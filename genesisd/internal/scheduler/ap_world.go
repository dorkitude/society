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
	apBudget          int
	apSpent           int
	visitedNPCShop    bool
	visitedMarket     bool
	visitedDock       bool
	peerReviewedToday bool
	wroteDiaryToday   bool
	chatSentToday     int
	cloudCoverPct     int
	weather           dayWeatherCtx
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
// Traveling to NPC Shops, Farmers'/Craft Market, or the 7-day Merchant Ship Dock costs 1 AP
// the FIRST time that Day, then 0 AP for every subsequent transaction at that venue!
func actionAPCost(act CitizenAction, sess *daySession) (cost int, markVenue func()) {
	a := strings.ToLower(strings.TrimSpace(act.Action))
	switch a {
	case "", "noop", "eat_pack":
		return 0, nil
	case "write_diary":
		// Evening diary reflection is 0 AP (free once per Day!) to strongly reward candid journaling!
		return 0, func() { sess.wroteDiaryToday = true }
	case "chat_post", "post_parlor", "send_chat", "parlor_message":
		// Public chat room messages cost 0 AP (up to 10 free messages per turn!)
		return 0, func() { sess.chatSentToday++ }

	// Travel-once venues (1 AP travel, 0 AP per transaction!)
	case "buy_shop", "dine", "eat", "feast", "buy_item", "buy_potion", "rent_tool", "book_tool":
		if sess.visitedNPCShop {
			return 0, nil
		}
		return 1, func() { sess.visitedNPCShop = true }
	case "buy_farm_food", "buy_goods", "sell_goods":
		if sess.visitedMarket {
			return 0, nil
		}
		return 1, func() { sess.visitedMarket = true }
	case "sell_to_ship":
		if sess.visitedDock {
			return 0, nil
		}
		return 1, func() { sess.visitedDock = true }

	// 1 AP quick civic, social, backroom, land & journal actions
	case "send_dm", "pay_citizen", "org_transfer", "set_opinion", "endorse_argument",
		"read_charter", "read_bill", "search_archives", "rag_search",
		"update_journal", "update_worldview", "update_working_memory",
		"set_land_terms", "lease_land", "buy_land", "post_errand", "attend_party",
		"skin_game", "buy_ad", "crowdfund_bill", "request_extension", "withdraw_bill",
		"open_channel", "open_parlor", "moderate_channel", "moderate_parlor":
		return 1, nil

	// 2 AP craft, labor, foraging, fishing, hunting, farming, stargazing (long-use!), hangouts & debate
	case "post_argument", "review_scroll", "create_listing", "buy_listing",
		"craft_arrows", "go_hunting", "tan_leather", "craft_garment", "go_fishing", "go_foraging",
		"labor_shift", "farm_harvest", "stargaze", "hangout", "hire_architect",
		"joint_research", "cosponsor_bill", "pitch_investment", "invest_venture", "leak_missive",
		"consult_great_library", "library_research", "brave_search",
		"open_prediction_market", "place_bet", "resolve_market",
		"house_grant", "improve_household", "propose_org_action", "debate_org_proposal", "decide_org_proposal":
		return 2, nil

	// 3 AP major undertakings (new bills, founding companies, running a rich citizen's errand)
	case "propose_charter", "propose_bill", "charter_corporation", "run_errand":
		return 3, nil

	// 4 AP social spectacle (Host a Party!)
	case "host_party":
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

	case "sell_to_ship":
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
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/world/ship/sell", map[string]any{
			"citizen_id": c.ID,
			"item_code":  act.ItemCode,
			"qty":        qty,
		}, &out); err != nil {
			return true, false, err
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		if out.NetPayout > 0 {
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountPortTrade, ledger.CitizenAccount(c.ID), out.NetPayout, "SHIP_EXPORT_SALE:"+out.ItemCode, tick, "")
		}
		if out.Tax > 0 {
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountPortTrade, ledger.AccountTreasury, out.Tax, "CIVIC_EXPORT_TAX:"+out.ItemCode, tick, "")
		}
		cancel()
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
	return false, false, nil
}
