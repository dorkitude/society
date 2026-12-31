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

func TestGrandExpansionPack6Systems(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "grand6.db"))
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

	// 1. Hot-Air Balloon Voyage
	if w := doReq(http.MethodPost, "/api/v1/grand/balloon/charter", map[string]any{"citizen_id": "nox-0001", "passenger_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("balloon: %d %s", w.Code, w.Body.String())
	}

	// 2. Solis River Boat Regatta (enter + cheer + settle!)
	if w := doReq(http.MethodPost, "/api/v1/grand/regatta/enter", map[string]any{"citizen_id": "nox-0001", "boat_name": "Solis Comet"}); w.Code != http.StatusOK {
		t.Fatalf("regatta enter: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/grand/regatta/cheer", map[string]any{"citizen_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("regatta cheer: %d %s", w.Code, w.Body.String())
	}

	// 3. Real J2000 Star Registry
	if w := doReq(http.MethodPost, "/api/v1/grand/star/register", map[string]any{"citizen_id": "nox-0001", "honoree_id": "nox-0002", "dedication": "Beacon of Hearth"}); w.Code != http.StatusOK {
		t.Fatalf("j2000 star: %d %s", w.Code, w.Body.String())
	}

	// 4. Wildlife Sanctuary Nest
	if w := doReq(http.MethodPost, "/api/v1/grand/sanctuary/sponsor", map[string]any{"citizen_id": "nox-0002", "species": "Meadow Barn Owl", "nickname": "Luna"}); w.Code != http.StatusOK {
		t.Fatalf("sanctuary: %d %s", w.Code, w.Body.String())
	}

	// 5. Citizen Printing Press & Illustrated Almanac
	if w := doReq(http.MethodPost, "/api/v1/grand/almanac/publish", map[string]any{"citizen_id": "nox-0001", "title": "Autumn Starlight Almanac"}); w.Code != http.StatusCreated {
		t.Fatalf("almanac publish: %d %s", w.Code, w.Body.String())
	}
	pw := doReq(http.MethodPost, "/api/v1/grand/almanac/pick", map[string]any{"buyer_id": "nox-0002"})
	if pw.Code != http.StatusOK {
		t.Fatalf("almanac pick: %d %s", pw.Code, pw.Body.String())
	}
	var picked struct {
		Edition store.AlmanacEdition `json:"edition"`
	}
	_ = json.Unmarshal(pw.Body.Bytes(), &picked)
	if w := doReq(http.MethodPost, "/api/v1/grand/almanac/buy-record", map[string]any{"edition_id": picked.Edition.ID, "buyer_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("almanac buy: %d %s", w.Code, w.Body.String())
	}

	// 6. Grand Estate Tea Pavilion + 0-AP Tea Hosting
	if w := doReq(http.MethodPost, "/api/v1/grand/folly/build", map[string]any{"citizen_id": "nox-0001", "style": "Wisteria Gazebo", "name": "Hearth Gazebo"}); w.Code != http.StatusCreated {
		t.Fatalf("folly build: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/grand/folly/tea", map[string]any{"citizen_id": "nox-0001"}); w.Code != http.StatusOK {
		t.Fatalf("folly tea: %d %s", w.Code, w.Body.String())
	}

	// 7. Advance 6 ticks and settle Regatta!
	for i := 0; i < 6; i++ {
		_, _ = st.AdvanceTick(ctx)
	}
	if w := doReq(http.MethodPost, "/internal/v1/grand/advance", nil); w.Code != http.StatusOK {
		t.Fatalf("grand advance: %d %s", w.Code, w.Body.String())
	}
}
