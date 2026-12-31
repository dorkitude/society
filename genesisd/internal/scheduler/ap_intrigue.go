package scheduler

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/self-governing-society/genesisd/internal/ledger"
)

// executeCivicIntrigueAction dispatches all Phase 1C intrigue, governance, trade, and expanded-item actions:
//   - Private Backrooms: open_backroom, invite_backroom, leak_backroom
//   - Penalty-Bond Compacts: propose_compact, sign_compact
//   - Anonymous Pamphlets & Private Investigations: publish_pamphlet, investigate_citizen
//   - Open Bounties (bulk items & civic tasks): post_bounty, claim_bounty
//   - Direct Barter: offer_barter, accept_barter
//   - Citizen Auctions: host_auction, bid_auction
//   - Parcel Improvements: upgrade_parcel
//   - Multi-Step Crafting & Rotating Ship Imports: craft_item, buy_ship_import
//   - Weather & Harvest Insurance: underwrite_policy, buy_policy
func (r *Runner) executeCivicIntrigueAction(ctx context.Context, c privateCitizen, act CitizenAction, tick int64) (bool, bool, error) {
	switch strings.ToLower(strings.TrimSpace(act.Action)) {
	case "open_backroom":
		topic := strings.TrimSpace(act.Topic)
		if topic == "" {
			topic = strings.TrimSpace(act.Title)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/backrooms/open", map[string]any{
			"citizen_id": c.ID,
			"topic":      topic,
			"charter":    act.Charter,
			"invite_ids": act.InviteIDs,
		}, nil)
		return true, err == nil, err

	case "invite_backroom":
		ch := strings.TrimSpace(act.Channel)
		if ch == "" {
			ch = strings.TrimSpace(act.ParlorID)
		}
		target := strings.TrimSpace(act.TargetID)
		if target == "" {
			target = strings.TrimSpace(act.RecipientID)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/backrooms/invite", map[string]any{
			"citizen_id": c.ID,
			"channel":    ch,
			"target_id":  target,
		}, nil)
		return true, err == nil, err

	case "leak_backroom":
		ch := strings.TrimSpace(act.Channel)
		if ch == "" {
			ch = strings.TrimSpace(act.ParlorID)
		}
		note := strings.TrimSpace(act.Note)
		if note == "" {
			note = strings.TrimSpace(act.Notes)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/backrooms/leak", map[string]any{
			"citizen_id": c.ID,
			"channel":    ch,
			"note":       note,
		}, nil)
		return true, err == nil, err

	case "propose_compact", "create_compact":
		bond := act.BondCredits
		if bond <= 0 {
			bond = act.Amount
		}
		if bond < 10 {
			bond = 25
		}
		if bond > 500 {
			bond = 500
		}
		terms := strings.TrimSpace(act.Terms)
		if terms == "" {
			terms = strings.TrimSpace(act.Body)
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, bond, "COMPACT_BOND_ESCROW", tick, ""); err != nil {
			return true, false, err
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/compacts", map[string]any{
			"citizen_id":    c.ID,
			"title":         act.Title,
			"terms":         terms,
			"rule_kind":     act.RuleKind,
			"rule_target":   act.RuleTarget,
			"rule_value":    act.RuleValue,
			"bond_credits":  bond,
			"duration_days": act.DurationDays,
		}, nil)
		if err != nil {
			_, _ = r.led.Transfer(ctx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), bond, "COMPACT_BOND_REFUND_ERR", tick, "")
			return true, false, err
		}
		return true, true, nil

	case "sign_compact":
		cid := strings.TrimSpace(act.CompactID)
		if cid == "" {
			cid = strings.TrimSpace(act.TargetID)
		}
		if cid == "" {
			return true, false, fmt.Errorf("compact_id is required")
		}
		var signed struct {
			ID          string `json:"id"`
			BondCredits int64  `json:"bond_credits"`
		}
		// Sign first to verify validity and fetch exact bond amount, then escrow!
		// Wait: verify balance first via brief or charge right after; if insufficient funds, return error cleanly.
		bal, _ := r.led.Balance(ctx, ledger.CitizenAccount(c.ID))
		if bal < 10 {
			return true, false, ledger.ErrInsufficientFunds
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/compacts/"+url.PathEscape(cid)+"/sign", map[string]any{
			"citizen_id": c.ID,
		}, &signed); err != nil {
			return true, false, err
		}
		if signed.BondCredits > 0 {
			_, _ = r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, signed.BondCredits, "COMPACT_SIGN_BOND:"+cid, tick, fmt.Sprintf("pact-sign-%s-%s", cid, c.ID))
		}
		return true, true, nil

	case "publish_pamphlet":
		const fee int64 = 15
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, fee, "ANONYMOUS_PAMPHLET_PRINT", tick, ""); err != nil {
			return true, false, err
		}
		headline := strings.TrimSpace(act.Headline)
		if headline == "" {
			headline = strings.TrimSpace(act.Title)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/pamphlets", map[string]any{
			"citizen_id": c.ID,
			"target_id":  act.TargetID,
			"headline":   headline,
			"body":       act.Body,
		}, nil)
		if err != nil {
			_, _ = r.led.Transfer(ctx, ledger.AccountTreasury, ledger.CitizenAccount(c.ID), fee, "PAMPHLET_REFUND_ERR", tick, "")
			return true, false, err
		}
		return true, true, nil

	case "investigate_citizen":
		const fee int64 = 35
		target := strings.TrimSpace(act.TargetID)
		if target == "" {
			target = strings.TrimSpace(act.RecipientID)
		}
		if target == "" {
			return true, false, fmt.Errorf("target_id is required")
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, fee, "INVESTIGATION_FEE:"+target, tick, ""); err != nil {
			return true, false, err
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/investigate", map[string]any{
			"citizen_id": c.ID,
			"target_id":  target,
		}, nil)
		if err != nil {
			_, _ = r.led.Transfer(ctx, ledger.AccountTreasury, ledger.CitizenAccount(c.ID), fee, "INVESTIGATION_REFUND_ERR", tick, "")
			return true, false, err
		}
		return true, true, nil

	case "post_bounty":
		rew := act.Amount
		if rew < 10 {
			rew = 30
		}
		if rew > 2000 {
			rew = 2000
		}
		desc := strings.TrimSpace(act.Description)
		if desc == "" {
			desc = strings.TrimSpace(act.Body)
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, rew, "BOUNTY_ESCROW", tick, ""); err != nil {
			return true, false, err
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/bounties", map[string]any{
			"citizen_id":     c.ID,
			"kind":           act.Kind,
			"item_code":      act.ItemCode,
			"qty_needed":     act.Qty,
			"title":          act.Title,
			"description":    desc,
			"reward_credits": rew,
		}, nil)
		if err != nil {
			_, _ = r.led.Transfer(ctx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), rew, "BOUNTY_REFUND_ERR", tick, "")
			return true, false, err
		}
		return true, true, nil

	case "claim_bounty":
		bid := strings.TrimSpace(act.BountyID)
		if bid == "" {
			bid = strings.TrimSpace(act.TargetID)
		}
		if bid == "" {
			return true, false, fmt.Errorf("bounty_id is required")
		}
		proof := strings.TrimSpace(act.ProofNote)
		if proof == "" {
			proof = strings.TrimSpace(act.Body)
		}
		var b struct {
			ID            string `json:"id"`
			RewardCredits int64  `json:"reward_credits"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/bounties/"+url.PathEscape(bid)+"/claim", map[string]any{
			"citizen_id": c.ID,
			"proof_note": proof,
		}, &b); err != nil {
			return true, false, err
		}
		if b.RewardCredits > 0 {
			_, _ = r.led.Transfer(ctx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), b.RewardCredits, "BOUNTY_PAYOUT:"+b.ID, tick, "bnty-pay-"+b.ID)
		}
		return true, true, nil

	case "offer_barter":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/barter", map[string]any{
			"citizen_id": c.ID,
			"offer_item": act.OfferItem,
			"offer_qty":  act.OfferQty,
			"want_item":  act.WantItem,
			"want_qty":   act.WantQty,
			"note":       act.Note,
		}, nil)
		return true, err == nil, err

	case "accept_barter":
		id := strings.TrimSpace(act.BarterID)
		if id == "" {
			id = strings.TrimSpace(act.TargetID)
		}
		if id == "" {
			return true, false, fmt.Errorf("barter_id is required")
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/barter/"+url.PathEscape(id)+"/accept", map[string]any{
			"citizen_id": c.ID,
		}, nil)
		return true, err == nil, err

	case "host_auction":
		assetCode := strings.TrimSpace(act.AssetCode)
		if assetCode == "" {
			assetCode = strings.TrimSpace(act.ItemCode)
		}
		if assetCode == "" {
			assetCode = strings.TrimSpace(act.ParcelID)
		}
		minBid := act.MinBid
		if minBid <= 0 {
			minBid = act.Amount
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/auctions", map[string]any{
			"citizen_id": c.ID,
			"asset_kind": act.AssetKind,
			"asset_code": assetCode,
			"qty":        act.Qty,
			"min_bid":    minBid,
		}, nil)
		return true, err == nil, err

	case "bid_auction":
		id := strings.TrimSpace(act.AuctionID)
		if id == "" {
			id = strings.TrimSpace(act.TargetID)
		}
		if id == "" || act.Amount <= 0 {
			return true, false, fmt.Errorf("auction_id and positive amount required")
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, act.Amount, "AUCTION_BID_ESCROW:"+id, tick, ""); err != nil {
			return true, false, err
		}
		var res struct {
			PrevBidder string `json:"prev_bidder"`
			PrevBid    int64  `json:"prev_bid"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/auctions/"+url.PathEscape(id)+"/bid", map[string]any{
			"citizen_id": c.ID,
			"amount":     act.Amount,
		}, &res); err != nil {
			_, _ = r.led.Transfer(ctx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), act.Amount, "AUCTION_BID_REFUND_ERR", tick, "")
			return true, false, err
		}
		if res.PrevBidder != "" && res.PrevBid > 0 {
			_, _ = r.led.Transfer(ctx, ledger.AccountEscrow, ledger.CitizenAccount(res.PrevBidder), res.PrevBid, "AUCTION_OUTBID_REFUND:"+id, tick, "")
		}
		return true, true, nil

	case "upgrade_parcel":
		pid := strings.TrimSpace(act.ParcelID)
		if pid == "" {
			return true, false, fmt.Errorf("parcel_id is required")
		}
		bal, _ := r.led.Balance(ctx, ledger.CitizenAccount(c.ID))
		if bal < 45 {
			return true, false, ledger.ErrInsufficientFunds
		}
		var res struct {
			Cost    int64  `json:"cost"`
			Summary string `json:"summary"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/economy/land/"+url.PathEscape(pid)+"/upgrade", map[string]any{
			"citizen_id":   c.ID,
			"upgrade_code": act.UpgradeCode,
		}, &res); err != nil {
			return true, false, err
		}
		if res.Cost > 0 {
			_, _ = r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, res.Cost, "PARCEL_UPGRADE:"+pid+":"+act.UpgradeCode, tick, "")
		}
		return true, true, nil

	case "craft_item":
		code := strings.TrimSpace(act.ItemCode)
		if code == "" {
			code = strings.TrimSpace(act.ShopCode)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/items/craft", map[string]any{
			"citizen_id": c.ID,
			"item_code":  code,
		}, nil)
		return true, err == nil, err

	case "buy_ship_import":
		code := strings.TrimSpace(act.ItemCode)
		if code == "" {
			code = strings.TrimSpace(act.ShopCode)
		}
		var def struct {
			Code      string `json:"code"`
			BaseValue int64  `json:"base_value"`
		}
		// Charge base price after verifying availability (or pre-check balance >= 25)
		bal, _ := r.led.Balance(ctx, ledger.CitizenAccount(c.ID))
		if bal < 25 {
			return true, false, ledger.ErrInsufficientFunds
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/items/ship-import", map[string]any{
			"citizen_id": c.ID,
			"item_code":  code,
		}, &def); err != nil {
			return true, false, err
		}
		if def.BaseValue > 0 {
			_, _ = r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, def.BaseValue, "SHIP_IMPORT:"+def.Code, tick, "")
		}
		return true, true, nil

	case "underwrite_policy":
		payout := act.PayoutCredits
		if payout <= 0 {
			payout = act.Amount
		}
		if payout < 10 || payout > 500 {
			return true, false, ledger.ErrInvalidAmount
		}
		prem := act.PremiumCredits
		if prem < 2 {
			prem = max(2, payout/5)
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, payout, "WEATHER_POLICY_COLLATERAL", tick, ""); err != nil {
			return true, false, err
		}
		targetTick := act.TargetTick
		if targetTick <= 0 {
			targetTick = act.TargetDay
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/insurance/underwrite", map[string]any{
			"citizen_id":      c.ID,
			"trigger_weather": act.TriggerWeather,
			"target_tick":     targetTick,
			"premium_credits": prem,
			"payout_credits":  payout,
		}, nil)
		if err != nil {
			_, _ = r.led.Transfer(ctx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), payout, "WEATHER_POLICY_REFUND_ERR", tick, "")
			return true, false, err
		}
		return true, true, nil

	case "buy_policy":
		pid := strings.TrimSpace(act.PolicyID)
		if pid == "" {
			pid = strings.TrimSpace(act.TargetID)
		}
		if pid == "" {
			return true, false, fmt.Errorf("policy_id is required")
		}
		var wp struct {
			ID             string `json:"id"`
			UnderwriterID  string `json:"underwriter_id"`
			PremiumCredits int64  `json:"premium_credits"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/insurance/"+url.PathEscape(pid)+"/buy", map[string]any{
			"citizen_id": c.ID,
		}, &wp); err != nil {
			return true, false, err
		}
		if wp.PremiumCredits > 0 && wp.UnderwriterID != "" {
			_, _ = r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.CitizenAccount(wp.UnderwriterID), wp.PremiumCredits, "WEATHER_POLICY_PREMIUM:"+wp.ID, tick, "wpol-prem-"+wp.ID)
		}
		return true, true, nil
	}
	return false, false, nil
}
