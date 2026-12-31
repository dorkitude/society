package api

import (
	"net/http"
)

func (s *Server) registerCoreEconomyRoutes() {
	// Public read endpoints for NPC Shops, Land Parcels & P2P Farmers' Market
	s.mux.HandleFunc("GET /api/v1/economy/shops", s.handleListNPCShops)
	s.mux.HandleFunc("GET /api/v1/economy/land", s.handleListLand)
	s.mux.HandleFunc("GET /api/v1/economy/farm-market", s.handleListFarmFood)

	// Genesis-authenticated mutations (after ledger transfer / verification)
	s.mux.HandleFunc("POST /api/v1/economy/shops/buy", s.requireGenesis(s.handleBuyNPCShop))
	s.mux.HandleFunc("POST /api/v1/economy/land/{id}/terms", s.requireGenesis(s.handleSetLandTerms))
	s.mux.HandleFunc("POST /api/v1/economy/land/{id}/evict", s.requireGenesis(s.handleEvictTenant))
	s.mux.HandleFunc("POST /api/v1/economy/land/{id}/lease", s.requireGenesis(s.handleLeaseLand))
	s.mux.HandleFunc("POST /api/v1/economy/land/{id}/buy", s.requireGenesis(s.handleBuyLand))
	s.mux.HandleFunc("POST /api/v1/economy/farm/harvest", s.requireGenesis(s.handleFarmHarvest))
	s.mux.HandleFunc("POST /api/v1/economy/farm/buy", s.requireGenesis(s.handleBuyFarmFood))

	// Internal daily scheduler hooks (restock/reprice NPC shops & settle land rents)
	s.mux.HandleFunc("POST /internal/v1/economy/shops/reprice", s.requireGenesis(s.handleRepriceNPCShops))
	s.mux.HandleFunc("GET /internal/v1/economy/land/rents-due", s.requireGenesis(s.handleDueLandRents))
	s.mux.HandleFunc("POST /internal/v1/economy/land/{id}/rent-settled", s.requireGenesis(s.handleMarkLandRentSettled))
}

func (s *Server) handleListNPCShops(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.ListNPCShopItems(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleListLand(w http.ResponseWriter, r *http.Request) {
	parcels, err := s.st.ListLandParcels(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"parcels": parcels})
}

func (s *Server) handleListFarmFood(w http.ResponseWriter, r *http.Request) {
	stalls, err := s.st.ListFarmFood(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stalls": stalls})
}

func (s *Server) handleBuyNPCShop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Code      string `json:"code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	it, err := s.st.ConsumeNPCShopStock(r.Context(), req.Code, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) handleSetLandTerms(w http.ResponseWriter, r *http.Request) {
	pid := r.PathValue("id")
	var req struct {
		OwnerID    string `json:"owner_id"`
		RentPerDay int64  `json:"rent_per_day"`
		ForSale    bool   `json:"for_sale"`
		SalePrice  int64  `json:"sale_price"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	lp, err := s.st.SetLandTerms(r.Context(), pid, req.OwnerID, req.RentPerDay, req.ForSale, req.SalePrice)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lp)
}

func (s *Server) handleEvictTenant(w http.ResponseWriter, r *http.Request) {
	pid := r.PathValue("id")
	var req struct {
		OwnerID string `json:"owner_id"`
		Reason  string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	lp, evictedID, err := s.st.EvictTenant(r.Context(), pid, req.OwnerID, req.Reason, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.OwnerID, tick, true)
	writeJSON(w, http.StatusOK, map[string]any{"parcel": lp, "evicted_tenant_id": evictedID})
}

func (s *Server) handleLeaseLand(w http.ResponseWriter, r *http.Request) {
	pid := r.PathValue("id")
	var req struct {
		TenantID string `json:"tenant_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	lp, err := s.st.LeaseLand(r.Context(), pid, req.TenantID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.TenantID, tick, true)
	writeJSON(w, http.StatusOK, lp)
}

func (s *Server) handleBuyLand(w http.ResponseWriter, r *http.Request) {
	pid := r.PathValue("id")
	var req struct {
		BuyerID string `json:"buyer_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	lp, err := s.st.TransferLandOwnership(r.Context(), pid, req.BuyerID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.BuyerID, tick, true)
	writeJSON(w, http.StatusOK, lp)
}

func (s *Server) handleFarmHarvest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FarmerID   string `json:"farmer_id"`
		ParcelID   string `json:"parcel_id"`
		FoodName   string `json:"food_name"`
		UnitPrice  int64  `json:"unit_price"`
		RecentRain bool   `json:"recent_rain"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.HarvestAndListFood(r.Context(), req.FarmerID, req.ParcelID, req.FoodName, req.UnitPrice, tick, req.RecentRain)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.FarmerID, tick, true)
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleBuyFarmFood(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ListingID   string `json:"listing_id"`
		BuyerID     string `json:"buyer_id"`
		CompanionID string `json:"companion_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.BuyFarmFoodUnit(r.Context(), req.ListingID, req.BuyerID, req.CompanionID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.BuyerID, tick, true)
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleRepriceNPCShops(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	n, err := s.st.RestockAndRepriceNPCShops(r.Context(), tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.EnsureLandParcelsSeeded(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"tick": tick, "items_repriced": n})
}

func (s *Server) handleDueLandRents(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	due, err := s.st.ListDueLandRents(r.Context(), tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rents": due})
}

func (s *Server) handleMarkLandRentSettled(w http.ResponseWriter, r *http.Request) {
	pid := r.PathValue("id")
	var req struct {
		Evicted bool `json:"evicted"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	if err := s.st.MarkLandRentSettled(r.Context(), pid, tick, req.Evicted); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
