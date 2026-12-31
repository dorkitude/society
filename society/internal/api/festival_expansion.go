package api

import (
	"net/http"
)

func (s *Server) registerFestivalExpansionRoutes() {
	s.mux.HandleFunc("POST /internal/v1/festival/advance", s.requireGenesis(s.handleAdvanceFestivalExpansion))
	s.mux.HandleFunc("POST /api/v1/festival/coming-of-age", s.requireGenesis(s.handleCelebrateComingOfAge))
	s.mux.HandleFunc("POST /api/v1/festival/memoir/pen", s.requireGenesis(s.handlePenElderMemoir))
	s.mux.HandleFunc("POST /api/v1/festival/memoir/attend", s.requireGenesis(s.handleAttendMemoirReading))
	s.mux.HandleFunc("POST /api/v1/festival/field-guide/log", s.requireGenesis(s.handleLogFieldSpecimen))
	s.mux.HandleFunc("POST /api/v1/festival/weather-ritual", s.requireGenesis(s.handleSeasonalWeatherRitual))
	s.mux.HandleFunc("POST /api/v1/festival/garden/tend", s.requireGenesis(s.handleTendCommunityGarden))
	s.mux.HandleFunc("POST /api/v1/festival/block-party/throw", s.requireGenesis(s.handleThrowBlockParty))
	s.mux.HandleFunc("POST /api/v1/festival/tournament/enter", s.requireGenesis(s.handleEnterGuildTournament))
	s.mux.HandleFunc("POST /api/v1/festival/tournament/vote", s.requireGenesis(s.handleVoteGuildTournament))
}

func (s *Server) handleAdvanceFestivalExpansion(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	payouts, err := s.st.AdvanceFestivalExpansion(r.Context(), tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tick": tick, "payouts": payouts})
}

func (s *Server) handleCelebrateComingOfAge(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		OathTrait string `json:"oath_trait"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, youthID, grant, sponsorGift, err := s.st.CelebrateComingOfAge(r.Context(), req.CitizenID, req.OathTrait, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":        msg,
		"youth_id":       youthID,
		"treasury_grant": grant,
		"sponsor_gift":   sponsorGift,
	})
}

func (s *Server) handlePenElderMemoir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Title     string `json:"title"`
		Excerpt   string `json:"excerpt"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	m, err := s.st.PenElderMemoir(r.Context(), req.CitizenID, req.Title, req.Excerpt, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) handleAttendMemoirReading(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	m, err := s.st.AttendMemoirReading(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleLogFieldSpecimen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Book      string `json:"book"`
		IsRainy   bool   `json:"is_rainy"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, grant, total, err := s.st.LogFieldSpecimen(r.Context(), req.CitizenID, req.Book, req.IsRainy, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "grant": grant, "total_unique": total})
}

func (s *Server) handleSeasonalWeatherRitual(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		IsRainy   bool   `json:"is_rainy"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.SeasonalWeatherRitual(r.Context(), req.CitizenID, req.IsRainy, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleTendCommunityGarden(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, stipend, err := s.st.TendCommunityGarden(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "stipend": stipend})
}

func (s *Server) handleThrowBlockParty(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.ThrowBlockParty(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleEnterGuildTournament(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		WorkTitle string `json:"work_title"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, isApprentice, stipend, err := s.st.EnterGuildTournament(r.Context(), req.CitizenID, req.WorkTitle, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "is_apprentice": isApprentice, "stipend": stipend})
}

func (s *Server) handleVoteGuildTournament(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		EntryID   string `json:"entry_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, raffle, err := s.st.VoteGuildTournament(r.Context(), req.CitizenID, req.EntryID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "raffle": raffle})
}
