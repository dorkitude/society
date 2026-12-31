package api

import (
	"net/http"
)

func (s *Server) registerSocialExpansionRoutes() {
	s.mux.HandleFunc("POST /internal/v1/social/advance", s.requireGenesis(s.handleAdvanceSocialExpansion))
	s.mux.HandleFunc("POST /api/v1/social/project/contribute", s.requireGenesis(s.handleContributeWorldProject))
	s.mux.HandleFunc("POST /api/v1/social/potluck/contribute", s.requireGenesis(s.handleContributePotluck))
	s.mux.HandleFunc("POST /api/v1/social/secret-gift/enroll", s.requireGenesis(s.handleEnrollSecretGift))
	s.mux.HandleFunc("POST /api/v1/social/pet-show/enter", s.requireGenesis(s.handleEnterPetShow))
	s.mux.HandleFunc("POST /api/v1/social/pet-show/cheer", s.requireGenesis(s.handleCheerPetShow))
	s.mux.HandleFunc("POST /api/v1/social/pet-playdate", s.requireGenesis(s.handleHostPetPlaydate))
	s.mux.HandleFunc("POST /api/v1/social/troupe/perform", s.requireGenesis(s.handlePerformTroupeShow))
	s.mux.HandleFunc("POST /api/v1/social/troupe/tip-target", s.requireGenesis(s.handleResolveTroupeTipTarget))
	s.mux.HandleFunc("POST /api/v1/social/troupe/tip-record", s.requireGenesis(s.handleRecordTroupeTip))
	s.mux.HandleFunc("POST /api/v1/social/cafe/open", s.requireGenesis(s.handleOpenCafeStall))
	s.mux.HandleFunc("POST /api/v1/social/cafe/pick", s.requireGenesis(s.handlePickOpenCafe))
	s.mux.HandleFunc("POST /api/v1/social/cafe/visit-record", s.requireGenesis(s.handleRecordCafeVisit))
}

func (s *Server) handleAdvanceSocialExpansion(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	payouts, err := s.st.AdvanceSocialExpansion(r.Context(), tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tick": tick, "payouts": payouts})
}

func (s *Server) handleContributeWorldProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Amount    int64  `json:"amount"`
		ItemCode  string `json:"item_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, completed, payouts, err := s.st.ContributeWorldProject(r.Context(), req.CitizenID, req.Amount, req.ItemCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "completed": completed, "payouts": payouts})
}

func (s *Server) handleContributePotluck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ItemCode  string `json:"item_code"`
		PaidBroth bool   `json:"paid_broth"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, feasted, payouts, err := s.st.ContributePotluck(r.Context(), req.CitizenID, req.ItemCode, req.PaidBroth, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "feasted": feasted, "payouts": payouts})
}

func (s *Server) handleEnrollSecretGift(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID  string `json:"citizen_id"`
		ItemCode   string `json:"item_code"`
		PaidParcel bool   `json:"paid_parcel"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.EnrollSecretGift(r.Context(), req.CitizenID, req.ItemCode, req.PaidParcel, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleEnterPetShow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.EnterPetShow(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleCheerPetShow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		EntryID   string `json:"entry_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.CheerPetShow(r.Context(), req.CitizenID, req.EntryID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleHostPetPlaydate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		GuestID   string `json:"guest_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, err := s.st.HostPetPlaydate(r.Context(), req.CitizenID, req.GuestID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handlePerformTroupeShow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ArtForm   string `json:"art_form"`
		Title     string `json:"title"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, stipend, harmony, err := s.st.PerformTroupeShow(r.Context(), req.CitizenID, req.ArtForm, req.Title, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "stipend": stipend, "harmony": harmony})
}

func (s *Server) handleResolveTroupeTipTarget(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PatronID string `json:"patron_id"`
		TargetID string `json:"target_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	perfID, title, err := s.st.ResolveTroupeTipTarget(r.Context(), req.PatronID, req.TargetID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"performer_id": perfID, "title": title})
}

func (s *Server) handleRecordTroupeTip(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PatronID    string `json:"patron_id"`
		PerformerID string `json:"performer_id"`
		Title       string `json:"title"`
		Amount      int64  `json:"amount"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	if err := s.st.RecordTroupeTip(r.Context(), req.PatronID, req.PerformerID, req.Title, req.Amount, tick); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleOpenCafeStall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		CafeName  string `json:"cafe_name"`
		Specialty string `json:"specialty"`
		ItemCode  string `json:"item_code"`
		Price     int64  `json:"price"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	cafe, hasPermit, err := s.st.OpenCafeStall(r.Context(), req.CitizenID, req.CafeName, req.Specialty, req.ItemCode, req.Price, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cafe": cafe, "has_permit": hasPermit})
}

func (s *Server) handlePickOpenCafe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VisitorID string `json:"visitor_id"`
		CafeID    string `json:"cafe_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	cafe, err := s.st.PickOpenCafe(r.Context(), req.VisitorID, req.CafeID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cafe": cafe})
}

func (s *Server) handleRecordCafeVisit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CafeID    string `json:"cafe_id"`
		VisitorID string `json:"visitor_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	cafe, err := s.st.RecordCafeVisit(r.Context(), req.CafeID, req.VisitorID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cafe": cafe})
}
