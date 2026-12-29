package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/lux-society/genesisd/internal/config"
	"github.com/lux-society/genesisd/internal/contractors"
	"github.com/lux-society/genesisd/internal/god"
	"github.com/lux-society/genesisd/internal/ledger"
	"github.com/lux-society/genesisd/internal/llm"
	"github.com/lux-society/genesisd/internal/scheduler"
	"github.com/lux-society/genesisd/internal/search"
	"github.com/lux-society/genesisd/internal/watchdog"
	"github.com/lux-society/genesisd/internal/weather"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	sub := os.Args[1]
	args := os.Args[2:]
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	switch sub {
	case "init-lux":
		cmdInitLux(ctx, args)
	case "init-nox":
		cmdInitNox(ctx, args)
	case "run":
		cmdRun(ctx, args)
	case "tick":
		cmdTick(ctx, args)
	case "god":
		cmdGod(ctx, args)
	case "expand-fantasy":
		cmdExpandFantasy(ctx, args)
	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`genesisd — Immutable Outer Supervisor, Ledger, Budget Governor & God/Fed Controller for Lux

Usage:
  genesisd init-lux [--base-dir .] [--citizens 50] [--budget 200] [--ticks-per-day 4] [--force]
  genesisd run      [--config data/lux/config.json] [--simulate]
  genesisd tick     [--config data/lux/config.json] [--ticks 1] [--simulate]
  genesisd god      <status|decree|inspire|mint|burn|grant|helicopter> [--config data/lux/config.json] [flags]
  genesisd expand-fantasy [--config data/lux/config.json] [--add 240] [--treasury-topup 15000]

Environment variables (auto-loaded from ~/.config/genesisd/.env):
  FIREWORKS_API_KEY   Fireworks Serverless API key (required unless --simulate)
  BRAVE_API_KEY       Brave Search API key
  LUX_GENESIS_TOKEN   Shared secret between genesisd and society`)
}

// acquireProcessLock uses an exclusive non-blocking flock so `genesisd run` and `genesisd tick`
// can NEVER split-brain supervise or mutate SocietyForkDir concurrently!
func acquireProcessLock(dataDir string) (*os.File, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(dataDir, "genesisd.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("another genesisd supervisor is already active (lock %s held): %w", lockPath, err)
	}
	return f, nil
}

func cmdInitLux(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("init-lux", flag.ExitOnError)
	baseDir := fs.String("base-dir", ".", "Project root containing society/ template")
	citizens := fs.Int("citizens", 50, "Initial Lux founding citizens")
	budget := fs.Float64("budget", 200.0, "Monthly USD hard budget cap")
	tpd := fs.Int("ticks-per-day", 4, "Global ticks per day (1..1440)")
	force := fs.Bool("force", false, "Overwrite existing config.json if present")
	_ = fs.Parse(args)

	if *citizens <= 0 {
		log.Fatalf("--citizens must be > 0")
	}
	if *budget < 0 {
		log.Fatalf("--budget must be >= 0")
	}
	if *tpd < 1 || *tpd > 1440 {
		log.Fatalf("--ticks-per-day must be between 1 and 1440")
	}

	absBase, err := filepath.Abs(*baseDir)
	if err != nil {
		log.Fatal(err)
	}
	cfg := config.DefaultLux(absBase)
	cfg.InitialCitizens = *citizens
	cfg.MonthlyBudgetUSD = *budget
	cfg.TicksPerDay = *tpd

	cfgPath := filepath.Join(cfg.DataDir, "config.json")
	if !*force {
		if _, err := os.Stat(cfgPath); err == nil {
			log.Fatalf("config %s already exists (pass --force to overwrite)", cfgPath)
		}
	}

	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		log.Fatal(err)
	}

	commit, err := watchdog.InitFork(cfg.SocietyTemplate, cfg.SocietyForkDir)
	if err != nil {
		log.Fatalf("init Lux fork: %v", err)
	}

	ledPath := filepath.Join(cfg.DataDir, "ledger.db")
	led, err := ledger.Open(ledPath, cfg.MonthlyBudgetMicroUSD(), cfg.SREReservePercent)
	if err != nil {
		log.Fatalf("open ledger: %v", err)
	}
	defer func() { _ = led.Close() }()

	// Idempotent Genesis endowments (safe even if re-run when Treasury balance happens to be 0!).
	if _, err := led.Transfer(ctx, ledger.AccountFedIssuance, ledger.AccountTreasury, cfg.InitialTreasuryCredits, "Genesis Treasury Endowment", 0, "genesis-treasury-endow"); err != nil && !errors.Is(err, ledger.ErrDuplicateIdemKey) {
		log.Fatalf("mint genesis treasury: %v", err)
	}
	for i := 1; i <= cfg.InitialCitizens; i++ {
		cid := fmt.Sprintf("lux-%04d", i)
		if _, err := led.Transfer(ctx, ledger.AccountFedIssuance, ledger.CitizenAccount(cid), cfg.InitialCitizenCredits, "Genesis Citizen Endowment", 0, "genesis-endow-"+cid); err != nil && !errors.Is(err, ledger.ErrDuplicateIdemKey) {
			log.Fatalf("endow citizen %s: %v", cid, err)
		}
	}

	if err := cfg.Save(cfgPath); err != nil {
		log.Fatalf("save config: %v", err)
	}

	tokHint := os.Getenv("LUX_GENESIS_TOKEN")
	if tokHint == "" {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		tokHint = hex.EncodeToString(b)
	}

	fmt.Printf("Lux initialized!\n  Fork repo:   %s (commit %s)\n  Ledger DB:   %s\n  Config:      %s\n  Budget cap:  $%.2f/month (%d ticks/day, %d citizens)\n",
		cfg.SocietyForkDir, commit, ledPath, cfgPath, cfg.MonthlyBudgetUSD, cfg.TicksPerDay, cfg.InitialCitizens)
	if os.Getenv("LUX_GENESIS_TOKEN") == "" {
		fmt.Printf("\nSet your environment variables before running:\n  export LUX_GENESIS_TOKEN=%s\n  export FIREWORKS_API_KEY=...\n  export BRAVE_API_KEY=...\n", tokHint)
	}
}

func cmdInitNox(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("init-nox", flag.ExitOnError)
	baseDir := fs.String("base-dir", ".", "Project root containing society-fork-template/")
	citizens := fs.Int("citizens", 60, "Initial Nox citizens (50% Normies, 25% Philosophers, 25% Supervillains)")
	budget := fs.Float64("budget", 25.0, "Monthly USD hard budget cap for Nox")
	tpd := fs.Int("ticks-per-day", 4, "Global ticks per day")
	force := fs.Bool("force", false, "Overwrite existing config.json if present")
	_ = fs.Parse(args)

	absBase, err := filepath.Abs(*baseDir)
	if err != nil {
		log.Fatal(err)
	}
	cfg := config.DefaultNox(absBase)
	cfg.InitialCitizens = *citizens
	cfg.MonthlyBudgetUSD = *budget
	cfg.TicksPerDay = *tpd

	cfgPath := filepath.Join(cfg.DataDir, "config.json")
	if !*force {
		if _, err := os.Stat(cfgPath); err == nil {
			log.Fatalf("config %s already exists (pass --force to overwrite)", cfgPath)
		}
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	commit, err := watchdog.InitFork(cfg.SocietyTemplate, cfg.SocietyForkDir)
	if err != nil {
		log.Fatalf("init Nox core-backed fork: %v", err)
	}

	ledPath := filepath.Join(cfg.DataDir, "ledger.db")
	led, err := ledger.Open(ledPath, cfg.MonthlyBudgetMicroUSD(), cfg.SREReservePercent)
	if err != nil {
		log.Fatalf("open Nox ledger: %v", err)
	}
	defer func() { _ = led.Close() }()

	if _, err := led.Transfer(ctx, ledger.AccountFedIssuance, ledger.AccountTreasury, cfg.InitialTreasuryCredits, "Genesis Treasury Endowment", 0, "genesis-treasury-endow"); err != nil && !errors.Is(err, ledger.ErrDuplicateIdemKey) {
		log.Fatalf("mint nox treasury: %v", err)
	}
	// Seed citizen purses + 20 House vaults with realistic Pareto endowments!
	houseSeeds := map[string]int64{
		"house-solis": 2400, "house-ironvein": 2200, "house-vance-marlowe": 2100, "house-ashblood": 1900, "house-starweaver": 2000,
		"house-corvus": 1300, "house-sterling": 1200, "oakhart-compact": 1100, "hearth-trade-league": 1100, "golden-clearinghouse": 1350, "red-vial-syndicate": 1150,
		"royal-astral-collegium": 5000, "guild-of-scales": 4500, "luminous-stacks": 3500, "lantern-press-syndicate": 3000,
		"quarry-kin-covenant": 550, "lens-wright-clan": 600, "wharf-runners-guild": 450, "granary-hearth-kin": 500, "under-ward-fellowship": 450,
	}
	for hid, amt := range houseSeeds {
		if _, err := led.Transfer(ctx, ledger.AccountFedIssuance, "house:"+hid, amt, "Genesis House Vault Endowment", 0, "genesis-house-"+hid); err != nil && !errors.Is(err, ledger.ErrDuplicateIdemKey) {
			log.Fatalf("endow house %s: %v", hid, err)
		}
	}
	for i := 1; i <= cfg.InitialCitizens; i++ {
		cid := fmt.Sprintf("nox-%04d", i)
		// Realistic Pareto spread: wealthy ~350, middle ~140, modest ~60
		var endow int64 = 120
		switch i % 5 {
		case 0:
			endow = 380
		case 1:
			endow = 210
		case 2:
			endow = 120
		case 3:
			endow = 75
		case 4:
			endow = 45
		}
		if _, err := led.Transfer(ctx, ledger.AccountFedIssuance, ledger.CitizenAccount(cid), endow, "Genesis Citizen Endowment", 0, "genesis-endow-"+cid); err != nil && !errors.Is(err, ledger.ErrDuplicateIdemKey) {
			log.Fatalf("endow citizen %s: %v", cid, err)
		}
	}

	if err := cfg.Save(cfgPath); err != nil {
		log.Fatalf("save Nox config: %v", err)
	}
	fmt.Printf("Nox (World of Night) initialized!\n  Core-backed Laws repo: %s (commit %s)\n  Ledger DB:             %s\n  Config:                %s\n  Mix:                   50%% Normies / 25%% Philosophers / 25%% Supervillains (%d citizens)\n  Budget cap:            $%.2f/month\n",
		cfg.SocietyForkDir, commit, ledPath, cfgPath, cfg.InitialCitizens, cfg.MonthlyBudgetUSD)
}

func cmdRun(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	cfgPath := fs.String("config", "data/lux/config.json", "Path to Lux config.json")
	controlAddr := fs.String("control-addr", "127.0.0.1:8081", "Local genesisd control API for live manual ticks")
	simulate := fs.Bool("simulate", false, "Run with offline mock LLM & Brave Search (no API keys required)")
	_ = fs.Parse(args)

	cfg, led, sup, runner := mustLoadRuntime(*cfgPath, *simulate)
	defer func() { _ = led.Close() }()

	lockFile, err := acquireProcessLock(cfg.DataDir)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = lockFile.Close() }()

	if err := sup.Start(ctx); err != nil {
		log.Fatalf("start supervised society: %v", err)
	}
	defer func() { _ = sup.Stop() }()

	// Expose local token-authenticated control endpoint so `genesisd tick` can trigger
	// ticks inside the single active supervisor process without split-brain locking.
	var ctrlSrv *http.Server
	if *controlAddr != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("POST /control/v1/tick", func(w http.ResponseWriter, r *http.Request) {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Genesis-Token")), []byte(cfg.GenesisToken)) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			sum, err := runner.RunTick(r.Context())
			w.Header().Set("Content-Type", "application/json")
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			_ = json.NewEncoder(w).Encode(sum)
		})
		ctrlSrv = &http.Server{
			Addr:              *controlAddr,
			Handler:           mux,
			ReadHeaderTimeout: 10 * time.Second,
		}
		go func() {
			if err := ctrlSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("control server error: %v", err)
			}
		}()
		defer func() {
			shCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = ctrlSrv.Shutdown(shCtx)
		}()
	}

	log.Printf("Lux is LIVE! Observer dashboard: %s (control: %s)", cfg.SocietyBaseURL, *controlAddr)
	if err := runner.RunLoop(ctx); err != nil && ctx.Err() == nil {
		log.Fatalf("scheduler loop exited: %v", err)
	}
}

func cmdTick(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("tick", flag.ExitOnError)
	cfgPath := fs.String("config", "data/lux/config.json", "Path to Lux config.json")
	controlAddr := fs.String("control-addr", "127.0.0.1:8081", "Control address if genesisd run is active")
	ticks := fs.Int("ticks", 1, "Number of ticks to execute sequentially")
	simulate := fs.Bool("simulate", false, "Run with offline mock LLM & Brave Search (no API keys required)")
	_ = fs.Parse(args)

	if *ticks < 1 {
		log.Fatal("--ticks must be >= 1")
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}

	// If `genesisd run` is already holding the supervisor lock, forward ticks cleanly to its control API!
	lockFile, lockErr := acquireProcessLock(cfg.DataDir)
	if lockErr != nil && !*simulate && *controlAddr != "" && cfg.GenesisToken != "" {
		client := &http.Client{Timeout: 30 * time.Minute}
		var summaries []scheduler.TickSummary
		for i := 0; i < *ticks; i++ {
			req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+*controlAddr+"/control/v1/tick", nil)
			req.Header.Set("X-Genesis-Token", cfg.GenesisToken)
			resp, err := client.Do(req)
			if err != nil {
				log.Fatalf("forward tick %d to genesisd run: %v", i+1, err)
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				log.Fatalf("control tick %d HTTP %d: %s", i+1, resp.StatusCode, strings.TrimSpace(string(body)))
			}
			var sum scheduler.TickSummary
			if err := json.Unmarshal(body, &sum); err != nil {
				log.Fatalf("decode tick %d: %v", i+1, err)
			}
			summaries = append(summaries, sum)
		}
		if len(summaries) == 1 {
			out, _ := json.MarshalIndent(summaries[0], "", "  ")
			fmt.Println(string(out))
			return
		}
		out, _ := json.MarshalIndent(summaries, "", "  ")
		fmt.Println(string(out))
		return
	}
	if lockErr != nil {
		log.Fatal(lockErr)
	}
	defer func() { _ = lockFile.Close() }()

	_, led, sup, runner := mustLoadRuntime(*cfgPath, *simulate)
	defer func() { _ = led.Close() }()

	if err := sup.Start(ctx); err != nil {
		log.Fatalf("start supervised society for tick: %v", err)
	}
	defer func() { _ = sup.Stop() }()

	var summaries []scheduler.TickSummary
	for i := 0; i < *ticks; i++ {
		sum, err := runner.RunTick(ctx)
		if err != nil {
			log.Fatalf("tick %d failed: %v", i+1, err)
		}
		summaries = append(summaries, sum)
	}
	if len(summaries) == 1 {
		out, _ := json.MarshalIndent(summaries[0], "", "  ")
		fmt.Println(string(out))
		return
	}
	out, _ := json.MarshalIndent(summaries, "", "  ")
	fmt.Println(string(out))
}

func cmdGod(ctx context.Context, args []string) {
	if len(args) < 1 {
		usage()
		os.Exit(1)
	}
	action := args[0]
	fs := flag.NewFlagSet("god-"+action, flag.ExitOnError)
	cfgPath := fs.String("config", "data/lux/config.json", "Path to Lux config.json")
	title := fs.String("title", "", "Decree/Inspiration title")
	summary := fs.String("summary", "", "Decree summary or Inspiration prompt")
	spec := fs.String("spec", "", "Optional markdown specification")
	billType := fs.String("type", "divine_decree", "Bill type (divine_decree or code_change)")
	citizenID := fs.String("citizen", "", "Target citizen ID (or comma-separated IDs for helicopter)")
	dropID := fs.String("drop-id", "", "Idempotency ID for Fed helicopter drop")
	amount := fs.Int64("amount", 0, "Credit amount")
	tickVal := fs.Int64("tick", 0, "Tick number for ledger metadata")
	reason := fs.String("reason", "Fed operation", "Ledger reason")
	_ = fs.Parse(args[1:])

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if (action == "decree" || action == "inspire") && cfg.GenesisToken == "" {
		log.Fatal("LUX_GENESIS_TOKEN environment variable is required for decree/inspire")
	}

	led, err := ledger.Open(filepath.Join(cfg.DataDir, "ledger.db"), cfg.MonthlyBudgetMicroUSD(), cfg.SREReservePercent)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = led.Close() }()

	ctrl := god.NewController(cfg, led)
	var out any
	switch action {
	case "status":
		out, err = ctrl.StatusReport(ctx)
	case "decree":
		out, err = ctrl.IssueDivineDecree(ctx, god.DecreeInput{Title: *title, Summary: *summary, SpecMD: *spec, BillType: *billType})
	case "inspire":
		out, err = ctrl.WhisperInspiration(ctx, *citizenID, *title, *summary)
	case "mint":
		out, err = ctrl.FedMint(ctx, *amount, *reason, *tickVal)
	case "burn":
		out, err = ctrl.FedBurn(ctx, *amount, *reason, *tickVal)
	case "grant":
		out, err = ctrl.FedDivineGrant(ctx, *citizenID, *amount, *reason, *tickVal)
	case "helicopter":
		ids := strings.Split(*citizenID, ",")
		out, err = ctrl.FedHelicopterDrop(ctx, *dropID, ids, *amount, *reason, *tickVal)
	default:
		log.Fatalf("unknown god subcommand %q", action)
	}
	if err != nil {
		log.Fatal(err)
	}
	raw, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(raw))
}

func mustLoadRuntime(cfgPath string, simulate bool) (config.Config, *ledger.Ledger, *watchdog.Supervisor, *scheduler.Runner) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if cfg.GenesisToken == "" {
		log.Fatal("LUX_GENESIS_TOKEN environment variable (or .env entry) is required")
	}
	if !simulate && cfg.FireworksAPIKey == "" {
		log.Fatal("FIREWORKS_API_KEY environment variable (or .env entry) is required (or pass --simulate for offline dry-run)")
	}
	led, err := ledger.Open(filepath.Join(cfg.DataDir, "ledger.db"), cfg.MonthlyBudgetMicroUSD(), cfg.SREReservePercent)
	if err != nil {
		log.Fatal(err)
	}
	_, _ = led.ReconcileStaleReservations(context.Background(), 10*time.Minute)

	dbPath := filepath.Join(cfg.DataDir, "society.db")
	sup, err := watchdog.NewSupervisor(cfg.SocietyForkDir, dbPath, cfg.SocietyAddr, cfg.SocietyBaseURL, cfg.GenesisToken)
	if err != nil {
		log.Fatal(err)
	}
	sup.SetInitialSeed(cfg.InitialCitizens, cfg.Seed, cfg.BaseCitizenModel)
	sup.SetPool(cfg.Pool, cfg.SocietyName)

	var llmCl llm.Client
	var searchCl search.Searcher
	if simulate {
		llmCl = newSimulatedLLM(led)
		searchCl = &search.MockSearcher{Led: led, BasePriceCreds: cfg.BraveQueryPriceCredits, MicroUSD: 5000}
	} else {
		llmCl = llm.NewFireworksClient(cfg.FireworksBaseURL, cfg.FireworksAPIKey, led)
		searchCl = search.NewBraveClient(cfg, led)
	}
	orch := contractors.NewOrchestrator(cfg, led, llmCl, sup)
	runner := scheduler.NewRunner(cfg, led, llmCl, searchCl, orch)
	runner.SetSupervisor(sup)
	if !simulate && (cfg.WeatherLat != 0 || cfg.WeatherLon != 0) {
		runner.SetWeatherOracle(weather.NewOracle(cfg.WeatherLat, cfg.WeatherLon))
	}
	return cfg, led, sup, runner
}

// newSimulatedLLM drives realistic offline citizen/contractor actions for `--simulate` smoke tests.
func newSimulatedLLM(led *ledger.Ledger) llm.Client {
	return &llm.MockClient{
		Led: led,
		Handler: func(req llm.CompletionRequest) (string, error) {
			if req.CitizenID == "CONTRACTOR_AUTHOR" {
				raw, _ := json.Marshal(contractors.AuthorProposal{
					Summary: "Add simulated Lux charter constant and unit test",
					Files: []contractors.FileEdit{
						{Path: "internal/models/charter.go", Content: "package models\n\nconst LuxCharter = \"Open Evidence, Honest Revision\"\n"},
						{Path: "internal/models/charter_test.go", Content: "package models\n\nimport \"testing\"\n\nfunc TestLuxCharter(t *testing.T) { if LuxCharter == \"\" { t.Fatal(\"empty\") } }\n"},
					},
					Vote: "merge",
				})
				return string(raw), nil
			}
			if req.CitizenID == "CONTRACTOR_REVIEWER" {
				raw, _ := json.Marshal(contractors.ReviewDecision{Vote: "merge", Comments: "Simulated cross-review passed."})
				return string(raw), nil
			}

			// Parse tick & open bills from the wake prompt so simulated citizens debate coherently!
			userPrompt := ""
			if len(req.Messages) > 1 {
				userPrompt = req.Messages[1].Content
			}
			var tick int64
			_, _ = fmt.Sscanf(userPrompt, "=== HIGH SPIRE SKY-WATCH (CYCLE %d) ===", &tick)

			var digest struct {
				Bills []struct {
					ID                string `json:"id"`
					Status            string `json:"status"`
					AssignedSkepticID string `json:"assigned_skeptic_id"`
					ConBriefSubmitted bool   `json:"con_brief_filed"`
				} `json:"bills"`
				MarketCatalog []struct {
					ID       string `json:"id"`
					SellerID string `json:"seller_id"`
				} `json:"market_catalog"`
			}
			if idx := strings.Index(userPrompt, "=== LUX TOWN SQUARE GAZETTE ==="); idx != -1 {
				sub := userPrompt[idx:]
				if start := strings.Index(sub, "{"); start != -1 {
					if end := strings.Index(sub, "\n=== LUX EXCHEQUER"); end > start {
						_ = json.Unmarshal([]byte(strings.TrimSpace(sub[start:end])), &digest)
					}
				}
			}

			var act scheduler.CitizenAction
			switch {
			case tick == 1 && req.CitizenID == "lux-0001":
				act = scheduler.CitizenAction{
					Action:           "propose_bill",
					Title:            "Codify Lux Charter Constant",
					Summary:          "Add models.LuxCharter to society codebase for public auditability.",
					SpecMD:           "Add internal/models/charter.go with LuxCharter and unit test.",
					BillType:         "code_change",
					EstimatedCredits: 100,
					FundingSource:    "treasury",
					FundingDetail:    "100 credits from Lux Treasury",
					DebateTicks:      2,
				}
			case tick == 1 && req.CitizenID == "lux-0002":
				act = scheduler.CitizenAction{
					Action:       "create_listing",
					Kind:         "knowledge_scroll",
					Title:        "Lux Empirical Debate Handbook",
					Description:  "Crux-lock methodology and Bayesian updating guide.",
					Content:      "Always pre-register falsifiable cruxes before entering polar stances.",
					PriceCredits: 15,
				}
			case tick == 1 && req.CitizenID == "lux-0003":
				act = scheduler.CitizenAction{Action: "buy_potion", PotionKind: "elixir_of_insight"}
			case tick == 1 && req.CitizenID == "lux-0004":
				act = scheduler.CitizenAction{Action: "brave_search", Query: "deliberative democracy falsifiability"}
			case len(digest.Bills) > 0 && (digest.Bills[0].Status == "debating" || digest.Bills[0].Status == "voting"):
				b := digest.Bills[0]
				if b.Status == "debating" && !b.ConBriefSubmitted && req.CitizenID == b.AssignedSkepticID {
					act = scheduler.CitizenAction{
						Action: "post_argument",
						BillID: b.ID,
						Kind:   "con_brief",
						Title:  "Con-Brief: Opportunity cost of charter PR",
						Body:   "Spends 100 credits from Treasury that could fund an arXiv experiment.",
					}
				} else if b.Status == "debating" && req.CitizenID == "lux-0003" {
					act = scheduler.CitizenAction{
						Action:    "post_argument",
						BillID:    b.ID,
						Kind:      "evidence",
						Title:     "Zero-overhead auditability evidence",
						Body:      "Compile-time constants add 0ns latency and anchor rollback verification.",
						Citations: []string{"arxiv://lux/charter"},
					}
				} else if req.CitizenID == "lux-0005" && len(digest.MarketCatalog) > 0 && tick == 2 {
					act = scheduler.CitizenAction{Action: "buy_listing", ListingID: digest.MarketCatalog[0].ID}
				} else if req.CitizenID == "lux-0002" && tick == 2 {
					act = scheduler.CitizenAction{Action: "buy_ad", Headline: "Debate Handbook on Sale!", Body: "15 credits in P2P market.", Amount: 15, DurationTicks: 4}
				} else if req.CitizenID == "lux-0009" {
					act = scheduler.CitizenAction{Action: "set_opinion", BillID: b.ID, Stance: "oppose", CruxCondition: "Show measurable governance improvement"}
				} else if req.CitizenID == "lux-0010" {
					act = scheduler.CitizenAction{Action: "set_opinion", BillID: b.ID, Stance: "defer"}
				} else {
					act = scheduler.CitizenAction{Action: "set_opinion", BillID: b.ID, Stance: "support", CruxCondition: "Revert if tests fail or cost exceeds 100 credits"}
				}
			default:
				act = scheduler.CitizenAction{Action: "noop"}
			}
			raw, _ := json.Marshal(act)
			return string(raw), nil
		},
	}
}
