package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

func (s *Server) registerCivicIntrigueRoutes() {
	// Compact per-citizen brief (anti-context-rot!)
	s.mux.HandleFunc("GET /internal/v1/intrigue/brief/{id}", s.requireGenesis(s.handleGetCivicIntrigueBrief))
	s.mux.HandleFunc("POST /internal/v1/intrigue/advance", s.requireGenesis(s.handleAdvanceCivicIntrigue))

	// Private Backrooms
	s.mux.HandleFunc("POST /api/v1/backrooms/open", s.requireGenesis(s.handleOpenBackroom))
	s.mux.HandleFunc("POST /api/v1/backrooms/invite", s.requireGenesis(s.handleInviteBackroom))
	s.mux.HandleFunc("POST /api/v1/backrooms/leak", s.requireGenesis(s.handleLeakBackroom))

	// Penalty-Bond Compacts
	s.mux.HandleFunc("POST /api/v1/compacts", s.requireGenesis(s.handleCreateCompact))
	s.mux.HandleFunc("POST /api/v1/compacts/{id}/sign", s.requireGenesis(s.handleSignCompact))

	// Anonymous Pamphlets & Private Investigations
	s.mux.HandleFunc("POST /api/v1/pamphlets", s.requireGenesis(s.handlePublishPamphlet))
	s.mux.HandleFunc("POST /api/v1/investigate", s.requireGenesis(s.handleInvestigateCitizen))

	// Open Bounties (Bulk Items & Civic Tasks)
	s.mux.HandleFunc("POST /api/v1/bounties", s.requireGenesis(s.handlePostBounty))
	s.mux.HandleFunc("POST /api/v1/bounties/{id}/claim", s.requireGenesis(s.handleClaimBounty))

	// Direct Barter, Citizen Auctions, Parcel Upgrades, Multi-Step Crafting, Ship Imports & Weather Insurance
	s.mux.HandleFunc("POST /api/v1/barter", s.requireGenesis(s.handleOfferBarter))
	s.mux.HandleFunc("POST /api/v1/barter/{id}/accept", s.requireGenesis(s.handleAcceptBarter))
	s.mux.HandleFunc("POST /api/v1/auctions", s.requireGenesis(s.handleHostAuction))
	s.mux.HandleFunc("POST /api/v1/auctions/{id}/bid", s.requireGenesis(s.handleBidAuction))
	s.mux.HandleFunc("POST /api/v1/economy/land/{id}/upgrade", s.requireGenesis(s.handleUpgradeParcel))
	s.mux.HandleFunc("POST /api/v1/items/craft", s.requireGenesis(s.handleCraftSupplyItem))
	s.mux.HandleFunc("POST /api/v1/items/ship-import", s.requireGenesis(s.handleBuyShipImport))
	s.mux.HandleFunc("POST /api/v1/insurance/underwrite", s.requireGenesis(s.handleUnderwriteWeatherPolicy))
	s.mux.HandleFunc("POST /api/v1/insurance/{id}/buy", s.requireGenesis(s.handleBuyWeatherPolicy))
}

func (s *Server) handleGetCivicIntrigueBrief(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	tick, _ := s.st.CurrentTick(r.Context())
	brief, err := s.st.GetCivicIntrigueBrief(r.Context(), cid, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, brief)
}

func (s *Server) handleAdvanceCivicIntrigue(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IsRainy bool    `json:"is_rainy"`
		IsClear bool    `json:"is_clear"`
		WindMPH float64 `json:"wind_mph"`
	}
	_ = decodeJSON(w, r, &req)
	tick, _ := s.st.CurrentTick(r.Context())
	settlements, err := s.st.AdvanceCivicIntrigue(r.Context(), tick, req.IsRainy, req.IsClear, req.WindMPH)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settlements": settlements})
}

func (s *Server) handleOpenBackroom(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string   `json:"citizen_id"`
		Topic     string   `json:"topic"`
		Charter   string   `json:"charter"`
		InviteIDs []string `json:"invite_ids"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p, err := s.st.OpenBackroom(r.Context(), req.CitizenID, req.Topic, req.Charter, req.InviteIDs)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	for _, inv := range req.InviteIDs {
		inv = strings.TrimSpace(inv)
		if inv != "" && inv != req.CitizenID {
			_, _ = s.st.PushInbox(r.Context(), models.InboxMessage{
				CitizenID: inv,
				SenderID:  req.CitizenID,
				Kind:      "system",
				Subject:   fmt.Sprintf("Private Backroom Invitation: %s", p.Name),
				Body:      fmt.Sprintf("%s invited you to private backroom %s (%s). Post there via chat_post with channel=%q.", req.CitizenID, p.Name, p.Topic, p.ID),
				Tick:      tick,
			})
		}
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleInviteBackroom(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Channel   string `json:"channel"`
		TargetID  string `json:"target_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p, err := s.st.InviteToBackroom(r.Context(), req.Channel, req.CitizenID, req.TargetID)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	_, _ = s.st.PushInbox(r.Context(), models.InboxMessage{
		CitizenID: req.TargetID,
		SenderID:  req.CitizenID,
		Kind:      "system",
		Subject:   fmt.Sprintf("Private Backroom Invitation: %s", p.Name),
		Body:      fmt.Sprintf("%s invited you to private backroom %s (%s). Post via chat_post channel=%q.", req.CitizenID, p.Name, p.Topic, p.ID),
		Tick:      tick,
	})
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleLeakBackroom(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Channel   string `json:"channel"`
		Note      string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	msg, err := s.st.LeakBackroom(r.Context(), req.Channel, req.CitizenID, req.Note)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, msg)
}

func (s *Server) handleCreateCompact(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID    string `json:"citizen_id"`
		Title        string `json:"title"`
		Terms        string `json:"terms"`
		RuleKind     string `json:"rule_kind"`
		RuleTarget   string `json:"rule_target"`
		RuleValue    int64  `json:"rule_value"`
		BondCredits  int64  `json:"bond_credits"`
		DurationDays int64  `json:"duration_days"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	c, err := s.st.CreateCompact(r.Context(), req.CitizenID, req.Title, req.Terms, req.RuleKind, req.RuleTarget, req.RuleValue, req.BondCredits, req.DurationDays, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleSignCompact(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	c, err := s.st.SignCompact(r.Context(), cid, req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handlePublishPamphlet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		TargetID  string `json:"target_id"`
		Headline  string `json:"headline"`
		Body      string `json:"body"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	p, delivered, err := s.st.PublishPamphlet(r.Context(), req.CitizenID, req.TargetID, req.Headline, req.Body, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, map[string]any{"pamphlet": p, "delivered_count": delivered})
}

func (s *Server) handleInvestigateCitizen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		TargetID  string `json:"target_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rep, err := s.st.InvestigateCitizen(r.Context(), req.CitizenID, req.TargetID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handlePostBounty(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID     string `json:"citizen_id"`
		Kind          string `json:"kind"`
		ItemCode      string `json:"item_code"`
		QtyNeeded     int    `json:"qty_needed"`
		Title         string `json:"title"`
		Description   string `json:"description"`
		RewardCredits int64  `json:"reward_credits"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	b, err := s.st.PostBounty(r.Context(), req.CitizenID, req.Kind, req.ItemCode, req.QtyNeeded, req.Title, req.Description, req.RewardCredits, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) handleClaimBounty(w http.ResponseWriter, r *http.Request) {
	bid := r.PathValue("id")
	var req struct {
		CitizenID string `json:"citizen_id"`
		ProofNote string `json:"proof_note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	b, err := s.st.ClaimBounty(r.Context(), bid, req.CitizenID, req.ProofNote, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) handleOfferBarter(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		OfferItem string `json:"offer_item"`
		OfferQty  int    `json:"offer_qty"`
		WantItem  string `json:"want_item"`
		WantQty   int    `json:"want_qty"`
		Note      string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	b, err := s.st.OfferBarter(r.Context(), req.CitizenID, req.OfferItem, req.OfferQty, req.WantItem, req.WantQty, req.Note, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) handleAcceptBarter(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	b, err := s.st.AcceptBarter(r.Context(), id, req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) handleHostAuction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		AssetKind string `json:"asset_kind"`
		AssetCode string `json:"asset_code"`
		Qty       int    `json:"qty"`
		MinBid    int64  `json:"min_bid"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	a, err := s.st.HostAuction(r.Context(), req.CitizenID, req.AssetKind, req.AssetCode, req.Qty, req.MinBid, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleBidAuction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		CitizenID string `json:"citizen_id"`
		Amount    int64  `json:"amount"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	a, prevBidder, prevBid, err := s.st.BidAuction(r.Context(), id, req.CitizenID, req.Amount, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, map[string]any{
		"auction":     a,
		"prev_bidder": prevBidder,
		"prev_bid":    prevBid,
	})
}

func (s *Server) handleUpgradeParcel(w http.ResponseWriter, r *http.Request) {
	pid := r.PathValue("id")
	var req struct {
		CitizenID   string `json:"citizen_id"`
		UpgradeCode string `json:"upgrade_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	cost, msg, err := s.st.UpgradeParcel(r.Context(), req.CitizenID, pid, req.UpgradeCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, map[string]any{"cost": cost, "summary": msg})
}

func (s *Server) handleCraftSupplyItem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ItemCode  string `json:"item_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, note, err := s.st.CraftSupplyItem(r.Context(), req.CitizenID, req.ItemCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, map[string]any{"drop": drop, "summary": note})
}

func (s *Server) handleBuyShipImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ItemCode  string `json:"item_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	code := strings.ToLower(strings.TrimSpace(req.ItemCode))
	imports := store.RotatingShipImportsForTick(tick)
	var found *store.CatalogItemDef
	for i := range imports {
		if imports[i].Code == code {
			found = &imports[i]
			break
		}
	}
	if found == nil {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("%q is not in this week's 4 rotating Merchant Ship foreign imports", code))
		return
	}
	if err := s.st.AddPackItem(r.Context(), req.CitizenID, found.Code, found.Name, found.Kind, 1, found.MoodDelta, found.BaseValue, tick); err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, found)
}

func (s *Server) handleUnderwriteWeatherPolicy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID      string `json:"citizen_id"`
		TriggerWeather string `json:"trigger_weather"`
		TargetTick     int64  `json:"target_tick"`
		PremiumCredits int64  `json:"premium_credits"`
		PayoutCredits  int64  `json:"payout_credits"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	wp, err := s.st.UnderwriteWeatherPolicy(r.Context(), req.CitizenID, req.TriggerWeather, req.TargetTick, req.PremiumCredits, req.PayoutCredits, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, wp)
}

func (s *Server) handleBuyWeatherPolicy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		CitizenID string `json:"citizen_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	wp, err := s.st.BuyWeatherPolicy(r.Context(), id, req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	_ = s.st.TouchCitizenActionTick(r.Context(), req.CitizenID, tick, true)
	writeJSON(w, http.StatusOK, wp)
}
