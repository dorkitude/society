package api_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/self-governing-society/society/internal/api"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

func TestFestivalExpansionPack5Systems(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "fest5.db")
	st, err := store.Open(dbPath)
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
	// Mark nox-0003 as Gen-2 youth for Coming-of-Age Rite!
	rawDB, _ := sql.Open("sqlite", dbPath)
	_, _ = rawDB.ExecContext(ctx, `UPDATE citizens SET generation = 2, parent_a_id = 'nox-0001', parent_b_id = 'nox-0002' WHERE id = 'nox-0003'`)
	_ = rawDB.Close()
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

	// 1. Coming-of-Age Rite (Gen-2 graduation + adult sponsorship!)
	if w := doReq(http.MethodPost, "/api/v1/festival/coming-of-age", map[string]any{"citizen_id": "nox-0003", "oath_trait": "Keeper of Lanterns"}); w.Code != http.StatusOK {
		t.Fatalf("youth coming of age: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/festival/coming-of-age", map[string]any{"citizen_id": "nox-0001"}); w.Code != http.StatusOK {
		t.Fatalf("adult sponsor coming of age: %d %s", w.Code, w.Body.String())
	}

	// 2. Elder Memoir + 0-AP Reading
	if w := doReq(http.MethodPost, "/api/v1/festival/memoir/pen", map[string]any{"citizen_id": "nox-0001", "title": "Winters by the Aqueduct"}); w.Code != http.StatusCreated {
		t.Fatalf("pen memoir: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/festival/memoir/attend", map[string]any{"citizen_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("attend memoir: %d %s", w.Code, w.Body.String())
	}

	// 3. Naturalist Field-Guide Compendium (5 sightings -> milestone bonus!)
	for i := 0; i < 5; i++ {
		if w := doReq(http.MethodPost, "/api/v1/festival/field-guide/log", map[string]any{"citizen_id": "nox-0001", "is_rainy": i%2 == 0}); w.Code != http.StatusOK {
			t.Fatalf("log specimen %d: %d %s", i, w.Code, w.Body.String())
		}
	}

	// 4. Weather Ritual + Community Garden + Block Party
	if w := doReq(http.MethodPost, "/api/v1/festival/weather-ritual", map[string]any{"citizen_id": "nox-0002", "is_rainy": true}); w.Code != http.StatusOK {
		t.Fatalf("weather ritual: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/festival/garden/tend", map[string]any{"citizen_id": "nox-0001"}); w.Code != http.StatusOK {
		t.Fatalf("tend garden: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/festival/block-party/throw", map[string]any{"citizen_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("throw block party: %d %s", w.Code, w.Body.String())
	}

	// 5. Grand Guild Masterwork Tournament (enter + vote + settle!)
	if w := doReq(http.MethodPost, "/api/v1/festival/tournament/enter", map[string]any{"citizen_id": "nox-0001", "work_title": "Astral Clockwork Lantern"}); w.Code != http.StatusOK {
		t.Fatalf("enter tournament: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/festival/tournament/vote", map[string]any{"citizen_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("vote tournament: %d %s", w.Code, w.Body.String())
	}
	for i := 0; i < 6; i++ {
		_, _ = st.AdvanceTick(ctx)
	}
	aw := doReq(http.MethodPost, "/internal/v1/festival/advance", nil)
	if aw.Code != http.StatusOK {
		t.Fatalf("advance festival: %d %s", aw.Code, aw.Body.String())
	}
	var adv struct {
		Payouts []store.FestivalPayout `json:"payouts"`
	}
	_ = json.Unmarshal(aw.Body.Bytes(), &adv)
	if len(adv.Payouts) == 0 {
		t.Fatalf("expected guild tournament champion payout, got none: %s", aw.Body.String())
	}
}
