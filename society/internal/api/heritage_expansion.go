package api

import (
	"net/http"
)

func (s *Server) registerHeritageExpansionRoutes() {
	s.mux.HandleFunc("POST /internal/v1/heritage/advance", s.requireGenesis(s.handleAdvanceHeritageExpansion))
	s.mux.HandleFunc("POST /api/v1/heritage/botanical/crossbreed", s.requireGenesis(s.handleCrossbreedBotanicals))
	s.mux.HandleFunc("POST /api/v1/heritage/caravan/charter", s.requireGenesis(s.handleCharterCaravan))
	s.mux.HandleFunc("POST /api/v1/heritage/caravan/join", s.requireGenesis(s.handleJoinCaravan))
	s.mux.HandleFunc("POST /api/v1/heritage/museum/loan", s.requireGenesis(s.handleLoanMuseumRelic))
	s.mux.HandleFunc("POST /api/v1/heritage/museum/pick", s.requireGenesis(s.handlePickMuseumExhibit))
	s.mux.HandleFunc("POST /api/v1/heritage/museum/visit-record", s.requireGenesis(s.handleRecordMuseumVisit))
	s.mux.HandleFunc("POST /api/v1/heritage/commission/post", s.requireGenesis(s.handlePostCommission))
	s.mux.HandleFunc("POST /api/v1/heritage/commission/fulfill", s.requireGenesis(s.handleFulfillCommission))
	s.mux.HandleFunc("POST /api/v1/heritage/heirloom/quote", s.requireGenesis(s.handleDynastyHeirloomQuote))
	s.mux.HandleFunc("POST /api/v1/heritage/heirloom/forge", s.requireGenesis(s.handleForgeDynastyHeirloom))
	s.mux.HandleFunc("POST /api/v1/heritage/endowment/found", s.requireGenesis(s.handleFoundDynastyEndowment))
}

func (s *Server) handleAdvanceHeritageExpansion(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	payouts, err := s.st.AdvanceHeritageExpansion(r.Context(), tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tick": tick, "payouts": payouts})
}

func (s *Server) handleCrossbreedBotanicals(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ParentA   string `json:"parent_a"`
		ParentB   string `json:"parent_b"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, usedKit, bounty, err := s.st.CrossbreedBotanicals(r.Context(), req.CitizenID, req.ParentA, req.ParentB, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "used_kit": usedKit, "bounty": bounty})
}

func (s *Server) handleCharterCaravan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		RouteCode string `json:"route_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	carv, err := s.st.CharterCaravan(r.Context(), req.CitizenID, req.RouteCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, carv)
}

func (s *Server) handleJoinCaravan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		CaravanID string `json:"caravan_id"`
		Role      string `json:"role"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.JoinCaravan(r.Context(), req.CitizenID, req.CaravanID, req.Role, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleLoanMuseumRelic(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ItemCode  string `json:"item_code"`
		WingCode  string `json:"wing_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	ex, err := s.st.LoanMuseumRelic(r.Context(), req.CitizenID, req.ItemCode, req.WingCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ex)
}

func (s *Server) handlePickMuseumExhibit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VisitorID string `json:"visitor_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	ex, err := s.st.PickMuseumExhibit(r.Context(), req.VisitorID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"exhibit": ex})
}

func (s *Server) handleRecordMuseumVisit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ExhibitID string `json:"exhibit_id"`
		VisitorID string `json:"visitor_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	ex, err := s.st.RecordMuseumVisit(r.Context(), req.ExhibitID, req.VisitorID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"exhibit": ex})
}

func (s *Server) handlePostCommission(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Category  string `json:"category"`
		Title     string `json:"title"`
		Bounty    int64  `json:"bounty"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.PostCommission(r.Context(), req.CitizenID, req.Category, req.Title, req.Bounty, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleFulfillCommission(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID    string `json:"citizen_id"`
		CommissionID string `json:"commission_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, artisanPay, guildFee, err := s.st.FulfillCommission(r.Context(), req.CitizenID, req.CommissionID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"commission": rec, "artisan_pay": artisanPay, "guild_fee": guildFee})
}

func (s *Server) handleDynastyHeirloomQuote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tier, cost, curName, err := s.st.DynastyHeirloomQuote(r.Context(), req.CitizenID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"next_tier": tier, "cost": cost, "current_name": curName})
}

func (s *Server) handleForgeDynastyHeirloom(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID    string `json:"citizen_id"`
		FamilyCrest  string `json:"family_crest"`
		HeirloomName string `json:"heirloom_name"`
		Cost         int64  `json:"cost"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	dh, err := s.st.ForgeDynastyHeirloom(r.Context(), req.CitizenID, req.FamilyCrest, req.HeirloomName, req.Cost, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dh)
}

func (s *Server) handleFoundDynastyEndowment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Name      string `json:"name"`
		Focus     string `json:"focus"`
		Amount    int64  `json:"amount"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, payouts, civicSink, err := s.st.FoundDynastyEndowment(r.Context(), req.CitizenID, req.Name, req.Focus, req.Amount, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "payouts": payouts, "civic_sink": civicSink})
}
