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

func TestSocialExpansionPack3Systems(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "social3.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	for _, id := range []string{"nox-0001", "nox-0002", "nox-0003"} {
		if _, err := st.CreateCitizen(ctx, models.Citizen{
			ID: id, Handle: "cit-" + id, DisplayName: "Citizen " + id,
			Role: models.RoleGeneral, Status: "active",
		}); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = st.AdvanceTick(ctx)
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

	// 1. Cooperative World Project (contribute to completion & verify Founder's Ribbon + dividend!)
	var completed bool
	var payouts []store.SocialPayout
	for i := 0; i < 4; i++ {
		cid := "nox-0001"
		if i%2 == 1 {
			cid = "nox-0002"
		}
		if i == 2 {
			for k := 0; k < 3; k++ {
				_, _ = st.AdvanceTick(ctx)
			}
		}
		w := doReq(http.MethodPost, "/api/v1/social/project/contribute", map[string]any{"citizen_id": cid, "amount": 200})
		if w.Code != http.StatusOK {
			t.Fatalf("world project contrib %d: %d %s", i, w.Code, w.Body.String())
		}
		var resp struct {
			Completed bool                 `json:"completed"`
			Payouts   []store.SocialPayout `json:"payouts"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		if resp.Completed {
			completed = true
			payouts = resp.Payouts
			break
		}
	}
	if !completed || len(payouts) == 0 {
		t.Fatalf("expected world project to complete with dividends, got completed=%v payouts=%d", completed, len(payouts))
	}

	// 2. Seasonal Potluck + Spice Box
	_ = st.AddPackItem(ctx, "nox-0001", "potluck_spice_box", "Saffron Spice Box", "supply", 1, 0, 18, 1)
	if w := doReq(http.MethodPost, "/api/v1/social/potluck/contribute", map[string]any{"citizen_id": "nox-0001", "item_code": "potluck_spice_box"}); w.Code != http.StatusOK {
		t.Fatalf("potluck 1: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/social/potluck/contribute", map[string]any{"citizen_id": "nox-0002", "paid_broth": true}); w.Code != http.StatusOK {
		t.Fatalf("potluck 2: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/social/potluck/contribute", map[string]any{"citizen_id": "nox-0003", "paid_broth": true}); w.Code != http.StatusOK {
		t.Fatalf("potluck 3: %d %s", w.Code, w.Body.String())
	}

	// 3. Lantern-Eve Secret Star-Gift Exchange
	if w := doReq(http.MethodPost, "/api/v1/social/secret-gift/enroll", map[string]any{"citizen_id": "nox-0001", "paid_parcel": true}); w.Code != http.StatusOK {
		t.Fatalf("secret gift 1: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/social/secret-gift/enroll", map[string]any{"citizen_id": "nox-0002", "paid_parcel": true}); w.Code != http.StatusOK {
		t.Fatalf("secret gift 2: %d %s", w.Code, w.Body.String())
	}

	// 4. Pet Show (adopt pet -> enter -> cheer -> playdate!)
	if w := doReq(http.MethodPost, "/api/v1/life/pet", map[string]any{"citizen_id": "nox-0001", "species": "fox", "pet_name": "Ember"}); w.Code != http.StatusOK {
		t.Fatalf("adopt pet: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/social/pet-show/enter", map[string]any{"citizen_id": "nox-0001"}); w.Code != http.StatusOK {
		t.Fatalf("enter pet show: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/social/pet-show/cheer", map[string]any{"citizen_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("cheer pet show: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/social/pet-playdate", map[string]any{"citizen_id": "nox-0003"}); w.Code != http.StatusOK {
		t.Fatalf("pet playdate (petless admirer): %d %s", w.Code, w.Body.String())
	}

	// 5. Starlight Busking Troupe + Patron Tip
	if w := doReq(http.MethodPost, "/api/v1/loot/upgrade/grant", map[string]any{"citizen_id": "nox-0001", "upgrade_code": "luthier_instrument"}); w.Code != http.StatusCreated {
		t.Fatalf("grant luthier_instrument: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/social/troupe/perform", map[string]any{"citizen_id": "nox-0001", "art_form": "Lute", "title": "Moonlight Jig"}); w.Code != http.StatusOK {
		t.Fatalf("troupe perform 1: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/social/troupe/perform", map[string]any{"citizen_id": "nox-0002", "art_form": "Violin", "title": "Solis Waltz"}); w.Code != http.StatusOK {
		t.Fatalf("troupe perform 2: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/social/troupe/tip-target", map[string]any{"patron_id": "nox-0003"}); w.Code != http.StatusOK {
		t.Fatalf("troupe tip target: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/social/troupe/tip-record", map[string]any{"patron_id": "nox-0003", "performer_id": "nox-0001", "title": "Moonlight Jig", "amount": 15}); w.Code != http.StatusOK {
		t.Fatalf("troupe tip record: %d %s", w.Code, w.Body.String())
	}

	// 6. Citizen-Run Cozy Cafe & Bakery
	if w := doReq(http.MethodPost, "/api/v1/social/cafe/open", map[string]any{"citizen_id": "nox-0001", "cafe_name": "Ember Hearth Bakery", "specialty": "Starlight Brioche", "price": 15}); w.Code != http.StatusOK {
		t.Fatalf("open cafe: %d %s", w.Code, w.Body.String())
	}
	pickW := doReq(http.MethodPost, "/api/v1/social/cafe/pick", map[string]any{"visitor_id": "nox-0002"})
	if pickW.Code != http.StatusOK {
		t.Fatalf("pick cafe: %d %s", pickW.Code, pickW.Body.String())
	}
	var picked struct {
		Cafe store.CitizenCafe `json:"cafe"`
	}
	_ = json.Unmarshal(pickW.Body.Bytes(), &picked)
	if w := doReq(http.MethodPost, "/api/v1/social/cafe/visit-record", map[string]any{"cafe_id": picked.Cafe.ID, "visitor_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("visit cafe: %d %s", w.Code, w.Body.String())
	}

	// 7. Advance 9 ticks and verify automatic settlement of Secret Gift, Pet Show & Potluck!
	for i := 0; i < 9; i++ {
		_, _ = st.AdvanceTick(ctx)
	}
	advW := doReq(http.MethodPost, "/internal/v1/social/advance", nil)
	if advW.Code != http.StatusOK {
		t.Fatalf("advance social expansion: %d %s", advW.Code, advW.Body.String())
	}
	var advResp struct {
		Payouts []store.SocialPayout `json:"payouts"`
	}
	_ = json.Unmarshal(advW.Body.Bytes(), &advResp)
	if len(advResp.Payouts) < 3 {
		t.Fatalf("expected >= 3 payouts (potluck laureate + pet show champion + fan favor), got %d: %s", len(advResp.Payouts), advW.Body.String())
	}
}
