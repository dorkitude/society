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

func TestHeritageExpansionPack4Systems(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "heritage4.db"))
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

	// 1. Botanical Hybridization (first-discovery bounty!)
	w := doReq(http.MethodPost, "/api/v1/heritage/botanical/crossbreed", map[string]any{"citizen_id": "nox-0001", "parent_a": "moonlit_rose", "parent_b": "spring_tulip"})
	if w.Code != http.StatusOK {
		t.Fatalf("crossbreed: %d %s", w.Code, w.Body.String())
	}

	// 2. Co-op Discovery Caravan (charter + join + 3-tick return settlement!)
	cw := doReq(http.MethodPost, "/api/v1/heritage/caravan/charter", map[string]any{"citizen_id": "nox-0001", "route_code": "amber_canyon"})
	if cw.Code != http.StatusCreated {
		t.Fatalf("charter caravan: %d %s", cw.Code, cw.Body.String())
	}
	if jw := doReq(http.MethodPost, "/api/v1/heritage/caravan/join", map[string]any{"citizen_id": "nox-0002", "role": "botanist"}); jw.Code != http.StatusOK {
		t.Fatalf("join caravan: %d %s", jw.Code, jw.Body.String())
	}

	// 3. Grand Heritage Museum (loan hybrid + visit!)
	lw := doReq(http.MethodPost, "/api/v1/heritage/museum/loan", map[string]any{"citizen_id": "nox-0001", "wing_code": "botanical_conservatory"})
	if lw.Code != http.StatusCreated {
		t.Fatalf("museum loan: %d %s", lw.Code, lw.Body.String())
	}
	pw := doReq(http.MethodPost, "/api/v1/heritage/museum/pick", map[string]any{"visitor_id": "nox-0002"})
	if pw.Code != http.StatusOK {
		t.Fatalf("museum pick: %d %s", pw.Code, pw.Body.String())
	}
	var picked struct {
		Exhibit store.MuseumExhibit `json:"exhibit"`
	}
	_ = json.Unmarshal(pw.Body.Bytes(), &picked)
	if vw := doReq(http.MethodPost, "/api/v1/heritage/museum/visit-record", map[string]any{"exhibit_id": picked.Exhibit.ID, "visitor_id": "nox-0002"}); vw.Code != http.StatusOK {
		t.Fatalf("museum visit: %d %s", vw.Code, vw.Body.String())
	}

	// 4. Custom P2P Artisan Commission (post + fulfill!)
	if pw := doReq(http.MethodPost, "/api/v1/heritage/commission/post", map[string]any{"citizen_id": "nox-0001", "category": "anniversary_gift", "title": "Starlight Silver Locket", "bounty": 80}); pw.Code != http.StatusCreated {
		t.Fatalf("post commission: %d %s", pw.Code, pw.Body.String())
	}
	if fw := doReq(http.MethodPost, "/api/v1/heritage/commission/fulfill", map[string]any{"citizen_id": "nox-0002"}); fw.Code != http.StatusOK {
		t.Fatalf("fulfill commission: %d %s", fw.Code, fw.Body.String())
	}

	// 5. Dynasty Heirloom + Youth Endowment
	if qw := doReq(http.MethodPost, "/api/v1/heritage/heirloom/quote", map[string]any{"citizen_id": "nox-0001"}); qw.Code != http.StatusOK {
		t.Fatalf("heirloom quote: %d %s", qw.Code, qw.Body.String())
	}
	if hw := doReq(http.MethodPost, "/api/v1/heritage/heirloom/forge", map[string]any{"citizen_id": "nox-0001", "family_crest": "Silver Owl", "heirloom_name": "Vance Star-Locket", "cost": 180}); hw.Code != http.StatusOK {
		t.Fatalf("forge heirloom: %d %s", hw.Code, hw.Body.String())
	}
	if ew := doReq(http.MethodPost, "/api/v1/heritage/endowment/found", map[string]any{"citizen_id": "nox-0001", "name": "Solis Youth Fund", "focus": "youth_scholarship", "amount": 200}); ew.Code != http.StatusOK {
		t.Fatalf("found endowment: %d %s", ew.Code, ew.Body.String())
	}

	// 6. Advance 8 ticks -> Caravan returns with payouts & Museum exhibit returns with +25% provenance!
	for i := 0; i < 8; i++ {
		_, _ = st.AdvanceTick(ctx)
	}
	aw := doReq(http.MethodPost, "/internal/v1/heritage/advance", nil)
	if aw.Code != http.StatusOK {
		t.Fatalf("advance heritage: %d %s", aw.Code, aw.Body.String())
	}
	var adv struct {
		Payouts []store.HeritagePayout `json:"payouts"`
	}
	_ = json.Unmarshal(aw.Body.Bytes(), &adv)
	if len(adv.Payouts) < 2 {
		t.Fatalf("expected >= 2 caravan return payouts, got %d: %s", len(adv.Payouts), aw.Body.String())
	}
}
