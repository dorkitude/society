package api

import (
	"net/http"
)

func (s *Server) registerLootExpansionRoutes() {
	s.mux.HandleFunc("GET /api/v1/loot/lockers", s.handleListMysteryLockers)
	s.mux.HandleFunc("POST /internal/v1/loot/lockers/advance", s.requireGenesis(s.handleAdvanceMysteryLockers))
	s.mux.HandleFunc("POST /api/v1/loot/lockers/{id}/bid", s.requireGenesis(s.handleBidMysteryLocker))
	s.mux.HandleFunc("POST /api/v1/loot/treasure-map/follow", s.requireGenesis(s.handleFollowTreasureMap))
	s.mux.HandleFunc("POST /api/v1/loot/treasure-map/grant", s.requireGenesis(s.handleGrantTreasureMap))
	s.mux.HandleFunc("POST /api/v1/loot/dredge", s.requireGenesis(s.handleDredgeRiver))
	s.mux.HandleFunc("POST /api/v1/loot/lockbox/open", s.requireGenesis(s.handleOpenLockbox))
	s.mux.HandleFunc("POST /api/v1/loot/starfall", s.requireGenesis(s.handleHarvestStarfall))
	s.mux.HandleFunc("POST /api/v1/loot/curio/open", s.requireGenesis(s.handleOpenCurioBox))
	s.mux.HandleFunc("POST /api/v1/loot/curio/redeem", s.requireGenesis(s.handleRedeemCollectorSet))
	s.mux.HandleFunc("POST /api/v1/loot/refine", s.requireGenesis(s.handleRefineQuality))
	s.mux.HandleFunc("POST /api/v1/loot/tarot", s.requireGenesis(s.handleDrawFateTarot))
	s.mux.HandleFunc("POST /api/v1/loot/upgrade/grant", s.requireGenesis(s.handleGrantPermanentUpgrade))
}

func (s *Server) handleListMysteryLockers(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"tick":    tick,
		"lockers": s.st.ListOpenMysteryLockers(r.Context()),
	})
}

func (s *Server) handleAdvanceMysteryLockers(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	settled, err := s.st.AdvanceMysteryLockers(r.Context(), tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tick": tick, "settled": settled})
}

func (s *Server) handleBidMysteryLocker(w http.ResponseWriter, r *http.Request) {
	lid := r.PathValue("id")
	var req struct {
		BidderID string `json:"bidder_id"`
		Amount   int64  `json:"amount"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	prevBidder, prevBid, locker, err := s.st.PlaceMysteryLockerBid(r.Context(), lid, req.BidderID, req.Amount, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"locker":      locker,
		"prev_bidder": prevBidder,
		"prev_bid":    prevBid,
	})
}

func (s *Server) handleGrantTreasureMap(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	tm, err := s.st.CreateTreasureMap(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, tm)
}

func (s *Server) handleFollowTreasureMap(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, drops, err := s.st.FollowTreasureMap(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "drops": drops})
}

func (s *Server) handleDredgeRiver(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drops, err := s.st.DredgeRiver(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drops": drops})
}

func (s *Server) handleOpenLockbox(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, drops, err := s.st.OpenLockbox(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "drops": drops})
}

func (s *Server) handleHarvestStarfall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		IsClear   bool   `json:"is_clear"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drops, err := s.st.HarvestStarfall(r.Context(), req.CitizenID, tick, req.IsClear)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drops": drops})
}

func (s *Server) handleOpenCurioBox(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Gilded    bool   `json:"gilded"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	sName, drop, err := s.st.OpenCurioBox(r.Context(), req.CitizenID, req.Gilded, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"series_name": sName, "drop": drop})
}

func (s *Server) handleRedeemCollectorSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID  string `json:"citizen_id"`
		SeriesCode string `json:"series_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	sName, bounty, err := s.st.RedeemCollectorSet(r.Context(), req.CitizenID, req.SeriesCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"series_name": sName, "bounty_credits": bounty})
}

func (s *Server) handleRefineQuality(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ItemCode  string `json:"item_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, drop, err := s.st.RefineQuality(r.Context(), req.CitizenID, req.ItemCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "drop": drop})
}

func (s *Server) handleDrawFateTarot(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	card, delta, coin, err := s.st.DrawFateTarot(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"card": card, "luck_delta": delta, "bonus_coin": coin})
}

func (s *Server) handleGrantPermanentUpgrade(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID   string `json:"citizen_id"`
		UpgradeCode string `json:"upgrade_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	u, err := s.st.GrantPermanentUpgrade(r.Context(), req.CitizenID, req.UpgradeCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, u)
}
