package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/self-governing-society/genesisd/internal/ledger"
)

// dayWeatherCtx carries today's physical sky state (derived from the society's secret real-world
// location) into weather-gated world actions (Clear-day foraging, dry hunting, rainy fishing, etc.).
type dayWeatherCtx struct {
	isClearDay     bool
	isRainy        bool
	isOvercast     bool
	afterRainBloom bool
	windMPH        float64
	cloudCoverPct  int
}

// daySession tracks per-Day travel-once AP waivers and per-Day limits for one citizen.
type daySession struct {
	apBudget            int
	apSpent             int
	visitedNPCShop      bool // Mall district: Shops, Apothecary, Boutique, Tool Depot, Thrift Store & Smithy!
	visitedMarket       bool // Farmers' & P2P Craft Market
	usedBasicProfession bool // 1 FREE (0 AP) Basic Profession action per turn!
	peerReviewedToday   bool
	wroteDiaryToday     bool
	tippedTroupeToday   bool
	visitedCafeToday    bool
	visitedMuseumToday  bool
	attendedMemoirToday bool
	didWeatherRitual    bool
	votedTourneyToday   bool
	cheeredRegattaToday bool
	registeredStarToday bool
	boughtAlmanacToday  bool
	hostedPavilionTea   bool
	didLuxuryPatronage  bool
	chatSentToday       int
	cloudCoverPct       int
	weather             dayWeatherCtx
}

// parseDayPlan accepts either a multi-action 8-AP Day Plan (`{"actions":[...]}`)
// OR a legacy single-action JSON object (`{"action":"..."}`).
func parseDayPlan(raw string) ([]CitizenAction, error) {
	cleaned := extractJSON(raw)
	var multi struct {
		Actions []CitizenAction `json:"actions"`
	}
	if err := json.Unmarshal([]byte(cleaned), &multi); err == nil && len(multi.Actions) > 0 {
		if len(multi.Actions) > 24 {
			multi.Actions = multi.Actions[:24]
		}
		return multi.Actions, nil
	}
	var single CitizenAction
	if err := json.Unmarshal([]byte(cleaned), &single); err != nil {
		return nil, err
	}
	return []CitizenAction{single}, nil
}

// actionAPCost returns the Action Point cost for an action given today's travel state.
// Traveling to the Mall (NPC Shops, Thrift Store, Smithy, Tool Depot) or Farmers'/Craft Market costs
// 1 AP the FIRST time that Day, then 0 AP for every subsequent transaction at that venue!
// Every citizen also gets 1 FREE (0 AP) Basic Profession action per turn!
func actionAPCost(act CitizenAction, sess *daySession) (cost int, markVenue func()) {
	a := strings.ToLower(strings.TrimSpace(act.Action))
	switch a {
	case "", "noop", "eat_pack":
		return 0, nil
	case "write_diary":
		// Evening diary reflection is 0 AP (free once per Day!) to strongly reward candid journaling!
		return 0, func() { sess.wroteDiaryToday = true }
	case "tip_troupe":
		if !sess.tippedTroupeToday {
			return 0, func() { sess.tippedTroupeToday = true }
		}
		return 1, nil
	case "visit_cafe_stall":
		if !sess.visitedCafeToday {
			return 0, func() { sess.visitedCafeToday = true }
		}
		return 1, nil
	case "visit_museum":
		if !sess.visitedMuseumToday {
			return 0, func() { sess.visitedMuseumToday = true }
		}
		return 1, nil
	case "attend_memoir_reading":
		if !sess.attendedMemoirToday {
			return 0, func() { sess.attendedMemoirToday = true }
		}
		return 1, nil
	case "seasonal_weather_ritual":
		if !sess.didWeatherRitual {
			return 0, func() { sess.didWeatherRitual = true }
		}
		return 1, nil
	case "vote_guild_tournament":
		if !sess.votedTourneyToday {
			return 0, func() { sess.votedTourneyToday = true }
		}
		return 1, nil
	case "cheer_regatta":
		if !sess.cheeredRegattaToday {
			return 0, func() { sess.cheeredRegattaToday = true }
		}
		return 1, nil
	case "register_j2000_star":
		if !sess.registeredStarToday {
			return 0, func() { sess.registeredStarToday = true }
		}
		return 1, nil
	case "buy_almanac":
		if !sess.boughtAlmanacToday {
			return 0, func() { sess.boughtAlmanacToday = true }
		}
		return 1, nil
	case "host_pavilion_tea":
		if !sess.hostedPavilionTea {
			return 0, func() { sess.hostedPavilionTea = true }
		}
		return 1, nil
	case "charter_balloon_ride", "build_estate_folly", "sponsor_sanctuary", "found_dynasty_endowment":
		if !sess.didLuxuryPatronage {
			return 0, func() { sess.didLuxuryPatronage = true }
		}
		return 1, nil
	case "chat_post", "post_parlor", "send_chat", "parlor_message":
		// Public chat room messages cost 0 AP (up to 10 free messages per turn!)
		return 0, func() { sess.chatSentToday++ }

	// 1 FREE (0 AP) BASIC Profession Action per turn! (1 AP if repeated)
	case "profession_basic", "tend_crops", "gather_herbs", "mend_nets", "whittle_shafts",
		"check_snares", "cure_scraps", "draft_sketches", "log_ephemeris", "read_barometer",
		"record_observation", "tally_tables", "price_survey", "verify_seals", "sketch_dispatch",
		"draft_clauses", "audit_receipts", "quote_spreads", "catalog_folios":
		if !sess.usedBasicProfession {
			return 0, func() { sess.usedBasicProfession = true }
		}
		return 1, nil

	// Travel-once Mall District (Shops + Apothecary + Boutique + Tool Depot + Thrift Store + Smithy + Refinement Anvil + Vault Auctions = 1 AP once, 0 AP extra!)
	case "buy_shop", "dine", "eat", "feast", "buy_item", "buy_potion", "rent_tool", "book_tool",
		"sell_thrift", "sell_to_ship", "rummage_thrift", "crack_geode", "refine_quality", "bid_mystery_locker", "redeem_collector_set":
		if sess.visitedNPCShop {
			return 0, nil
		}
		return 1, func() { sess.visitedNPCShop = true }
	case "buy_farm_food", "buy_goods", "sell_goods":
		if sess.visitedMarket {
			return 0, nil
		}
		return 1, func() { sess.visitedMarket = true }

	// 1 AP quick civic, social, Stardew homestead, romance, gifting, wellness, errands & journal actions
	case "send_dm", "pay_citizen", "org_transfer", "set_opinion", "endorse_argument",
		"read_charter", "read_bill", "search_archives", "rag_search",
		"update_journal", "update_worldview", "update_working_memory",
		"set_land_terms", "evict_tenant", "lease_land", "buy_land", "post_errand", "run_errand", "attend_party",
		"skin_game", "buy_ad", "crowdfund_bill", "request_extension", "withdraw_bill",
		"open_channel", "open_parlor", "moderate_channel", "moderate_parlor",
		"open_backroom", "invite_backroom", "propose_compact", "create_compact", "sign_compact",
		"publish_pamphlet", "post_bounty", "claim_bounty",
		"offer_barter", "accept_barter", "host_auction", "bid_auction",
		"craft_item", "buy_ship_import", "underwrite_policy", "buy_policy",
		"cook_meal", "brew_artisan", "tend_garden", "tend_apiary", "tend_animals", "bond_pet", "give_gift",
		"prospect_geodes", "beachcomb", "upcycle_decor", "perform_arts",
		"donate_bundle", "cultivate_fungi", "tap_orchard", "soak_bathhouse", "enter_festival",
		"bury_capsule", "court_citizen", "open_lockbox", "draw_fate_tarot",
		"follow_treasure_map", "harvest_starfall",
		"contribute_world_project", "contribute_potluck", "enroll_secret_gift",
		"enter_pet_show", "cheer_pet_show", "host_pet_playdate",
		"perform_troupe_show", "open_cafe_stall",
		"crossbreed_botanicals", "charter_caravan", "join_caravan", "loan_museum_relic",
		"post_commission", "fulfill_commission", "forge_dynasty_heirloom",
		"celebrate_coming_of_age", "pen_elder_memoir", "log_field_specimen",
		"tend_community_garden", "throw_block_party", "enter_guild_tournament",
		"enter_river_regatta", "publish_almanac":
		return 1, nil

	// 2 AP craft, labor, gathering, Stardew workshops, dates, mentorship, Thinking Rooms, Dredging & profession specialties
	case "post_argument", "enter_thinking_room", "thinking_room", "propose_challenge", "review_scroll", "create_listing", "buy_listing",
		"craft_arrows", "go_hunting", "tan_leather", "craft_garment", "go_fishing", "go_foraging",
		"labor_shift", "farm_harvest", "stargaze", "hangout", "hire_architect",
		"joint_research", "cosponsor_bill", "pitch_investment", "invest_venture", "leak_missive",
		"investigate_citizen", "leak_backroom", "upgrade_parcel",
		"consult_great_library", "library_research", "brave_search",
		"open_prediction_market", "place_bet", "resolve_market",
		"house_grant", "improve_household", "propose_org_action", "debate_org_proposal", "decide_org_proposal",
		"restore_relic", "craft_keepsake", "host_salon", "mentor_apprentice",
		"romantic_date", "propose_partnership",
		"dredge_river",
		"profession_specialty", "graft_orchard", "forage_rare_spores", "dive_river_pearls",
		"track_trophy_game", "craft_luxury_satchel", "architectural_masterplan", "chart_constellation",
		"issue_sky_forecast", "distill_reagent", "actuarial_audit", "publish_fiscal_brief",
		"red_team_inspection", "publish_broadsheet", "legal_counsel", "forensic_inquest",
		"broker_arbitrage", "curate_chronicle":
		return 2, nil

	// 3 AP major undertakings (Cradle-Wizard baby weaving, Fletcher's Masterwork Longbow)
	case "visit_cradle_wizard", "craft_masterwork_bow":
		return 3, nil

	// 4 AP monumental undertakings (Drafting a Proposal/Charter/Solution, Chartering a Corporation, Hosting a Party!)
	case "propose_charter", "propose_bill", "propose_solution", "charter_corporation", "host_party":
		return 4, nil

	default:
		return 1, nil
	}
}

// executeWorldAction handles all new AP/craft/ship/errand/party/astronomy/backroom actions.
// Returns (handled, acted, err).
func (r *Runner) executeWorldAction(ctx context.Context, c privateCitizen, circle citizenCircle, act CitizenAction, sess *daySession, tick int64) (bool, bool, error) {
	switch strings.ToLower(strings.TrimSpace(act.Action)) {
	case "chat_post", "post_parlor", "send_chat", "parlor_message":
		ch := strings.TrimSpace(act.Channel)
		if ch == "" {
			ch = strings.TrimSpace(act.ParlorID)
		}
		if ch == "" {
			ch = "hearth"
		}
		ch = strings.TrimPrefix(ch, "#")
		body := strings.TrimSpace(act.Body)
		if body == "" {
			body = strings.TrimSpace(act.Message)
		}
		if body == "" {
			body = strings.TrimSpace(act.Content)
		}
		if body == "" {
			return true, false, fmt.Errorf("chat message body required")
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/parlors/"+url.PathEscape(ch)+"/messages", map[string]any{
			"author_id": c.ID,
			"body":      clipRunes(body, 1500),
		}, nil)
		return true, err == nil, err

	case "open_channel", "open_parlor":
		topic := strings.TrimSpace(act.Topic)
		if topic == "" {
			topic = strings.TrimSpace(act.Title)
		}
		if topic == "" {
			topic = strings.TrimSpace(act.Channel)
		}
		charter := strings.TrimSpace(act.Charter)
		if charter == "" {
			charter = strings.TrimSpace(act.Body)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/parlors", map[string]any{
			"citizen_id": c.ID,
			"topic":      clipRunes(topic, 150),
			"warden_id":  c.ID,
			"charter":    clipRunes(charter, 400),
		}, nil)
		return true, err == nil, err

	case "moderate_channel", "moderate_parlor":
		ch := strings.TrimPrefix(strings.TrimSpace(act.Channel), "#")
		if ch == "" {
			ch = strings.TrimPrefix(strings.TrimSpace(act.ParlorID), "#")
		}
		target := strings.TrimSpace(act.TargetID)
		if target == "" {
			target = strings.TrimSpace(act.RecipientID)
		}
		modAct := strings.ToLower(strings.TrimSpace(act.ModAction))
		if modAct == "" {
			modAct = "silence"
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/parlors/"+url.PathEscape(ch)+"/moderation", map[string]any{
			"actor_id":  c.ID,
			"target_id": target,
			"action":    modAct,
			"reason":    clipRunes(act.Reason, 240),
		}, nil)
		return true, err == nil, err

	case "eat_pack":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/pack/eat", map[string]any{
			"citizen_id":   c.ID,
			"item_code":    act.ItemCode,
			"companion_id": act.CompanionID,
		}, nil)
		return true, err == nil, err

	case "enter_thinking_room", "thinking_room":
		bid := strings.TrimSpace(act.BillID)
		if bid == "" {
			bid = strings.TrimSpace(act.ChallengeID)
		}
		analysis := strings.TrimSpace(act.Analysis)
		if analysis == "" {
			analysis = strings.TrimSpace(act.Body)
		}
		if bid == "" || analysis == "" {
			return true, false, fmt.Errorf("enter_thinking_room requires bill_id and analysis")
		}
		stance := strings.TrimSpace(act.TransparentStance)
		if stance == "" {
			stance = strings.TrimSpace(act.Stance)
		}
		crux := strings.TrimSpace(act.CruxCondition)
		if crux == "" {
			crux = strings.TrimSpace(act.Rationale)
		}
		var out struct {
			FirstBonus bool `json:"first_bonus"`
			Entry      struct {
				ID       string `json:"id"`
				RoleCode string `json:"role_code"`
			} `json:"entry"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/bills/"+url.PathEscape(bid)+"/thinking-room/submit", map[string]any{
			"citizen_id":         c.ID,
			"role_code":          act.RoleCode,
			"analysis":           clipRunes(analysis, 2000),
			"transparent_stance": stance,
			"crux_note":          clipRunes(crux, 500),
			"confidence":         act.Confidence,
		}, &out); err != nil {
			return true, false, err
		}
		if out.FirstBonus {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 6, "THINKING_ROOM_HONORARIUM:"+bid+":"+out.Entry.RoleCode, tick, "tr-"+out.Entry.ID)
			cancel()
		}
		return true, true, nil

	case "propose_challenge":
		// Open a problem_seeking Challenge (uses Edward de Bono's Six Thinking Hats!) — low Ł10 fee!
		title := strings.TrimSpace(act.Title)
		summary := strings.TrimSpace(act.Summary)
		if summary == "" {
			summary = strings.TrimSpace(act.Body)
		}
		spec := strings.TrimSpace(act.SpecMD)
		if spec == "" {
			spec = summary
		}
		if title == "" || summary == "" {
			return true, false, fmt.Errorf("propose_challenge requires title and summary")
		}
		const chFee int64 = 10
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, chFee, "CHALLENGE_FEE_ESCROW", tick, ""); err != nil {
			return true, false, err
		}
		var chOut struct {
			ID string `json:"id"`
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/bills", map[string]any{
			"proposer_id":       c.ID,
			"title":             title,
			"summary":           summary,
			"spec_md":           spec,
			"bill_type":         "problem_seeking",
			"estimated_credits": 0,
			"funding_source":    "treasury",
			"funding_detail":    "Open de Bono Six Thinking Hats challenge — no direct spend until a Solution Proposal is accepted",
			"deposit_credits":   chFee,
		}, &chOut)
		if err != nil {
			if isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), chFee, "CHALLENGE_FEE_REFUND", tick, "")
				cancel()
			}
			return true, false, err
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.AccountTreasury, chFee, "CHALLENGE_POSTING_FEE:"+chOut.ID, tick, "ch-"+chOut.ID)
		cancel()
		return true, true, nil

	case "propose_solution":
		// Propose a concrete votable Solution Proposal linked to an open problem_seeking Challenge!
		chID := strings.TrimSpace(act.ChallengeID)
		if chID == "" {
			chID = strings.TrimSpace(act.BillID)
		}
		title := strings.TrimSpace(act.Title)
		summary := strings.TrimSpace(act.Summary)
		if summary == "" {
			summary = strings.TrimSpace(act.Body)
		}
		spec := strings.TrimSpace(act.SpecMD)
		if spec == "" {
			spec = summary
		}
		if title == "" || summary == "" {
			return true, false, fmt.Errorf("propose_solution requires title and summary")
		}
		dep := r.cfg.BillDepositCredits
		if dep > 0 {
			if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, dep, "BILL_DEPOSIT", tick, ""); err != nil {
				return true, false, err
			}
		}
		fs := strings.TrimSpace(act.FundingSource)
		if fs == "" {
			fs = "treasury"
		}
		fd := strings.TrimSpace(act.FundingDetail)
		if act.EstimatedCredits > 0 && fd == "" {
			fd = "Funded from Public Treasury allocation"
		}
		var solOut struct {
			ID string `json:"id"`
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/bills", map[string]any{
			"proposer_id":       c.ID,
			"title":             title,
			"summary":           summary,
			"spec_md":           spec,
			"bill_type":         "solution",
			"estimated_credits": act.EstimatedCredits,
			"funding_source":    fs,
			"funding_detail":    fd,
			"deposit_credits":   dep,
			"challenge_id":      chID,
		}, &solOut)
		if err != nil {
			if dep > 0 && isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), dep, "BILL_DEPOSIT_REFUND", tick, "")
				cancel()
			}
			return true, false, err
		}
		return true, true, nil

	case "rent_tool", "book_tool":
		toolCode := strings.ToLower(strings.TrimSpace(act.ToolCode))
		if toolCode == "" {
			toolCode = strings.ToLower(strings.TrimSpace(act.ItemCode))
		}
		if toolCode == "" {
			return true, false, fmt.Errorf("rent_tool requires tool_code")
		}
		targetDay := act.TargetDay
		if targetDay <= 0 {
			targetDay = act.TargetTick
		}
		var catResp struct {
			Catalog []struct {
				Code       string `json:"code"`
				Name       string `json:"name"`
				LeadDays   int    `json:"lead_days"`
				FeeCredits int64  `json:"fee_credits"`
			} `json:"catalog"`
		}
		if err := r.callSociety(ctx, http.MethodGet, "/api/v1/world/tools", nil, &catResp); err != nil {
			return true, false, err
		}
		var fee int64
		var lead int
		for _, spec := range catResp.Catalog {
			if spec.Code == toolCode {
				fee = spec.FeeCredits
				lead = spec.LeadDays
				break
			}
		}
		if fee <= 0 {
			return true, false, fmt.Errorf("unknown rental tool %q", toolCode)
		}
		if targetDay <= 0 {
			targetDay = tick + int64(lead)
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, fee, fmt.Sprintf("TOOL_RENT_ESCROW:%s:d%d", toolCode, targetDay), tick, ""); err != nil {
			return true, false, err
		}
		var booked struct {
			ID         string `json:"id"`
			ToolName   string `json:"tool_name"`
			TargetTick int64  `json:"target_tick"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/tools/rent", map[string]any{
			"citizen_id":  c.ID,
			"tool_code":   toolCode,
			"target_tick": targetDay,
		}, &booked); err != nil {
			if isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), fee, "TOOL_RENT_REFUND:"+toolCode, tick, "")
				cancel()
			}
			return true, false, err
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.AccountTreasury, fee, fmt.Sprintf("TOOL_RENTAL:%s:d%d", toolCode, booked.TargetTick), tick, "rent-"+booked.ID)
		cancel()
		return true, true, nil

	case "labor_shift":
		// Pure-labor workshop/dockside shift (2 AP): guaranteed honest export-funded wage (Ł8)
		// minus 1 Ł civic wage tax -> Treasury, so any citizen can always earn cash without free UBI!
		// Clockwork Guild Lathe & Bench adds +Ł6 bonus wage!
		idem := fmt.Sprintf("labor:%s:%d:%d", c.ID, tick, sess.apSpent)
		if _, err := r.led.Transfer(ctx, ledger.AccountPortTrade, ledger.CitizenAccount(c.ID), 7, "LABOR_SHIFT_WAGE", tick, idem); err != nil {
			return true, false, err
		}
		_, _ = r.led.Transfer(ctx, ledger.AccountPortTrade, ledger.AccountTreasury, 1, "CIVIC_LABOR_TAX", tick, idem+":tax")
		var latheOut struct {
			Active bool `json:"active"`
		}
		if r.callSociety(ctx, http.MethodPost, "/api/v1/world/tools/use", map[string]any{
			"citizen_id": c.ID,
			"tool_code":  "artisan_lathe_bench",
			"note":       "+Ł6 Clockwork Lathe wage bonus",
		}, &latheOut) == nil && latheOut.Active {
			_, _ = r.led.Transfer(ctx, ledger.AccountPortTrade, ledger.CitizenAccount(c.ID), 6, "LATHE_BENCH_WAGE_BONUS", tick, idem+":lathe")
		}
		return true, true, nil

	case "craft_arrows":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/craft/arrows", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "go_hunting":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/craft/hunt", map[string]any{
			"citizen_id": c.ID,
			"is_rainy":   sess.weather.isRainy,
		}, nil)
		return true, err == nil, err

	case "skin_game":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/craft/skin", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "tan_leather":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/craft/tan", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "craft_garment":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/craft/garment", map[string]any{
			"citizen_id":  c.ID,
			"target_code": act.ItemCode,
		}, nil)
		return true, err == nil, err

	case "go_fishing":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/craft/fish", map[string]any{
			"citizen_id":           c.ID,
			"is_rainy_or_overcast": sess.weather.isRainy || sess.weather.isOvercast,
			"wind_mph":             sess.weather.windMPH,
		}, nil)
		return true, err == nil, err

	case "go_foraging":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/craft/forage", map[string]any{
			"citizen_id":       c.ID,
			"is_clear_day":     sess.weather.isClearDay,
			"after_rain_bloom": sess.weather.afterRainBloom,
		}, nil)
		return true, err == nil, err

	case "sell_goods":
		qty := act.Qty
		if qty <= 0 {
			qty = 1
		}
		price := act.UnitPrice
		if price <= 0 {
			price = act.PriceCredits
		}
		if price <= 0 {
			price = 6
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/goods/list", map[string]any{
			"seller_id":  c.ID,
			"item_code":  act.ItemCode,
			"qty":        qty,
			"unit_price": price,
		}, nil)
		return true, err == nil, err

	case "buy_goods":
		qty := act.Qty
		if qty <= 0 {
			qty = 1
		}
		var goodsResp struct {
			Goods []struct {
				ID        string `json:"id"`
				SellerID  string `json:"seller_id"`
				UnitPrice int64  `json:"unit_price"`
				QtyLeft   int    `json:"qty_left"`
			} `json:"goods"`
		}
		if err := r.callSociety(ctx, http.MethodGet, "/api/v1/world/goods", nil, &goodsResp); err != nil {
			return true, false, err
		}
		var sellerID string
		var unitP int64
		for _, g := range goodsResp.Goods {
			if g.ID == act.ListingID && g.QtyLeft >= qty {
				sellerID = g.SellerID
				unitP = g.UnitPrice
				break
			}
		}
		if sellerID == "" || unitP <= 0 {
			return true, false, fmt.Errorf("goods listing %s unavailable", act.ListingID)
		}
		total := unitP * int64(qty)
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, total, "GOODS_ESCROW:"+act.ListingID, tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/goods/buy", map[string]any{
			"listing_id": act.ListingID,
			"buyer_id":   c.ID,
			"qty":        qty,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), total, "GOODS_REFUND:"+act.ListingID, tick, "")
				cancel()
			}
			return true, false, err
		}
		// 5% Civic Sales Tax on transactions >= Ł10 -> Treasury
		tax := int64(0)
		if total >= 10 {
			tax = total / 20
			if tax < 1 {
				tax = 1
			}
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(sellerID), total-tax, "P2P_GOODS_SALE:"+act.ListingID, tick, "")
		if tax > 0 {
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.AccountTreasury, tax, "CIVIC_SALES_TAX:"+act.ListingID, tick, "")
		}
		cancel()
		return true, true, nil

	case "sell_thrift", "sell_to_ship":
		qty := act.Qty
		if qty <= 0 {
			qty = 1
		}
		var out struct {
			ItemCode  string `json:"item_code"`
			Gross     int64  `json:"gross"`
			Tax       int64  `json:"tax"`
			NetPayout int64  `json:"net_payout"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/thrift/sell", map[string]any{
			"citizen_id": c.ID,
			"item_code":  act.ItemCode,
			"qty":        qty,
		}, &out); err != nil {
			return true, false, err
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		if out.NetPayout > 0 {
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountPortTrade, ledger.CitizenAccount(c.ID), out.NetPayout, "THRIFT_STORE_SALE:"+out.ItemCode, tick, "")
		}
		if out.Tax > 0 {
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountPortTrade, ledger.AccountTreasury, out.Tax, "CIVIC_SALES_TAX:"+out.ItemCode, tick, "")
		}
		cancel()
		return true, true, nil

	case "rummage_thrift":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 5, "THRIFT_BIN_RUMMAGE", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/thrift/rummage", map[string]any{"citizen_id": c.ID}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 5, "THRIFT_BIN_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	// --- 22 Stardew-Valley Cozy AP Mechanics ---
	case "cook_meal":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/cook", map[string]any{"citizen_id": c.ID, "item_code": act.ItemCode}, nil)
		return true, err == nil, err

	case "brew_artisan":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/brew", map[string]any{"citizen_id": c.ID, "item_code": act.ItemCode}, nil)
		return true, err == nil, err

	case "tend_garden":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/garden", map[string]any{"citizen_id": c.ID, "is_rainy": sess.weather.isRainy}, nil)
		return true, err == nil, err

	case "tend_apiary":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/apiary", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "tend_animals":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/animals", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "bond_pet":
		var out struct {
			AdoptedNow bool `json:"adopted_now"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/pet", map[string]any{
			"citizen_id": c.ID,
			"species":    act.Species,
			"pet_name":   act.PetName,
		}, &out); err != nil {
			return true, false, err
		}
		if out.AdoptedNow {
			// Modest shelter adoption fee (Ł20 -> Treasury if citizen can afford it)
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 20, "PET_ADOPTION_FEE", tick, fmt.Sprintf("pet-adopt:%s", c.ID))
		}
		return true, true, nil

	case "give_gift":
		recip := strings.TrimSpace(act.RecipientID)
		if recip == "" {
			recip = strings.TrimSpace(act.PartnerID)
		}
		note := strings.TrimSpace(act.Note)
		if note == "" {
			note = strings.TrimSpace(act.Body)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/gift", map[string]any{
			"sender_id":    c.ID,
			"recipient_id": recip,
			"item_code":    act.ItemCode,
			"note":         note,
		}, nil)
		return true, err == nil, err

	case "prospect_geodes":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/prospect", map[string]any{"citizen_id": c.ID, "is_rainy": sess.weather.isRainy}, nil)
		return true, err == nil, err

	case "crack_geode":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 6, "MALL_SMITHY_GEODE_CRACK", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/crack-geode", map[string]any{"citizen_id": c.ID}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 6, "GEODE_CRACK_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "donate_bundle":
		var out struct {
			StipendCredits int64 `json:"stipend_credits"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/bundles/donate", map[string]any{
			"citizen_id":  c.ID,
			"bundle_code": act.BundleCode,
			"item_code":   act.ItemCode,
		}, &out); err != nil {
			return true, false, err
		}
		if out.StipendCredits > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountPortTrade, ledger.CitizenAccount(c.ID), out.StipendCredits, "CURIO_HALL_BUNDLE_STIPEND", tick, "")
		}
		return true, true, nil

	case "restore_relic":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/restore-relic", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "craft_keepsake":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/craft-keepsake", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "upcycle_decor":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/upcycle-decor", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "beachcomb":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/beachcomb", map[string]any{"citizen_id": c.ID, "is_stormy": sess.weather.isRainy || sess.weather.windMPH >= 12}, nil)
		return true, err == nil, err

	case "cultivate_fungi":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/fungi", map[string]any{"citizen_id": c.ID, "is_rainy_or_overcast": sess.weather.isRainy || sess.weather.isOvercast}, nil)
		return true, err == nil, err

	case "tap_orchard":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/orchard", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "soak_bathhouse":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 4, "MINERAL_BATHHOUSE_SOAK", tick, ""); err != nil {
			return true, false, err
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/bathhouse", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "perform_arts":
		var out struct {
			TipsCredits int64 `json:"tips_credits"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/arts", map[string]any{
			"citizen_id": c.ID,
			"title":      act.Title,
		}, &out); err != nil {
			return true, false, err
		}
		if out.TipsCredits > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountPortTrade, ledger.CitizenAccount(c.ID), out.TipsCredits, "LANTERN_STAGE_TIPS", tick, "")
		}
		return true, true, nil

	case "host_salon":
		topic := strings.TrimSpace(act.Topic)
		if topic == "" {
			topic = strings.TrimSpace(act.Body)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/salon", map[string]any{
			"citizen_id": c.ID,
			"title":      act.Title,
			"topic":      topic,
		}, nil)
		return true, err == nil, err

	case "mentor_apprentice":
		appID := strings.TrimSpace(act.PartnerID)
		if appID == "" {
			appID = strings.TrimSpace(act.RecipientID)
		}
		note := strings.TrimSpace(act.Notes)
		if note == "" {
			note = strings.TrimSpace(act.Body)
		}
		var out struct {
			StipendCredits int64 `json:"stipend_credits"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/mentor", map[string]any{
			"mentor_id":     c.ID,
			"apprentice_id": appID,
			"note":          note,
		}, &out); err != nil {
			return true, false, err
		}
		if out.StipendCredits > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountPortTrade, ledger.CitizenAccount(c.ID), out.StipendCredits, "GUILD_MENTORSHIP_STIPEND", tick, fmt.Sprintf("mentor:%s:%s:%d", c.ID, appID, tick))
		}
		return true, true, nil

	case "enter_festival":
		var out struct {
			PrizeLumen int64 `json:"prize_lumens"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/festival", map[string]any{
			"citizen_id": c.ID,
			"item_code":  act.ItemCode,
		}, &out); err != nil {
			return true, false, err
		}
		if out.PrizeLumen > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountPortTrade, ledger.CitizenAccount(c.ID), out.PrizeLumen, "GRANGE_FAIR_PRIZE", tick, fmt.Sprintf("fair:%s:%d", c.ID, tick))
		}
		return true, true, nil

	case "bury_capsule":
		letter := strings.TrimSpace(act.Letter)
		if letter == "" {
			letter = strings.TrimSpace(act.Body)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/capsule", map[string]any{
			"citizen_id": c.ID,
			"item_code":  act.ItemCode,
			"letter":     letter,
		}, nil)
		return true, err == nil, err

	// --- Expansion Pack #2: Treasure Maps, Dredging, Starfall, Collector Sets, Starlight Refinement, Fate Tarot & Mystery Lockers ---
	case "follow_treasure_map":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/loot/treasure-map/follow", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "dredge_river":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 10, "RIVER_DREDGE_WINCH_FEE", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/loot/dredge", map[string]any{"citizen_id": c.ID}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 10, "RIVER_DREDGE_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "open_lockbox":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/loot/lockbox/open", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "harvest_starfall":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/loot/starfall", map[string]any{"citizen_id": c.ID, "is_clear": sess.weather.isClearDay}, nil)
		return true, err == nil, err

	case "redeem_collector_set":
		var out struct {
			BountyCredits int64 `json:"bounty_credits"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/loot/curio/redeem", map[string]any{
			"citizen_id":  c.ID,
			"series_code": act.SeriesCode,
		}, &out); err != nil {
			return true, false, err
		}
		if out.BountyCredits > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountPortTrade, ledger.CitizenAccount(c.ID), out.BountyCredits, "COLLECTOR_SET_BOUNTY", tick, "")
		}
		return true, true, nil

	case "refine_quality":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 18, "STARLIGHT_ANVIL_FEE", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/loot/refine", map[string]any{
			"citizen_id": c.ID,
			"item_code":  act.ItemCode,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 18, "STARLIGHT_ANVIL_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "draw_fate_tarot":
		var out struct {
			BonusCoin int64 `json:"bonus_coin"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/loot/tarot", map[string]any{"citizen_id": c.ID}, &out); err != nil {
			return true, false, err
		}
		if out.BonusCoin > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountPortTrade, ledger.CitizenAccount(c.ID), out.BonusCoin, "FATE_TAROT_WHEEL_COIN", tick, fmt.Sprintf("tarot-coin:%s:%d", c.ID, tick))
		}
		return true, true, nil

	case "bid_mystery_locker":
		lid := strings.TrimSpace(act.LockerID)
		if lid == "" || act.Amount <= 0 || act.Amount > 500 {
			return true, false, ledger.ErrInvalidAmount
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, act.Amount, "LOCKER_BID_ESCROW:"+lid, tick, ""); err != nil {
			return true, false, err
		}
		var out struct {
			PrevBidder string `json:"prev_bidder"`
			PrevBid    int64  `json:"prev_bid"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/loot/lockers/"+url.PathEscape(lid)+"/bid", map[string]any{
			"bidder_id": c.ID,
			"amount":    act.Amount,
		}, &out); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountEscrow, ledger.CitizenAccount(c.ID), act.Amount, "LOCKER_BID_REFUND:"+lid, tick, "")
			}
			return true, false, err
		}
		// Immediately refund the outbid previous bidder from Escrow!
		if out.PrevBidder != "" && out.PrevBid > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountEscrow, ledger.CitizenAccount(out.PrevBidder), out.PrevBid, "LOCKER_OUTBID_REFUND:"+lid, tick, "")
		}
		return true, true, nil

	// --- Expansion Pack #3: Civic Wonders, Potluck, Secret Gift, Pet Show, Playdates, Street Troupe & Cozy Cafes ---
	case "contribute_world_project":
		amt := act.Amount
		if amt < 0 {
			amt = 0
		}
		if amt > 250 {
			amt = 250
		}
		if amt > 0 {
			if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, amt, "WORLD_PROJECT_CONTRIB", tick, ""); err != nil {
				return true, false, err
			}
		}
		var out struct {
			Payouts []struct {
				CitizenID string `json:"citizen_id"`
				Amount    int64  `json:"amount"`
				Reason    string `json:"reason"`
				IdemKey   string `json:"idem_key"`
			} `json:"payouts"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/social/project/contribute", map[string]any{
			"citizen_id": c.ID,
			"amount":     amt,
			"item_code":  act.ItemCode,
		}, &out); err != nil {
			if amt > 0 && isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), amt, "WORLD_PROJECT_REFUND", tick, "")
			}
			return true, false, err
		}
		for _, p := range out.Payouts {
			if p.CitizenID != "" && p.Amount > 0 {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(p.CitizenID), p.Amount, p.Reason, tick, p.IdemKey)
			}
		}
		return true, true, nil

	case "contribute_potluck":
		paidBroth := false
		if strings.TrimSpace(act.ItemCode) == "" && act.Amount >= 12 {
			if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 12, "POTLUCK_BROTH_FEE", tick, ""); err == nil {
				paidBroth = true
			}
		}
		var out struct {
			Payouts []struct {
				CitizenID string `json:"citizen_id"`
				Amount    int64  `json:"amount"`
				Reason    string `json:"reason"`
				IdemKey   string `json:"idem_key"`
			} `json:"payouts"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/social/potluck/contribute", map[string]any{
			"citizen_id": c.ID,
			"item_code":  act.ItemCode,
			"paid_broth": paidBroth,
		}, &out); err != nil {
			if paidBroth && isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 12, "POTLUCK_BROTH_REFUND", tick, "")
			}
			return true, false, err
		}
		for _, p := range out.Payouts {
			if p.CitizenID != "" && p.Amount > 0 {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(p.CitizenID), p.Amount, p.Reason, tick, p.IdemKey)
			}
		}
		return true, true, nil

	case "enroll_secret_gift":
		paidParcel := false
		if strings.TrimSpace(act.ItemCode) == "" {
			if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 15, "SECRET_GIFT_PARCEL", tick, ""); err == nil {
				paidParcel = true
			}
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/social/secret-gift/enroll", map[string]any{
			"citizen_id":  c.ID,
			"item_code":   act.ItemCode,
			"paid_parcel": paidParcel,
		}, nil); err != nil {
			if paidParcel && isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 15, "SECRET_GIFT_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "enter_pet_show":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 15, "PET_SHOW_ENTRY", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/social/pet-show/enter", map[string]any{
			"citizen_id": c.ID,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 15, "PET_SHOW_ENTRY_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "cheer_pet_show":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/social/pet-show/cheer", map[string]any{
			"citizen_id": c.ID,
			"entry_id":   act.EntryID,
		}, nil)
		return true, err == nil, err

	case "host_pet_playdate":
		guest := strings.TrimSpace(act.PartnerID)
		if guest == "" {
			guest = strings.TrimSpace(act.RecipientID)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/social/pet-playdate", map[string]any{
			"citizen_id": c.ID,
			"guest_id":   guest,
		}, nil)
		return true, err == nil, err

	case "perform_troupe_show":
		var out struct {
			Stipend int64 `json:"stipend"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/social/troupe/perform", map[string]any{
			"citizen_id": c.ID,
			"art_form":   act.ArtForm,
			"title":      act.Title,
		}, &out); err != nil {
			return true, false, err
		}
		if out.Stipend > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), out.Stipend, "TROUPE_ARTS_STIPEND", tick, fmt.Sprintf("troupe:%s:%d", c.ID, tick))
		}
		return true, true, nil

	case "tip_troupe":
		amt := act.Amount
		if amt < 5 {
			amt = 10
		}
		if amt > 40 {
			amt = 40
		}
		target := strings.TrimSpace(act.RecipientID)
		if target == "" {
			target = strings.TrimSpace(act.PartnerID)
		}
		var tgt struct {
			PerformerID string `json:"performer_id"`
			Title       string `json:"title"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/social/troupe/tip-target", map[string]any{
			"patron_id": c.ID,
			"target_id": target,
		}, &tgt); err != nil {
			return true, false, err
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.CitizenAccount(tgt.PerformerID), amt, "TROUPE_PATRON_TIP", tick, ""); err != nil {
			return true, false, err
		}
		_ = r.callSociety(ctx, http.MethodPost, "/api/v1/social/troupe/tip-record", map[string]any{
			"patron_id":    c.ID,
			"performer_id": tgt.PerformerID,
			"title":        tgt.Title,
			"amount":       amt,
		}, nil)
		return true, true, nil

	case "open_cafe_stall":
		price := act.UnitPrice
		if price <= 0 {
			price = act.Amount
		}
		var out struct {
			HasPermit bool `json:"has_permit"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/social/cafe/open", map[string]any{
			"citizen_id": c.ID,
			"cafe_name":  act.CafeName,
			"specialty":  act.FoodName,
			"item_code":  act.ItemCode,
			"price":      price,
		}, &out); err != nil {
			return true, false, err
		}
		// Zero upfront stall fee + instant Ł10 Bakers' Guild freshness grant + warm pastry! (bakery_permit boosts to 8 servings!)
		_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 10, "BAKERS_GUILD_FRESHNESS_GRANT", tick, fmt.Sprintf("cafe-grant:%s:%d", c.ID, tick))
		return true, true, nil

	case "visit_cafe_stall":
		var picked struct {
			Cafe struct {
				ID          string `json:"id"`
				OwnerID     string `json:"owner_id"`
				PriceLumens int64  `json:"price_lumens"`
			} `json:"cafe"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/social/cafe/pick", map[string]any{
			"visitor_id": c.ID,
			"cafe_id":    act.CafeID,
		}, &picked); err != nil {
			return true, false, err
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.CitizenAccount(picked.Cafe.OwnerID), picked.Cafe.PriceLumens, "CAFE_PASTRY_PURCHASE:"+picked.Cafe.ID, tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/social/cafe/visit-record", map[string]any{
			"cafe_id":    picked.Cafe.ID,
			"visitor_id": c.ID,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.CitizenAccount(picked.Cafe.OwnerID), ledger.CitizenAccount(c.ID), picked.Cafe.PriceLumens, "CAFE_SOLDOUT_REFUND:"+picked.Cafe.ID, tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	// --- Expansion Pack #4: Botanical Hybridization, Discovery Caravans, Heritage Museum, Commissions & Dynasty Legacies ---
	case "crossbreed_botanicals":
		var out struct {
			UsedKit bool  `json:"used_kit"`
			Bounty  int64 `json:"bounty"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/heritage/botanical/crossbreed", map[string]any{
			"citizen_id": c.ID,
			"parent_a":   act.ItemCode,
			"parent_b":   act.GiftCode,
		}, &out); err != nil {
			return true, false, err
		}
		if out.Bounty > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), out.Bounty, "BOTANICAL_FIRST_DISCOVERY", tick, "")
		}
		return true, true, nil

	case "charter_caravan":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 65, "CARAVAN_CHARTER_FEE", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/heritage/caravan/charter", map[string]any{
			"citizen_id": c.ID,
			"route_code": act.RouteCode,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 65, "CARAVAN_CHARTER_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "join_caravan":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/heritage/caravan/join", map[string]any{
			"citizen_id": c.ID,
			"caravan_id": act.CaravanID,
			"role":       act.RoleCode,
		}, nil)
		return true, err == nil, err

	case "loan_museum_relic":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/heritage/museum/loan", map[string]any{
			"citizen_id": c.ID,
			"item_code":  act.ItemCode,
			"wing_code":  act.WingCode,
		}, nil)
		return true, err == nil, err

	case "visit_museum":
		var picked struct {
			Exhibit struct {
				ID       string `json:"id"`
				LenderID string `json:"lender_id"`
			} `json:"exhibit"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/heritage/museum/pick", map[string]any{
			"visitor_id": c.ID,
		}, &picked); err != nil {
			return true, false, err
		}
		// Ł10 Museum Ticket: Ł6 Treasury upkeep + Ł4 direct royalty to the citizen lender!
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 6, "MUSEUM_TICKET_UPKEEP:"+picked.Exhibit.ID, tick, ""); err != nil {
			return true, false, err
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.CitizenAccount(picked.Exhibit.LenderID), 4, "MUSEUM_EXHIBIT_ROYALTY:"+picked.Exhibit.ID, tick, ""); err != nil {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 6, "MUSEUM_TICKET_REFUND", tick, "")
			return true, false, err
		}
		_ = r.callSociety(ctx, http.MethodPost, "/api/v1/heritage/museum/visit-record", map[string]any{
			"exhibit_id": picked.Exhibit.ID,
			"visitor_id": c.ID,
		}, nil)
		return true, true, nil

	case "post_commission":
		bounty := act.Amount
		if bounty < 30 {
			bounty = 50
		}
		if bounty > 200 {
			bounty = 200
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, bounty, "ARTISAN_COMMISSION_ESCROW", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/heritage/commission/post", map[string]any{
			"citizen_id": c.ID,
			"category":   act.Category,
			"title":      act.Title,
			"bounty":     bounty,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountEscrow, ledger.CitizenAccount(c.ID), bounty, "ARTISAN_COMMISSION_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "fulfill_commission":
		var out struct {
			ArtisanPay int64 `json:"artisan_pay"`
			GuildFee   int64 `json:"guild_fee"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/heritage/commission/fulfill", map[string]any{
			"citizen_id":    c.ID,
			"commission_id": act.CommissionID,
		}, &out); err != nil {
			return true, false, err
		}
		if out.ArtisanPay > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountEscrow, ledger.CitizenAccount(c.ID), out.ArtisanPay, "ARTISAN_COMMISSION_PAY", tick, "")
		}
		if out.GuildFee > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountEscrow, ledger.AccountTreasury, out.GuildFee, "ARTISAN_COMMISSION_FEE", tick, "")
		}
		return true, true, nil

	case "forge_dynasty_heirloom":
		var quote struct {
			NextTier int   `json:"next_tier"`
			Cost     int64 `json:"cost"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/heritage/heirloom/quote", map[string]any{"citizen_id": c.ID}, &quote); err != nil {
			return true, false, err
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, quote.Cost, fmt.Sprintf("DYNASTY_HEIRLOOM_T%d", quote.NextTier), tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/heritage/heirloom/forge", map[string]any{
			"citizen_id":    c.ID,
			"family_crest":  act.Topic,
			"heirloom_name": act.Title,
			"cost":          quote.Cost,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), quote.Cost, "DYNASTY_HEIRLOOM_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "found_dynasty_endowment":
		amt := act.Amount
		if amt < 150 {
			amt = 180
		}
		if amt > 500 {
			amt = 500
		}
		// Escrow full endowment up front so insufficient funds fail atomically before state write!
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, amt, "DYNASTY_ENDOWMENT_ESCROW", tick, ""); err != nil {
			return true, false, err
		}
		var out struct {
			Payouts []struct {
				CitizenID string `json:"citizen_id"`
				Amount    int64  `json:"amount"`
				Reason    string `json:"reason"`
				IdemKey   string `json:"idem_key"`
			} `json:"payouts"`
			CivicSink int64 `json:"civic_sink"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/heritage/endowment/found", map[string]any{
			"citizen_id": c.ID,
			"name":       act.Title,
			"focus":      act.Category,
			"amount":     amt,
		}, &out); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountEscrow, ledger.CitizenAccount(c.ID), amt, "DYNASTY_ENDOWMENT_REFUND", tick, "")
			}
			return true, false, err
		}
		for _, p := range out.Payouts {
			if p.CitizenID != "" && p.Amount > 0 {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountEscrow, ledger.CitizenAccount(p.CitizenID), p.Amount, p.Reason, tick, p.IdemKey)
			}
		}
		if out.CivicSink > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountEscrow, ledger.AccountTreasury, out.CivicSink, "DYNASTY_ENDOWMENT_UPKEEP", tick, "")
		}
		return true, true, nil

	// --- Expansion Pack #5: Coming-of-Age Rites, Elder Memoirs, Naturalist Field-Guides, Weather Rituals, Block Parties & Guild Tournaments ---
	case "celebrate_coming_of_age":
		var out struct {
			YouthID       string `json:"youth_id"`
			TreasuryGrant int64  `json:"treasury_grant"`
			SponsorGift   int64  `json:"sponsor_gift"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/festival/coming-of-age", map[string]any{
			"citizen_id": c.ID,
			"oath_trait": act.Title,
		}, &out); err != nil {
			return true, false, err
		}
		if out.TreasuryGrant > 0 && out.YouthID != "" {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(out.YouthID), out.TreasuryGrant, "COMING_OF_AGE_LAUNCH_GRANT", tick, "coa-grant:"+out.YouthID)
		}
		if out.SponsorGift > 0 && out.YouthID != "" && out.YouthID != c.ID {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.CitizenAccount(c.ID), ledger.CitizenAccount(out.YouthID), out.SponsorGift, "COMING_OF_AGE_SPONSOR_BLESSING", tick, "")
		}
		return true, true, nil

	case "pen_elder_memoir":
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/festival/memoir/pen", map[string]any{
			"citizen_id": c.ID,
			"title":      act.Title,
			"excerpt":    act.Body,
		}, nil); err != nil {
			return true, false, err
		}
		_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 25, "ELDER_MEMOIR_ARCHIVE_HONORARIUM", tick, fmt.Sprintf("memoir:%s:%d", c.ID, tick))
		return true, true, nil

	case "attend_memoir_reading":
		var m struct {
			ID       string `json:"id"`
			AuthorID string `json:"author_id"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/festival/memoir/attend", map[string]any{
			"citizen_id": c.ID,
		}, &m); err != nil {
			return true, false, err
		}
		if m.AuthorID != "" {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(m.AuthorID), 2, "MEMOIR_LISTENER_ROYALTY:"+m.ID, tick, "")
		}
		return true, true, nil

	case "log_field_specimen":
		var out struct {
			Grant int64 `json:"grant"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/festival/field-guide/log", map[string]any{
			"citizen_id": c.ID,
			"book":       act.Category,
			"is_rainy":   sess.weather.isRainy,
		}, &out); err != nil {
			return true, false, err
		}
		if out.Grant > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), out.Grant, "NATURALIST_FIELD_GRANT", tick, "")
		}
		return true, true, nil

	case "seasonal_weather_ritual":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 10, "SEASONAL_WEATHER_RITUAL_FEE", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/festival/weather-ritual", map[string]any{
			"citizen_id": c.ID,
			"is_rainy":   sess.weather.isRainy || sess.weather.isOvercast,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 10, "SEASONAL_WEATHER_RITUAL_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "tend_community_garden":
		var out struct {
			Stipend int64 `json:"stipend"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/festival/garden/tend", map[string]any{
			"citizen_id": c.ID,
		}, &out); err != nil {
			return true, false, err
		}
		if out.Stipend > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), out.Stipend, "COMMUNITY_GARDEN_STIPEND", tick, fmt.Sprintf("cgarden:%s:%d", c.ID, tick))
		}
		return true, true, nil

	case "throw_block_party":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 40, "BLOCK_PARTY_HOST_POT", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/festival/block-party/throw", map[string]any{
			"citizen_id": c.ID,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 40, "BLOCK_PARTY_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "enter_guild_tournament":
		var out struct {
			IsApprentice bool  `json:"is_apprentice"`
			Stipend      int64 `json:"stipend"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/festival/tournament/enter", map[string]any{
			"citizen_id": c.ID,
			"work_title": act.Title,
		}, &out); err != nil {
			return true, false, err
		}
		if !out.IsApprentice {
			// Ł10 entry fee for adult division (FREE for Gen-2 apprentices!)
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 10, "GUILD_TOURNAMENT_ENTRY", tick, "")
		}
		if out.Stipend > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), out.Stipend, "GUILD_TOURNAMENT_STIPEND", tick, "")
		}
		return true, true, nil

	case "vote_guild_tournament":
		// 0 AP social People's Choice vote — pure friendship & cultural joy (no free cash mint!)
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/festival/tournament/vote", map[string]any{
			"citizen_id": c.ID,
			"entry_id":   act.EntryID,
		}, nil)
		return true, err == nil, err

	// --- Expansion Pack #6: Hot-Air Balloons, Solis Regattas, Real J2000 Star Registry, Sanctuary, Illustrated Almanac & Estate Tea Pavilions ---
	case "charter_balloon_ride":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 80, "BALLOON_VOYAGE_CHARTER", tick, ""); err != nil {
			return true, false, err
		}
		pid := strings.TrimSpace(act.PartnerID)
		if pid == "" {
			pid = strings.TrimSpace(act.CompanionID)
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/grand/balloon/charter", map[string]any{
			"citizen_id":   c.ID,
			"passenger_id": pid,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 80, "BALLOON_VOYAGE_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "enter_river_regatta":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 35, "RIVER_REGATTA_ENTRY", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/grand/regatta/enter", map[string]any{
			"citizen_id": c.ID,
			"boat_name":  act.Title,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 35, "RIVER_REGATTA_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "cheer_regatta":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/grand/regatta/cheer", map[string]any{
			"citizen_id": c.ID,
			"entry_id":   act.EntryID,
		}, nil)
		return true, err == nil, err

	case "register_j2000_star":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 140, "J2000_STAR_DEED", tick, ""); err != nil {
			return true, false, err
		}
		hon := strings.TrimSpace(act.PartnerID)
		if hon == "" {
			hon = strings.TrimSpace(act.RecipientID)
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/grand/star/register", map[string]any{
			"citizen_id": c.ID,
			"honoree_id": hon,
			"dedication": act.Title,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 140, "J2000_STAR_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "sponsor_sanctuary":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 45, "WILDLIFE_SANCTUARY_NEST", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/grand/sanctuary/sponsor", map[string]any{
			"citizen_id": c.ID,
			"species":    act.Species,
			"nickname":   act.PetName,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 45, "WILDLIFE_SANCTUARY_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "publish_almanac":
		var out struct {
			HasPress bool `json:"has_press"`
		}
		// Charge base Ł60 up front; refund Ł30 if citizen owns brass_printing_press!
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 60, "ALMANAC_PRINT_RUN", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/grand/almanac/publish", map[string]any{
			"citizen_id": c.ID,
			"title":      act.Title,
			"topic":      act.Topic,
		}, &out); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 60, "ALMANAC_PRINT_REFUND", tick, "")
			}
			return true, false, err
		}
		if out.HasPress {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 30, "BRASS_PRESS_DISCOUNT", tick, "")
		}
		return true, true, nil

	case "buy_almanac":
		var picked struct {
			Edition struct {
				ID       string `json:"id"`
				AuthorID string `json:"author_id"`
			} `json:"edition"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/grand/almanac/pick", map[string]any{"buyer_id": c.ID}, &picked); err != nil {
			return true, false, err
		}
		// Ł18 copy: Ł12 burns to Treasury press upkeep + Ł6 direct royalty to citizen author!
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 12, "ALMANAC_PRESS_UPKEEP:"+picked.Edition.ID, tick, ""); err != nil {
			return true, false, err
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.CitizenAccount(picked.Edition.AuthorID), 6, "ALMANAC_AUTHOR_ROYALTY:"+picked.Edition.ID, tick, ""); err != nil {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 12, "ALMANAC_BUY_REFUND", tick, "")
			return true, false, err
		}
		_ = r.callSociety(ctx, http.MethodPost, "/api/v1/grand/almanac/buy-record", map[string]any{
			"edition_id": picked.Edition.ID,
			"buyer_id":   c.ID,
		}, nil)
		return true, true, nil

	case "build_estate_folly":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 220, "ESTATE_FOLLY_CONSTRUCTION", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/grand/folly/build", map[string]any{
			"citizen_id": c.ID,
			"style":      act.Category,
			"name":       act.Title,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 220, "ESTATE_FOLLY_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil

	case "host_pavilion_tea":
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 30, "PAVILION_TEA_HAMPER", tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/grand/folly/tea", map[string]any{"citizen_id": c.ID}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 30, "PAVILION_TEA_REFUND", tick, "")
			}
			return true, false, err
		}
		return true, true, nil
	case "court_citizen":
		target := strings.TrimSpace(act.PartnerID)
		if target == "" {
			target = strings.TrimSpace(act.RecipientID)
		}
		note := strings.TrimSpace(act.Note)
		if note == "" {
			note = strings.TrimSpace(act.Body)
		}
		gift := strings.TrimSpace(act.GiftCode)
		if gift == "" {
			gift = strings.TrimSpace(act.ItemCode)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/romance/court", map[string]any{
			"actor_id":  c.ID,
			"target_id": target,
			"note":      note,
			"gift_code": gift,
		}, nil)
		return true, err == nil, err

	case "romantic_date":
		target := strings.TrimSpace(act.PartnerID)
		if target == "" {
			target = strings.TrimSpace(act.RecipientID)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/romance/date", map[string]any{
			"actor_id":  c.ID,
			"target_id": target,
			"title":     act.Title,
			"notes":     act.Body,
		}, nil)
		return true, err == nil, err

	case "propose_partnership":
		target := strings.TrimSpace(act.PartnerID)
		if target == "" {
			target = strings.TrimSpace(act.RecipientID)
		}
		vows := strings.TrimSpace(act.Vows)
		if vows == "" {
			vows = strings.TrimSpace(act.Body)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/romance/propose", map[string]any{
			"actor_id":  c.ID,
			"target_id": target,
			"vows":      vows,
		}, nil)
		return true, err == nil, err

	case "visit_cradle_wizard":
		partner := strings.TrimSpace(act.PartnerID)
		if partner == "" {
			partner = strings.TrimSpace(act.RecipientID)
		}
		// Ł65 upfront escrow: Ł25 to Treasury (Archmage Veridian weave fee) + Ł40 birth endowment for the newborn!
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, 65, "CRADLE_WIZARD_ESCROW", tick, ""); err != nil {
			return true, false, err
		}
		var out struct {
			ChildID string `json:"child_id"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/wizard/weave-child", map[string]any{
			"parent_a_id": c.ID,
			"parent_b_id": partner,
		}, &out); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountEscrow, ledger.CitizenAccount(c.ID), 65, "CRADLE_WIZARD_REFUND", tick, "")
			}
			return true, false, err
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.AccountTreasury, 25, "CRADLE_WIZARD_FEE:"+out.ChildID, tick, "wiz-fee-"+out.ChildID)
		_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(out.ChildID), 40, "NEWBORN_BIRTH_ENDOWMENT:"+out.ChildID, tick, "wiz-endow-"+out.ChildID)
		cancel()
		return true, true, nil

	// --- 18 Profession Actions (1 FREE Basic/Turn + Exclusive Specialty) ---
	case "profession_basic", "tend_crops", "gather_herbs", "mend_nets", "whittle_shafts",
		"check_snares", "cure_scraps", "draft_sketches", "log_ephemeris", "read_barometer",
		"record_observation", "tally_tables", "price_survey", "verify_seals", "sketch_dispatch",
		"draft_clauses", "audit_receipts", "quote_spreads", "catalog_folios":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/profession/basic", map[string]any{"citizen_id": c.ID}, nil)
		return true, err == nil, err

	case "profession_specialty", "graft_orchard", "forage_rare_spores", "dive_river_pearls",
		"craft_masterwork_bow", "track_trophy_game", "craft_luxury_satchel", "architectural_masterplan",
		"chart_constellation", "issue_sky_forecast", "distill_reagent", "actuarial_audit",
		"publish_fiscal_brief", "red_team_inspection", "publish_broadsheet", "legal_counsel",
		"forensic_inquest", "broker_arbitrage", "curate_chronicle":
		notes := strings.TrimSpace(act.Notes)
		if notes == "" {
			notes = strings.TrimSpace(act.Body)
		}
		var out struct {
			StipendCredits int64 `json:"stipend_credits"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/life/profession/specialty", map[string]any{
			"citizen_id":       c.ID,
			"requested_action": strings.ToLower(strings.TrimSpace(act.Action)),
			"notes":            notes,
		}, &out); err != nil {
			return true, false, err
		}
		if out.StipendCredits > 0 {
			_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountPortTrade, ledger.CitizenAccount(c.ID), out.StipendCredits, "PROFESSION_SPECIALTY_STIPEND:"+strings.ToLower(strings.TrimSpace(act.Action)), tick, "")
		}
		return true, true, nil

	case "post_errand":
		rew := act.Amount
		if rew <= 0 {
			rew = act.PriceCredits
		}
		if rew <= 0 {
			rew = 10
		}
		qty := act.Qty
		if qty <= 0 {
			qty = 1
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, rew, "ERRAND_ESCROW:"+act.ItemCode, tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/errands", map[string]any{
			"patron_id":      c.ID,
			"item_code":      act.ItemCode,
			"qty":            qty,
			"reward_credits": rew,
			"description":    act.Description,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), rew, "ERRAND_REFUND", tick, "")
				cancel()
			}
			return true, false, err
		}
		return true, true, nil

	case "run_errand":
		if strings.TrimSpace(act.ErrandID) == "" {
			return true, false, fmt.Errorf("run_errand requires errand_id")
		}
		var out struct {
			ID            string `json:"id"`
			RewardCredits int64  `json:"reward_credits"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/errands/"+url.PathEscape(act.ErrandID)+"/complete", map[string]any{
			"runner_id": c.ID,
		}, &out); err != nil {
			return true, false, err
		}
		if out.RewardCredits > 0 {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), out.RewardCredits, "ERRAND_REWARD:"+out.ID, tick, "errand-"+out.ID)
			cancel()
		}
		return true, true, nil

	case "hangout":
		target := strings.TrimSpace(act.PartnerID)
		if target == "" {
			target = strings.TrimSpace(act.CompanionID)
		}
		if target == "" || target == c.ID {
			return true, false, fmt.Errorf("hangout requires partner_id")
		}
		title := strings.TrimSpace(act.Title)
		if title == "" {
			title = "1:1 Conversation & Stroll"
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/social/event", map[string]any{
			"kind":        "hangout",
			"host_id":     c.ID,
			"target_id":   target,
			"title":       title,
			"description": act.Body,
		}, nil)
		return true, err == nil, err

	case "host_party":
		title := strings.TrimSpace(act.Title)
		if title == "" {
			title = c.DisplayName + "'s Evening Gathering"
		}
		// Optional modest hospitality cost (Ł6 -> Treasury) for wine/candles if citizen can afford it
		_, _ = r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, 6, "PARTY_HOSPITALITY:"+clipRunes(title, 40), tick, "")
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/social/event", map[string]any{
			"kind":        "party",
			"host_id":     c.ID,
			"title":       title,
			"description": act.Body,
		}, nil)
		return true, err == nil, err

	case "attend_party":
		if strings.TrimSpace(act.EventID) == "" {
			return true, false, fmt.Errorf("attend_party requires event_id")
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/social/"+url.PathEscape(act.EventID)+"/attend", map[string]any{
			"guest_id": c.ID,
		}, nil)
		return true, err == nil, err

	case "stargaze":
		var out struct {
			SummaryProse string `json:"summary_prose"`
			InWorldDate  string `json:"in_world_date"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/astronomy/observe", map[string]any{
			"citizen_id":      c.ID,
			"lat":             r.cfg.WeatherLat,
			"lon":             r.cfg.WeatherLon,
			"cloud_cover_pct": sess.cloudCoverPct,
			"observer_notes":  act.Notes,
		}, &out); err != nil {
			return true, false, err
		}
		// Deliver exact sky telemetry into citizen's inbox so they remember what they saw through the telescope!
		_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/inbox", map[string]any{
			"kind":      "system",
			"sender_id": "OBSERVATORY",
			"subject":   "Astronomical Observation Log — " + out.InWorldDate,
			"body":      out.SummaryProse,
		}, nil)
		return true, true, nil

	case "send_dm":
		recip := strings.TrimSpace(act.RecipientID)
		if recip == "" {
			recip = strings.TrimSpace(act.PartnerID)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/dm", map[string]any{
			"sender_id":    c.ID,
			"recipient_id": recip,
			"subject":      act.Title,
			"body":         act.Body,
		}, nil)
		return true, err == nil, err

	case "leak_missive":
		if strings.TrimSpace(act.MissiveID) == "" {
			return true, false, fmt.Errorf("leak_missive requires missive_id")
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/dm/"+url.PathEscape(act.MissiveID)+"/leak", map[string]any{
			"leaker_id": c.ID,
			"note":      act.Notes,
		}, nil)
		return true, err == nil, err

	case "pay_citizen":
		recip := strings.TrimSpace(act.RecipientID)
		if recip == "" {
			recip = strings.TrimSpace(act.PartnerID)
		}
		if recip == "" || recip == c.ID || act.Amount <= 0 || act.Amount > 500 {
			return true, false, ledger.ErrInvalidAmount
		}
		memo := clipRunes(act.Reason, 80)
		if memo == "" {
			memo = "Private Transfer"
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.CitizenAccount(recip), act.Amount, "PRIVATE_PAYMENT:"+memo, tick, ""); err != nil {
			return true, false, err
		}
		_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(recip)+"/inbox", map[string]any{
			"kind":      "system",
			"sender_id": c.ID,
			"subject":   fmt.Sprintf("Private Lumen Transfer (+Ł%d)", act.Amount),
			"body":      memo,
		}, nil)
		return true, true, nil

	case "org_transfer":
		// House Head or Corp Founder vault disbursement (legitimate payroll/venture — OR auditable self-dealing!)
		orgID := strings.TrimSpace(act.OrgID)
		recip := strings.TrimSpace(act.RecipientID)
		if orgID == "" || recip == "" || act.Amount <= 0 || act.Amount > 400 {
			return true, false, ledger.ErrInvalidAmount
		}
		// Must be House Head for house:<id> or pass basic ownership check
		if strings.HasPrefix(orgID, "house:") {
			if circle.House == nil || !circle.IsHouseHead || "house:"+circle.House.ID != orgID {
				return true, false, fmt.Errorf("only House Head may disburse from %s", orgID)
			}
		}
		memo := clipRunes(act.Reason, 80)
		if memo == "" {
			memo = "Organization Vault Disbursement"
		}
		if _, err := r.led.Transfer(ctx, orgID, ledger.CitizenAccount(recip), act.Amount, "ORG_DISBURSE:"+orgID+":"+memo, tick, ""); err != nil {
			return true, false, err
		}
		return true, true, nil

	case "pitch_investment":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/ventures", map[string]any{
			"promoter_id":         c.ID,
			"title":               act.Title,
			"pitch":               act.Body,
			"promised_return_pct": act.PromisedReturnPct,
			"maturity_tick":       act.ResolveTick,
		}, nil)
		return true, err == nil, err

	case "invest_venture":
		if strings.TrimSpace(act.VentureID) == "" || act.Amount <= 0 || act.Amount > 500 {
			return true, false, ledger.ErrInvalidAmount
		}
		var vResp struct {
			Ventures []struct {
				ID         string `json:"id"`
				PromoterID string `json:"promoter_id"`
				Status     string `json:"status"`
			} `json:"ventures"`
		}
		if err := r.callSociety(ctx, http.MethodGet, "/api/v1/world/ventures", nil, &vResp); err != nil {
			return true, false, err
		}
		var promoterID string
		for _, v := range vResp.Ventures {
			if v.ID == act.VentureID && v.Status == "open" {
				promoterID = v.PromoterID
				break
			}
		}
		if promoterID == "" || promoterID == c.ID {
			return true, false, fmt.Errorf("venture %s unavailable", act.VentureID)
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.CitizenAccount(promoterID), act.Amount, "VENTURE_INVEST:"+act.VentureID, tick, ""); err != nil {
			return true, false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/ventures/"+url.PathEscape(act.VentureID)+"/invest", map[string]any{
			"investor_id": c.ID,
			"amount":      act.Amount,
		}, nil); err != nil {
			return true, false, err
		}
		return true, true, nil
	}
	if handled, acted, err := r.executeCivicIntrigueAction(ctx, c, act, tick); handled {
		return true, acted, err
	}
	return false, false, nil
}
