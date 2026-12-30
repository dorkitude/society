package api

import (
	"net/http"
	"strings"
)

func (s *Server) registerStardewLifeRoutes() {
	// Public read routes
	s.mux.HandleFunc("GET /api/v1/life/bundles", s.handleListCivicBundles)
	s.mux.HandleFunc("GET /api/v1/life/professions", s.handleListProfessionActions)

	// Genesis-authenticated life-sim, romance, aging, Cradle-Wizard, Gene Elixir, Thrift Store & Profession routes
	s.mux.HandleFunc("POST /internal/v1/life/advance-aging", s.requireGenesis(s.handleAdvanceAging))
	s.mux.HandleFunc("POST /api/v1/life/romance/court", s.requireGenesis(s.handleCourtCitizen))
	s.mux.HandleFunc("POST /api/v1/life/romance/date", s.requireGenesis(s.handleRomanticDate))
	s.mux.HandleFunc("POST /api/v1/life/romance/propose", s.requireGenesis(s.handleProposePartnership))
	s.mux.HandleFunc("POST /api/v1/life/wizard/weave-child", s.requireGenesis(s.handleWeaveChild))
	s.mux.HandleFunc("POST /api/v1/life/gene-elixir", s.requireGenesis(s.handleApplyGeneElixir))

	// Mall Thrift Store NPC (always open, shares Mall travel waiver!)
	s.mux.HandleFunc("POST /api/v1/world/thrift/sell", s.requireGenesis(s.handleSellThrift))
	s.mux.HandleFunc("POST /api/v1/world/thrift/rummage", s.requireGenesis(s.handleRummageThrift))

	// 22 Stardew-Valley Cozy AP Mechanics
	s.mux.HandleFunc("POST /api/v1/life/cook", s.requireGenesis(s.handleCookMeal))
	s.mux.HandleFunc("POST /api/v1/life/brew", s.requireGenesis(s.handleBrewArtisan))
	s.mux.HandleFunc("POST /api/v1/life/garden", s.requireGenesis(s.handleTendGarden))
	s.mux.HandleFunc("POST /api/v1/life/apiary", s.requireGenesis(s.handleTendApiary))
	s.mux.HandleFunc("POST /api/v1/life/animals", s.requireGenesis(s.handleTendAnimals))
	s.mux.HandleFunc("POST /api/v1/life/pet", s.requireGenesis(s.handleBondPet))
	s.mux.HandleFunc("POST /api/v1/life/gift", s.requireGenesis(s.handleGiveGift))
	s.mux.HandleFunc("POST /api/v1/life/prospect", s.requireGenesis(s.handleProspectGeodes))
	s.mux.HandleFunc("POST /api/v1/life/crack-geode", s.requireGenesis(s.handleCrackGeode))
	s.mux.HandleFunc("POST /api/v1/life/bundles/donate", s.requireGenesis(s.handleDonateBundle))
	s.mux.HandleFunc("POST /api/v1/life/restore-relic", s.requireGenesis(s.handleRestoreRelic))
	s.mux.HandleFunc("POST /api/v1/life/craft-keepsake", s.requireGenesis(s.handleCraftKeepsake))
	s.mux.HandleFunc("POST /api/v1/life/upcycle-decor", s.requireGenesis(s.handleUpcycleDecor))
	s.mux.HandleFunc("POST /api/v1/life/beachcomb", s.requireGenesis(s.handleBeachcomb))
	s.mux.HandleFunc("POST /api/v1/life/fungi", s.requireGenesis(s.handleCultivateFungi))
	s.mux.HandleFunc("POST /api/v1/life/orchard", s.requireGenesis(s.handleTapOrchard))
	s.mux.HandleFunc("POST /api/v1/life/bathhouse", s.requireGenesis(s.handleSoakBathhouse))
	s.mux.HandleFunc("POST /api/v1/life/arts", s.requireGenesis(s.handlePerformArts))
	s.mux.HandleFunc("POST /api/v1/life/salon", s.requireGenesis(s.handleHostSalon))
	s.mux.HandleFunc("POST /api/v1/life/mentor", s.requireGenesis(s.handleMentorApprentice))
	s.mux.HandleFunc("POST /api/v1/life/festival", s.requireGenesis(s.handleEnterFestival))
	s.mux.HandleFunc("POST /api/v1/life/capsule", s.requireGenesis(s.handleBuryCapsule))

	// 18 Profession-Exclusive Actions (Basic 0 AP once/turn + Exclusive Specialty)
	s.mux.HandleFunc("POST /api/v1/life/profession/basic", s.requireGenesis(s.handleProfessionBasic))
	s.mux.HandleFunc("POST /api/v1/life/profession/specialty", s.requireGenesis(s.handleProfessionSpecialty))
}

func (s *Server) handleListCivicBundles(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"tick":          tick,
		"fair_open":     tick > 0 && tick%7 == 0,
		"bundles":       s.st.ListCivicBundles(r.Context()),
	})
}

func (s *Server) handleListProfessionActions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"professions": s.st.GetCitizenStardewSummary(r.Context(), r.URL.Query().Get("citizen_id"), 0)})
}

func (s *Server) handleAdvanceAging(w http.ResponseWriter, r *http.Request) {
	tick, _ := s.st.CurrentTick(r.Context())
	aged, retired, err := s.st.AdvanceCitizenAging(r.Context(), tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tick": tick, "aged": aged, "retired": retired})
}

func (s *Server) handleCourtCitizen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ActorID  string `json:"actor_id"`
		TargetID string `json:"target_id"`
		Note     string `json:"note"`
		GiftCode string `json:"gift_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.CourtCitizen(r.Context(), req.ActorID, req.TargetID, req.Note, req.GiftCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleRomanticDate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ActorID  string `json:"actor_id"`
		TargetID string `json:"target_id"`
		Title    string `json:"title"`
		Notes    string `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.RomanticDate(r.Context(), req.ActorID, req.TargetID, req.Title, req.Notes, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleProposePartnership(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ActorID  string `json:"actor_id"`
		TargetID string `json:"target_id"`
		Vows     string `json:"vows"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.ProposePartnership(r.Context(), req.ActorID, req.TargetID, req.Vows, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleWeaveChild(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ParentAID string `json:"parent_a_id"`
		ParentBID string `json:"parent_b_id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	child, boostTier, err := s.st.WeaveChildWithWizard(r.Context(), req.ParentAID, req.ParentBID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"child_id":        child.ID,
		"child_handle":    child.Handle,
		"child_name":      child.DisplayName,
		"child_race":      child.Race,
		"child_profession": child.Profession,
		"gene_boost_tier": boostTier,
	})
}

func (s *Server) handleApplyGeneElixir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Tier      int    `json:"tier"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Tier < 1 {
		req.Tier = 1
	}
	tick, _ := s.st.CurrentTick(r.Context())
	summary, err := s.st.ApplyGeneMaxElixir(r.Context(), req.CitizenID, req.Tier, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": summary, "tier": req.Tier})
}

func (s *Server) handleSellThrift(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ItemCode  string `json:"item_code"`
		Qty       int    `json:"qty"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	name, gross, tax, net, bonus, err := s.st.SellToThrift(r.Context(), req.CitizenID, req.ItemCode, req.Qty, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"item_code":      strings.ToLower(strings.TrimSpace(req.ItemCode)),
		"item_name":      name,
		"qty":            max(1, req.Qty),
		"gross":          gross,
		"tax":            tax,
		"net_payout":     net,
		"handcart_bonus": bonus,
	})
}

func (s *Server) handleRummageThrift(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, note, err := s.st.RummageThrift(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drop": drop, "note": note})
}

func (s *Server) handleCookMeal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ItemCode  string `json:"item_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.CookMeal(r.Context(), req.CitizenID, req.ItemCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleBrewArtisan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ItemCode  string `json:"item_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	msg, drop, err := s.st.BrewArtisan(r.Context(), req.CitizenID, req.ItemCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg, "drop": drop})
}

func (s *Server) handleTendGarden(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		IsRainy   bool   `json:"is_rainy"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.TendGarden(r.Context(), req.CitizenID, tick, req.IsRainy)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleTendApiary(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drops, err := s.st.TendApiary(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drops": drops})
}

func (s *Server) handleTendAnimals(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.TendAnimals(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleBondPet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Species   string `json:"species"`
		PetName   string `json:"pet_name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	pet, found, adopted, err := s.st.BondPet(r.Context(), req.CitizenID, req.Species, req.PetName, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pet": pet, "found": found, "adopted_now": adopted})
}

func (s *Server) handleGiveGift(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SenderID    string `json:"sender_id"`
		RecipientID string `json:"recipient_id"`
		ItemCode    string `json:"item_code"`
		Note        string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	reaction, boost, err := s.st.GiveGift(r.Context(), req.SenderID, req.RecipientID, req.ItemCode, req.Note, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reaction": reaction, "bond_boost": boost})
}

func (s *Server) handleProspectGeodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		IsRainy   bool   `json:"is_rainy"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drops, err := s.st.ProspectGeodes(r.Context(), req.CitizenID, tick, req.IsRainy)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drops": drops})
}

func (s *Server) handleCrackGeode(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.CrackGeode(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleDonateBundle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID  string `json:"citizen_id"`
		BundleCode string `json:"bundle_code"`
		ItemCode   string `json:"item_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	bName, stipend, completed, err := s.st.DonateBundle(r.Context(), req.CitizenID, req.BundleCode, req.ItemCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bundle_name": bName, "stipend_credits": stipend, "just_completed": completed})
}

func (s *Server) handleRestoreRelic(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.RestoreRelic(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleCraftKeepsake(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.CraftKeepsake(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleUpcycleDecor(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.UpcycleDecor(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleBeachcomb(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		IsStormy  bool   `json:"is_stormy"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drops, err := s.st.Beachcomb(r.Context(), req.CitizenID, tick, req.IsStormy)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drops": drops})
}

func (s *Server) handleCultivateFungi(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID         string `json:"citizen_id"`
		IsRainyOrOvercast bool   `json:"is_rainy_or_overcast"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.CultivateFungi(r.Context(), req.CitizenID, tick, req.IsRainyOrOvercast)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleTapOrchard(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, err := s.st.TapOrchard(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, drop)
}

func (s *Server) handleSoakBathhouse(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	met, err := s.st.SoakBathhouse(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"neighbors_met": met})
}

func (s *Server) handlePerformArts(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Title     string `json:"title"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	drop, tips, err := s.st.PerformArts(r.Context(), req.CitizenID, req.Title, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drop": drop, "tips_credits": tips})
}

func (s *Server) handleHostSalon(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		Title     string `json:"title"`
		Topic     string `json:"topic"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	ev, err := s.st.HostSalon(r.Context(), req.CitizenID, req.Title, req.Topic, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ev)
}

func (s *Server) handleMentorApprentice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MentorID     string `json:"mentor_id"`
		ApprenticeID string `json:"apprentice_id"`
		Note         string `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	if err := s.st.MentorApprentice(r.Context(), req.MentorID, req.ApprenticeID, req.Note, tick); err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stipend_credits": 10})
}

func (s *Server) handleEnterFestival(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ItemCode  string `json:"item_code"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	rec, err := s.st.EnterFestival(r.Context(), req.CitizenID, req.ItemCode, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func (s *Server) handleBuryCapsule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID string `json:"citizen_id"`
		ItemCode  string `json:"item_code"`
		Letter    string `json:"letter"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	id, err := s.st.BuryCapsule(r.Context(), req.CitizenID, req.ItemCode, req.Letter, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) handleProfessionBasic(w http.ResponseWriter, r *http.Request) {
	var req struct{ CitizenID string `json:"citizen_id"` }
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	name, drops, err := s.st.DoProfessionBasic(r.Context(), req.CitizenID, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"action_name": name, "drops": drops})
}

func (s *Server) handleProfessionSpecialty(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CitizenID       string `json:"citizen_id"`
		RequestedAction string `json:"requested_action"`
		Notes           string `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	tick, _ := s.st.CurrentTick(r.Context())
	name, drops, stipend, err := s.st.DoProfessionSpecialty(r.Context(), req.CitizenID, req.RequestedAction, req.Notes, tick)
	if err != nil {
		mapStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"action_name": name, "drops": drops, "stipend_credits": stipend})
}
