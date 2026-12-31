package api

import (
	"net/http"
)

func (s *Server) registerGrandExpansionRoutes() {
	s.mux.HandleFunc("POST /internal/v1/grand/advance", s.requireGenesis(s.handleAdvanceGrandExpansion))
	s.mux.HandleFunc("POST /api/v1/grand/balloon/charter", s.requireGenesis(s.handleCharterBalloonRide))
	s.mux.HandleFunc("POST /api/v1/grand/regatta/enter", s.requireGenesis(s.handleEnterRiverRegatta))
	s.mux.HandleFunc("POST /api/v1/grand/regatta/cheer", s.requireGenesis(s.handleCheerRegatta))
	s.mux.HandleFunc("POST /api/v1/grand/star/register", s.requireGenesis(s.handleRegisterJ2000Star))
	s.mux.HandleFunc("POST /api/v1/grand/sanctuary/sponsor", s.requireGenesis(s.handleSponsorSanctuary))
	s.mux.HandleFunc("POST /api/v1/grand/almanac/publish", s.requireGenesis(s.handlePublishAlmanac))
	s.mux.HandleFunc("POST /api/v1/grand/almanac/pick", s.requireGenesis(s.handlePickAlmanac))
	s.mux.HandleFunc("POST /api/v1/grand/almanac/buy-record", s.requireGenesis(s.handleRecordAlmanacPurchase))
	s.mux.HandleFunc("POST /api/v1/grand/folly/build", s.requireGenesis(s.handleBuildEstateFolly))
	s.mux.HandleFunc("POST /api/v1/grand/folly/tea", s.requireGenesis(s.handleHostPavilionTea))
}

func (s *Server) handleAdvanceGrandExpansion(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	if err := s.st.AdvanceGrandExpansion(r.Context(), tick); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tick": tick, "ok": true})
}

func (s *Server) handleCharterBalloonRide(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID   string `json:"citizen_id"`
		PassengerID string `json:"passenger_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.CharterBalloonRide(r.Context(), req.CitizenID, req.PassengerID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleEnterRiverRegatta(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		BoatName  string `json:"boat_name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.EnterRiverRegatta(r.Context(), req.CitizenID, req.BoatName, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleCheerRegatta(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		EntryID   string `json:"entry_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.CheerRegatta(r.Context(), req.CitizenID, req.EntryID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleRegisterJ2000Star(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID  string `json:"citizen_id"`
		HonoreeID  string `json:"honoree_id"`
		Dedication string `json:"dedication"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	st, err := s.st.RegisterJ2000Star(r.Context(), req.CitizenID, req.HonoreeID, req.Dedication, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSponsorSanctuary(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Species   string `json:"species"`
		Nickname  string `json:"nickname"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.SponsorSanctuary(r.Context(), req.CitizenID, req.Species, req.Nickname, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handlePublishAlmanac(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Title     string `json:"title"`
		Topic     string `json:"topic"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	ed, hasPress, err := s.st.PublishAlmanac(r.Context(), req.CitizenID, req.Title, req.Topic, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"edition": ed, "has_press": hasPress})
}

func (s *Server) handlePickAlmanac(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BuyerID string `json:"buyer_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	ed, err := s.st.PickAlmanac(r.Context(), req.BuyerID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"edition": ed})
}

func (s *Server) handleRecordAlmanacPurchase(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EditionID string `json:"edition_id"`
		BuyerID   string `json:"buyer_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	ed, err := s.st.RecordAlmanacPurchase(r.Context(), req.EditionID, req.BuyerID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"edition": ed})
}

func (s *Server) handleBuildEstateFolly(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Style     string `json:"style"`
		Name      string `json:"name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	ef, err := s.st.BuildEstateFolly(r.Context(), req.CitizenID, req.Style, req.Name, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ef)
}

func (s *Server) handleHostPavilionTea(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.HostPavilionTea(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}
