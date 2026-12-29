package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

func TestFlourishingHappinessFriendshipsEquityAndTopDownOrgs(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "soc.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Seed a House and 2 Citizens (Leader + Member)
	if _, err := st.UpsertHouse(ctx, models.House{
		ID: "house-solis", Name: "House Solis", Kind: "great_house", EstateTier: "patrician",
		HeadCitizenID: "cit-0001", Motto: "Light Measured", CreatedTick: 1,
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []models.Citizen{
		{ID: "cit-0001", Handle: "maren", DisplayName: "Maren", Role: models.RoleGeneral, Status: "active", HouseID: "house-solis", HouseName: "House Solis", EstateTier: "patrician"},
		{ID: "cit-0002", Handle: "quin", DisplayName: "Quin", Role: models.RoleEconomist, Status: "active", HouseID: "house-solis", HouseName: "House Solis", EstateTier: "patrician"},
	} {
		if _, err := st.CreateCitizen(ctx, c); err != nil {
			t.Fatal(err)
		}
	}

	srv := NewServer(st, "secret-token")
	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("X-Genesis-Token", "secret-token")
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}

	// 1. Founder charters a corporation -> receives 100% equity, grants 30% to partner -> +20 friendship!
	corp, err := st.CreateCorporation(ctx, store.CorporationInput{
		FounderID: "cit-0001", Name: "Quicksilver Exchange", Purpose: "Market making", InitialCapital: 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if w := doReq(http.MethodPost, "/api/v1/orgs/equity/grant", map[string]any{
		"citizen_id": "cit-0001", "corp_id": corp.ID, "recipient_id": "cit-0002", "shares_bps": 3000,
	}); w.Code != http.StatusOK {
		t.Fatalf("grant equity HTTP %d: %s", w.Code, w.Body.String())
	}

	// 2. Member proposes an internal House initiative; member CANNOT decide top-down (403); House Head CAN approve!
	wProp := doReq(http.MethodPost, "/api/v1/orgs/proposals", map[string]any{
		"citizen_id": "cit-0002", "org_id": "house:house-solis",
		"title": "Fund Joint Observatory", "body": "Commit House patronage to sky verification.", "category": "venture",
	})
	if wProp.Code != http.StatusCreated {
		t.Fatalf("create org proposal HTTP %d: %s", wProp.Code, wProp.Body.String())
	}
	var prop store.OrgProposal
	_ = json.Unmarshal(wProp.Body.Bytes(), &prop)

	if w := doReq(http.MethodPost, "/api/v1/orgs/proposals/"+prop.ID+"/comments", map[string]any{
		"citizen_id": "cit-0001", "stance": "support", "body": "Strong return on verification.",
	}); w.Code != http.StatusCreated {
		t.Fatalf("comment org proposal HTTP %d: %s", w.Code, w.Body.String())
	}

	// Non-leader attempting top-down decision MUST be rejected
	if w := doReq(http.MethodPost, "/api/v1/orgs/proposals/"+prop.ID+"/decide", map[string]any{
		"citizen_id": "cit-0002", "decision": "approved", "rationale": "Trying to self-approve",
	}); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-leader decision, got %d: %s", w.Code, w.Body.String())
	}

	// House Head makes binding top-down executive decision
	if w := doReq(http.MethodPost, "/api/v1/orgs/proposals/"+prop.ID+"/decide", map[string]any{
		"citizen_id": "cit-0001", "decision": "approved", "rationale": "Approved by Head of House Solis.",
	}); w.Code != http.StatusOK {
		t.Fatalf("leader decide HTTP %d: %s", w.Code, w.Body.String())
	}

	// 3. Snapshot Happiness & Net Worth -> verify equity share (30% of 1000 = 300) adds to cit-0002 Net Worth!
	if w := doReq(http.MethodPost, "/internal/v1/happiness/snapshot", map[string]any{
		"tick": 5,
		"balances": map[string]int64{
			"citizen:cit-0001": 500,
			"citizen:cit-0002": 100,
			"corp:" + corp.ID:  1000,
			"house:house-solis": 4000,
		},
	}); w.Code != http.StatusOK {
		t.Fatalf("happiness snapshot HTTP %d: %s", w.Code, w.Body.String())
	}

	wBrief := doReq(http.MethodGet, "/api/v1/citizens/cit-0002/flourishing", nil)
	if wBrief.Code != http.StatusOK {
		t.Fatalf("get flourishing HTTP %d: %s", wBrief.Code, wBrief.Body.String())
	}
	var brief store.CitizenFlourishingBrief
	_ = json.Unmarshal(wBrief.Body.Bytes(), &brief)
	if brief.Latest.LiquidBalance != 100 || brief.Latest.EquityValue != 300 || brief.Latest.NetWorth != 400 {
		t.Fatalf("unexpected net worth breakdown: %+v", brief.Latest)
	}
	if len(brief.Friends) == 0 || brief.Friends[0].BondStrength <= 0 {
		t.Fatalf("expected positive friendship bond from equity partnership, got %+v", brief.Friends)
	}
	if brief.Latest.OverallScore <= 0 || len(brief.LowestDims) != 3 {
		t.Fatalf("expected valid 10-dim happiness score and 3 lowest dims, got %+v", brief)
	}
}
