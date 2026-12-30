package api

import (
	"net/http"

	"github.com/self-governing-society/society/internal/debate"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

func (s *Server) registerThinkingRoomRoutes() {
	// Public read endpoints
	s.mux.HandleFunc("GET /api/v1/thinking-rooms/frameworks", s.handleThinkingRoomFrameworks)
	s.mux.HandleFunc("GET /api/v1/bills/{id}/thinking-room", s.handleGetThinkingRoom)

	// Genesis-authenticated mutations
	s.mux.HandleFunc("POST /api/v1/bills/{id}/thinking-room/submit", s.requireGenesis(s.handleSubmitThinkingRoomEntry))
	s.mux.HandleFunc("POST /internal/v1/thinking-rooms/seed-open", s.requireGenesis(s.handleSeedOpenThinkingRooms))
}

func (s *Server) handleThinkingRoomFrameworks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"munger_roles":  store.MungerRoles,
		"de_bono_roles": store.DeBonoRoles,
	})
}

func (s *Server) handleGetThinkingRoom(w http.ResponseWriter, r *http.Request) {
	bid := r.PathValue("id")
	snap, err := s.st.GetThinkingRoom(r.Context(), bid)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleSubmitThinkingRoomEntry(w http.ResponseWriter, r *http.Request) {
	bid := r.PathValue("id")
	var req struct {
		CitizenID         string `json:"citizen_id"`
		RoleCode          string `json:"role_code"`
		Analysis          string `json:"analysis"`
		TransparentStance string `json:"transparent_stance"` // support | oppose | defer | undecided | exploring
		CruxNote          string `json:"crux_note"`
		Confidence        float64 `json:"confidence"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	entry, firstBonus, err := s.st.SubmitThinkingRoomEntry(r.Context(), bid, req.CitizenID, req.RoleCode, req.Analysis, req.TransparentStance, req.CruxNote, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}

	// Keep transparent votes synchronized in the standard opinions table for Munger proposal evaluations!
	if entry.Framework == "munger" {
		st := models.OpinionStance(entry.TransparentStance)
		if st == models.StanceSupport || st == models.StanceOppose || st == models.StanceDefer {
			conf := req.Confidence
			if conf <= 0 || conf > 1 {
				conf = 0.72
			}
			crux := req.CruxNote
			if crux == "" {
				crux = "Transparent stance recorded during " + entry.RoleLabel + " evaluation."
			}
			_, _, _ = s.deb.SetOpinion(r.Context(), debate.SetOpinionInput{
				BillID:        bid,
				CitizenID:     req.CitizenID,
				Stance:        st,
				CruxCondition: crux,
				Confidence:    conf,
				Rationale:     "[Thinking Room · " + entry.RoleLabel + "] " + clipDigest(entry.Analysis, 420),
			}, tick)
		}
	}

	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusCreated, map[string]any{
		"entry":       entry,
		"first_bonus": firstBonus,
	})
}

func (s *Server) handleSeedOpenThinkingRooms(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	n, err := s.st.EnsureOpenBillsSeededInThinkingRooms(r.Context(), tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tick": tick, "seeded_rooms": n})
}
