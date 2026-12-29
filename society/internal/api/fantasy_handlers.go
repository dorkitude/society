package api

import (
	"net/http"

	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

func (s *Server) handleListHouses(w http.ResponseWriter, r *http.Request) {
	houses, err := s.st.ListHouses(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"houses": houses})
}

func (s *Server) handleUpsertHouse(w http.ResponseWriter, r *http.Request) {
	var h models.House
	if !decodeJSON(w, r, &h) {
		return
	}
	saved, err := s.st.UpsertHouse(r.Context(), h)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

func (s *Server) handleUpdateCitizenProfile(w http.ResponseWriter, r *http.Request) {
	var up store.CitizenProfileUpdate
	if !decodeJSON(w, r, &up) {
		return
	}
	if err := s.st.UpdateCitizenProfile(r.Context(), r.PathValue("id"), up); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (s *Server) handleTouchCitizenAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tick  int64 `json:"tick"`
		Acted bool  `json:"acted"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.st.TouchCitizenActionTick(r.Context(), r.PathValue("id"), req.Tick, req.Acted); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"touched": true})
}

func (s *Server) handleGetCitizenCircle(w http.ResponseWriter, r *http.Request) {
	circle, err := s.st.GetCitizenCircle(r.Context(), r.PathValue("id"))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, circle)
}

func (s *Server) handleListPriorityCitizens(w http.ResponseWriter, r *http.Request) {
	ids, err := s.st.ListPriorityCitizenIDs(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"citizen_ids": ids})
}

func (s *Server) handleCreateRetainer(w http.ResponseWriter, r *http.Request) {
	var ret models.Retainer
	if !decodeJSON(w, r, &ret) {
		return
	}
	created, err := s.st.CreateRetainer(r.Context(), ret)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleListDueRetainers(w http.ResponseWriter, r *http.Request) {
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	due, err := s.st.ListDueRetainers(r.Context(), tick)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"retainers": due, "tick": tick})
}

func (s *Server) handleMarkRetainerPaid(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tick int64 `json:"tick"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.st.MarkRetainerPaid(r.Context(), r.PathValue("id"), req.Tick); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"paid": true})
}

func (s *Server) handleReviewScroll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ReviewerID string `json:"reviewer_id"`
		Verdict    string `json:"verdict"`
		Notes      string `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.st.CreateScrollReview(r.Context(), r.PathValue("id"), req.ReviewerID, req.Verdict, req.Notes, -1)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}
