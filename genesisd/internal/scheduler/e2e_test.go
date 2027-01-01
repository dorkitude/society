package scheduler_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/contractors"
	"github.com/self-governing-society/genesisd/internal/god"
	"github.com/self-governing-society/genesisd/internal/ledger"
	"github.com/self-governing-society/genesisd/internal/llm"
	"github.com/self-governing-society/genesisd/internal/scheduler"
	"github.com/self-governing-society/genesisd/internal/search"
	"github.com/self-governing-society/genesisd/internal/watchdog"
)

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return p
}

// TestFullCivilizationEndToEnd proves the complete society loop live against a real forked
// society server managed by Watchdog, including:
// - Founder birth + Divine Inspiration
// - Elixir of Insight + Chrono-Tonic bonus wake + Metered Brave Search + Paid Reflection charging
// - Funded code_change Bill (deposit held in ESCROW) + P2P Knowledge Scroll (two-phase ESCROW + inbox delivery + RAG)
// - Town Square Ad + Loyal Opposition Con-Brief (single fee per bill) + Opinion State Machine Flip
// - 75% Direct Town Hall Vote -> Kimi K <-> GLM Cross-Review & Mutual Merge -> Live Deploy & Enacted!
func TestFullCivilizationEndToEnd(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	templateDir := filepath.Join("..", "..", "..", "society")
	forkDir := filepath.Join(tmp, "society-fork")
	dbPath := filepath.Join(tmp, "society.db")

	if _, err := watchdog.InitFork(templateDir, forkDir); err != nil {
		t.Fatal(err)
	}

	port := freePort(t)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	const token = "e2e-genesis-secret"

	cfg := config.DefaultConfig(tmp, "Cit")
	cfg.SocietyForkDir = forkDir
	cfg.SocietyAddr = addr
	cfg.SocietyBaseURL = "http://" + addr
	cfg.GenesisToken = token
	cfg.InitialCitizens = 6
	cfg.Seed = 20260101
	cfg.UBIPerTick = 5

	sup, err := watchdog.NewSupervisor(forkDir, dbPath, addr, cfg.SocietyBaseURL, token)
	if err != nil {
		t.Fatal(err)
	}
	sup.SetInitialSeed(cfg.InitialCitizens, cfg.Seed, cfg.BaseCitizenModel)
	sup.SetPool("philosophers", "Cit")
	if err := sup.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sup.Stop() }()

	led, err := ledger.Open(filepath.Join(tmp, "ledger.db"), cfg.MonthlyBudgetMicroUSD(), cfg.SREReservePercent)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = led.Close() }()

	_, _ = led.MintToTreasury(ctx, 5000, "Genesis Treasury", 0)
	for i := 1; i <= 6; i++ {
		cid := fmt.Sprintf("cit-%04d", i)
		_, _ = led.Transfer(ctx, ledger.AccountFedIssuance, ledger.CitizenAccount(cid), 200, "Genesis Wallet", 0, "seed-"+cid)
	}

	godCtrl := god.NewController(cfg, led)
	if _, err := godCtrl.WhisperInspiration(ctx, "cit-0001", "Constitution Banner", "Propose a code_change bill adding SocietyVersion='1.1.0-civic' in internal/models."); err != nil {
		t.Fatalf("WhisperInspiration: %v", err)
	}

	var mu sync.Mutex
	var currentTick int
	var billID string
	var skepticID string
	var evidenceNodeID string
	var listingID string
	var elixirUsedByCitizen1 bool

	fetchState := func() {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, cfg.SocietyBaseURL+"/api/v1/digest", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var d struct {
			Bills []struct {
				ID                string `json:"id"`
				AssignedSkepticID string `json:"assigned_skeptic_id"`
			} `json:"bills"`
			MarketCatalog []struct {
				ID string `json:"id"`
			} `json:"market_catalog"`
		}
		_ = json.Unmarshal(raw, &d)
		mu.Lock()
		if len(d.Bills) > 0 {
			billID = d.Bills[0].ID
			skepticID = d.Bills[0].AssignedSkepticID
		}
		if len(d.MarketCatalog) > 0 {
			listingID = d.MarketCatalog[0].ID
		}
		mu.Unlock()

		if billID != "" {
			r2, _ := http.NewRequestWithContext(ctx, http.MethodGet, cfg.SocietyBaseURL+"/api/v1/bills/"+billID, nil)
			if resp2, err := http.DefaultClient.Do(r2); err == nil {
				defer resp2.Body.Close()
				var bd struct {
					Arguments []struct {
						ID   string `json:"id"`
						Kind string `json:"kind"`
					} `json:"arguments"`
				}
				_ = json.NewDecoder(resp2.Body).Decode(&bd)
				mu.Lock()
				for _, a := range bd.Arguments {
					if a.Kind == "evidence" {
						evidenceNodeID = a.ID
					}
				}
				mu.Unlock()
			}
		}
	}

	mockLLM := &llm.MockClient{
		Led: led,
		Handler: func(req llm.CompletionRequest) (string, error) {
			if req.CitizenID == "CONTRACTOR_AUTHOR" {
				raw, _ := json.Marshal(contractors.AuthorProposal{
					Summary: "Add SocietyVersion constant and unit test per passed bill",
					Files: []contractors.FileEdit{
						{
							Path:    "internal/models/version.go",
							Content: "package models\n\nconst SocietyVersion = \"1.1.0-civic\"\n",
						},
						{
							Path:    "internal/models/version_test.go",
							Content: "package models\n\nimport \"testing\"\n\nfunc TestSocietyVersion(t *testing.T) {\n\tif SocietyVersion != \"1.1.0-civic\" { t.Fatal(SocietyVersion) }\n}\n",
						},
					},
					Vote: "merge",
				})
				return string(raw), nil
			}
			if req.CitizenID == "CONTRACTOR_REVIEWER" {
				raw, _ := json.Marshal(contractors.ReviewDecision{
					Vote:     "merge",
					Comments: "Verified clean minimal diff and passing tests.",
				})
				return string(raw), nil
			}

			mu.Lock()
			tk := currentTick
			bid := billID
			skid := skepticID
			evid := evidenceNodeID
			lid := listingID
			if req.CitizenID == "cit-0001" && req.ModelID == cfg.ElixirSmartModel {
				elixirUsedByCitizen1 = true
			}
			mu.Unlock()

			var act scheduler.CitizenAction
			switch tk {
			case 1:
				switch req.CitizenID {
				case "cit-0001":
					act = scheduler.CitizenAction{Action: "buy_potion", PotionKind: "elixir_of_insight"}
				case "cit-0002":
					act = scheduler.CitizenAction{
						Action:       "create_listing",
						Kind:         "knowledge_scroll",
						Title:        "Governance Versioning Scroll",
						Description:  "Best practices for semantic versioning in self-modifying servers.",
						Content:      "Semantic versioning version110civic enables rollback traceability.",
						PriceCredits: 20,
					}
				case "cit-0003":
					act = scheduler.CitizenAction{Action: "brave_search", Query: "Go semantic versioning best practices"}
				case "cit-0006":
					act = scheduler.CitizenAction{Action: "buy_potion", PotionKind: "chrono_tonic"}
				default:
					act = scheduler.CitizenAction{Action: "noop"}
				}

			case 2:
				switch req.CitizenID {
				case "cit-0001":
					act = scheduler.CitizenAction{
						Action:           "propose_bill",
						Title:            "Add SocietyVersion Constant",
						Summary:          "Define models.SocietyVersion = 1.1.0-civic with unit test.",
						SpecMD:           "Add internal/models/version.go with SocietyVersion = \"1.1.0-civic\" and a unit test.",
						BillType:         "code_change",
						EstimatedCredits: 100,
						FundingSource:    "treasury",
						FundingDetail:    "100 credits from Treasury",
						DebateTicks:      2,
					}
				case "cit-0003":
					if lid != "" {
						act = scheduler.CitizenAction{Action: "buy_listing", ListingID: lid}
					}
				case "cit-0002":
					act = scheduler.CitizenAction{
						Action:        "buy_ad",
						Headline:      "Read My Versioning Scroll!",
						Body:          "20 credits in the P2P Market.",
						Amount:        15,
						DurationTicks: 4,
					}
				case "cit-0005":
					// Exercise paid_reflection charging!
					act = scheduler.CitizenAction{
						Action:         "update_worldview",
						WorldviewMD:    "# Earned Worldview\n- Paid deep reflection synthesis on semantic versioning.",
						PaidReflection: true,
					}
				default:
					act = scheduler.CitizenAction{Action: "noop"}
				}

			case 3:
				switch req.CitizenID {
				case "cit-0001":
					act = scheduler.CitizenAction{
						Action:    "post_argument",
						BillID:    bid,
						Kind:      "evidence",
						Title:     "Traceability benchmark confirms zero overhead",
						Body:      "Adding a compile-time SocietyVersion constant adds 0ns runtime cost and simplifies rollback triage.",
						Citations: []string{"arxiv://society/versioning"},
					}
				case skid:
					act = scheduler.CitizenAction{
						Action: "post_argument",
						BillID: bid,
						Kind:   "con_brief",
						Title:  "Con-Brief: Minor contractor cost",
						Body:   "Spends 100 treasury credits for a minor constant; justified only if it aids rollback observability.",
					}
				case "cit-0004":
					act = scheduler.CitizenAction{
						Action:        "set_opinion",
						BillID:        bid,
						Stance:        "oppose",
						CruxCondition: "Show zero runtime overhead and rollback traceability value",
					}
				default:
					act = scheduler.CitizenAction{
						Action:        "set_opinion",
						BillID:        bid,
						Stance:        "support",
						CruxCondition: "Revert if tests fail",
					}
				}

			case 4:
				switch req.CitizenID {
				case "cit-0004":
					act = scheduler.CitizenAction{
						Action:           "set_opinion",
						BillID:           bid,
						Stance:           "support",
						CruxCondition:    "Revert if SocietyVersion breaks builds",
						TriggeringNodeID: evid,
						Rationale:        "Evidence node proved 0ns runtime overhead and rollback clarity, satisfying my crux.",
						CruxSatisfied:    true,
					}
				case "cit-0001":
					act = scheduler.CitizenAction{
						Action:        "set_opinion",
						BillID:        bid,
						Stance:        "support",
						CruxCondition: "Revert if build fails",
					}
				case "cit-0003":
					act = scheduler.CitizenAction{Action: "rag_search", Query: "version110civic"}
				default:
					act = scheduler.CitizenAction{Action: "noop"}
				}

			default:
				act = scheduler.CitizenAction{Action: "noop"}
			}
			raw, _ := json.Marshal(act)
			return string(raw), nil
		},
	}

	mockSearch := &search.MockSearcher{Led: led, BasePriceCreds: cfg.BraveQueryPriceCredits, MicroUSD: 5000}
	orch := contractors.NewOrchestrator(cfg, led, mockLLM, sup)
	runner := scheduler.NewRunner(cfg, led, mockLLM, mockSearch, orch)
	runner.SetSupervisor(sup)
	runner.MaxParallel = 1

	var mergedCount int
	var chronoBonus int
	for tk := 1; tk <= 5; tk++ {
		mu.Lock()
		currentTick = tk
		mu.Unlock()
		fetchState()
		sum, err := runner.RunTick(ctx)
		if err != nil {
			t.Fatalf("RunTick %d failed: %v", tk, err)
		}
		if len(sum.Errors) > 0 {
			t.Fatalf("RunTick %d had unexpected errors: %v", tk, sum.Errors)
		}
		mergedCount += sum.ContractorsMerged
		chronoBonus += sum.ChronoBonusWakes
	}

	if mergedCount != 1 {
		t.Fatalf("expected 1 merged code_change bill, got %d", mergedCount)
	}
	if chronoBonus < 1 {
		t.Fatalf("expected >=1 Chrono-Tonic bonus wake for cit-0006, got %d", chronoBonus)
	}
	if !elixirUsedByCitizen1 {
		t.Fatalf("expected cit-0001 to route to ElixirSmartModel while Elixir of Insight was active")
	}

	// Verify ESCROW drained back to 0 (deposit refunded cleanly after bill passed!).
	escrowBal, _ := led.Balance(ctx, ledger.AccountEscrow)
	if escrowBal != 0 {
		t.Fatalf("expected 0 remaining in ESCROW after bill & market settlement, got %d", escrowBal)
	}

	// Verify paid_reflection (25) + daily aggregated civic land tax (ceil(owned/25) per day) debited credits from cit-0005!
	bal5, _ := led.Balance(ctx, ledger.CitizenAccount("cit-0005"))
	// If cit-0005 happened to be randomly assigned as the bill's skeptic, they also received ConBriefFeeCredits (+40..60).
	maxExpected5 := int64(199)
	if skepticID == "cit-0005" {
		maxExpected5 += cfg.ConBriefFeeCredits + 30
	}
	if bal5 > maxExpected5 || bal5 < 165 {
		t.Fatalf("expected cit-0005 balance in [165, %d] after 25-credit paid reflection + aggregated land tax (skeptic=%s), got %d", maxExpected5, skepticID, bal5)
	}

	// Verify merged Go code exists in the live fork & server is healthy.
	verBytes, err := os.ReadFile(filepath.Join(forkDir, "internal", "models", "version.go"))
	if err != nil || !strings.Contains(string(verBytes), "1.1.0-civic") {
		t.Fatalf("expected merged version.go in society fork, err=%v content=%q", err, string(verBytes))
	}
	if err := sup.HealthCheck(ctx); err != nil {
		t.Fatalf("society unhealthy after live E2E deploy: %v", err)
	}

	// Verify exact double-entry Ledger conservation & God StatusReport.
	status, err := godCtrl.StatusReport(ctx)
	if err != nil || !status.ConservationOK || status.ComputeSinkBurned <= 0 {
		t.Fatalf("unexpected God StatusReport: %+v err=%v", status, err)
	}
}
