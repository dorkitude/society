package config

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// MicroUSDPerDollar converts USD dollars to exact integer micro-USD (1 USD = 1,000,000 micro-USD).
const MicroUSDPerDollar int64 = 1_000_000

// Config defines the immutable physics, budget governor, model routing, and economic parameters
// enforced by genesisd for a society. All secrets carry json:"-" and are loaded exclusively from env.
type Config struct {
	SocietyName       string  `json:"society_name"`
	Pool              string  `json:"pool,omitempty"` // "philosophers" | "mixed" | "adversarial" | "everyday"
	DataDir           string  `json:"data_dir"`
	SocietyTemplate   string  `json:"society_template"`
	SocietyForkDir    string  `json:"society_fork_dir"`
	SocietyAddr       string  `json:"society_addr"`
	SocietyBaseURL    string  `json:"society_base_url"`
	GenesisToken      string  `json:"-"` // Loaded from GENESIS_TOKEN env, never serialized to disk
	InitialCitizens   int     `json:"initial_citizens"`
	Seed              uint64  `json:"seed"`
	TicksPerDay       int     `json:"ticks_per_day"`
	MaxWakesPerDay    int     `json:"max_wakes_per_day,omitempty"` // 0 = EVERY active citizen wakes every Day!
	MonthlyBudgetUSD  float64 `json:"monthly_budget_usd"`
	DailyBudgetUSD    float64 `json:"daily_budget_usd,omitempty"`  // Optional hard daily USD spend ceiling (0 = unlimited within monthly cap)
	SREReservePercent int     `json:"sre_reserve_percent"` // Reserved % of budget kept strictly for crash recovery
	ClimateBiome      string  `json:"climate_biome,omitempty"` // Procedural seasonal climate biome (temperate_coastal | subarctic_maritime | continental_four_season | arid_highland | monsoon_archipelago)
	WeatherLat        float64 `json:"weather_lat"`             // Observer latitude for J2000 night-sky astronomy (and legacy climate fallback)
	WeatherLon        float64 `json:"weather_lon"`

	// Fireworks Serverless API (INT-tiered citizen cognition + dual-model contractors)
	FireworksBaseURL    string `json:"fireworks_base_url"`
	FireworksAPIKey     string `json:"-"` // Loaded from FIREWORKS_API_KEY env, never serialized to disk
	LowIntCitizenModel  string `json:"low_int_citizen_model"`
	BaseCitizenModel    string `json:"base_citizen_model"`
	HighIntCitizenModel string `json:"high_int_citizen_model"`
	ElixirSmartModel    string `json:"elixir_smart_model"`
	ContractorKimiModel string `json:"contractor_kimi_model"`
	ContractorGLMModel  string `json:"contractor_glm_model"`

	// Approximate per-1M-token pricing in USD for budget metering
	LowIntInputUSDPer1M      float64 `json:"low_int_input_usd_per_1m"`
	LowIntOutputUSDPer1M     float64 `json:"low_int_output_usd_per_1m"`
	BaseInputUSDPer1M        float64 `json:"base_input_usd_per_1m"`
	BaseOutputUSDPer1M       float64 `json:"base_output_usd_per_1m"`
	HighIntInputUSDPer1M     float64 `json:"high_int_input_usd_per_1m"`
	HighIntOutputUSDPer1M    float64 `json:"high_int_output_usd_per_1m"`
	ElixirInputUSDPer1M      float64 `json:"elixir_input_usd_per_1m"`
	ElixirOutputUSDPer1M     float64 `json:"elixir_output_usd_per_1m"`
	ContractorInputUSDPer1M  float64 `json:"contractor_input_usd_per_1m"`
	ContractorOutputUSDPer1M float64 `json:"contractor_output_usd_per_1m"`

	// Optional Secondary OpenAI-Compatible Provider (e.g., Featherless PAYG for cheap MoEs + abliterated villains)
	SecondaryBaseURL       string  `json:"secondary_base_url,omitempty"`
	SecondaryAPIKey        string  `json:"-"` // Loaded from SECONDARY_API_KEY or FEATHERLESS_API_KEY env; empty allowed for keyless proxies
	NormieModel            string  `json:"normie_model,omitempty"`
	NormieInputUSDPer1M    float64 `json:"normie_input_usd_per_1m,omitempty"`
	NormieOutputUSDPer1M   float64 `json:"normie_output_usd_per_1m,omitempty"`
	ScholarModel           string  `json:"scholar_model,omitempty"`
	ScholarInputUSDPer1M   float64 `json:"scholar_input_usd_per_1m,omitempty"`
	ScholarOutputUSDPer1M  float64 `json:"scholar_output_usd_per_1m,omitempty"`
	VillainModel           string  `json:"villain_model,omitempty"`
	VillainInputUSDPer1M   float64 `json:"villain_input_usd_per_1m,omitempty"`
	VillainOutputUSDPer1M  float64 `json:"villain_output_usd_per_1m,omitempty"`
	VillainMinTrait        int     `json:"villain_min_trait,omitempty"` // Route to VillainModel when Machiavellianism or MoralFlexibility >= threshold (default 70)
	VillainMaxPromptChars  int     `json:"villain_max_prompt_chars,omitempty"` // Context safety guard for 32K models (default 64000 chars)
	InferenceLogDir        string  `json:"inference_log_dir,omitempty"`        // Local spool dir for sharded YYYY/MM/DD/<type>/*.jsonl inference logs (override via SOCIETY_AI_LOG_DIR)

	// Brave Search API
	BraveBaseURL         string  `json:"brave_base_url"`
	BraveAPIKey          string  `json:"-"` // Loaded from BRAVE_API_KEY env, never serialized to disk
	BraveCostPerQueryUSD float64 `json:"brave_cost_per_query_usd"`

	// Base in-world economy prices (credits, before dynamic inflation multiplier)
	InitialTreasuryCredits int64 `json:"initial_treasury_credits"`
	InitialCitizenCredits  int64 `json:"initial_citizen_credits"`
	UBIPerTick             int64 `json:"ubi_per_tick"` // 5 credits/tick = 20 credits/day at 4 ticks/day
	ElixirPriceCredits     int64 `json:"elixir_price_credits"`
	ChronoTonicPrice       int64 `json:"chrono_tonic_price_credits"`
	SightDraughtPrice      int64 `json:"sight_draught_price_credits"`
	SightDraughtCharges    int   `json:"sight_draught_charges"`
	BraveQueryPriceCredits int64 `json:"brave_query_price_credits"`
	BillDepositCredits     int64 `json:"bill_deposit_credits"`
	ConBriefFeeCredits     int64 `json:"con_brief_fee_credits"`
	PassedBillReward       int64 `json:"passed_bill_reward_credits"`
	AdBaseCostCredits      int64 `json:"ad_base_cost_credits"`
	PaidReflectionCredits  int64 `json:"paid_reflection_credits"`
	ContractorJobBaseCost  int64 `json:"contractor_job_base_credits"`
	SREIncidentCost        int64 `json:"sre_incident_cost_credits"`
}

// SlugifyName converts a society display name into a clean lowercase filesystem/ID slug.
func SlugifyName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if (r == '-' || r == '_' || r == ' ') && b.Len() > 0 && b.String()[b.Len()-1] != '-' {
			b.WriteByte('-')
		}
		if b.Len() >= 24 {
			break
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "my-society"
	}
	return out
}

// DefaultConfig returns the standard configuration for a new self-governing society
// ($100/month cap, 4 ticks/day, upgradeable core-backed fork template, Kimi K + GLM contractors).
func DefaultConfig(baseDir, societyName string) Config {
	societyName = strings.TrimSpace(societyName)
	if societyName == "" {
		societyName = "MySociety"
	}
	slug := SlugifyName(societyName)
	dataDir := filepath.Join(baseDir, "data", slug)
	tplDir := filepath.Join(baseDir, "society-fork-template")
	if _, err := os.Stat(tplDir); err != nil {
		tplDir = filepath.Join(baseDir, "society")
	}
	return Config{
		SocietyName:              societyName,
		Pool:                     "mixed",
		DataDir:                  dataDir,
		SocietyTemplate:          tplDir,
		SocietyForkDir:           filepath.Join(dataDir, "repo"),
		SocietyAddr:              "127.0.0.1:8080",
		SocietyBaseURL:           "http://127.0.0.1:8080",
		GenesisToken:             os.Getenv("GENESIS_TOKEN"),
		InitialCitizens:          50,
		Seed:                     20260101,
		TicksPerDay:              4,
		MonthlyBudgetUSD:         100.0,
		SREReservePercent:        5,
		ClimateBiome:             "temperate_coastal",
		WeatherLat:               37.8715,  // Observer latitude/longitude for J2000 night-sky astronomy
		WeatherLon:               -122.2730,
		FireworksBaseURL:         "https://api.fireworks.ai/inference/v1",
		FireworksAPIKey:          os.Getenv("FIREWORKS_API_KEY"),
		LowIntCitizenModel:       "accounts/fireworks/models/nemotron-lightning-3p5-30b-a3b",
		BaseCitizenModel:         "accounts/fireworks/models/glm-5p3-flash",
		HighIntCitizenModel:      "accounts/fireworks/models/glm-5p4",
		ElixirSmartModel:         "accounts/fireworks/models/kimi-k3p1-pro",
		ContractorKimiModel:      "accounts/fireworks/models/kimi-k3p1-pro",
		ContractorGLMModel:       "accounts/fireworks/models/glm-5p4",
		LowIntInputUSDPer1M:      0.15,
		LowIntOutputUSDPer1M:     0.45,
		BaseInputUSDPer1M:        0.25,
		BaseOutputUSDPer1M:       0.75,
		HighIntInputUSDPer1M:     0.90,
		HighIntOutputUSDPer1M:    2.70,
		ElixirInputUSDPer1M:      0.90,
		ElixirOutputUSDPer1M:     2.70,
		ContractorInputUSDPer1M:  0.90,
		ContractorOutputUSDPer1M: 2.70,
		BraveBaseURL:             "https://api.search.brave.com/res/v1/web/search",
		BraveAPIKey:              os.Getenv("BRAVE_API_KEY"),
		BraveCostPerQueryUSD:     0.005,
		InitialTreasuryCredits:   10000,
		InitialCitizenCredits:    100,
		UBIPerTick:               0, // Replaced passive UBI with AP-driven labor, crafts, 7-day export ship & civic taxes!
		ElixirPriceCredits:       40,
		ChronoTonicPrice:         15,
		SightDraughtPrice:        20,
		SightDraughtCharges:      5,
		BraveQueryPriceCredits:   5,
		BillDepositCredits:       20,
		ConBriefFeeCredits:       20,
		PassedBillReward:         60,
		AdBaseCostCredits:        15,
		PaidReflectionCredits:    25,
		ContractorJobBaseCost:    100,
		SREIncidentCost:          150,
	}
}

// MonthlyBudgetMicroUSD returns the monthly cap in exact micro-USD.
// NaN, Inf, or <= 0 safely return 0 (hard $0 freeze, never unlimited!).
func (c Config) MonthlyBudgetMicroUSD() int64 {
	if math.IsNaN(c.MonthlyBudgetUSD) || math.IsInf(c.MonthlyBudgetUSD, 0) || c.MonthlyBudgetUSD <= 0 {
		return 0
	}
	scaled := math.Round(c.MonthlyBudgetUSD * float64(MicroUSDPerDollar))
	if scaled >= float64(math.MaxInt64) {
		return math.MaxInt64
	}
	return int64(scaled)
}

// EstimateTokenMicroUSD computes ceiling integer micro-USD cost for a given token usage and per-1M rates.
func EstimateTokenMicroUSD(inTokens, outTokens int, inPer1M, outPer1M float64) int64 {
	if inTokens < 0 {
		inTokens = 0
	}
	if outTokens < 0 {
		outTokens = 0
	}
	if math.IsNaN(inPer1M) || math.IsInf(inPer1M, 0) || inPer1M < 0 {
		inPer1M = 0
	}
	if math.IsNaN(outPer1M) || math.IsInf(outPer1M, 0) || outPer1M < 0 {
		outPer1M = 0
	}
	// Because 1M micro-USD = $1, tokens * ($/1M) == micro-USD directly.
	totalF := math.Ceil(float64(inTokens)*inPer1M + float64(outTokens)*outPer1M)
	if (inTokens > 0 || outTokens > 0) && totalF < 1 {
		return 1
	}
	if totalF >= float64(math.MaxInt64) {
		return math.MaxInt64
	}
	return int64(totalF)
}

// Save writes non-secret configuration fields to path (never persists API keys or GenesisToken).
func (c Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

// LoadDotEnv loads KEY=VALUE pairs from a .env file into process env without overriding
// variables that are already set in the environment. Silently ignores missing files.
func LoadDotEnv(paths ...string) {
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			line = strings.TrimPrefix(line, "export ")
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			k = strings.TrimSpace(k)
			v = strings.TrimSpace(v)
			v = strings.Trim(v, `"'`)
			if k != "" && os.Getenv(k) == "" {
				_ = os.Setenv(k, v)
			}
		}
		_ = f.Close()
	}
}

// DefaultEnvPath returns the standard XDG config path for genesisd secrets (~/.config/genesisd/.env).
func DefaultEnvPath() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "genesisd", ".env")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "genesisd", ".env")
	}
	return ""
}

// Load seeds defaults from DefaultConfig, overlays fields from path, and hydrates secrets from env
// (checking ~/.config/genesisd/.env first, then optional local .env).
func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	absDir, _ := filepath.Abs(filepath.Dir(path))
	// Avoid nesting data/<slug>/data/<slug> when config lives inside data/<slug>/config.json.
	baseDir := absDir
	societySlug := filepath.Base(absDir)
	if filepath.Base(filepath.Dir(absDir)) == "data" {
		baseDir = filepath.Dir(filepath.Dir(absDir))
	}
	var envPaths []string
	if std := DefaultEnvPath(); std != "" {
		envPaths = append(envPaths, std)
	}
	envPaths = append(envPaths, filepath.Join(baseDir, ".env"), ".env")
	LoadDotEnv(envPaths...)
	c := DefaultConfig(baseDir, societySlug)
	if err := json.Unmarshal(raw, &c); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	if env := os.Getenv("FIREWORKS_API_KEY"); env != "" {
		c.FireworksAPIKey = env
	}
	if env := os.Getenv("BRAVE_API_KEY"); env != "" {
		c.BraveAPIKey = env
	}
	if env := os.Getenv("GENESIS_TOKEN"); env != "" {
		c.GenesisToken = env
	}
	if env := os.Getenv("SECONDARY_API_KEY"); env != "" {
		c.SecondaryAPIKey = env
	} else if env := os.Getenv("FEATHERLESS_API_KEY"); env != "" {
		c.SecondaryAPIKey = env
	}
	return c, nil
}
