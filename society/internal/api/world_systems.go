package api

import (
	"net/http"

	"github.com/self-governing-society/society/internal/calendar"
	"github.com/self-governing-society/society/internal/store"
)

func (s *Server) registerWorldSystemsRoutes() {
	// Public read routes
	s.mux.HandleFunc("GET /api/v1/world/calendar", s.handleWorldCalendar)
	s.mux.HandleFunc("GET /api/v1/world/goods", s.handleListGoodsMarket)
	s.mux.HandleFunc("GET /api/v1/world/errands", s.handleListErrands)
	s.mux.HandleFunc("GET /api/v1/world/parties", s.handleListParties)
	s.mux.HandleFunc("GET /api/v1/world/astronomy", s.handleListAstronomyLogs)
	s.mux.HandleFunc("GET /api/v1/world/leaks", s.handleListLeakedMissives)
	s.mux.HandleFunc("GET /api/v1/world/ventures", s.handleListVentures)
	s.mux.HandleFunc("GET /api/v1/world/ship", s.handleShipManifest)
	s.mux.HandleFunc("GET /api/v1/world/tools", s.handleListRentalTools)
	s.mux.HandleFunc("GET /api/v1/citizens/{id}/world-state", s.handleCitizenWorldState)

	// Genesis-authenticated mutations
	s.mux.HandleFunc("POST /api/v1/world/tools/rent", s.requireGenesis(s.handleBookToolRental))
	s.mux.HandleFunc("POST /api/v1/world/tools/use", s.requireGenesis(s.handleRecordToolRentalUse))
	s.mux.HandleFunc("POST /internal/v1/world/tools/advance", s.requireGenesis(s.handleAdvanceToolRentals))
	s.mux.HandleFunc("POST /api/v1/world/pack/add", s.requireGenesis(s.handleAddPackItem))
	s.mux.HandleFunc("POST /api/v1/world/pack/eat", s.requireGenesis(s.handleEatFromPack))
	s.mux.HandleFunc("POST /api/v1/world/craft/arrows", s.requireGenesis(s.handleCraftArrows))
	s.mux.HandleFunc("POST /api/v1/world/craft/hunt", s.requireGenesis(s.handleGoHunting))
	s.mux.HandleFunc("POST /api/v1/world/craft/skin", s.requireGenesis(s.handleSkinGame))
	s.mux.HandleFunc("POST /api/v1/world/craft/tan", s.requireGenesis(s.handleTanLeather))
	s.mux.HandleFunc("POST /api/v1/world/craft/garment", s.requireGenesis(s.handleCraftGarment))
	s.mux.HandleFunc("POST /api/v1/world/craft/fish", s.requireGenesis(s.handleGoFishing))
	s.mux.HandleFunc("POST /api/v1/world/craft/forage", s.requireGenesis(s.handleGoForaging))
	s.mux.HandleFunc("POST /api/v1/world/goods/list", s.requireGenesis(s.handleCreateGoodsListing))
	s.mux.HandleFunc("POST /api/v1/world/goods/buy", s.requireGenesis(s.handleBuyGoodsListing))
	s.mux.HandleFunc("POST /api/v1/world/ship/sell", s.requireGenesis(s.handleSellToShip))
	s.mux.HandleFunc("POST /api/v1/world/errands", s.requireGenesis(s.handleCreateErrand))
	s.mux.HandleFunc("POST /api/v1/world/errands/{id}/complete", s.requireGenesis(s.handleCompleteErrand))
	s.mux.HandleFunc("POST /api/v1/world/social/event", s.requireGenesis(s.handleCreateSocialEvent))
	s.mux.HandleFunc("POST /api/v1/world/social/{id}/attend", s.requireGenesis(s.handleAttendParty))
	s.mux.HandleFunc("POST /api/v1/world/astronomy/observe", s.requireGenesis(s.handleObserveAstronomy))
	s.mux.HandleFunc("POST /api/v1/world/dm", s.requireGenesis(s.handleSendPrivateMissive))
	s.mux.HandleFunc("POST /api/v1/world/dm/{id}/leak", s.requireGenesis(s.handleLeakPrivateMissive))
	s.mux.HandleFunc("POST /api/v1/world/ventures", s.requireGenesis(s.handleCreateVenture))
	s.mux.HandleFunc("POST /api/v1/world/ventures/{id}/invest", s.requireGenesis(s.handleInvestVenture))
	s.mux.HandleFunc("POST /internal/v1/world/ap-log", s.requireGenesis(s.handleRecordDayAPLog))
}

func (s *Server) handleWorldCalendar(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	wd := calendar.DateForDay(tick)
	fairOpen := tick > 0 && tick%7 == 0
	nextFairIn := 7 - (tick % 7)
	if fairOpen {
		nextFairIn = 0
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"date":            wd,
		"thrift_open":     true,
		"fair_open":       fairOpen,
		"next_fair_in":    nextFairIn,
		"seasonal_forage": calendar.SeasonalForageCatalog(wd.Season),
	})
}

func (s *Server) handleShipManifest(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	docked := tick > 0 && tick%7 == 0
	nextIn := 7 - (tick % 7)
	if docked {
		nextIn = 0
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tick":        tick,
		"docked":      docked,
		"next_in":     nextIn,
		"buy_prices":  store.MerchantShipBuyPrices,
	})
}

func (s *Server) handleCitizenWorldState(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	tick, _ := s.st.CurrentTick(r.Context())
	pack, _ := s.st.ListPackItems(r.Context(), cid)
	daysHungry := s.st.DaysSinceLastMeal(r.Context(), cid, tick)
	parcels, _ := s.st.ListLandParcels(r.Context())
	var owned, leased []store.LandParcel
	for _, p := range parcels {
		if p.OwnerID == cid {
			owned = append(owned, p)
		}
		if p.TenantID == cid {
			leased = append(leased, p)
		}
	}
	astro, _ := s.st.ListAstronomyLogs(r.Context(), cid, 3)
	rentals, _ := s.st.ListCitizenToolRentals(r.Context(), cid, tick)
	pendingThinking, _ := s.st.ListCitizenPendingThinkingRoles(r.Context(), cid)
	var activeTools, upcomingTools []store.ToolRental
	for _, tr := range rentals {
		if tr.TargetTick <= tick && tr.TargetTick+4 >= tick && (tr.Status == "active" || tr.Status == "reserved") {
			activeTools = append(activeTools, tr)
		} else if tr.TargetTick > tick && tr.Status == "reserved" {
			upcomingTools = append(upcomingTools, tr)
		}
	}
	packQty := map[string]int{}
	for _, pi := range pack {
		packQty[pi.ItemCode] = pi.Qty
	}
	openErrs, _ := s.st.ListOpenErrands(r.Context())
	var matchingErrands []store.ErrandContract
	for _, ec := range openErrs {
		if ec.PatronID != cid && packQty[ec.ItemCode] >= ec.Qty {
			matchingErrands = append(matchingErrands, ec)
			if len(matchingErrands) >= 4 {
				break
			}
		}
	}
	stardew := s.st.GetCitizenStardewSummary(r.Context(), cid, tick)
	loot := s.st.GetCitizenLootSummary(r.Context(), cid, tick)
	social := s.st.GetSocialExpansionSummary(r.Context(), cid, tick)
	heritage := s.st.GetHeritageExpansionSummary(r.Context(), cid, tick)
	festival := s.st.GetFestivalExpansionSummary(r.Context(), cid, tick)
	grand := s.st.GetGrandExpansionSummary(r.Context(), cid, tick)
	writeJSON(w, http.StatusOK, map[string]any{
		"tick":                   tick,
		"date":                   calendar.DateForDay(tick),
		"pack":                   pack,
		"days_since_meal":        daysHungry,
		"owned_parcels":          owned,
		"leased_parcels":         leased,
		"recent_astronomy":       astro,
		"active_tools":           activeTools,
		"upcoming_tools":         upcomingTools,
		"pending_thinking_roles": pendingThinking,
		"matching_errands":       matchingErrands,
		"stardew":                stardew,
		"loot":                   loot,
		"social":                 social,
		"heritage":               heritage,
		"festival":               festival,
		"grand":                  grand,
	})
}

func (s *Server) handleListRentalTools(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	recent, _ := s.st.ListRecentToolRentals(r.Context(), 40)
	activeToday, _ := s.st.ListActiveToolRentalsForTick(r.Context(), tick)
	writeJSON(w, http.StatusOK, map[string]any{
		"tick":           tick,
		"catalog":        store.RentalToolCatalog,
		"active_today":   activeToday,
		"recent_rentals": recent,
	})
}

func (s *Server) handleBookToolRental(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID  string `json:"citizen_id"`
		ToolCode   string `json:"tool_code"`
		TargetTick int64  `json:"target_tick"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.BookToolRental(r.Context(), req.CitizenID, req.ToolCode, tick, req.TargetTick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleRecordToolRentalUse(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ToolCode  string `json:"tool_code"`
		Note      string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rent, ok := s.st.ActiveToolRental(r.Context(), req.CitizenID, req.ToolCode, tick)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	_ = s.st.RecordToolRentalUse(r.Context(), rent.ID, req.Note)
	writeJSON(w, http.StatusOK, map[string]any{"active": true, "rental": rent})
}

func (s *Server) handleAdvanceToolRentals(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	act, exp, err := s.st.AdvanceToolRentalsForDay(r.Context(), tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tick": tick, "activated": act, "expired": exp})
}

func (s *Server) handleListGoodsMarket(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.ListGoodsMarket(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"goods": items})
}

func (s *Server) handleListErrands(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListOpenErrands(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"errands": list})
}

func (s *Server) handleListParties(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	minT := tick - 2
	if minT < 0 {
		minT = 0
	}
	list, err := s.st.ListRecentParties(r.Context(), minT)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"parties": list})
}

func (s *Server) handleListAstronomyLogs(w http.ResponseWriter, r *http.Request) {
	cid := r.URL.Query().Get("citizen_id")
	list, err := s.st.ListAstronomyLogs(r.Context(), cid, 40)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": list})
}

func (s *Server) handleListLeakedMissives(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListLeakedMissives(r.Context(), 20)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"leaks": list})
}

func (s *Server) handleListVentures(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.ListInvestmentVentures(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ventures": list})
}

func (s *Server) handleAddPackItem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ItemCode  string `json:"item_code"`
		ItemName  string `json:"item_name"`
		Kind      string `json:"kind"`
		Qty       int    `json:"qty"`
		MoodDelta int    `json:"mood_delta"`
		BaseValue int64  `json:"base_value"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	if err := s.st.AddPackItem(r.Context(), req.CitizenID, req.ItemCode, req.ItemName, req.Kind, req.Qty, req.MoodDelta, req.BaseValue, tick); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleEatFromPack(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID   string `json:"citizen_id"`
		ItemCode    string `json:"item_code"`
		CompanionID string `json:"companion_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	it, err := s.st.EatFromPack(r.Context(), req.CitizenID, req.ItemCode, req.CompanionID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) handleCraftArrows(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.CraftArrows(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleGoHunting(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		IsRainy   bool   `json:"is_rainy"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drops, err := s.st.GoHunting(r.Context(), req.CitizenID, tick, req.IsRainy)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drops": drops})
}

func (s *Server) handleSkinGame(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drops, err := s.st.SkinGame(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drops": drops})
}

func (s *Server) handleTanLeather(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.TanLeather(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleCraftGarment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID  string `json:"citizen_id"`
		TargetCode string `json:"target_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.CraftGarment(r.Context(), req.CitizenID, req.TargetCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleGoFishing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID         string  `json:"citizen_id"`
		IsRainyOrOvercast bool    `json:"is_rainy_or_overcast"`
		WindMPH           float64 `json:"wind_mph"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drops, err := s.st.GoFishing(r.Context(), req.CitizenID, tick, req.IsRainyOrOvercast, req.WindMPH)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drops": drops})
}

func (s *Server) handleGoForaging(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID      string `json:"citizen_id"`
		IsClearDay     *bool  `json:"is_clear_day"`
		AfterRainBloom bool   `json:"after_rain_bloom"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	isClear := true
	if req.IsClearDay != nil {
		isClear = *req.IsClearDay
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, season, err := s.st.GoForaging(r.Context(), req.CitizenID, tick, isClear, req.AfterRainBloom)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drop": drop, "season": season})
}

func (s *Server) handleCreateGoodsListing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SellerID  string `json:"seller_id"`
		ItemCode  string `json:"item_code"`
		Qty       int    `json:"qty"`
		UnitPrice int64  `json:"unit_price"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.CreateGoodsListing(r.Context(), req.SellerID, req.ItemCode, req.Qty, req.UnitPrice, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleBuyGoodsListing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ListingID string `json:"listing_id"`
		BuyerID   string `json:"buyer_id"`
		Qty       int    `json:"qty"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.BuyGoodsListing(r.Context(), req.ListingID, req.BuyerID, req.Qty, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleSellToShip(w http.ResponseWriter, r *http.Request) {
	// Legacy endpoint now delegates seamlessly to the always-open Mall Thrift Store NPC!
	s.handleSellThrift(w, r)
}

func (s *Server) handleCreateErrand(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PatronID      string `json:"patron_id"`
		ItemCode      string `json:"item_code"`
		Qty           int    `json:"qty"`
		RewardCredits int64  `json:"reward_credits"`
		Description   string `json:"description"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.CreateErrand(r.Context(), req.PatronID, req.ItemCode, req.Qty, req.RewardCredits, req.Description, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleCompleteErrand(w http.ResponseWriter, r *http.Request) {
	eid := r.PathValue("id")
	var req struct{ RunnerID string `json:"runner_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.CompleteErrand(r.Context(), eid, req.RunnerID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleCreateSocialEvent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind        string `json:"kind"`
		HostID      string `json:"host_id"`
		TargetID    string `json:"target_id"`
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.CreateSocialEvent(r.Context(), req.Kind, req.HostID, req.TargetID, req.Title, req.Description, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleAttendParty(w http.ResponseWriter, r *http.Request) {
	eid := r.PathValue("id")
	var req struct{ GuestID string `json:"guest_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.AttendParty(r.Context(), eid, req.GuestID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleObserveAstronomy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID     string  `json:"citizen_id"`
		Lat           float64 `json:"lat"`
		Lon           float64 `json:"lon"`
		CloudCoverPct int     `json:"cloud_cover_pct"`
		ObserverNotes string  `json:"observer_notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.RecordAstronomyLog(r.Context(), req.CitizenID, tick, req.Lat, req.Lon, req.CloudCoverPct, req.ObserverNotes)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleSendPrivateMissive(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SenderID    string `json:"sender_id"`
		RecipientID string `json:"recipient_id"`
		Subject     string `json:"subject"`
		Body        string `json:"body"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.SendPrivateMissive(r.Context(), req.SenderID, req.RecipientID, req.Subject, req.Body, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleLeakPrivateMissive(w http.ResponseWriter, r *http.Request) {
	mid := r.PathValue("id")
	var req struct {
		LeakerID string `json:"leaker_id"`
		Note     string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.LeakPrivateMissive(r.Context(), mid, req.LeakerID, req.Note, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleCreateVenture(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PromoterID        string `json:"promoter_id"`
		Title             string `json:"title"`
		Pitch             string `json:"pitch"`
		PromisedReturnPct int    `json:"promised_return_pct"`
		MaturityTick      int64  `json:"maturity_tick"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.CreateInvestmentVenture(r.Context(), req.PromoterID, req.Title, req.Pitch, req.PromisedReturnPct, req.MaturityTick, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleInvestVenture(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("id")
	var req struct {
		InvestorID string `json:"investor_id"`
		Amount     int64  `json:"amount"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.RecordVentureInvestment(r.Context(), vid, req.InvestorID, req.Amount, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleRecordDayAPLog(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		APBudget  int    `json:"ap_budget"`
		APSpent   int    `json:"ap_spent"`
		Summary   string `json:"summary"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	if err := s.st.RecordDayAPLog(r.Context(), req.CitizenID, tick, req.APBudget, req.APSpent, req.Summary); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
