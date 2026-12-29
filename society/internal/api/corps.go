package api

import (
	"net/http"
	"strings"

	"github.com/self-governing-society/society/internal/store"
)

func (s *Server) handleListCorporations(w http.ResponseWriter, r *http.Request) {
	corps, err := s.st.ListCorporations(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"corporations": corps})
}

func (s *Server) handleCreateCorporation(w http.ResponseWriter, r *http.Request) {
	var in store.CorporationInput
	if !decodeJSON(w, r, &in) {
		return
	}
	corp, err := s.st.CreateCorporation(r.Context(), in)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, corp)
}

func (s *Server) handleListPredictions(w http.ResponseWriter, r *http.Request) {
	markets, err := s.st.ListPredictionMarkets(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"markets": markets})
}

func (s *Server) handleCreatePrediction(w http.ResponseWriter, r *http.Request) {
	var in store.PredictionMarketInput
	if !decodeJSON(w, r, &in) {
		return
	}
	market, err := s.st.CreatePredictionMarket(r.Context(), in)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, market)
}

func (s *Server) handlePlacePredictionBet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Side      string `json:"side"`
		Amount    int64  `json:"amount"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	bet, err := s.st.PlacePredictionBet(r.Context(), r.PathValue("id"), req.CitizenID, req.Side, req.Amount)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, bet)
}

func (s *Server) handleResolvePrediction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ResolverID string `json:"resolver_id"`
		Outcome    string `json:"outcome"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	outcome := strings.ToLower(strings.TrimSpace(req.Outcome))
	payouts, err := s.st.ResolvePredictionMarket(r.Context(), r.PathValue("id"), req.ResolverID, outcome)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"outcome": outcome, "payouts": payouts})
}
