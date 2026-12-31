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

func TestStardewMechanicsRomanceWizardReproductionThriftAndProfessions(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "stardew.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	c1 := models.Citizen{
		ID: "nox-0001", Handle: "clara-reed", DisplayName: "Clara Reed",
		Role: models.RoleGeneral, Race: "Vesperian Human", Profession: "yeoman_farmer", Status: "active",
		Genome: models.Genome{
			Stats:   models.RPGStats{INT: 14, WIS: 13, CHA: 15, PER: 12, END: 14, WIL: 13, EMP: 16},
			Lineage: []models.ThinkerWeight{{Name: "Elinor Ostrom", Weight: 0.6}, {Name: "Abraham Lincoln", Weight: 0.4}},
		},
	}
	c2 := models.Citizen{
		ID: "nox-0002", Handle: "soren-vale", DisplayName: "Soren Vale",
		Role: models.RoleScientist, Race: "Aurelian High Elf", Profession: "river_fisher", Status: "active",
		Genome: models.Genome{
			Stats:   models.RPGStats{INT: 17, WIS: 15, CHA: 12, PER: 16, END: 12, WIL: 14, EMP: 13},
			Lineage: []models.ThinkerWeight{{Name: "Carl Sagan", Weight: 0.55}, {Name: "Karl Popper", Weight: 0.45}},
		},
	}
	for _, c := range []models.Citizen{c1, c2} {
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

	// Advance to Day 7 so Weekly Grange Fair is open too
	for i := 0; i < 7; i++ {
		_, _ = st.AdvanceTick(ctx)
	}

	// 1. Profession Basic (0 AP) & Profession-Locked Exclusive Specialty
	if w := doReq(http.MethodPost, "/api/v1/life/profession/basic", map[string]any{"citizen_id": "nox-0001"}); w.Code != http.StatusOK {
		t.Fatalf("farmer basic: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/life/profession/specialty", map[string]any{"citizen_id": "nox-0001", "requested_action": "graft_orchard"}); w.Code != http.StatusOK {
		t.Fatalf("farmer exclusive graft_orchard: %d %s", w.Code, w.Body.String())
	}
	// Cross-profession lock MUST reject yeoman_farmer calling river_fisher's dive_river_pearls!
	if w := doReq(http.MethodPost, "/api/v1/life/profession/specialty", map[string]any{"citizen_id": "nox-0001", "requested_action": "dive_river_pearls"}); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong profession exclusive, got %d %s", w.Code, w.Body.String())
	}

	// 2. Cozy Homestead, Cooking, Brewing, Pet, Prospecting, Geodes, Beachcomb, Fungi, Orchard, Bathhouse, Arts, Salon, Mentor, Capsule
	for _, ep := range []struct {
		path string
		body map[string]any
	}{
		{"/api/v1/life/garden", map[string]any{"citizen_id": "nox-0001", "is_rainy": true}},
		{"/api/v1/life/apiary", map[string]any{"citizen_id": "nox-0001"}},
		{"/api/v1/life/animals", map[string]any{"citizen_id": "nox-0001"}},
		{"/api/v1/life/cook", map[string]any{"citizen_id": "nox-0001"}},
		{"/api/v1/life/brew", map[string]any{"citizen_id": "nox-0001"}},
		{"/api/v1/life/pet", map[string]any{"citizen_id": "nox-0001", "species": "cat", "pet_name": "Clover"}},
		{"/api/v1/life/pet", map[string]any{"citizen_id": "nox-0001"}},
		{"/api/v1/life/prospect", map[string]any{"citizen_id": "nox-0002", "is_rainy": true}},
		{"/api/v1/life/beachcomb", map[string]any{"citizen_id": "nox-0002", "is_stormy": true}},
		{"/api/v1/life/fungi", map[string]any{"citizen_id": "nox-0002", "is_rainy_or_overcast": true}},
		{"/api/v1/life/orchard", map[string]any{"citizen_id": "nox-0002"}},
		{"/api/v1/life/bathhouse", map[string]any{"citizen_id": "nox-0001"}},
		{"/api/v1/life/bathhouse", map[string]any{"citizen_id": "nox-0002"}},
		{"/api/v1/life/arts", map[string]any{"citizen_id": "nox-0001", "title": "Autumn Dawn"}},
		{"/api/v1/life/salon", map[string]any{"citizen_id": "nox-0001", "title": "Tea & Stars", "topic": "Seasons"}},
		{"/api/v1/life/mentor", map[string]any{"mentor_id": "nox-0002", "apprentice_id": "nox-0001", "note": "River currents"}},
		{"/api/v1/life/upcycle-decor", map[string]any{"citizen_id": "nox-0001"}},
		{"/api/v1/life/capsule", map[string]any{"citizen_id": "nox-0001", "letter": "Remember Year 1000!"}},
	} {
		w := doReq(http.MethodPost, ep.path, ep.body)
		if w.Code < 200 || w.Code >= 300 {
			t.Fatalf("%s failed: %d %s", ep.path, w.Code, w.Body.String())
		}
	}

	// Geode cracking, relic restoration, keepsake jewelry, bundle donation & Grange Fair
	_ = st.AddPackItem(ctx, "nox-0002", "sealed_geode", "Geode", "resource", 1, 0, 9, 7)
	if w := doReq(http.MethodPost, "/api/v1/life/crack-geode", map[string]any{"citizen_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("crack geode: %d %s", w.Code, w.Body.String())
	}
	_ = st.AddPackItem(ctx, "nox-0002", "tarnished_relic", "Relic", "resource", 1, 0, 12, 7)
	if w := doReq(http.MethodPost, "/api/v1/life/restore-relic", map[string]any{"citizen_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("restore relic: %d %s", w.Code, w.Body.String())
	}
	_ = st.AddPackItem(ctx, "nox-0002", "river_pearl", "Pearl", "luxury", 1, 0, 36, 7)
	if w := doReq(http.MethodPost, "/api/v1/life/craft-keepsake", map[string]any{"citizen_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("craft keepsake: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/life/bundles/donate", map[string]any{"citizen_id": "nox-0002", "bundle_code": "artisan_and_stars", "item_code": "pearl_locket"}); w.Code != http.StatusOK {
		t.Fatalf("donate bundle: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/life/festival", map[string]any{"citizen_id": "nox-0002", "item_code": "restored_heirloom"}); w.Code != http.StatusCreated {
		t.Fatalf("enter festival: %d %s", w.Code, w.Body.String())
	}

	// 3. Mall Thrift Store (always open ANY day!) + Mystery Bin Rummage
	_, _ = st.AdvanceTick(ctx) // Day 8 (non-ship day!) — Thrift Store MUST still work!
	if w := doReq(http.MethodPost, "/api/v1/world/thrift/sell", map[string]any{"citizen_id": "nox-0001", "item_code": "wildflower_honey", "qty": 1}); w.Code != http.StatusOK {
		t.Fatalf("sell thrift on Day 8: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/world/thrift/rummage", map[string]any{"citizen_id": "nox-0002"}); w.Code != http.StatusOK {
		t.Fatalf("rummage thrift: %d %s", w.Code, w.Body.String())
	}

	// 4. PG Romance, Gene Maximization Elixir, and Asexual Cradle-Wizard Genetic Mixing!
	if w := doReq(http.MethodPost, "/api/v1/life/romance/court", map[string]any{"actor_id": "nox-0001", "target_id": "nox-0002", "note": "Tea under the stars?"}); w.Code != http.StatusOK {
		t.Fatalf("court: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/life/romance/date", map[string]any{"actor_id": "nox-0001", "target_id": "nox-0002", "title": "River Lantern Walk"}); w.Code != http.StatusOK {
		t.Fatalf("date: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/life/romance/propose", map[string]any{"actor_id": "nox-0001", "target_id": "nox-0002", "vows": "Together through every season!"}); w.Code != http.StatusOK {
		t.Fatalf("propose partnership: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/life/gene-elixir", map[string]any{"citizen_id": "nox-0001", "tier": 3}); w.Code != http.StatusOK {
		t.Fatalf("gene elixir: %d %s", w.Code, w.Body.String())
	}
	wChild := doReq(http.MethodPost, "/api/v1/life/wizard/weave-child", map[string]any{"parent_a_id": "nox-0001", "parent_b_id": "nox-0002"})
	if wChild.Code != http.StatusCreated {
		t.Fatalf("weave child: %d %s", wChild.Code, wChild.Body.String())
	}
	var childResp struct {
		ChildID       string `json:"child_id"`
		GeneBoostTier int    `json:"gene_boost_tier"`
	}
	_ = json.Unmarshal(wChild.Body.Bytes(), &childResp)
	if childResp.ChildID == "" || childResp.GeneBoostTier != 0 {
		t.Fatalf("expected valid child with zero Lamarckian gene_boost_tier, got %+v", childResp)
	}
	childCit, err := st.GetCitizenPrivate(ctx, childResp.ChildID)
	if err != nil {
		t.Fatalf("load woven child: %v", err)
	}
	if len(childCit.Genome.Lineage) != 10 {
		t.Fatalf("expected woven child to inherit 10 Mendelian genes, got %d", len(childCit.Genome.Lineage))
	}

	// 5. Aging advance on Day 14
	for i := 0; i < 6; i++ {
		_, _ = st.AdvanceTick(ctx)
	}
	wAge := doReq(http.MethodPost, "/internal/v1/life/advance-aging", nil)
	if wAge.Code != http.StatusOK {
		t.Fatalf("advance aging: %d %s", wAge.Code, wAge.Body.String())
	}

	// 6. Small-price NPC shop repricing fix: hearth_stew (BasePrice=3) MUST rise when sold out!
	for i := 0; i < 10; i++ {
		_, _ = st.ConsumeNPCShopStock(ctx, "hearth_stew", 14)
	}
	if _, err := st.RestockAndRepriceNPCShops(ctx, 15); err != nil {
		t.Fatal(err)
	}
	stew, err := st.LookupNPCShopItem(ctx, "hearth_stew")
	if err != nil || stew.CurrentPrice <= 3 {
		t.Fatalf("expected sold-out hearth_stew price > 3, got %d (err=%v)", stew.CurrentPrice, err)
	}
}
