package api

import (
	"net/http"
	"strconv"
)

func (s *Server) registerParlorRoutes() {
	s.mux.HandleFunc("GET /api/v1/parlors", s.handleListParlors)
	s.mux.HandleFunc("GET /api/v1/parlors/recent", s.handleRecentParlorMessages)
	s.mux.HandleFunc("GET /api/v1/parlors/{id}/scroll", s.handleParlorScroll)
	s.mux.HandleFunc("POST /api/v1/parlors", s.requireGenesis(s.handleOpenParlor))
	s.mux.HandleFunc("POST /api/v1/parlors/{id}/banner", s.requireGenesis(s.handleParlorBanner))
	s.mux.HandleFunc("POST /api/v1/parlors/{id}/deputies", s.requireGenesis(s.handleParlorDeputy))
	s.mux.HandleFunc("POST /api/v1/parlors/{id}/moderation", s.requireGenesis(s.handleParlorModeration))
	s.mux.HandleFunc("POST /api/v1/parlors/{id}/messages", s.requireGenesis(s.handleParlorMessage))
}

func (s *Server) handleListParlors(w http.ResponseWriter, r *http.Request) {
	parlors, err := s.st.ListParlors(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"parlors": parlors})
}

func (s *Server) handleRecentParlorMessages(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	messages, err := s.st.ListRecentParlorMessages(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": messages})
}

func (s *Server) handleParlorScroll(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	messages, err := s.st.ListParlorMessages(r.Context(), r.PathValue("id"), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": messages})
}

func (s *Server) handleOpenParlor(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Topic     string `json:"topic"`
		WardenID  string `json:"warden_id"`
		Charter   string `json:"charter"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p, err := s.st.OpenParlor(r.Context(), req.CitizenID, req.Topic, req.WardenID, req.Charter)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleParlorBanner(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Banner    string `json:"banner"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.st.SetParlorBanner(r.Context(), r.PathValue("id"), req.CitizenID, req.Banner); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (s *Server) handleParlorDeputy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WardenID string `json:"warden_id"`
		DeputyID string `json:"deputy_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.st.AppointParlorDeputy(r.Context(), r.PathValue("id"), req.WardenID, req.DeputyID); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"appointed": true})
}

func (s *Server) handleParlorModeration(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ActorID  string `json:"actor_id"`
		TargetID string `json:"target_id"`
		Action   string `json:"action"`
		Reason   string `json:"reason"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.st.ModerateParlor(r.Context(), r.PathValue("id"), req.ActorID, req.TargetID, req.Action, req.Reason); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recorded": true})
}

func (s *Server) handleParlorMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AuthorID string `json:"author_id"`
		Body     string `json:"body"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	m, err := s.st.SpeakInParlor(r.Context(), r.PathValue("id"), req.AuthorID, req.Body)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}
