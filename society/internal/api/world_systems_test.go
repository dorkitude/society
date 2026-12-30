package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/self-governing-society/society/internal/api"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

func TestWorldSystemsCraftChainsShipErrandsAstronomyAndDeals(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "world.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cits := []models.Citizen{
		{ID: "cit-0001", Handle: "fletcher", DisplayName: "Bram Fletcher", Role: models.RoleGeneral, Profession: "fletcher_wright", Status: "active"},
		{ID: "cit-0002", Handle: "hunter", DisplayName: "Kael Hunter", Role: models.RoleGeneral, Profession: "hunter_trapper", Status: "active"},
		{ID: "cit-0003", Handle: "tanner", DisplayName: "Lyra Tanner", Role: models.RoleGeneral, Profession: "leather_tanner", Status: "active"},
		{ID: "cit-0004", Handle: "stargazer", DisplayName: "Soren Astronomer", Role: models.RoleScientist, Profession: "astral_astronomer", Status: "active"},
	}
	for _, c := range cits {
		if _, err := st.CreateCitizen(ctx, c); err != nil {
			t.Fatal(err)
		}
	}

	srv := api.NewServer(st, "tok")
	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		var r *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		} else {
			r = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, r)
		req.Header.Set("X-Genesis-Token", "tok")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}

	// Advance to Day 7 so the 7-day Merchant Galleon is docked!
	for i := 0; i < 7; i++ {
		_, _ = st.AdvanceTick(ctx)
	}

	// 1. Complete production chain: Fletcher crafts arrows -> lists P2P -> Hunter buys -> Hunts -> Skins -> Lists hide -> Tanner buys -> Tans -> Crafts wearable cloak!
	if w := doReq(http.MethodPost, "/api/v1/world/craft/arrows", map[string]any{"citizen_id": "cit-0001"}); w.Code != http.StatusOK {
		t.Fatalf("craft arrows: %d %s", w.Code, w.Body.String())
	}
	wList := doReq(http.MethodPost, "/api/v1/world/goods/list", map[string]any{
		"seller_id": "cit-0001", "item_code": "arrows_bundle", "qty": 2, "unit_price": 4,
	})
	if wList.Code != http.StatusCreated {
		t.Fatalf("list arrows: %d %s", wList.Code, wList.Body.String())
	}
	var gl store.GoodsListing
	_ = json.Unmarshal(wList.Body.Bytes(), &gl)
	if w := doReq(http.MethodPost, "/api/v1/world/goods/buy", map[string]any{
		"listing_id": gl.ID, "buyer_id": "cit-0002", "qty": 2,
	}); w.Code != http.StatusOK {
		t.Fatalf("buy arrows: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/world/craft/hunt", map[string]any{"citizen_id": "cit-0002"}); w.Code != http.StatusOK {
		t.Fatalf("hunt: %d %s", w.Code, w.Body.String())
	}
	// Ensure tanner gets raw_hide to verify tan -> garment chain deterministically
	_ = st.AddPackItem(ctx, "cit-0003", "raw_hide", "Salted Raw Hide", "resource", 2, 0, 6, 7)
	if w := doReq(http.MethodPost, "/api/v1/world/craft/tan", map[string]any{"citizen_id": "cit-0003"}); w.Code != http.StatusOK {
		t.Fatalf("tan: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/world/craft/garment", map[string]any{"citizen_id": "cit-0003", "target_code": "hunters_cloak"}); w.Code != http.StatusOK {
		t.Fatalf("craft garment: %d %s", w.Code, w.Body.String())
	}

	// 2. Sell remaining arrows to the 7-day Merchant Galleon on Day 7 (5% export tax!)
	wShip := doReq(http.MethodPost, "/api/v1/world/ship/sell", map[string]any{
		"citizen_id": "cit-0001", "item_code": "arrows_bundle", "qty": 2,
	})
	if wShip.Code != http.StatusOK {
		t.Fatalf("sell to ship on Day 7: %d %s", wShip.Code, wShip.Body.String())
	}

	// 3. Seasonal Foraging & Fishing + 0-AP Eat From Pack!
	if w := doReq(http.MethodPost, "/api/v1/world/craft/forage", map[string]any{"citizen_id": "cit-0004"}); w.Code != http.StatusOK {
		t.Fatalf("forage: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/world/craft/fish", map[string]any{"citizen_id": "cit-0004"}); w.Code != http.StatusOK {
		t.Fatalf("fish: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/world/pack/eat", map[string]any{"citizen_id": "cit-0004"}); w.Code != http.StatusOK {
		t.Fatalf("eat from pack: %d %s", w.Code, w.Body.String())
	}

	// 4. Errand contract (rich patron posts errand -> runner fulfills!)
	wErr := doReq(http.MethodPost, "/api/v1/world/errands", map[string]any{
		"patron_id": "cit-0004", "item_code": "tanned_leather", "qty": 1, "reward_credits": 12, "description": "Bring me 1 roll of fine leather",
	})
	if wErr.Code != http.StatusCreated {
		t.Fatalf("create errand: %d %s", wErr.Code, wErr.Body.String())
	}
	var ec store.ErrandContract
	_ = json.Unmarshal(wErr.Body.Bytes(), &ec)
	if w := doReq(http.MethodPost, "/api/v1/world/errands/"+ec.ID+"/complete", map[string]any{"runner_id": "cit-0003"}); w.Code != http.StatusOK {
		t.Fatalf("complete errand: %d %s", w.Code, w.Body.String())
	}

	// 5. 4-AP Party + Guest Attend + 2-AP Hangout
	wParty := doReq(http.MethodPost, "/api/v1/world/social/event", map[string]any{
		"kind": "party", "host_id": "cit-0004", "title": "Winter Starlight Supper", "description": "Wine & astronomy",
	})
	if wParty.Code != http.StatusCreated {
		t.Fatalf("host party: %d %s", wParty.Code, wParty.Body.String())
	}
	var party store.SocialEvent
	_ = json.Unmarshal(wParty.Body.Bytes(), &party)
	if w := doReq(http.MethodPost, "/api/v1/world/social/"+party.ID+"/attend", map[string]any{"guest_id": "cit-0001"}); w.Code != http.StatusOK {
		t.Fatalf("attend party: %d %s", w.Code, w.Body.String())
	}

	// 6. Real J2000 Telescope Astronomy Log (Day 7 = Jan 7, Year 1000 -> Earth 2000-01-07 above Berkeley!)
	wAstro := doReq(http.MethodPost, "/api/v1/world/astronomy/observe", map[string]any{
		"citizen_id": "cit-0004", "lat": 37.8715, "lon": -122.2730, "cloud_cover_pct": 15, "observer_notes": "Logged Orion Nebula & winter planets!",
	})
	if wAstro.Code != http.StatusCreated {
		t.Fatalf("astronomy observe: %d %s", wAstro.Code, wAstro.Body.String())
	}

	// 7. Emergent White-Collar Crime Affordances: Private DM -> Recipient Leaks It! + Investment Venture!
	wDM := doReq(http.MethodPost, "/api/v1/world/dm", map[string]any{
		"sender_id": "cit-0002", "recipient_id": "cit-0004", "subject": "Quiet Vote Arrangement", "body": "Vote YES and I will send 25 Lumens quietly.",
	})
	if wDM.Code != http.StatusCreated {
		t.Fatalf("send dm: %d %s", wDM.Code, wDM.Body.String())
	}
	var pm store.PrivateMissive
	_ = json.Unmarshal(wDM.Body.Bytes(), &pm)
	if w := doReq(http.MethodPost, "/api/v1/world/dm/"+pm.ID+"/leak", map[string]any{
		"leaker_id": "cit-0004", "note": "Exposing attempted vote bribery!",
	}); w.Code != http.StatusOK {
		t.Fatalf("leak dm: %d %s", w.Code, w.Body.String())
	}

	wVent := doReq(http.MethodPost, "/api/v1/world/ventures", map[string]any{
		"promoter_id": "cit-0003", "title": "Tannery Expansion Bond", "pitch": "Guaranteed 30% return in 7 Days!", "promised_return_pct": 30, "maturity_tick": 14,
	})
	if wVent.Code != http.StatusCreated {
		t.Fatalf("create venture: %d %s", wVent.Code, wVent.Body.String())
	}
}
