package god

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/ledger"
)

// Controller exposes God (Divine Decrees, Divine Inspirations) and Federal Reserve
// (monetary policy, idempotent helicopter drops, Divine Grants) controls over the society.
type Controller struct {
	cfg        config.Config
	led        *ledger.Ledger
	httpClient *http.Client
}

// NewController constructs a God & Fed controller targeting society's internal API and genesisd's ledger.
func NewController(cfg config.Config, led *ledger.Ledger) *Controller {
	return &Controller{
		cfg:        cfg,
		led:        led,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

// DecreeInput specifies an auto-enacted Divine Decree.
type DecreeInput struct {
	Title            string `json:"title"`
	Summary          string `json:"summary"`
	SpecMD           string `json:"spec_md"`
	BillType         string `json:"bill_type"` // "divine_decree" or "code_change"
	EstimatedCredits int64  `json:"estimated_credits"`
}

// IssueDivineDecree auto-enacts a bill into the society's law and broadcasts it to all active citizens.
func (g *Controller) IssueDivineDecree(ctx context.Context, in DecreeInput) (map[string]any, error) {
	if in.BillType == "" {
		in.BillType = "divine_decree"
	}
	return g.postSociety(ctx, "/internal/v1/god/decree", in)
}

// WhisperInspiration quietly delivers a Divine Inspiration into one citizen's inbox so they
// may propose it as a normal Town Hall bill subject to Civil Disagreement.
func (g *Controller) WhisperInspiration(ctx context.Context, citizenID, subject, prompt string) (map[string]any, error) {
	citizenID = strings.TrimSpace(citizenID)
	if citizenID == "" {
		return nil, fmt.Errorf("citizen_id required")
	}
	return g.postSociety(ctx, "/internal/v1/god/inspire", map[string]string{
		"citizen_id": citizenID,
		"subject":    subject,
		"prompt":     prompt,
	})
}

// FedMint prints new credits into the society's public Treasury.
func (g *Controller) FedMint(ctx context.Context, amount int64, reason string, tick int64) (string, error) {
	return g.led.MintToTreasury(ctx, amount, reason, tick)
}

// FedBurn removes credits from the society's public Treasury.
func (g *Controller) FedBurn(ctx context.Context, amount int64, reason string, tick int64) (string, error) {
	return g.led.BurnFromTreasury(ctx, amount, reason, tick)
}

// FedDivineGrant mints fresh "export revenue" credits directly to a citizen for an external deliverable.
func (g *Controller) FedDivineGrant(ctx context.Context, citizenID string, amount int64, reason string, tick int64) (string, error) {
	return g.led.GrantExternalReward(ctx, citizenID, amount, reason, tick)
}

// FedHelicopterDrop distributes newly minted stimulus credits equally to unique non-empty citizen IDs.
// Pass a stable dropID so retries after partial failures are safely idempotent!
func (g *Controller) FedHelicopterDrop(ctx context.Context, dropID string, citizenIDs []string, perCitizen int64, reason string, tick int64) (int, error) {
	if perCitizen <= 0 {
		return 0, ledger.ErrInvalidAmount
	}
	dropID = strings.TrimSpace(dropID)
	if dropID == "" {
		dropID = "drop-" + uuid.NewString()
	}

	seen := make(map[string]struct{}, len(citizenIDs))
	count := 0
	for _, raw := range citizenIDs {
		cid := strings.TrimSpace(raw)
		if cid == "" {
			continue
		}
		if _, dup := seen[cid]; dup {
			continue
		}
		seen[cid] = struct{}{}

		idem := dropID + ":" + cid
		_, err := g.led.Transfer(ctx, ledger.AccountFedIssuance, ledger.CitizenAccount(cid), perCitizen, "FED_HELICOPTER: "+reason, tick, idem)
		if errors.Is(err, ledger.ErrDuplicateIdemKey) {
			continue
		}
		if err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// Status summarizes the society's live macroeconomic, budget, and society health state.
type Status struct {
	MonthKey            string  `json:"month_key"`
	MonthlyBudgetUSD    float64 `json:"monthly_budget_usd"`
	MonthlySpentUSD     float64 `json:"monthly_spent_usd"`
	BudgetUsedPercent   float64 `json:"budget_used_percent"`
	InflationMultiplier float64 `json:"inflation_multiplier"`
	TreasuryCredits     int64   `json:"treasury_credits"`
	ComputeSinkBurned   int64   `json:"compute_sink_burned_credits"`
	ConservationOK      bool    `json:"conservation_ok"`
}

// StatusReport queries genesisd's ledger and USD governor for an exact macroeconomic snapshot.
func (g *Controller) StatusReport(ctx context.Context) (Status, error) {
	month := ledger.MonthKey(time.Now())
	spentMicro, err := g.led.MonthlySpendMicroUSD(ctx, month)
	if err != nil {
		return Status{}, err
	}
	mult, err := g.led.PriceMultiplier(ctx, month)
	if err != nil {
		return Status{}, err
	}
	treasury, err := g.led.Balance(ctx, ledger.AccountTreasury)
	if err != nil {
		return Status{}, err
	}
	sink, err := g.led.Balance(ctx, ledger.AccountSinkCompute)
	if err != nil {
		return Status{}, err
	}
	consOK := g.led.VerifyConservation(ctx) == nil

	spentUSD := float64(spentMicro) / float64(config.MicroUSDPerDollar)
	pct := 0.0
	if g.cfg.MonthlyBudgetUSD > 0 {
		pct = (spentUSD / g.cfg.MonthlyBudgetUSD) * 100.0
	}
	return Status{
		MonthKey:            month,
		MonthlyBudgetUSD:    g.cfg.MonthlyBudgetUSD,
		MonthlySpentUSD:     spentUSD,
		BudgetUsedPercent:   pct,
		InflationMultiplier: mult,
		TreasuryCredits:     treasury,
		ComputeSinkBurned:   sink,
		ConservationOK:      consOK,
	}, nil
}

func (g *Controller) postSociety(ctx context.Context, path string, body any) (map[string]any, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	url := strings.TrimRight(g.cfg.SocietyBaseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Genesis-Token", g.cfg.GenesisToken)

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("society %s HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	var out map[string]any
	if err := json.Unmarshal(respBytes, &out); err != nil {
		return nil, err
	}
	return out, nil
}
