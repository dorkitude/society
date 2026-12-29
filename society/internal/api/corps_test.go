package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/self-governing-society/society/internal/store"
)

const corpsTestToken = "corps-test-token"

func corpsNewServer(t *testing.T) *Server {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return NewServer(st, corpsTestToken)
}

func corpsCall(t *testing.T, s *Server, method, path string, body any, token string, want int) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-Genesis-Token", token)
	}
	rr := httptest.NewRecorder()
	s.ServeHTTP(rr, req)
	if rr.Code != want {
		t.Fatalf("%s %s: got status %d, want %d; body=%s", method, path, rr.Code, want, rr.Body.String())
	}
	return rr
}

func corpsDecode(t *testing.T, rr *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(rr.Body.Bytes(), dst); err != nil {
		t.Fatalf("decode response %q: %v", rr.Body.String(), err)
	}
}

func corpsCreateCorp(t *testing.T, s *Server) store.Corporation {
	t.Helper()
	rr := corpsCall(t, s, http.MethodPost, "/api/v1/corporations", map[string]any{
		"founder_id": "founder-1", "name": "Aurora Tools", "purpose": "Build tools", "initial_capital": 250,
	}, corpsTestToken, http.StatusCreated)
	var corp store.Corporation
	corpsDecode(t, rr, &corp)
	return corp
}

func corpsCreateMarket(t *testing.T, s *Server, corpID, question string) store.PredictionMarket {
	t.Helper()
	rr := corpsCall(t, s, http.MethodPost, "/api/v1/predictions", map[string]any{
		"corp_id": corpID, "creator_id": "creator-1", "question": question,
		"category": "economics", "resolve_tick": 8,
	}, corpsTestToken, http.StatusCreated)
	var market store.PredictionMarket
	corpsDecode(t, rr, &market)
	return market
}

func corpsBet(t *testing.T, s *Server, marketID, citizenID, side string, amount int64) {
	t.Helper()
	corpsCall(t, s, http.MethodPost, "/api/v1/predictions/"+marketID+"/bets", map[string]any{
		"citizen_id": citizenID, "side": side, "amount": amount,
	}, corpsTestToken, http.StatusCreated)
}

func corpsResolve(t *testing.T, s *Server, marketID, outcome string) []store.PredictionPayout {
	t.Helper()
	rr := corpsCall(t, s, http.MethodPost, "/api/v1/predictions/"+marketID+"/resolve", map[string]any{
		"resolver_id": "resolver-1", "outcome": outcome,
	}, corpsTestToken, http.StatusOK)
	var res struct {
		Outcome string                    `json:"outcome"`
		Payouts []store.PredictionPayout `json:"payouts"`
	}
	corpsDecode(t, rr, &res)
	if res.Outcome != outcome {
		t.Fatalf("outcome = %q, want %q", res.Outcome, outcome)
	}
	return res.Payouts
}

func corpsMarket(t *testing.T, s *Server, id string) store.PredictionMarket {
	t.Helper()
	rr := corpsCall(t, s, http.MethodGet, "/api/v1/predictions", nil, "", http.StatusOK)
	var res struct {
		Markets []store.PredictionMarket `json:"markets"`
	}
	corpsDecode(t, rr, &res)
	for _, market := range res.Markets {
		if market.ID == id {
			return market
		}
	}
	t.Fatalf("market %q not found in %#v", id, res.Markets)
	return store.PredictionMarket{}
}

func TestCorporationEndpoints(t *testing.T) {
	s := corpsNewServer(t)
	rr := corpsCall(t, s, http.MethodGet, "/api/v1/corporations", nil, "", http.StatusOK)
	var empty struct {
		Corporations []store.Corporation `json:"corporations"`
	}
	corpsDecode(t, rr, &empty)
	if empty.Corporations == nil || len(empty.Corporations) != 0 {
		t.Fatalf("initial corporations = %#v, want empty array", empty.Corporations)
	}

	corpsCall(t, s, http.MethodPost, "/api/v1/corporations", map[string]any{
		"founder_id": "f", "name": "Unauthorized Corp",
	}, "", http.StatusUnauthorized)
	corpsCall(t, s, http.MethodPost, "/api/v1/corporations", map[string]any{
		"founder_id": "f", "name": "",
	}, corpsTestToken, http.StatusBadRequest)
	corpsCall(t, s, http.MethodPost, "/api/v1/corporations", map[string]any{
		"founder_id": "f", "name": "Bad Capital", "initial_capital": -1,
	}, corpsTestToken, http.StatusBadRequest)

	corp := corpsCreateCorp(t, s)
	if !strings.Contains(corp.ID, "aurora-tools") || corp.InitialCapital != 250 || corp.CreatedTick != 0 {
		t.Fatalf("unexpected corporation: %#v", corp)
	}
	rr = corpsCall(t, s, http.MethodGet, "/api/v1/corporations", nil, "", http.StatusOK)
	var listed struct {
		Corporations []store.Corporation `json:"corporations"`
	}
	corpsDecode(t, rr, &listed)
	if len(listed.Corporations) != 1 || listed.Corporations[0].ID != corp.ID {
		t.Fatalf("listed corporations = %#v", listed.Corporations)
	}
}

func TestPredictionMarketAccountingAndPayouts(t *testing.T) {
	s := corpsNewServer(t)
	corp := corpsCreateCorp(t, s)
	corpsCall(t, s, http.MethodPost, "/api/v1/predictions", map[string]any{
		"corp_id": "missing", "creator_id": "c", "question": "Missing corp?", "resolve_tick": 2,
	}, corpsTestToken, http.StatusNotFound)
	corpsCall(t, s, http.MethodPost, "/api/v1/predictions", map[string]any{
		"corp_id": corp.ID, "creator_id": "c", "question": "Unauthorized?", "resolve_tick": 2,
	}, "", http.StatusUnauthorized)

	market := corpsCreateMarket(t, s, corp.ID, "Will output double?")
	if market.Status != "open" || market.YesPool != 0 || market.NoPool != 0 || market.Category != "economics" {
		t.Fatalf("unexpected new market: %#v", market)
	}
	for _, req := range []map[string]any{
		{"citizen_id": "a", "side": "maybe", "amount": 1},
		{"citizen_id": "a", "side": "yes", "amount": 0},
		{"citizen_id": "", "side": "yes", "amount": 1},
	} {
		corpsCall(t, s, http.MethodPost, "/api/v1/predictions/"+market.ID+"/bets", req, corpsTestToken, http.StatusBadRequest)
	}
	corpsCall(t, s, http.MethodPost, "/api/v1/predictions/"+market.ID+"/bets", map[string]any{
		"citizen_id": "a", "side": "yes", "amount": 1,
	}, "", http.StatusUnauthorized)

	corpsBet(t, s, market.ID, "alice", "yes", 60)
	corpsBet(t, s, market.ID, "bob", "yes", 40)
	corpsBet(t, s, market.ID, "carol", "no", 50)
	market = corpsMarket(t, s, market.ID)
	if market.YesPool != 100 || market.NoPool != 50 {
		t.Fatalf("pools = yes %d, no %d; want 100, 50", market.YesPool, market.NoPool)
	}

	corpsCall(t, s, http.MethodPost, "/api/v1/predictions/"+market.ID+"/resolve", map[string]any{
		"resolver_id": "r", "outcome": "invalid",
	}, corpsTestToken, http.StatusBadRequest)
	payouts := corpsResolve(t, s, market.ID, "yes")
	got := make(map[string]int64)
	for _, payout := range payouts {
		got[payout.CitizenID] = payout.Amount
	}
	if len(got) != 2 || got["alice"] != 90 || got["bob"] != 60 {
		t.Fatalf("payouts = %#v, want alice=90 bob=60", payouts)
	}
	market = corpsMarket(t, s, market.ID)
	if market.Status != "resolved" || market.Outcome != "yes" || market.YesPool != 100 || market.NoPool != 50 {
		t.Fatalf("resolved market = %#v", market)
	}
	corpsCall(t, s, http.MethodPost, "/api/v1/predictions/"+market.ID+"/resolve", map[string]any{
		"resolver_id": "r", "outcome": "yes",
	}, corpsTestToken, http.StatusBadRequest)
	corpsCall(t, s, http.MethodPost, "/api/v1/predictions/"+market.ID+"/bets", map[string]any{
		"citizen_id": "late", "side": "no", "amount": 1,
	}, corpsTestToken, http.StatusBadRequest)
}

func TestPredictionRefundsAndIntegerDivision(t *testing.T) {
	t.Run("refund and aggregate when winning pool is empty", func(t *testing.T) {
		s := corpsNewServer(t)
		corp := corpsCreateCorp(t, s)
		market := corpsCreateMarket(t, s, corp.ID, "Refund market?")
		corpsBet(t, s, market.ID, "alice", "no", 25)
		corpsBet(t, s, market.ID, "bob", "no", 75)
		corpsBet(t, s, market.ID, "alice", "no", 5)
		payouts := corpsResolve(t, s, market.ID, "yes")
		got := make(map[string]int64)
		for _, payout := range payouts {
			got[payout.CitizenID] = payout.Amount
		}
		if len(got) != 2 || got["alice"] != 30 || got["bob"] != 75 {
			t.Fatalf("refunds = %#v, want alice=30 bob=75", payouts)
		}
	})

	t.Run("pro rata shares use largest remainder with zero escrow dust", func(t *testing.T) {
		s := corpsNewServer(t)
		corp := corpsCreateCorp(t, s)
		market := corpsCreateMarket(t, s, corp.ID, "Remainder market?")
		for _, citizen := range []string{"a", "b", "c"} {
			corpsBet(t, s, market.ID, citizen, "yes", 1)
		}
		corpsBet(t, s, market.ID, "d", "no", 1)
		payouts := corpsResolve(t, s, market.ID, "yes")
		if len(payouts) != 3 {
			t.Fatalf("payouts = %#v, want three winners", payouts)
		}
		var total int64
		for _, payout := range payouts {
			total += payout.Amount
		}
		if total != 4 || payouts[0].Amount != 2 || payouts[1].Amount != 1 || payouts[2].Amount != 1 {
			t.Fatalf("payouts = %#v (sum=%d), want zero-dust largest-remainder [2,1,1] summing to 4", payouts, total)
		}
	})

	t.Run("market without bets resolves to empty payouts", func(t *testing.T) {
		s := corpsNewServer(t)
		corp := corpsCreateCorp(t, s)
		market := corpsCreateMarket(t, s, corp.ID, "Empty market?")
		if payouts := corpsResolve(t, s, market.ID, "no"); len(payouts) != 0 {
			t.Fatalf("payouts = %#v, want empty", payouts)
		}
	})
}
