package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/self-governing-society/society/internal/debate"
	"github.com/self-governing-society/society/internal/market"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

const maxRequestBodyBytes = 256 << 10 // 256 KiB hard JSON body cap

// Server exposes the society's read-only Observer/Public API and token-authenticated
// genesisd endpoints (all citizen writes & private/viewer-scoped reads pass through genesisd
// so citizen identity, ledger settlement, and blind-opening isolation cannot be spoofed).
type Server struct {
	st           *store.Store
	deb          *debate.Engine
	mkt          *market.Service
	genesisToken string
	mux          *http.ServeMux

	beforeTickHooks    []func(context.Context) error
	afterTickHooks     []func(context.Context, int64) error
	beforeProposeHooks []func(context.Context, []byte) error
	afterProposeHooks  []func(context.Context, []byte, string, int64) error
}

// NewServer constructs the society HTTP handler.
func NewServer(st *store.Store, genesisToken string) *Server {
	s := &Server{
		st:           st,
		deb:          debate.NewEngine(st),
		mkt:          market.NewService(st),
		genesisToken: genesisToken,
		mux:          http.NewServeMux(),
	}
	s.routes()
	return s
}

// ServeHTTP satisfies http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// MountLawRoute registers a public HTTP route contributed by a citizen-enacted law.
func (s *Server) MountLawRoute(pattern string, h http.HandlerFunc) {
	s.mux.HandleFunc(pattern, h)
}

// MountLawGenesisRoute registers a genesis-authenticated HTTP route contributed by a citizen-enacted law.
func (s *Server) MountLawGenesisRoute(pattern string, h http.HandlerFunc) {
	s.mux.HandleFunc(pattern, s.requireGenesis(h))
}

// RegisterBeforeTickHook adds a callback run immediately before canonical tick & bill resolution.
func (s *Server) RegisterBeforeTickHook(fn func(context.Context) error) {
	if fn != nil {
		s.beforeTickHooks = append(s.beforeTickHooks, fn)
	}
}

// RegisterAfterTickHook adds a callback run immediately after canonical tick & bill resolution.
func (s *Server) RegisterAfterTickHook(fn func(context.Context, int64) error) {
	if fn != nil {
		s.afterTickHooks = append(s.afterTickHooks, fn)
	}
}

// RegisterBeforeProposeBillHook adds a validator run on raw JSON before a bill is created.
func (s *Server) RegisterBeforeProposeBillHook(fn func(context.Context, []byte) error) {
	if fn != nil {
		s.beforeProposeHooks = append(s.beforeProposeHooks, fn)
	}
}

// RegisterAfterProposeBillHook adds a callback run after a bill is created (receiving raw JSON, bill ID, and opened tick).
func (s *Server) RegisterAfterProposeBillHook(fn func(context.Context, []byte, string, int64) error) {
	if fn != nil {
		s.afterProposeHooks = append(s.afterProposeHooks, fn)
	}
}

func (s *Server) routes() {
	// Public read-only Health, Live Observer Dashboard & Town Square views
	// (strictly strips Genome, SoulMD, paid content, and unrevealed blind-opening stances)
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /", s.handleDashboard)
	s.mux.HandleFunc("GET /api/v1/observer/snapshot", s.handleObserverSnapshot)
	s.mux.HandleFunc("GET /api/v1/digest", s.handleTownDigest)
	s.mux.HandleFunc("GET /api/v1/citizens", s.handleListCitizensPublic)
	s.mux.HandleFunc("GET /api/v1/citizens/{id}", s.handleGetCitizenPublic)
	s.mux.HandleFunc("GET /api/v1/rag/search", s.handleSearchRAG)
	s.mux.HandleFunc("GET /api/v1/bills", s.handleListBills)
	s.mux.HandleFunc("GET /api/v1/bills/{id}", s.handleGetBill)
	s.mux.HandleFunc("GET /api/v1/market/listings", s.handleListCatalog)
	s.mux.HandleFunc("GET /api/v1/market/listings/{id}", s.handleGetListingMeta)
	s.mux.HandleFunc("GET /api/v1/ads", s.handleListAds)
	s.mux.HandleFunc("GET /api/v1/houses", s.handleListHouses)
	s.mux.HandleFunc("GET /api/v1/corporations", s.handleListCorporations)
	s.mux.HandleFunc("GET /api/v1/predictions", s.handleListPredictions)

	// Authenticated citizen mutations (dispatched by genesisd after identity + ledger settlement)
	s.mux.HandleFunc("POST /api/v1/bills", s.requireGenesis(s.handleProposeBill))
	s.mux.HandleFunc("POST /api/v1/bills/{id}/arguments", s.requireGenesis(s.handlePostArgument))
	s.mux.HandleFunc("POST /api/v1/arguments/{id}/endorse", s.requireGenesis(s.handleEndorseArgument))
	s.mux.HandleFunc("POST /api/v1/bills/{id}/opinions", s.requireGenesis(s.handleSetOpinion))
	s.mux.HandleFunc("POST /api/v1/bills/{id}/extend", s.requireGenesis(s.handleRequestExtension))
	s.mux.HandleFunc("POST /api/v1/bills/{id}/crowdfund", s.requireGenesis(s.handleCrowdfundBill))
	s.mux.HandleFunc("POST /api/v1/bills/{id}/withdraw", s.requireGenesis(s.handleWithdrawBill))
	s.mux.HandleFunc("POST /api/v1/market/listings", s.requireGenesis(s.handleCreateListing))
	s.mux.HandleFunc("POST /api/v1/market/listings/{id}/buy", s.requireGenesis(s.handleBuyListing))
	s.mux.HandleFunc("POST /api/v1/market/listings/{id}/review", s.requireGenesis(s.handleReviewScroll))
	s.mux.HandleFunc("POST /api/v1/ads", s.requireGenesis(s.handleCreateAd))
	s.mux.HandleFunc("POST /api/v1/corporations", s.requireGenesis(s.handleCreateCorporation))
	s.mux.HandleFunc("POST /api/v1/predictions", s.requireGenesis(s.handleCreatePrediction))
	s.mux.HandleFunc("POST /api/v1/predictions/{id}/bets", s.requireGenesis(s.handlePlacePredictionBet))
	s.mux.HandleFunc("POST /api/v1/predictions/{id}/resolve", s.requireGenesis(s.handleResolvePrediction))

	// Internal genesisd / God Admin API (requires X-Genesis-Token)
	s.mux.HandleFunc("POST /internal/v1/ticks/advance", s.requireGenesis(s.handleAdvanceTick))
	s.mux.HandleFunc("POST /internal/v1/houses", s.requireGenesis(s.handleUpsertHouse))
	s.mux.HandleFunc("POST /internal/v1/citizens", s.requireGenesis(s.handleCreateCitizen))
	s.mux.HandleFunc("GET /internal/v1/citizens", s.requireGenesis(s.handleListCitizensPrivate))
	s.mux.HandleFunc("GET /internal/v1/citizens/priority", s.requireGenesis(s.handleListPriorityCitizens))
	s.mux.HandleFunc("GET /internal/v1/citizens/{id}", s.requireGenesis(s.handleGetCitizenPrivate))
	s.mux.HandleFunc("POST /internal/v1/citizens/{id}/profile", s.requireGenesis(s.handleUpdateCitizenProfile))
	s.mux.HandleFunc("POST /internal/v1/citizens/{id}/touch", s.requireGenesis(s.handleTouchCitizenAction))
	s.mux.HandleFunc("GET /internal/v1/citizens/{id}/circle", s.requireGenesis(s.handleGetCitizenCircle))
	s.mux.HandleFunc("POST /internal/v1/citizens/{id}/worldview", s.requireGenesis(s.handleUpdateWorldview))
	s.mux.HandleFunc("POST /internal/v1/citizens/{id}/working-memory", s.requireGenesis(s.handleUpdateWorkingMemory))
	s.mux.HandleFunc("GET /internal/v1/citizens/{id}/inbox", s.requireGenesis(s.handleListInbox))
	s.mux.HandleFunc("GET /internal/v1/citizens/{id}/providence", s.requireGenesis(s.handleListProvidence))
	s.mux.HandleFunc("GET /internal/v1/citizens/{id}/opinions", s.requireGenesis(s.handleListCitizenOpinions))
	s.mux.HandleFunc("POST /internal/v1/citizens/{id}/inbox/read", s.requireGenesis(s.handleMarkInboxRead))
	s.mux.HandleFunc("POST /internal/v1/citizens/{id}/inbox", s.requireGenesis(s.handlePushInbox))
	s.mux.HandleFunc("POST /internal/v1/retainers", s.requireGenesis(s.handleCreateRetainer))
	s.mux.HandleFunc("GET /internal/v1/retainers/due", s.requireGenesis(s.handleListDueRetainers))
	s.mux.HandleFunc("POST /internal/v1/retainers/{id}/paid", s.requireGenesis(s.handleMarkRetainerPaid))
	s.mux.HandleFunc("POST /internal/v1/god/decree", s.requireGenesis(s.handleDivineDecree))
	s.mux.HandleFunc("POST /internal/v1/god/inspire", s.requireGenesis(s.handleDivineInspiration))
	s.mux.HandleFunc("POST /internal/v1/bills/{id}/enacted", s.requireGenesis(s.handleMarkEnacted))
	s.mux.HandleFunc("POST /internal/v1/fantasy/expand", s.requireGenesis(s.handleFantasyExpand))
	s.registerFlourishingRoutes()
	s.registerLivingRoutes()
	s.registerCoreEconomyRoutes()
	s.registerWorldSystemsRoutes()
	s.registerParlorRoutes()
	s.registerThinkingRoomRoutes()
	s.registerStardewLifeRoutes()
	s.registerLootExpansionRoutes()
	s.registerSocialExpansionRoutes()
	s.registerHeritageExpansionRoutes()
	s.registerFestivalExpansionRoutes()
	s.registerGrandExpansionRoutes()
	s.registerCivicIntrigueRoutes()
}

func (s *Server) isGenesisAuth(r *http.Request) bool {
	if s.genesisToken == "" {
		return false
	}
	got := r.Header.Get("X-Genesis-Token")
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.genesisToken)) == 1
}

func (s *Server) requireGenesis(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.genesisToken == "" {
			writeErr(w, http.StatusForbidden, "genesis API disabled (no token configured)")
			return
		}
		if !s.isGenesisAuth(r) {
			writeErr(w, http.StatusUnauthorized, "unauthorized genesis token")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "database unhealthy")
		return
	}
	active, err := s.st.CountActiveCitizens(r.Context())
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "database unhealthy")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"society":         s.st.SocietyName(r.Context()),
		"current_tick":    tick,
		"active_citizens": active,
	})
}

func clipDigest(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "..."
}

func diegeticBillType(bt models.BillType) string {
	if bt == models.BillTypeCodeChange {
		return "world_charter"
	}
	return string(bt)
}

func (s *Server) handleTownDigest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tick, err := s.st.CurrentTick(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	bills, err := s.deb.ListBills(ctx, "", 12)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	transitions, err := s.deb.ListRecentTransitions(ctx, 6)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ads, err := s.mkt.ListActiveAds(ctx, tick, 4)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	catalog, err := s.mkt.ListCatalog(ctx, 10)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	census, err := s.st.GetCensusSummary(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Compact bill headlines (omit full spec_md so 250-citizen prompts stay ~2KB instead of 40KB!).
	type billHeadline struct {
		ID               string `json:"id"`
		ProposerID       string `json:"proposer_id"`
		Title            string `json:"title"`
		Summary          string `json:"summary"`
		Type             string `json:"type"`
		Status           string `json:"status"`
		EstimatedCredits int64  `json:"estimated_credits"`
		FundingSource    string `json:"funding_source"`
		DebateEndTick    int64  `json:"debate_end_tick"`
		AssignedSkeptic  string `json:"assigned_skeptic_id,omitempty"`
		ConBriefFiled    bool   `json:"con_brief_filed"`
		YesVotes         int    `json:"yes_votes"`
		NoVotes          int    `json:"no_votes"`
		DeferVotes       int    `json:"defer_votes"`
	}
	type argSummary struct {
		ID           string `json:"node_id"`
		Kind         string `json:"kind"`
		AuthorID     string `json:"author_id"`
		Title        string `json:"title"`
		Excerpt      string `json:"excerpt"`
		Endorsements int    `json:"endorsements"`
	}

	compactBills := make([]billHeadline, 0, len(bills))
	openBillArgs := map[string][]argSummary{}
	for _, b := range bills {
		compactBills = append(compactBills, billHeadline{
			ID:              b.ID,
			ProposerID:      b.ProposerID,
			Title:           b.Title,
			Summary:         clipDigest(b.Summary, 200),
			Type:            diegeticBillType(b.BillType),
			Status:          string(b.Status),
			EstimatedCredits: b.EstimatedCredits,
			FundingSource:   string(b.FundingSource),
			DebateEndTick:   b.DebateEndTick,
			AssignedSkeptic: b.AssignedSkepticID,
			ConBriefFiled:   b.ConBriefSubmitted,
			YesVotes:        b.YesVotes,
			NoVotes:         b.NoVotes,
			DeferVotes:      b.DeferVotes,
		})
		if b.Status == models.BillStatusDebating || b.Status == models.BillStatusVoting || b.Status == models.BillStatusBlindOpening {
			if det, derr := s.deb.GetBillDetail(ctx, b.ID, "", false); derr == nil {
				limit := len(det.Arguments)
				if limit > 4 {
					limit = 4
				}
				summaries := make([]argSummary, 0, limit)
				for _, a := range det.Arguments[:limit] {
					summaries = append(summaries, argSummary{
						ID:           a.ID,
						Kind:         string(a.Kind),
						AuthorID:     a.AuthorID,
						Title:        clipDigest(a.Title, 100),
						Excerpt:      clipDigest(a.Body, 220),
						Endorsements: a.Endorsements,
					})
				}
				openBillArgs[b.ID] = summaries
			}
		}
	}

	type transHeadline struct {
		Tick      int64  `json:"tick"`
		BillID    string `json:"bill_id"`
		CitizenID string `json:"citizen_id"`
		From      string `json:"from"`
		To        string `json:"to"`
		Rationale string `json:"rationale"`
	}
	compactTrans := make([]transHeadline, 0, len(transitions))
	for _, tr := range transitions {
		compactTrans = append(compactTrans, transHeadline{
			Tick:      tr.Tick,
			BillID:    tr.BillID,
			CitizenID: tr.CitizenID,
			From:      string(tr.FromStance),
			To:        string(tr.ToStance),
			Rationale: clipDigest(tr.Rationale, 160),
		})
	}

	type listingHeadline struct {
		ID          string `json:"id"`
		SellerID    string `json:"seller_id"`
		Kind        string `json:"kind"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Price       int64  `json:"price_credits"`
		Sales       int    `json:"sales"`
	}
	compactCatalog := make([]listingHeadline, 0, len(catalog))
	for _, it := range catalog {
		compactCatalog = append(compactCatalog, listingHeadline{
			ID:          it.ID,
			SellerID:    it.SellerID,
			Kind:        string(it.Kind),
			Title:       clipDigest(it.Title, 100),
			Description: clipDigest(it.Description, 140),
			Price:       it.PriceCredits,
			Sales:       it.SalesCount,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"society":             s.st.SocietyName(r.Context()),
		"current_tick":        tick,
		"active_citizens":     census.TotalActive,
		"census":              census,
		"bills":               compactBills,
		"open_bill_arguments": openBillArgs,
		"recent_transitions":  compactTrans,
		"active_ads":          ads,
		"market_catalog":      compactCatalog,
	})
}

func (s *Server) handleObserverSnapshot(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tick, err := s.st.CurrentTick(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	citizens, err := s.st.ListCitizensPublic(ctx, false)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	bills, err := s.deb.ListBills(ctx, "", 30)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	transitions, err := s.deb.ListRecentTransitions(ctx, 25)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ads, err := s.mkt.ListActiveAds(ctx, tick, 10)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	catalog, err := s.mkt.ListCatalog(ctx, 25)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"society":            s.st.SocietyName(r.Context()),
		"current_tick":       tick,
		"citizens":           citizens,
		"bills":              bills,
		"recent_transitions": transitions,
		"active_ads":         ads,
		"market_catalog":     catalog,
	})
}

func (s *Server) handleListCitizensPublic(w http.ResponseWriter, r *http.Request) {
	onlyActive := r.URL.Query().Get("active") != "false"
	citizens, err := s.st.ListCitizensPublic(r.Context(), onlyActive)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"citizens": citizens})
}

func (s *Server) handleGetCitizenPublic(w http.ResponseWriter, r *http.Request) {
	c, err := s.st.GetCitizenPublic(r.Context(), r.PathValue("id"))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// handleSearchRAG enforces strict scoping: unauthenticated callers only search PUBLIC documents.
// Private/purchased Knowledge Scroll retrieval requires X-Genesis-Token.
func (s *Server) handleSearchRAG(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	citizenID := ""
	if s.isGenesisAuth(r) {
		citizenID = r.URL.Query().Get("citizen_id")
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	results, err := s.st.SearchRAG(r.Context(), citizenID, q, store.RAGSearchOptions{Limit: limit})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) handleListBills(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	bills, err := s.deb.ListBills(r.Context(), status, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bills": bills})
}

// handleGetBill masks unrevealed BLIND_OPENING stances for unauthenticated callers.
// Viewer-scoped blind-opening reads require X-Genesis-Token.
func (s *Server) handleGetBill(w http.ResponseWriter, r *http.Request) {
	viewerID := ""
	if s.isGenesisAuth(r) {
		viewerID = r.URL.Query().Get("viewer_id")
	}
	detail, err := s.deb.GetBillDetail(r.Context(), r.PathValue("id"), viewerID, false)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) proposeBillWithHooks(w http.ResponseWriter, r *http.Request, divine bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer r.Body.Close()
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	var in debate.ProposeBillInput
	if err := json.Unmarshal(rawBody, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	in.IsDivineDecree = divine
	if divine && in.BillType == "" {
		in.BillType = models.BillTypeDivineDecree
	}
	for _, fn := range s.beforeProposeHooks {
		if err := fn(r.Context(), rawBody); err != nil {
			mapStoreErr(w, err)
			return
		}
	}
	bill, err := s.deb.ProposeBill(r.Context(), in, -1)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	for _, fn := range s.afterProposeHooks {
		if err := fn(r.Context(), rawBody, bill.ID, bill.OpenedTick); err != nil {
			// Compensate: close bill so a failed post-filing hook cannot leave an escaped active bill.
			_, _ = s.st.RawWriterDB().ExecContext(r.Context(), `UPDATE bills SET status = 'closed' WHERE id = ?`, bill.ID)
			mapStoreErr(w, err)
			return
		}
	}
	// Automatically delegate Charlie Munger (votable proposals) or Edward de Bono (problem_seeking) Thinking Room roles!
	_, _ = s.st.SeedThinkingRoomRoles(r.Context(), bill.ID, string(bill.BillType), bill.Title, bill.ProposerID, bill.OpenedTick)
	if in.ChallengeID != "" {
		_ = s.st.LinkChallengeSolution(r.Context(), in.ChallengeID, bill.ID, bill.ProposerID, bill.OpenedTick)
	}
	writeJSON(w, http.StatusCreated, bill)
}

func (s *Server) handleProposeBill(w http.ResponseWriter, r *http.Request) {
	s.proposeBillWithHooks(w, r, false)
}

func (s *Server) handlePostArgument(w http.ResponseWriter, r *http.Request) {
	var in debate.PostArgumentInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.BillID = r.PathValue("id")
	arg, err := s.deb.PostArgument(r.Context(), in, -1)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, arg)
}

func (s *Server) handleEndorseArgument(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	added, err := s.deb.EndorseArgument(r.Context(), r.PathValue("id"), req.CitizenID, -1)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"endorsed": true, "newly_added": added})
}

func (s *Server) handleSetOpinion(w http.ResponseWriter, r *http.Request) {
	var in debate.SetOpinionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.BillID = r.PathValue("id")
	op, tr, err := s.deb.SetOpinion(r.Context(), in, -1)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"opinion": op, "transition": tr})
}

func (s *Server) handleRequestExtension(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	ext, newEnd, err := s.deb.RequestExtension(r.Context(), r.PathValue("id"), req.CitizenID, -1)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"extended": ext, "debate_end_tick": newEnd})
}

func (s *Server) handleCrowdfundBill(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount int64 `json:"amount"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.deb.RecordCrowdfund(r.Context(), r.PathValue("id"), req.Amount); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"crowdfunded": true})
}

func (s *Server) handleWithdrawBill(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	dep, err := s.deb.WithdrawBill(r.Context(), r.PathValue("id"), req.CitizenID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"withdrawn": true, "deposit_credits": dep})
}

func (s *Server) handleListCatalog(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.mkt.ListCatalog(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"listings": items})
}

func (s *Server) handleGetListingMeta(w http.ResponseWriter, r *http.Request) {
	item, err := s.mkt.GetListingMeta(r.Context(), r.PathValue("id"))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) handleCreateListing(w http.ResponseWriter, r *http.Request) {
	var in market.CreateListingInput
	if !decodeJSON(w, r, &in) {
		return
	}
	item, err := s.mkt.CreateListing(r.Context(), in, -1)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleBuyListing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BuyerID string `json:"buyer_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := s.mkt.RecordPurchase(r.Context(), r.PathValue("id"), req.BuyerID, -1)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListAds(w http.ResponseWriter, r *http.Request) {
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ads, err := s.mkt.ListActiveAds(r.Context(), tick, 10)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ads": ads})
}

func (s *Server) handleCreateAd(w http.ResponseWriter, r *http.Request) {
	var in market.CreateAdInput
	if !decodeJSON(w, r, &in) {
		return
	}
	ad, err := s.mkt.CreateAdBanner(r.Context(), in, -1)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ad)
}

// --- Internal genesisd / God Admin Handlers ---

func (s *Server) handleAdvanceTick(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	for _, fn := range s.beforeTickHooks {
		if err := fn(ctx); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	tick, resolutions, err := s.deb.AdvanceTickAndBills(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, fn := range s.afterTickHooks {
		if err := fn(ctx, tick); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"current_tick": tick,
		"resolutions":  resolutions,
	})
}

func (s *Server) handleCreateCitizen(w http.ResponseWriter, r *http.Request) {
	var c models.Citizen
	if !decodeJSON(w, r, &c) {
		return
	}
	created, err := s.st.CreateCitizen(r.Context(), c)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleListCitizensPrivate(w http.ResponseWriter, r *http.Request) {
	onlyActive := r.URL.Query().Get("active") != "false"
	citizens, err := s.st.ListCitizensPrivate(r.Context(), onlyActive)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"citizens": citizens})
}

func (s *Server) handleGetCitizenPrivate(w http.ResponseWriter, r *http.Request) {
	c, err := s.st.GetCitizenPrivate(r.Context(), r.PathValue("id"))
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleUpdateWorldview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WorldviewMD    string `json:"worldview_md"`
		PaidReflection bool   `json:"paid_reflection"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.st.UpdateWorldview(r.Context(), r.PathValue("id"), req.WorldviewMD, tick, req.PaidReflection); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (s *Server) handleUpdateWorkingMemory(w http.ResponseWriter, r *http.Request) {
	var wm models.WorkingMemory
	if !decodeJSON(w, r, &wm) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.st.UpdateWorkingMemory(r.Context(), r.PathValue("id"), wm, tick); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true})
}

func (s *Server) handleListInbox(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	msgs, err := s.st.ListUnreadInbox(r.Context(), r.PathValue("id"), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs})
}

func (s *Server) handleListProvidence(w http.ResponseWriter, r *http.Request) {
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	minTick := tick - 6
	if minTick < 0 {
		minTick = 0
	}
	msgs, err := s.st.ListRecentProvidence(r.Context(), r.PathValue("id"), minTick)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"providence": msgs})
}

func (s *Server) handleListCitizenOpinions(w http.ResponseWriter, r *http.Request) {
	ops, err := s.deb.ListCitizenOpenOpinions(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"opinions": ops})
}

func (s *Server) handleMarkInboxRead(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MessageIDs []string `json:"message_ids"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.st.MarkInboxRead(r.Context(), r.PathValue("id"), req.MessageIDs, tick); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"marked_read": len(req.MessageIDs)})
}

func (s *Server) handlePushInbox(w http.ResponseWriter, r *http.Request) {
	var msg models.InboxMessage
	if !decodeJSON(w, r, &msg) {
		return
	}
	msg.CitizenID = r.PathValue("id")
	if msg.Tick == 0 {
		var err error
		msg.Tick, err = s.st.CurrentTick(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	created, err := s.st.PushInbox(r.Context(), msg)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDivineDecree(w http.ResponseWriter, r *http.Request) {
	s.proposeBillWithHooks(w, r, true)
}

func (s *Server) handleDivineInspiration(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Subject   string `json:"subject"`
		Prompt    string `json:"prompt"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, err := s.st.CurrentTick(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	msg, err := s.st.PushInbox(r.Context(), models.InboxMessage{
		CitizenID: req.CitizenID,
		Tick:      tick,
		Kind:      models.InboxDivineInspiration,
		SenderID:  "DREAM_LOG",
		Subject:   "Vivid Dream: " + strings.TrimSpace(req.Subject),
		Body:      strings.TrimSpace(req.Prompt),
	})
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleMarkEnacted(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CommitHash string `json:"commit_hash"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.deb.MarkBillEnacted(r.Context(), r.PathValue("id"), req.CommitHash); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enacted": true})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func mapStoreErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, debate.ErrForbiddenAction),
		errors.Is(err, store.ErrForbidden):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, store.ErrDuplicateHandle),
		errors.Is(err, debate.ErrDuplicateArgument),
		errors.Is(err, store.ErrOwnershipConflict),
		errors.Is(err, market.ErrAlreadyPurchased):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, store.ErrInvalidInput),
		errors.Is(err, store.ErrWorldviewBudgetExceeded),
		errors.Is(err, debate.ErrInvalidBill),
		errors.Is(err, debate.ErrInvalidTransition),
		errors.Is(err, debate.ErrCooldownActive),
		errors.Is(err, debate.ErrBillClosed),
		errors.Is(err, debate.ErrInactiveCitizen),
		errors.Is(err, market.ErrSelfPurchase),
		errors.Is(err, market.ErrListingInactive),
		errors.Is(err, market.ErrInactiveCitizen),
		strings.Contains(err.Error(), "FOREIGN KEY constraint failed"):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}
