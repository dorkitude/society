package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/self-governing-society/society/internal/market"
	"github.com/self-governing-society/society/internal/models"
)

func (s *Server) registerFlourishingRoutes() {
	// Public read-only endpoints for Happiness, Friendships, Diary, Equity & Top-Down Organizations
	s.mux.HandleFunc("GET /api/v1/citizens/{id}/flourishing", s.handleGetCitizenFlourishing)
	s.mux.HandleFunc("GET /api/v1/citizens/{id}/diary", s.handleListDiary)
	s.mux.HandleFunc("GET /api/v1/citizens/{id}/meals", s.handleListMeals)
	s.mux.HandleFunc("GET /api/v1/orgs/proposals", s.handleListOrgProposals)

	// Authenticated citizen mutations (dispatched by genesisd)
	s.mux.HandleFunc("POST /api/v1/citizens/{id}/diary", s.requireGenesis(s.handleWriteDiary))
	s.mux.HandleFunc("POST /api/v1/citizens/{id}/dine", s.requireGenesis(s.handleRecordMeal))
	s.mux.HandleFunc("POST /api/v1/projects/cosponsor", s.requireGenesis(s.handleCosponsorBill))
	s.mux.HandleFunc("POST /api/v1/projects/joint-research", s.requireGenesis(s.handleJointResearch))
	s.mux.HandleFunc("POST /api/v1/orgs/equity/grant", s.requireGenesis(s.handleGrantOrgEquity))
	s.mux.HandleFunc("POST /api/v1/orgs/proposals", s.requireGenesis(s.handleCreateOrgProposal))
	s.mux.HandleFunc("POST /api/v1/orgs/proposals/{id}/comments", s.requireGenesis(s.handleCommentOrgProposal))
	s.mux.HandleFunc("POST /api/v1/orgs/proposals/{id}/decide", s.requireGenesis(s.handleDecideOrgProposal))

	// Internal genesisd snapshot hook (computes daily friendship decay, net worth & 10-dim happiness)
	s.mux.HandleFunc("POST /internal/v1/happiness/snapshot", s.requireGenesis(s.handleHappinessSnapshot))
	s.mux.HandleFunc("GET /internal/v1/citizens/{id}/flourishing", s.requireGenesis(s.handleGetCitizenFlourishing))
}

func (s *Server) handleListDiary(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	entries, err := s.st.ListDiaryEntries(r.Context(), cid, 50)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func (s *Server) handleWriteDiary(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	var req struct {
		Mood           string `json:"mood"`
		Title          string `json:"title"`
		Body           string `json:"body"`
		PotionEnhanced bool   `json:"potion_enhanced"`
		ActiveMods     string `json:"active_mods"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	e, err := s.st.WriteDiaryEntry(r.Context(), cid, req.Mood, req.Title, req.Body, tick, req.PotionEnhanced, req.ActiveMods)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), cid, tick, true)
	writeJSON(w, http.StatusCreated, e)
}

func (s *Server) handleListMeals(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	meals, err := s.st.ListMeals(r.Context(), cid, 30)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"meals": meals})
}

func (s *Server) handleRecordMeal(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	var req struct {
		MealKind    string `json:"meal_kind"`
		MealName    string `json:"meal_name"`
		CostCredits int64  `json:"cost_credits"`
		CompanionID string `json:"companion_id"`
		MoodDelta   int    `json:"mood_delta"`
		Notes       string `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	rec, err := s.st.RecordMeal(r.Context(), cid, req.MealKind, req.MealName, req.CostCredits, req.CompanionID, req.MoodDelta, req.Notes, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), cid, tick, true)
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleGetCitizenFlourishing(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	brief, err := s.st.GetCitizenFlourishingBrief(r.Context(), cid)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, brief)
}

func (s *Server) handleListOrgProposals(w http.ResponseWriter, r *http.Request) {
	orgID := strings.TrimSpace(r.URL.Query().Get("org_id"))
	list, err := s.st.ListOrgProposals(r.Context(), orgID, 50)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"proposals": list})
}

func (s *Server) handleCosponsorBill(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		BillID    string `json:"bill_id"`
		Rationale string `json:"rationale"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	tick, err := s.st.CurrentTick(ctx)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	detail, err := s.deb.GetBillDetail(ctx, req.BillID, req.CitizenID, true)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	bill := detail.Bill
	if bill.ProposerID == "" || bill.ProposerID == "GOD" || bill.ProposerID == req.CitizenID {
		writeErr(w, http.StatusBadRequest, "cannot co-sponsor this bill (must be another citizen's bill)")
		return
	}
	jp, err := s.st.RecordJointProject(ctx, "cosponsor_bill", req.CitizenID, bill.ProposerID, bill.ID, "Co-sponsoring charter: "+bill.Title, 18.0, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(ctx, req.CitizenID, tick, true)
	writeJSON(w, http.StatusCreated, map[string]any{
		"joint_project": jp,
		"bill_id":       bill.ID,
		"partner_id":    bill.ProposerID,
	})
}

func (s *Server) handleJointResearch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID    string `json:"citizen_id"`
		PartnerID    string `json:"partner_id"`
		Kind         string `json:"kind"`
		Title        string `json:"title"`
		Description  string `json:"description"`
		Content      string `json:"content"`
		PriceCredits int64  `json:"price_credits"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.PartnerID == "" || req.PartnerID == req.CitizenID {
		writeErr(w, http.StatusBadRequest, "partner_id must be a distinct citizen")
		return
	}
	ctx := r.Context()
	if _, err := s.st.GetCitizenPublic(ctx, req.PartnerID); err != nil {
		mapStoreErr(w, err)
		return
	}
	tick, err := s.st.CurrentTick(ctx)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	if req.Kind == "" {
		req.Kind = "knowledge_scroll"
	}
	desc := strings.TrimSpace(req.Description)
	if !strings.Contains(desc, req.PartnerID) {
		desc = fmt.Sprintf("Joint work with %s. %s", req.PartnerID, desc)
	}
	listing, err := s.mkt.CreateListing(ctx, market.CreateListingInput{
		SellerID:     req.CitizenID,
		Kind:         models.ListingKind(req.Kind),
		Title:        req.Title,
		Description:  desc,
		Content:      req.Content,
		PriceCredits: req.PriceCredits,
	}, -1)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	jp, err := s.st.RecordJointProject(ctx, "joint_research", req.CitizenID, req.PartnerID, listing.ID, "Joint research: "+listing.Title, 16.0, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(ctx, req.CitizenID, tick, true)
	writeJSON(w, http.StatusCreated, map[string]any{
		"listing":       listing,
		"joint_project": jp,
	})
}

func (s *Server) handleGrantOrgEquity(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID   string `json:"citizen_id"`
		CorpID      string `json:"corp_id"`
		RecipientID string `json:"recipient_id"`
		SharesBPS   int64  `json:"shares_bps"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	eq, err := s.st.GrantOrgEquity(r.Context(), req.CorpID, req.CitizenID, req.RecipientID, req.SharesBPS, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, eq)
}

func (s *Server) handleCreateOrgProposal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		OrgID     string `json:"org_id"`
		Title     string `json:"title"`
		Body      string `json:"body"`
		Category  string `json:"category"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	p, err := s.st.CreateOrgProposal(r.Context(), req.OrgID, req.CitizenID, req.Title, req.Body, req.Category, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleCommentOrgProposal(w http.ResponseWriter, r *http.Request) {
	propID := r.PathValue("id")
	var req struct {
		CitizenID string `json:"citizen_id"`
		Stance    string `json:"stance"`
		Body      string `json:"body"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	cm, err := s.st.CommentOnOrgProposal(r.Context(), propID, req.CitizenID, req.Stance, req.Body, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusCreated, cm)
}

func (s *Server) handleDecideOrgProposal(w http.ResponseWriter, r *http.Request) {
	propID := r.PathValue("id")
	var req struct {
		CitizenID string `json:"citizen_id"`
		Decision  string `json:"decision"`
		Rationale string `json:"rationale"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	p, err := s.st.DecideOrgProposal(r.Context(), propID, req.CitizenID, req.Decision, req.Rationale, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleHappinessSnapshot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tick     int64            `json:"tick"`
		Balances map[string]int64 `json:"balances"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Tick <= 0 {
		t, err := s.st.CurrentTick(r.Context())
		if err != nil {
			mapStoreErr(w, err)
			return
		}
		req.Tick = t
	}
	if req.Balances == nil {
		req.Balances = map[string]int64{}
	}
	n, err := s.st.ComputeAndRecordDailyHappiness(r.Context(), req.Tick, req.Balances)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tick": req.Tick, "citizens_scored": n})
}
