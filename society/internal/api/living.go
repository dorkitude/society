package api

import (
	"net/http"

	"github.com/self-governing-society/society/internal/store"
)

func (s *Server) registerLivingRoutes() {
	s.mux.HandleFunc("GET /api/v1/items/catalog", s.handleItemCatalog)
	s.mux.HandleFunc("GET /api/v1/citizens/{id}/items", s.handleListCitizenItems)
	s.mux.HandleFunc("POST /api/v1/citizens/{id}/items", s.requireGenesis(s.handleAcquireItem))

	s.mux.HandleFunc("GET /api/v1/citizens/{id}/journals", s.handleGetSpecialJournals)
	s.mux.HandleFunc("POST /api/v1/citizens/{id}/journals", s.requireGenesis(s.handleUpdateSpecialJournal))

	s.mux.HandleFunc("GET /api/v1/households/{id}", s.handleGetHousehold)
	s.mux.HandleFunc("POST /api/v1/households/{id}/improve", s.requireGenesis(s.handleImproveHousehold))
	s.mux.HandleFunc("POST /api/v1/households/{id}/architect-advice", s.requireGenesis(s.handleArchitectAdvice))
}

func (s *Server) handleItemCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": store.ItemCatalog})
}

func (s *Server) handleListCitizenItems(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.ListCitizenItems(r.Context(), r.PathValue("id"))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAcquireItem(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	var req struct {
		ItemCode string `json:"item_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	it, def, err := s.st.AcquireItem(r.Context(), cid, req.ItemCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), cid, tick, true)
	writeJSON(w, http.StatusCreated, map[string]any{"item": it, "definition": def})
}

func (s *Server) handleGetSpecialJournals(w http.ResponseWriter, r *http.Request) {
	j, err := s.st.GetSpecialJournals(r.Context(), r.PathValue("id"))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, j)
}

func (s *Server) handleUpdateSpecialJournal(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	var req struct {
		Page    string `json:"page"` // "world_model" | "todo"
		Content string `json:"content"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	j, err := s.st.UpdateSpecialJournal(r.Context(), cid, req.Page, req.Content, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), cid, tick, true)
	writeJSON(w, http.StatusOK, j)
}

func (s *Server) handleGetHousehold(w http.ResponseWriter, r *http.Request) {
	st, err := s.st.EnsureHouseholdState(r.Context(), r.PathValue("id"))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleImproveHousehold(w http.ResponseWriter, r *http.Request) {
	hid := r.PathValue("id")
	var req struct {
		ActorID     string `json:"actor_id"`
		UpgradeCode string `json:"upgrade_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	st, rec, err := s.st.ImproveHousehold(r.Context(), hid, req.ActorID, req.UpgradeCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.ActorID, tick, true)
	writeJSON(w, http.StatusCreated, map[string]any{"state": st, "upgrade": rec})
}

func (s *Server) handleArchitectAdvice(w http.ResponseWriter, r *http.Request) {
	hid := r.PathValue("id")
	advice, err := s.st.ArchitectConsultation(r.Context(), hid)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"house_id": hid, "advice": advice})
}
