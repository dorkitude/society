package search

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/ledger"
)

// Result represents a single web search hit returned to a citizen.
type Result struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
}

// FormatForGreatLibrary masks raw web URLs and domains into diegetic Outer Planar Folio citations
// so citizens receive 100% real empirical substance without breaking fantasy immersion.
func FormatForGreatLibrary(results []Result) string {
	var sb strings.Builder
	for i, r := range results {
		desc := strings.TrimSpace(r.Description)
		rd := []rune(desc)
		if len(rd) > 260 {
			desc = string(rd[:260]) + "..."
		}
		fmt.Fprintf(&sb, "[Outer Folio %d] %s — %s\n", i+1, strings.TrimSpace(r.Title), desc)
	}
	return strings.TrimSpace(sb.String())
}

// Searcher abstracts Brave Web Search (live HTTP vs deterministic mock).
type Searcher interface {
	Search(ctx context.Context, citizenID, query string, currentTick int64, count int) ([]Result, int64, error)
}

// BraveClient executes metered Brave Web Search queries through genesisd's credit ledger
// and $200/month USD budget governor. Citizens with an active Sight Draught consume 1 charge;
// otherwise they pay the inflation-adjusted per-query credit fee. Both credits and Sight Draught
// charges are refunded via a detached cleanup context on upstream failure.
type BraveClient struct {
	baseURL         string
	apiKey          string
	costPerQueryUSD float64
	basePriceCreds  int64
	httpClient      *http.Client
	led             *ledger.Ledger
}

// NewBraveClient creates a metered Brave Search client.
func NewBraveClient(cfg config.Config, led *ledger.Ledger) *BraveClient {
	return &BraveClient{
		baseURL:         cfg.BraveBaseURL,
		apiKey:          cfg.BraveAPIKey,
		costPerQueryUSD: cfg.BraveCostPerQueryUSD,
		basePriceCreds:  cfg.BraveQueryPriceCredits,
		httpClient:      &http.Client{Timeout: 15 * time.Second},
		led:             led,
	}
}

// Search validates inputs, builds the request, bills credits or consumes 1 Sight Draught charge,
// reserves real USD budget, executes Brave Search, and safely refunds on failure.
func (b *BraveClient) Search(ctx context.Context, citizenID, query string, currentTick int64, count int) ([]Result, int64, error) {
	citizenID = strings.TrimSpace(citizenID)
	query = strings.TrimSpace(query)
	if citizenID == "" || query == "" {
		return nil, 0, fmt.Errorf("citizen_id and query required")
	}
	if b.apiKey == "" {
		return nil, 0, fmt.Errorf("BRAVE_API_KEY not configured")
	}
	if count <= 0 || count > 10 {
		count = 5
	}

	// Build HTTP request BEFORE reserving budget or consuming charges.
	u, err := url.Parse(b.baseURL)
	if err != nil {
		return nil, 0, fmt.Errorf("parse brave url: %w", err)
	}
	q := u.Query()
	q.Set("q", query)
	q.Set("count", fmt.Sprintf("%d", count))
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", b.apiKey)

	month := ledger.MonthKey(time.Now())
	microUSD := int64(math.Round(b.costPerQueryUSD * float64(config.MicroUSDPerDollar)))
	if microUSD < 1 {
		microUSD = 5000
	}

	// 1. Reserve USD budget BEFORE billing credits or calling Brave.
	resID, err := b.led.ReserveBudget(ctx, month, ledger.SpendBraveSearch, "brave_web_search", citizenID, microUSD)
	if err != nil {
		return nil, 0, err
	}

	// 2. Consume 1 Sight Draught charge if available; else debit inflation-adjusted credit price.
	potionID, err := b.led.ConsumePotionCharge(ctx, citizenID, ledger.PotionSightDraught, currentTick)
	if err != nil {
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_ = b.led.FinalizeSpend(cleanCtx, resID, 0, 0, 0)
		cancel()
		return nil, 0, err
	}

	var chargedCredits int64
	if potionID == "" {
		price, err := b.led.InflatedPrice(ctx, month, b.basePriceCreds)
		if err != nil {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			_ = b.led.FinalizeSpend(cleanCtx, resID, 0, 0, 0)
			cancel()
			return nil, 0, err
		}
		if _, err := b.led.Transfer(ctx, ledger.CitizenAccount(citizenID), ledger.AccountSinkCompute, price, "BRAVE_SEARCH:"+query, currentTick, ""); err != nil {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			_ = b.led.FinalizeSpend(cleanCtx, resID, 0, 0, 0)
			cancel()
			return nil, 0, err
		}
		chargedCredits = price
	}

	refundOnFail := func() {
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = b.led.FinalizeSpend(cleanCtx, resID, 0, 0, 0)
		if potionID != "" {
			_ = b.led.RefundPotionCharge(cleanCtx, potionID)
		}
		if chargedCredits > 0 {
			_, _ = b.led.Transfer(cleanCtx, ledger.AccountSinkCompute, ledger.CitizenAccount(citizenID), chargedCredits, "BRAVE_SEARCH_REFUND", currentTick, "")
		}
	}

	resp, err := b.httpClient.Do(req)
	if err != nil {
		refundOnFail()
		return nil, 0, fmt.Errorf("brave search request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		refundOnFail()
		return nil, 0, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		refundOnFail()
		return nil, 0, fmt.Errorf("brave search HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Web struct {
			Results []struct {
				Title       string `json:"title"`
				URL         string `json:"url"`
				Description string `json:"description"`
			} `json:"results"`
		} `json:"web"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		refundOnFail()
		return nil, 0, fmt.Errorf("decode brave response: %w", err)
	}

	cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	_ = b.led.FinalizeSpend(cleanCtx, resID, 0, 0, microUSD)
	cancel()

	out := make([]Result, 0, len(parsed.Web.Results))
	for _, r := range parsed.Web.Results {
		out = append(out, Result{
			Title:       r.Title,
			URL:         r.URL,
			Description: r.Description,
		})
	}
	return out, chargedCredits, nil
}

// MockSearcher meters credits & USD budget identically to BraveClient without making real network calls.
type MockSearcher struct {
	Led            *ledger.Ledger
	BasePriceCreds int64
	MicroUSD       int64
	Results        []Result
}

func (m *MockSearcher) Search(ctx context.Context, citizenID, query string, currentTick int64, count int) ([]Result, int64, error) {
	citizenID = strings.TrimSpace(citizenID)
	query = strings.TrimSpace(query)
	if citizenID == "" || query == "" {
		return nil, 0, fmt.Errorf("citizen_id and query required")
	}
	month := ledger.MonthKey(time.Now())
	micro := m.MicroUSD
	if micro <= 0 {
		micro = 5000
	}
	basePrice := m.BasePriceCreds
	if basePrice <= 0 {
		basePrice = 5
	}

	resID, err := m.Led.ReserveBudget(ctx, month, ledger.SpendBraveSearch, "mock_brave", citizenID, micro)
	if err != nil {
		return nil, 0, err
	}
	potionID, err := m.Led.ConsumePotionCharge(ctx, citizenID, ledger.PotionSightDraught, currentTick)
	if err != nil {
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_ = m.Led.FinalizeSpend(cleanCtx, resID, 0, 0, 0)
		cancel()
		return nil, 0, err
	}
	var charged int64
	if potionID == "" {
		price, err := m.Led.InflatedPrice(ctx, month, basePrice)
		if err != nil {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			_ = m.Led.FinalizeSpend(cleanCtx, resID, 0, 0, 0)
			cancel()
			return nil, 0, err
		}
		if _, err := m.Led.Transfer(ctx, ledger.CitizenAccount(citizenID), ledger.AccountSinkCompute, price, "BRAVE_SEARCH:"+query, currentTick, ""); err != nil {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			_ = m.Led.FinalizeSpend(cleanCtx, resID, 0, 0, 0)
			cancel()
			return nil, 0, err
		}
		charged = price
	}
	cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	_ = m.Led.FinalizeSpend(cleanCtx, resID, 0, 0, micro)
	cancel()
	if len(m.Results) > 0 {
		return m.Results, charged, nil
	}
	return []Result{
		{
			Title:       "ArXiv Reference: " + query,
			URL:         "https://arxiv.org/abs/2601.00001",
			Description: "Peer-reviewed empirical evidence relevant to " + query,
		},
	}, charged, nil
}
