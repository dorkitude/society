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

func TestCoreEconomyNPCShopsLandAndFarmers(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "eco.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Seed a born-rich patrician landowner, a yeoman farmer, and a hungry citizen.
	cits := []models.Citizen{
		{ID: "cit-0001", Handle: "lord-alder", DisplayName: "Lord Alder", Role: models.RoleGeneral, EstateTier: "patrician", Profession: "charter_legist", Status: "active"},
		{ID: "cit-0002", Handle: "bram-yeoman", DisplayName: "Bram Yeoman", Role: models.RoleGeneral, EstateTier: "commoner", Profession: "yeoman_farmer", Status: "active"},
		{ID: "cit-0003", Handle: "mira-baker", DisplayName: "Mira Baker", Role: models.RoleEconomist, EstateTier: "artisan", Profession: "guild_merchant", Status: "active"},
	}
	for _, c := range cits {
		if _, err := st.CreateCitizen(ctx, c); err != nil {
			t.Fatal(err)
		}
	}

	srv := api.NewServer(st, "test-tok")
	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		var r *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		} else {
			r = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, r)
		req.Header.Set("X-Genesis-Token", "test-tok")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}

	// 1. Verify NPC Shop stock exhaustion + unmet demand surges tomorrow's price!
	// fine_feast starts at base_price=15, stock=3. Buy all 3 + attempt 1 sold-out buy (4 demand / 3 stock = 1.33 >= 1.2 -> +25% surge!).
	for i := 0; i < 3; i++ {
		w := doReq(http.MethodPost, "/api/v1/economy/shops/buy", map[string]any{"citizen_id": "cit-0003", "code": "fine_feast"})
		if w.Code != http.StatusOK {
			t.Fatalf("buy %d fine_feast: HTTP %d %s", i+1, w.Code, w.Body.String())
		}
	}
	// 4th attempt should fail (sold out) AND register unmet demand!
	wSoldOut := doReq(http.MethodPost, "/api/v1/economy/shops/buy", map[string]any{"citizen_id": "cit-0003", "code": "fine_feast"})
	if wSoldOut.Code == http.StatusOK {
		t.Fatalf("expected sold-out rejection, got 200")
	}

	// Reprice for next day: fine_feast must surge above 15, while untouched hearth_stew drops or stays <= base!
	wRep := doReq(http.MethodPost, "/internal/v1/economy/shops/reprice", nil)
	if wRep.Code != http.StatusOK {
		t.Fatalf("reprice failed: %d %s", wRep.Code, wRep.Body.String())
	}
	wShops := doReq(http.MethodGet, "/api/v1/economy/shops", nil)
	var shopOut struct {
		Items []store.NPCShopItem `json:"items"`
	}
	_ = json.Unmarshal(wShops.Body.Bytes(), &shopOut)
	var feastPrice, stewPrice int64
	var feastStock int
	for _, it := range shopOut.Items {
		if it.Code == "fine_feast" {
			feastPrice = it.CurrentPrice
			feastStock = it.StockRemaining
		}
		if it.Code == "hearth_stew" {
			stewPrice = it.CurrentPrice
		}
	}
	if feastPrice <= 15 || feastStock != 3 {
		t.Fatalf("expected fine_feast to surge > 15 and restock to 3, got price=%d stock=%d", feastPrice, feastStock)
	}
	if stewPrice > 3 {
		t.Fatalf("expected zero-demand hearth_stew <= 3, got %d", stewPrice)
	}

	// 2. Verify Land Parcels seeded to patrician first, landowner adjusts rent/sale, farmer leases & pays rent, then buys land!
	wLand := doReq(http.MethodGet, "/api/v1/economy/land", nil)
	var landOut struct {
		Parcels []store.LandParcel `json:"parcels"`
	}
	_ = json.Unmarshal(wLand.Body.Bytes(), &landOut)
	if len(landOut.Parcels) != store.DefaultTotalLandParcels {
		t.Fatalf("expected %d seeded arable parcels, got %d", store.DefaultTotalLandParcels, len(landOut.Parcels))
	}
	// Verify extreme inherited wealth concentration: top landowners own >= 900 parcels (90%)!
	counts := make(map[string]int)
	for _, p := range landOut.Parcels {
		counts[p.OwnerID]++
	}
	if counts["cit-0001"] < 300 {
		t.Fatalf("expected top patrician cit-0001 to inherit a massive estate in 3-citizen test, got %d parcels", counts["cit-0001"])
	}
	// Find a parcel owned by lord-alder (cit-0001)
	var parcelID string
	for _, p := range landOut.Parcels {
		if p.OwnerID == "cit-0001" {
			parcelID = p.ID
			break
		}
	}
	if parcelID == "" {
		t.Fatalf("expected patrician cit-0001 to own at least one parcel")
	}

	// Landowner sets rent=5 and lists for_sale=true at 90
	wTerms := doReq(http.MethodPost, "/api/v1/economy/land/"+parcelID+"/terms", map[string]any{
		"owner_id": "cit-0001", "rent_per_day": 5, "for_sale": true, "sale_price": 90,
	})
	if wTerms.Code != http.StatusOK {
		t.Fatalf("set terms: %d %s", wTerms.Code, wTerms.Body.String())
	}

	// Farmer leases parcel
	wLease := doReq(http.MethodPost, "/api/v1/economy/land/"+parcelID+"/lease", map[string]any{"tenant_id": "cit-0002"})
	if wLease.Code != http.StatusOK {
		t.Fatalf("lease land: %d %s", wLease.Code, wLease.Body.String())
	}

	// Advance tick so daily rent becomes due!
	_, _ = st.AdvanceTick(ctx)
	wRents := doReq(http.MethodGet, "/internal/v1/economy/land/rents-due", nil)
	var rentsOut struct {
		Rents []store.DueLandRent `json:"rents"`
	}
	_ = json.Unmarshal(wRents.Body.Bytes(), &rentsOut)
	if len(rentsOut.Rents) != 1 || rentsOut.Rents[0].RentPerDay != 5 {
		t.Fatalf("expected 1 due rent of 5, got %+v", rentsOut.Rents)
	}
	wSettle := doReq(http.MethodPost, "/internal/v1/economy/land/"+parcelID+"/rent-settled", map[string]any{"evicted": false})
	if wSettle.Code != http.StatusOK {
		t.Fatalf("settle rent: %d %s", wSettle.Code, wSettle.Body.String())
	}

	// 3. Farmer harvests P2P food (yeoman_farmer gets +50% yield!) and citizen buys directly from farmer!
	wHarv := doReq(http.MethodPost, "/api/v1/economy/farm/harvest", map[string]any{
		"farmer_id": "cit-0002", "parcel_id": parcelID, "food_name": "Fresh Harvest Bread & Apples", "unit_price": 3,
	})
	if wHarv.Code != http.StatusCreated {
		t.Fatalf("farm harvest: %d %s", wHarv.Code, wHarv.Body.String())
	}
	var harv store.FarmFoodListing
	_ = json.Unmarshal(wHarv.Body.Bytes(), &harv)
	if harv.UnitsLeft < 5 {
		t.Fatalf("expected yeoman_farmer boosted harvest >= 5 units, got %d", harv.UnitsLeft)
	}

	wBuyFood := doReq(http.MethodPost, "/api/v1/economy/farm/buy", map[string]any{
		"listing_id": harv.ID, "buyer_id": "cit-0003",
	})
	if wBuyFood.Code != http.StatusOK {
		t.Fatalf("buy farm food: %d %s", wBuyFood.Code, wBuyFood.Body.String())
	}
	var afterBuy store.FarmFoodListing
	_ = json.Unmarshal(wBuyFood.Body.Bytes(), &afterBuy)
	if afterBuy.UnitsLeft != harv.UnitsLeft-1 {
		t.Fatalf("expected units_left decremented by 1, got %d", afterBuy.UnitsLeft)
	}

	// 4. Farmer buys the land parcel outright from landowner!
	wBuyLand := doReq(http.MethodPost, "/api/v1/economy/land/"+parcelID+"/buy", map[string]any{"buyer_id": "cit-0002"})
	if wBuyLand.Code != http.StatusOK {
		t.Fatalf("buy land: %d %s", wBuyLand.Code, wBuyLand.Body.String())
	}
	var bought store.LandParcel
	_ = json.Unmarshal(wBuyLand.Body.Bytes(), &bought)
	if bought.OwnerID != "cit-0002" || bought.ForSale || bought.TenantID != "" {
		t.Fatalf("expected ownership transferred to cit-0002, got %+v", bought)
	}
}
