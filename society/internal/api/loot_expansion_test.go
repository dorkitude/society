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

func TestLootExpansionPack2Systems(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "loot2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	for _, id := range []string{"nox-0001", "nox-0002"} {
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

	// 1. Permanent Upgrade + Fate Tarot + 3-stage Treasure Map
	if w := doReq(http.MethodPost, "/api/v1/loot/upgrade/grant", map[string]any{"citizen_id": "nox-0001", "upgrade_code": "heirloom_vault"}); w.Code != http.StatusCreated {
		t.Fatalf("grant upgrade: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/loot/tarot", map[string]any{"citizen_id": "nox-0001"}); w.Code != http.StatusOK {
		t.Fatalf("fate tarot: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/loot/treasure-map/grant", map[string]any{"citizen_id": "nox-0001"}); w.Code != http.StatusCreated {
		t.Fatalf("grant map: %d %s", w.Code, w.Body.String())
	}
	for step := 1; step <= 3; step++ {
		if w := doReq(http.MethodPost, "/api/v1/loot/treasure-map/follow", map[string]any{"citizen_id": "nox-0001"}); w.Code != http.StatusOK {
			t.Fatalf("follow map step %d: %d %s", step, w.Code, w.Body.String())
		}
	}

	// 2. River Dredge, Lockbox, Starfall, Quality Refinement, Curio Box
	if w := doReq(http.MethodPost, "/api/v1/loot/dredge", map[string]any{"citizen_id": "nox-0001"}); w.Code != http.StatusOK {
		t.Fatalf("dredge: %d %s", w.Code, w.Body.String())
	}
	_ = st.AddPackItem(ctx, "nox-0001", "sunken_lockbox", "Lockbox", "luxury", 1, 0, 22, 1)
	if w := doReq(http.MethodPost, "/api/v1/loot/lockbox/open", map[string]any{"citizen_id": "nox-0001"}); w.Code != http.StatusOK {
		t.Fatalf("open lockbox: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/loot/starfall", map[string]any{"citizen_id": "nox-0001", "is_clear": true}); w.Code != http.StatusOK {
		t.Fatalf("starfall: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/loot/refine", map[string]any{"citizen_id": "nox-0001"}); w.Code != http.StatusOK {
		t.Fatalf("refine: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/loot/curio/open", map[string]any{"citizen_id": "nox-0001", "gilded": true}); w.Code != http.StatusOK {
		t.Fatalf("open curio: %d %s", w.Code, w.Body.String())
	}

	// 3. Mystery Locker Spawn, Outbid & Settlement
	if w := doReq(http.MethodPost, "/internal/v1/loot/lockers/advance", nil); w.Code != http.StatusOK {
		t.Fatalf("spawn lockers: %d %s", w.Code, w.Body.String())
	}
	wList := doReq(http.MethodGet, "/api/v1/loot/lockers", nil)
	var lr struct {
		Lockers []store.MysteryLocker `json:"lockers"`
	}
	_ = json.Unmarshal(wList.Body.Bytes(), &lr)
	if len(lr.Lockers) < 2 {
		t.Fatalf("expected 2 open lockers, got %d", len(lr.Lockers))
	}
	lid := lr.Lockers[0].ID
	if w := doReq(http.MethodPost, "/api/v1/loot/lockers/"+lid+"/bid", map[string]any{"bidder_id": "nox-0001", "amount": 80}); w.Code != http.StatusOK {
		t.Fatalf("bid 1: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/loot/lockers/"+lid+"/bid", map[string]any{"bidder_id": "nox-0002", "amount": 95}); w.Code != http.StatusOK {
		t.Fatalf("bid 2: %d %s", w.Code, w.Body.String())
	}
	for i := 0; i < 5; i++ {
		_, _ = st.AdvanceTick(ctx)
	}
	if w := doReq(http.MethodPost, "/internal/v1/loot/lockers/advance", nil); w.Code != http.StatusOK {
		t.Fatalf("settle lockers: %d %s", w.Code, w.Body.String())
	}
}
