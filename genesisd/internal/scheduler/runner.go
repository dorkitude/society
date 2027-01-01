package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/contractors"
	"github.com/self-governing-society/genesisd/internal/divine"
	"github.com/self-governing-society/genesisd/internal/ledger"
	"github.com/self-governing-society/genesisd/internal/llm"
	"github.com/self-governing-society/genesisd/internal/search"
	"github.com/self-governing-society/genesisd/internal/watchdog"
	"github.com/self-governing-society/genesisd/internal/weather"
)

// SocietyHTTPError distinguishes definitive HTTP status rejections (safe to refund escrow)
// from ambiguous client timeouts where society may already have committed.
type SocietyHTTPError struct {
	Method     string
	Path       string
	StatusCode int
	Body       string
}

func (e *SocietyHTTPError) Error() string {
	return fmt.Sprintf("society %s %s HTTP %d: %s", e.Method, e.Path, e.StatusCode, e.Body)
}

func isDefinitiveRejection(err error) bool {
	var he *SocietyHTTPError
	return errors.As(err, &he) && he.StatusCode >= 400 && he.StatusCode < 500
}

// CitizenAction is the structured JSON turn output returned by a waking citizen.
type CitizenAction struct {
	Action string `json:"action"` // noop | propose_bill | post_argument | endorse_argument | set_opinion | request_extension | crowdfund_bill | create_listing | buy_listing | buy_ad | buy_potion | brave_search | rag_search | read_bill | update_worldview | update_working_memory

	// Bill / Debate fields
	BillID           string   `json:"bill_id,omitempty"`
	ParentID         string   `json:"parent_id,omitempty"`
	NodeID           string   `json:"node_id,omitempty"`
	Title            string   `json:"title,omitempty"`
	Summary          string   `json:"summary,omitempty"`
	SpecMD           string   `json:"spec_md,omitempty"`
	BillType         string   `json:"bill_type,omitempty"`
	EstimatedCredits int64    `json:"estimated_credits,omitempty"`
	FundingSource    string   `json:"funding_source,omitempty"`
	FundingDetail    string   `json:"funding_detail,omitempty"`
	DebateTicks      int64    `json:"debate_ticks,omitempty"`
	Kind             string   `json:"kind,omitempty"`
	Body             string   `json:"body,omitempty"`
	Citations        []string `json:"citations,omitempty"`

	// Opinion State Machine fields
	Stance           string  `json:"stance,omitempty"`
	CruxCondition    string  `json:"crux_condition,omitempty"`
	Confidence       float64 `json:"confidence,omitempty"`
	TriggeringNodeID string  `json:"triggering_node_id,omitempty"`
	Rationale        string  `json:"rationale,omitempty"`
	CruxSatisfied    bool    `json:"crux_satisfied,omitempty"`

	// Market / Ads / Potions / Library / Corporations / Predictions / Memory fields
	ListingID      string          `json:"listing_id,omitempty"`
	Description    string          `json:"description,omitempty"`
	Content        string          `json:"content,omitempty"`
	PriceCredits   int64           `json:"price_credits,omitempty"`
	Headline       string          `json:"headline,omitempty"`
	Amount         int64           `json:"amount,omitempty"`
	DurationTicks  int64           `json:"duration_ticks,omitempty"`
	PotionKind     string          `json:"potion_kind,omitempty"`
	Query          string          `json:"query,omitempty"`
	WorldviewMD    string          `json:"worldview_md,omitempty"`
	PaidReflection bool            `json:"paid_reflection,omitempty"`
	WorkingMemory  json.RawMessage `json:"working_memory,omitempty"`

	// Private Corporations & Prediction Market fields (active once the society passes enabling World Charters!)
	CorpName       string `json:"corp_name,omitempty"`
	CorpPurpose    string `json:"corp_purpose,omitempty"`
	CorpID         string `json:"corp_id,omitempty"`
	InitialCapital int64  `json:"initial_capital,omitempty"`
	MarketID       string `json:"market_id,omitempty"`
	Question       string `json:"question,omitempty"`
	Category       string `json:"category,omitempty"` // e.g. "weather" | "governance" | "economy"
	ResolveTick    int64  `json:"resolve_tick,omitempty"`
	Side           string `json:"side,omitempty"`    // "yes" | "no"
	Outcome        string `json:"outcome,omitempty"` // "yes" | "no"

	// Academic Peer-Review & House Patronage fields
	Verdict     string `json:"verdict,omitempty"`      // "verified" | "needs_revision"
	Notes       string `json:"notes,omitempty"`        // peer-review evaluation notes
	RecipientID string `json:"recipient_id,omitempty"` // target citizen for house_grant / grant_org_equity
	Reason      string `json:"reason,omitempty"`       // purpose of house_grant

	// Social Flourishing, 1:1 Joint Projects, Personal Diary, Business Equity & Top-Down Organization Proposals
	PartnerID  string `json:"partner_id,omitempty"`  // 1:1 collaborator for joint_research
	SharesBPS  int64  `json:"shares_bps,omitempty"`  // equity basis points (100 = 1%, 2000 = 20%)
	OrgID      string `json:"org_id,omitempty"`      // "house:<id>" or "corp:<id>"
	ProposalID string `json:"proposal_id,omitempty"` // internal org proposal ID
	Decision   string `json:"decision,omitempty"`    // "approved" | "vetoed"
	Mood       string `json:"mood,omitempty"`        // optional diary mood (e.g. "reflective", "hopeful", "restless")

	// Eating & Drinking (Sustenance -> Mood/Vitality & 1:1 Shared Meals)
	Meal        string `json:"meal,omitempty"`         // hearth_stew | artisan_tea | tavern_ale | spiced_wine | fine_feast
	CompanionID string `json:"companion_id,omitempty"` // optional friend to share a meal with

	// Clothes/Possessions, Opaque 10-Dim Households & Special Always-In-Context Journal Pages
	ItemCode    string `json:"item_code,omitempty"`    // vanity or rare mild stat-increasing wearable
	HouseID     string `json:"house_id,omitempty"`     // household ID for improve_household / hire_architect
	UpgradeCode string `json:"upgrade_code,omitempty"` // household improvement project code
	ArchitectID string `json:"architect_id,omitempty"` // architect citizen hired for blueprint consultation
	Page        string `json:"page,omitempty"`         // "world_model" | "todo"

	// Core NPC Shops (limited stock + supply/demand), Landowners/Rent/Sales & P2P Farming
	ShopCode   string `json:"shop_code,omitempty"`    // scarce NPC shop item code
	ParcelID   string `json:"parcel_id,omitempty"`    // arable land parcel ID
	RentPerDay int64  `json:"rent_per_day,omitempty"` // daily rent charged by landowner
	ForSale    bool   `json:"for_sale,omitempty"`     // whether landowner lists parcel for sale
	SalePrice  int64  `json:"sale_price,omitempty"`   // land parcel purchase price
	FoodName   string `json:"food_name,omitempty"`    // P2P farm harvest food name
	UnitPrice  int64  `json:"unit_price,omitempty"`   // P2P farm food / goods unit price

	// 8-AP Multi-Action World Systems (Crafts, Ship, Errands, Parties, Astronomy, Private DMs & Ventures)
	Qty               int    `json:"qty,omitempty"`
	ErrandID          string `json:"errand_id,omitempty"`
	EventID           string `json:"event_id,omitempty"`
	MissiveID         string `json:"missive_id,omitempty"`
	VentureID         string `json:"venture_id,omitempty"`
	PromisedReturnPct int    `json:"promised_return_pct,omitempty"`

	// Built-In Multi-Channel Public Chat Rooms (FREE to read, 0 AP up to 10 messages/turn!)
	Channel   string `json:"channel,omitempty"`
	ParlorID  string `json:"parlor_id,omitempty"`
	Message   string `json:"message,omitempty"`
	Topic     string `json:"topic,omitempty"`
	Charter   string `json:"charter,omitempty"`
	TargetID  string `json:"target_id,omitempty"`
	ModAction string `json:"mod_action,omitempty"`

	// Forward-Booked Single-Day Rental Tools (Must be reserved 1 or 2 Days in advance!)
	ToolCode   string `json:"tool_code,omitempty"`
	TargetDay  int64  `json:"target_day,omitempty"`
	TargetTick int64  `json:"target_tick,omitempty"`

	// Stardew Life-Sim, PG Romance, Pets, Community Bundles, Time Capsules & Expansion Pack #2 Loot
	BundleCode string `json:"bundle_code,omitempty"`
	Species    string `json:"species,omitempty"`
	PetName    string `json:"pet_name,omitempty"`
	GiftCode   string `json:"gift_code,omitempty"`
	Vows       string `json:"vows,omitempty"`
	Letter     string `json:"letter,omitempty"`
	Note       string `json:"note,omitempty"`
	LockerID   string `json:"locker_id,omitempty"`
	SeriesCode string `json:"series_code,omitempty"`
	EntryID    string `json:"entry_id,omitempty"`
	CafeID     string `json:"cafe_id,omitempty"`
	CafeName     string `json:"cafe_name,omitempty"`
	ArtForm      string `json:"art_form,omitempty"`
	RouteCode    string `json:"route_code,omitempty"`
	CaravanID    string `json:"caravan_id,omitempty"`
	WingCode     string `json:"wing_code,omitempty"`
	CommissionID string `json:"commission_id,omitempty"`

	// Charlie Munger & Edward de Bono Thinking Rooms + Open Challenges / Solution Proposals
	RoleCode          string `json:"role_code,omitempty"`
	Analysis          string `json:"analysis,omitempty"`
	TransparentStance string `json:"transparent_stance,omitempty"`
	ChallengeID       string `json:"challenge_id,omitempty"`

	// Phase 1C Intrigue, Governance, Trade & Expanded-Item Actions
	InviteIDs      []string `json:"invite_ids,omitempty"`
	Terms          string   `json:"terms,omitempty"`
	RuleKind       string   `json:"rule_kind,omitempty"`
	RuleTarget     string   `json:"rule_target,omitempty"`
	RuleValue      int64    `json:"rule_value,omitempty"`
	BondCredits    int64    `json:"bond_credits,omitempty"`
	DurationDays   int64    `json:"duration_days,omitempty"`
	CompactID      string   `json:"compact_id,omitempty"`
	BountyID       string   `json:"bounty_id,omitempty"`
	ProofNote      string   `json:"proof_note,omitempty"`
	OfferItem      string   `json:"offer_item,omitempty"`
	OfferQty       int      `json:"offer_qty,omitempty"`
	WantItem       string   `json:"want_item,omitempty"`
	WantQty        int      `json:"want_qty,omitempty"`
	BarterID       string   `json:"barter_id,omitempty"`
	AssetKind      string   `json:"asset_kind,omitempty"`
	AssetCode      string   `json:"asset_code,omitempty"`
	AuctionID      string   `json:"auction_id,omitempty"`
	MinBid         int64    `json:"min_bid,omitempty"`
	TriggerWeather string   `json:"trigger_weather,omitempty"`
	PremiumCredits int64    `json:"premium_credits,omitempty"`
	PayoutCredits  int64    `json:"payout_credits,omitempty"`
	PolicyID       string   `json:"policy_id,omitempty"`
}

// TickSummary reports what occurred during a single global society tick (Day).
type TickSummary struct {
	Tick              int64
	CitizensWoken     int
	ChronoBonusWakes  int
	ActionsExecuted   int
	BillsResolved     int
	ContractorsMerged int
	SRERecoveries     int
	Errors            []string
}

// Runner drives a society's global tick clock (4 ticks/day default), runtime SRE recovery,
// escrow-safe citizen actions, Chrono-Tonic bonus wakes, and Kimi+GLM contractor execution.
type Runner struct {
	cfg          config.Config
	led          *ledger.Ledger
	llmCl        llm.Client
	searcher     search.Searcher
	orch         *contractors.Orchestrator
	sup          *watchdog.Supervisor
	weatherOr    *weather.Oracle
	divineCl     *divine.Client
	httpClient   *http.Client
	mu           sync.Mutex
	prCounter       int
	execAttempts    map[string]int
	MaxParallel     int
	MaxWakesPerTick int
	Logger          *log.Logger
}

// NewRunner constructs a society tick runner.
func NewRunner(cfg config.Config, led *ledger.Ledger, llmCl llm.Client, searcher search.Searcher, orch *contractors.Orchestrator) *Runner {
	tr := &http.Transport{
		MaxIdleConns:        64,
		MaxIdleConnsPerHost: 32,
		MaxConnsPerHost:     32,
		IdleConnTimeout:     60 * time.Second,
	}
	return &Runner{
		cfg:          cfg,
		led:          led,
		llmCl:        llmCl,
		searcher:     searcher,
		orch:         orch,
		divineCl:     divine.New(""),
		httpClient:   &http.Client{Timeout: 25 * time.Second, Transport: tr},
		execAttempts: map[string]int{},
		MaxParallel:  20,
		Logger:       log.Default(),
	}
}

// SetSupervisor attaches the Watchdog Supervisor so Runner detects runtime crashes and triggers SRE recovery.
func (r *Runner) SetSupervisor(sup *watchdog.Supervisor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sup = sup
}

// SetWeatherOracle attaches the society's hidden real-world weather oracle (secret coordinates -> in-world sky report).
func (r *Runner) SetWeatherOracle(o *weather.Oracle) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.weatherOr = o
}

// EnsureHealthyOrRecover checks society's live health before a tick; if society crashed at runtime,
// attempts restart/rollback and wakes Kimi K + GLM SRE contractors using the 5% SRE budget reserve.
func (r *Runner) EnsureHealthyOrRecover(ctx context.Context) (recovered bool, err error) {
	r.mu.Lock()
	sup := r.sup
	r.mu.Unlock()
	if sup == nil {
		return false, nil
	}
	if sup.IsRunning() && sup.HealthCheck(ctx) == nil {
		return false, nil
	}

	r.Logger.Printf("SRE ALERT: society unhealthy or exited at runtime; attempting watchdog restart/recovery")
	if startErr := sup.Start(ctx); startErr == nil {
		return true, nil
	}

	// Restart failed -> assemble CrashReport and wake Kimi K + GLM SRE contractors!
	head, _ := watchdog.HeadCommit(r.cfg.SocietyForkDir)
	report := &watchdog.CrashReport{
		FailedCommit:   head,
		RolledBackTo:   sup.LastGoodCommit(),
		Phase:          "runtime_crash",
		ErrorMessage:   "society crashed at runtime and failed direct restart",
		CapturedOutput: sup.CapturedLogs(),
		OccurredAt:     time.Now().UTC(),
	}
	if r.orch == nil {
		return false, fmt.Errorf("society crashed and no SRE contractor orchestrator configured")
	}
	_, sreErr := r.orch.ExecuteJob(ctx, contractors.JobInput{
		JobID:         fmt.Sprintf("sre-%d", time.Now().Unix()),
		Title:         "Emergency SRE Crash Hotfix",
		SpecMD:        "Investigate the runtime crash in society, fix the root cause with a regression test, and restore /healthz.",
		IsSREIncident: true,
		CrashReport:   report,
	})
	if sreErr != nil {
		return false, fmt.Errorf("SRE contractor recovery failed: %w", sreErr)
	}
	return true, nil
}

// RunTick executes one complete society tick (Day).
func (r *Runner) RunTick(ctx context.Context) (TickSummary, error) {
	var sum TickSummary

	// 0a. Enforce hard daily USD spend ceiling if configured (guards against exceeding daily API limits).
	if r.cfg.DailyBudgetUSD > 0 {
		todayUTC := time.Now().UTC().Format("2006-01-02")
		if spentMicro, derr := r.led.DailySpendMicroUSD(ctx, todayUTC); derr == nil {
			capMicro := int64(r.cfg.DailyBudgetUSD * float64(config.MicroUSDPerDollar))
			if spentMicro >= capMicro {
				return sum, fmt.Errorf("daily USD budget ceiling reached for %s ($%.2f / $%.2f)", todayUTC, float64(spentMicro)/1e6, r.cfg.DailyBudgetUSD)
			}
		}
	}

	// 0b. Live SRE health check & auto-recovery before touching society.
	if rec, err := r.EnsureHealthyOrRecover(ctx); err != nil {
		return sum, fmt.Errorf("sre recovery failed: %w", err)
	} else if rec {
		sum.SRERecoveries++
	}

	// 1. Advance global tick and collect newly resolved bills.
	var advResp struct {
		CurrentTick int64 `json:"current_tick"`
		Resolutions []struct {
			Bill struct {
				ID             string `json:"id"`
				ProposerID     string `json:"proposer_id"`
				Title          string `json:"title"`
				SpecMD         string `json:"spec_md"`
				BillType       string `json:"bill_type"`
				Status         string `json:"status"`
				DepositCredits int64  `json:"deposit_credits"`
				IsDivineDecree bool   `json:"is_divine_decree"`
			} `json:"Bill"`
			Passed      bool `json:"Passed"`
			BurnDeposit bool `json:"BurnDeposit"`
		} `json:"resolutions"`
	}
	if err := r.callSociety(ctx, http.MethodPost, "/internal/v1/ticks/advance", nil, &advResp); err != nil {
		return sum, fmt.Errorf("advance tick: %w", err)
	}
	tick := advResp.CurrentTick
	sum.Tick = tick
	sum.BillsResolved = len(advResp.Resolutions)

	// 2. Settle deposits out of dedicated ESCROW (never drained by UBI!) and pay passed-bill rewards.
	for _, res := range advResp.Resolutions {
		b := res.Bill
		if b.DepositCredits > 0 && b.ProposerID != "" && b.ProposerID != "GOD" {
			var depErr error
			if res.BurnDeposit {
				_, depErr = r.led.Transfer(ctx, ledger.AccountEscrow, ledger.AccountSinkCompute, b.DepositCredits, "DEPOSIT_BURNED:"+b.ID, tick, "dep-burn-"+b.ID)
			} else {
				_, depErr = r.led.Transfer(ctx, ledger.AccountEscrow, ledger.CitizenAccount(b.ProposerID), b.DepositCredits, "DEPOSIT_REFUND:"+b.ID, tick, "dep-refund-"+b.ID)
			}
			if depErr != nil && !errors.Is(depErr, ledger.ErrDuplicateIdemKey) {
				sum.Errors = append(sum.Errors, fmt.Sprintf("deposit settle %s: %v", b.ID, depErr))
			}
		}
		if res.Passed && b.ProposerID != "" && b.ProposerID != "GOD" && r.cfg.PassedBillReward > 0 {
			if _, rewErr := r.led.Transfer(ctx, ledger.AccountTreasury, ledger.CitizenAccount(b.ProposerID), r.cfg.PassedBillReward, "PASSED_BILL_REWARD:"+b.ID, tick, "bill-reward-"+b.ID); rewErr != nil && !errors.Is(rewErr, ledger.ErrDuplicateIdemKey) && !errors.Is(rewErr, ledger.ErrInsufficientFunds) {
				sum.Errors = append(sum.Errors, fmt.Sprintf("reward %s: %v", b.ID, rewErr))
			}
		}
	}

	// 2b. Settle merit-gated Academy Chairs & House Retainers (paid ONLY when worker was active since last payout).
	var dueRetResp struct {
		Retainers []struct {
			ID            string `json:"id"`
			PatronAccount string `json:"patron_account"`
			PatronName    string `json:"patron_name"`
			WorkerID      string `json:"worker_id"`
			Title         string `json:"title"`
			AmountCredits int64  `json:"amount_credits"`
			LastPaidTick  int64  `json:"last_paid_tick"`
		} `json:"retainers"`
	}
	if err := r.callSociety(ctx, http.MethodGet, "/internal/v1/retainers/due", nil, &dueRetResp); err == nil {
		for _, ret := range dueRetResp.Retainers {
			if ret.AmountCredits <= 0 || ret.PatronAccount == "" || ret.WorkerID == "" {
				continue
			}
			// Key idempotency on LastPaidTick so a transient MarkRetainerPaid error can never double-pay on tick+1!
			idem := fmt.Sprintf("retainer:%s:since:%d", ret.ID, ret.LastPaidTick)
			_, terr := r.led.Transfer(ctx, ret.PatronAccount, ledger.CitizenAccount(ret.WorkerID), ret.AmountCredits, "RETAINER:"+ret.Title, tick, idem)
			if terr == nil || errors.Is(terr, ledger.ErrDuplicateIdemKey) {
				_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/retainers/"+url.PathEscape(ret.ID)+"/paid", map[string]int64{"tick": tick}, nil)
			}
		}
	}

	// 3. Load active citizens & distribute idempotent Civic UBI (or subsistence floor for large republics > 30 citizens).
	var citResp struct {
		Citizens []privateCitizen `json:"citizens"`
	}
	if err := r.callSociety(ctx, http.MethodGet, "/internal/v1/citizens?active=true", nil, &citResp); err != nil {
		return sum, fmt.Errorf("list active citizens: %w", err)
	}
	if r.cfg.UBIPerTick > 0 {
		largeRepublic := len(citResp.Citizens) > 30
		for _, c := range citResp.Citizens {
			amt := r.cfg.UBIPerTick
			reason := "CIVIC_UBI"
			if largeRepublic {
				// In a large republic, legacy UBI acted as a Ł2 subsistence floor for low-Lumen citizens (<Ł40),
				// so citizens earn real wealth through scholarship, retainers, broadsheets, audits, and markets!
				bal, berr := r.led.Balance(ctx, ledger.CitizenAccount(c.ID))
				if berr != nil || bal >= 40 {
					continue
				}
				amt = 2
				reason = "SUBSISTENCE_FLOOR"
			}
			_, err := r.led.Transfer(ctx, ledger.AccountTreasury, ledger.CitizenAccount(c.ID), amt, reason, tick, fmt.Sprintf("ubi:%s:%d", c.ID, tick))
			if err != nil && !errors.Is(err, ledger.ErrDuplicateIdemKey) && !errors.Is(err, ledger.ErrInsufficientFunds) {
				sum.Errors = append(sum.Errors, fmt.Sprintf("ubi %s: %v", c.ID, err))
			}
		}
	}

	// 3b. Daily Core Economy Maintenance: restock/reprice scarce NPC shops by supply & demand,
	// advance forward-booked rental tools (activate today's & expire unused past rentals),
	// ensure arable land parcels are seeded to born-rich landowners, and collect daily Land Rent!
	_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/economy/shops/reprice", nil, nil)
	_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/world/tools/advance", nil, nil)
	_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/thinking-rooms/seed-open", nil, nil)
	_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/life/advance-aging", nil, nil)
	var lockSettle struct {
		Settled []struct {
			LockerID   string `json:"LockerID"`
			WinnerID   string `json:"WinnerID"`
			WinningBid int64  `json:"WinningBid"`
		} `json:"settled"`
	}
	if r.callSociety(ctx, http.MethodPost, "/internal/v1/loot/lockers/advance", nil, &lockSettle) == nil {
		for _, sl := range lockSettle.Settled {
			if sl.WinningBid > 0 {
				_, _ = r.led.Transfer(ctx, ledger.AccountEscrow, ledger.AccountTreasury, sl.WinningBid, "MYSTERY_LOCKER_WIN:"+sl.LockerID, tick, "locker-win-"+sl.LockerID)
			}
		}
	}
	var socialAdvance struct {
		Payouts []struct {
			CitizenID string `json:"citizen_id"`
			Amount    int64  `json:"amount"`
			Reason    string `json:"reason"`
			IdemKey   string `json:"idem_key"`
		} `json:"payouts"`
	}
	if r.callSociety(ctx, http.MethodPost, "/internal/v1/social/advance", nil, &socialAdvance) == nil {
		for _, p := range socialAdvance.Payouts {
			if p.CitizenID != "" && p.Amount > 0 {
				_, _ = r.led.Transfer(ctx, ledger.AccountTreasury, ledger.CitizenAccount(p.CitizenID), p.Amount, p.Reason, tick, p.IdemKey)
			}
		}
	}
	var heritageAdvance struct {
		Payouts []struct {
			CitizenID string `json:"citizen_id"`
			Amount    int64  `json:"amount"`
			Reason    string `json:"reason"`
			IdemKey   string `json:"idem_key"`
		} `json:"payouts"`
	}
	if r.callSociety(ctx, http.MethodPost, "/internal/v1/heritage/advance", nil, &heritageAdvance) == nil {
		for _, p := range heritageAdvance.Payouts {
			if p.CitizenID != "" && p.Amount > 0 {
				_, _ = r.led.Transfer(ctx, ledger.AccountTreasury, ledger.CitizenAccount(p.CitizenID), p.Amount, p.Reason, tick, p.IdemKey)
			}
		}
	}
	var festAdvance struct {
		Payouts []struct {
			CitizenID string `json:"citizen_id"`
			Amount    int64  `json:"amount"`
			Reason    string `json:"reason"`
			IdemKey   string `json:"idem_key"`
		} `json:"payouts"`
	}
	if r.callSociety(ctx, http.MethodPost, "/internal/v1/festival/advance", nil, &festAdvance) == nil {
		for _, p := range festAdvance.Payouts {
			if p.CitizenID != "" && p.Amount > 0 {
				_, _ = r.led.Transfer(ctx, ledger.AccountTreasury, ledger.CitizenAccount(p.CitizenID), p.Amount, p.Reason, tick, p.IdemKey)
			}
		}
	}
	_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/grand/advance", nil, nil)
	var dueRentsResp struct {
		Rents []struct {
			ParcelID   string `json:"parcel_id"`
			ParcelName string `json:"parcel_name"`
			TenantID   string `json:"tenant_id"`
			OwnerID    string `json:"owner_id"`
			RentPerDay int64  `json:"rent_per_day"`
		} `json:"rents"`
	}
	if err := r.callSociety(ctx, http.MethodGet, "/internal/v1/economy/land/rents-due", nil, &dueRentsResp); err == nil {
		for _, rent := range dueRentsResp.Rents {
			if rent.RentPerDay <= 0 || rent.TenantID == "" || rent.OwnerID == "" || rent.TenantID == rent.OwnerID {
				continue
			}
			idem := fmt.Sprintf("land-rent:%s:%d", rent.ParcelID, tick)
			_, rerr := r.led.Transfer(ctx, ledger.CitizenAccount(rent.TenantID), ledger.CitizenAccount(rent.OwnerID), rent.RentPerDay, "LAND_RENT:"+rent.ParcelID, tick, idem)
			if rerr == nil || errors.Is(rerr, ledger.ErrDuplicateIdemKey) {
				_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/economy/land/"+url.PathEscape(rent.ParcelID)+"/rent-settled", map[string]bool{"evicted": false}, nil)
			} else if errors.Is(rerr, ledger.ErrInsufficientFunds) {
				_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/economy/land/"+url.PathEscape(rent.ParcelID)+"/rent-settled", map[string]bool{"evicted": true}, nil)
				_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(rent.TenantID)+"/inbox", map[string]any{
					"kind":      "system",
					"sender_id": rent.OwnerID,
					"subject":   "Land Lease Eviction: " + rent.ParcelName,
					"body":      fmt.Sprintf("You could not pay the daily rent of %d for %s on Day %d, so the lease has ended.", rent.RentPerDay, rent.ParcelName, tick),
				}, nil)
			}
		}
	}

	// Daily Land Tax (Ł1/day per 25 owned arable parcels, min Ł1 -> Treasury) aggregated per landowner
	// so mega-estates (up to 180 parcels) pay proportional taxes in one clean double-entry transfer per Day!
	var taxLandResp struct {
		Parcels []struct {
			ID      string `json:"id"`
			OwnerID string `json:"owner_id"`
		} `json:"parcels"`
	}
	if err := r.callSociety(ctx, http.MethodGet, "/api/v1/economy/land", nil, &taxLandResp); err == nil {
		parcelsByOwner := make(map[string]int64)
		for _, lp := range taxLandResp.Parcels {
			if lp.OwnerID != "" {
				parcelsByOwner[lp.OwnerID]++
			}
		}
		ownerIDs := make([]string, 0, len(parcelsByOwner))
		for oid := range parcelsByOwner {
			ownerIDs = append(ownerIDs, oid)
		}
		sort.Strings(ownerIDs)
		for _, oid := range ownerIDs {
			cnt := parcelsByOwner[oid]
			taxAmt := (cnt + 24) / 25 // ceil(cnt / 25), min 1
			_, _ = r.led.Transfer(ctx, ledger.CitizenAccount(oid), ledger.AccountTreasury, taxAmt, fmt.Sprintf("CIVIC_LAND_TAX:%d_parcels", cnt), tick, fmt.Sprintf("land-tax:%s:%d", oid, tick))
		}
	}

	// 3c. Sample the society's procedural seasonal climate model for this Day
	// plus yesterday (for post-rain wild-forage bloom) and Day+1/+2 (for uncertain Barometer Outlook).
	socName := strings.TrimSpace(r.cfg.SocietyName)
	if socName == "" {
		socName = "the Republic"
	}
	skyReport := fmt.Sprintf("Weather Tower [Day %d]: Clear and calm skies over %s [CLEAR DAY — Wild Foraging OPEN].", tick, socName)
	dayW := dayWeatherCtx{isClearDay: true, cloudCoverPct: 15, windMPH: 5.0}
	r.mu.Lock()
	wo := r.weatherOr
	r.mu.Unlock()
	if wo != nil {
		if obs, werr := wo.ForDay(ctx, tick); werr == nil {
			prevObs, _ := wo.ForDay(ctx, max(1, tick-1))
			plus1Obs, _ := wo.ForDay(ctx, tick+1)
			plus2Obs, _ := wo.ForDay(ctx, tick+2)
			skyReport = weather.FormatForDayWithOutlook(tick, obs, prevObs, plus1Obs, plus2Obs)
			dayW = dayWeatherCtx{
				isClearDay:     obs.IsClearDay(),
				isRainy:        obs.IsRainyDay(),
				isOvercast:     !obs.IsClearDay() && !obs.IsRainyDay(),
				afterRainBloom: prevObs.IsRainyDay() && obs.IsClearDay(),
				windMPH:        obs.WindMPH,
				cloudCoverPct:  obs.CloudCoverPct,
			}
		}
	}

	// 3d. Settle Penalty-Bond Compacts, Citizen Auctions, Weather Insurance Policies & Expired Bounties.
	var intrigueAdv struct {
		Settlements []struct {
			FromAccount string `json:"from_account"`
			ToAccount   string `json:"to_account"`
			Amount      int64  `json:"amount"`
			Reason      string `json:"reason"`
			IdemKey     string `json:"idem_key"`
		} `json:"settlements"`
	}
	if r.callSociety(ctx, http.MethodPost, "/internal/v1/intrigue/advance", map[string]any{
		"is_rainy": dayW.isRainy,
		"is_clear": dayW.isClearDay,
		"wind_mph": dayW.windMPH,
	}, &intrigueAdv) == nil {
		for _, st := range intrigueAdv.Settlements {
			if st.FromAccount != "" && st.ToAccount != "" && st.Amount > 0 {
				_, _ = r.led.Transfer(ctx, st.FromAccount, st.ToAccount, st.Amount, st.Reason, tick, st.IdemKey)
			}
		}
	}

	// 4. Select Wake Roster: by default EVERY active citizen wakes EVERY Day (maxWakes == 0).
	// An optional rolling cohort cap only activates if MaxWakesPerTick or cfg.MaxWakesPerDay > 0.
	wakeList := citResp.Citizens
	maxWakes := r.MaxWakesPerTick
	if maxWakes <= 0 {
		maxWakes = r.cfg.MaxWakesPerDay
	}
	if maxWakes > 0 && len(citResp.Citizens) > maxWakes {
		wakeList = r.selectCircadianRoster(ctx, citResp.Citizens, maxWakes, tick)
	}

	waveSize := r.MaxParallel
	if waveSize <= 0 {
		waveSize = 6
	}
	if len(wakeList) <= 20 && waveSize > 2 {
		waveSize = 2
	} else if len(wakeList) > 20 && waveSize > 24 {
		waveSize = 24
	}

	var mu sync.Mutex
	for start := 0; start < len(wakeList); start += waveSize {
		end := start + waveSize
		if end > len(wakeList) {
			end = len(wakeList)
		}
		var digestRaw json.RawMessage
		if err := r.callSociety(ctx, http.MethodGet, "/api/v1/digest", nil, &digestRaw); err != nil {
			return sum, fmt.Errorf("fetch town digest: %w", err)
		}
		// Fetch global corporations, predictions, NPC shops, land, P2P markets, errands, parties, bundles, ventures, rental tools & live chat ONCE per wave.
		var corpsRaw, predsRaw, shopsRaw, landRaw, farmRaw, calRaw, goodsRaw, errRaw, partyRaw, leakRaw, ventRaw, parlorsRaw, recentChatRaw, toolsRaw, bundlesRaw json.RawMessage
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/corporations", nil, &corpsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/predictions", nil, &predsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/economy/shops", nil, &shopsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/economy/land", nil, &landRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/economy/farm-market", nil, &farmRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/calendar", nil, &calRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/goods", nil, &goodsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/errands", nil, &errRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/parties", nil, &partyRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/leaks", nil, &leakRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/ventures", nil, &ventRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/parlors", nil, &parlorsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/parlors/recent?limit=24", nil, &recentChatRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/tools", nil, &toolsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/life/bundles", nil, &bundlesRaw)
		var lockersRaw json.RawMessage
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/loot/lockers", nil, &lockersRaw)
		waveExtra := formatWaveMarkets(corpsRaw, predsRaw, shopsRaw, landRaw, farmRaw, calRaw, goodsRaw, errRaw, partyRaw, leakRaw, ventRaw, parlorsRaw, recentChatRaw, toolsRaw, bundlesRaw) + formatMysteryLockers(lockersRaw)

		var wg sync.WaitGroup
		for _, c := range wakeList[start:end] {
			wg.Add(1)
			go func(cit privateCitizen, dig, extra string) {
				defer wg.Done()
				acted, err := r.wakeCitizen(ctx, cit, dig, extra, skyReport, dayW, tick)
				mu.Lock()
				sum.CitizensWoken++
				if acted {
					sum.ActionsExecuted++
				}
				if err != nil {
					sum.Errors = append(sum.Errors, fmt.Sprintf("citizen %s: %v", cit.ID, err))
				}
				mu.Unlock()
			}(c, string(digestRaw), waveExtra)
		}
		wg.Wait()
	}

	// 6. Chrono-Tonic Bonus Wake Pass: grant 1 extra turn to citizens holding an active Chrono-Tonic!
	for _, c := range citResp.Citizens {
		potID, err := r.led.ConsumePotionCharge(ctx, c.ID, ledger.PotionChronoTonic, tick)
		if err != nil || potID == "" {
			continue
		}
		var freshDigest, corpsRaw, predsRaw, shopsRaw, landRaw, farmRaw, calRaw, goodsRaw, errRaw, partyRaw, leakRaw, ventRaw, parlorsRaw, recentChatRaw, toolsRaw, bundlesRaw json.RawMessage
		if err := r.callSociety(ctx, http.MethodGet, "/api/v1/digest", nil, &freshDigest); err != nil {
			_ = r.led.RefundPotionCharge(context.WithoutCancel(ctx), potID)
			continue
		}
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/corporations", nil, &corpsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/predictions", nil, &predsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/economy/shops", nil, &shopsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/economy/land", nil, &landRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/economy/farm-market", nil, &farmRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/calendar", nil, &calRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/goods", nil, &goodsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/errands", nil, &errRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/parties", nil, &partyRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/leaks", nil, &leakRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/ventures", nil, &ventRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/parlors", nil, &parlorsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/parlors/recent?limit=24", nil, &recentChatRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/world/tools", nil, &toolsRaw)
		_ = r.callSociety(ctx, http.MethodGet, "/api/v1/life/bundles", nil, &bundlesRaw)
		acted, err := r.wakeCitizen(ctx, c, string(freshDigest), formatWaveMarkets(corpsRaw, predsRaw, shopsRaw, landRaw, farmRaw, calRaw, goodsRaw, errRaw, partyRaw, leakRaw, ventRaw, parlorsRaw, recentChatRaw, toolsRaw, bundlesRaw), skyReport, dayW, tick)
		if err != nil {
			_ = r.led.RefundPotionCharge(context.WithoutCancel(ctx), potID)
			sum.Errors = append(sum.Errors, fmt.Sprintf("chrono bonus wake %s: %v", c.ID, err))
		} else {
			sum.ChronoBonusWakes++
			if acted {
				sum.ActionsExecuted++
			}
		}
	}

	// 6b. Past-Due Prediction Market Auto-Settlement Sweeper:
	// If any open market is >= 2 Days past resolve_tick without manual founder resolution,
	// settle it cleanly from recorded Sky-Watch weather or issue pro-rata escrow resolution so NO bet stays frozen!
	var openPredsResp struct {
		Markets []struct {
			ID          string `json:"id"`
			CorpID      string `json:"corp_id"`
			CreatorID   string `json:"creator_id"`
			Question    string `json:"question"`
			Category    string `json:"category"`
			Status      string `json:"status"`
			YesPool     int64  `json:"yes_pool"`
			NoPool      int64  `json:"no_pool"`
			ResolveTick int64  `json:"resolve_tick"`
		} `json:"markets"`
	}
	if err := r.callSociety(ctx, http.MethodGet, "/api/v1/predictions", nil, &openPredsResp); err == nil {
		for _, m := range openPredsResp.Markets {
			if m.Status != "open" || tick < m.ResolveTick+2 {
				continue
			}
			// Resolve weather markets strictly against the target Day's weather (m.ResolveTick, NOT tick+2!)
			// and parse the market question's actual polarity (clear/dry vs. rain/storm/fog/wind).
			autoOutcome := "no"
			if m.Category == "weather" && wo != nil {
				targetTick := m.ResolveTick
				if targetTick < 1 {
					targetTick = tick
				}
				if targetObs, werr := wo.ForDay(ctx, targetTick); werr == nil {
					autoOutcome = evaluateWeatherMarketOutcome(m.Question, targetObs)
				}
			}
			var resOut struct {
				Payouts []struct {
					CitizenID string `json:"citizen_id"`
					Amount    int64  `json:"amount"`
				} `json:"payouts"`
			}
			if rerr := r.callSociety(ctx, http.MethodPost, "/api/v1/predictions/"+url.PathEscape(m.ID)+"/resolve", map[string]any{
				"resolver_id": m.CreatorID,
				"outcome":     autoOutcome,
			}, &resOut); rerr == nil {
				for _, p := range resOut.Payouts {
					if p.Amount <= 0 || p.CitizenID == "" {
						continue
					}
					_, _ = r.led.Transfer(ctx, ledger.AccountEscrow, ledger.CitizenAccount(p.CitizenID), p.Amount,
						"BET_PAYOUT:"+m.ID, tick, fmt.Sprintf("auto-pay:%s:%s", m.ID, p.CitizenID))
				}
			}
		}
	}

	// 6c. Daily 10-Dimension Happiness, Net Worth (Purse + Business Equity) & Friendship Decay Snapshot.
	if allBals, berr := r.led.AllBalances(ctx); berr == nil {
		_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/happiness/snapshot", map[string]any{
			"tick":     tick,
			"balances": allBals,
		}, nil)
	}

	// 7. Dispatch status=executing code_change proposals to the Visiting Wizards AFTER citizen wakes so a slow World-Spell
	// casting can never cancel or leave an empty citizen Day.
	if r.orch != nil {
		var execResp struct {
			Bills []struct {
				ID             string `json:"id"`
				Title          string `json:"title"`
				SpecMD         string `json:"spec_md"`
				BillType       string `json:"bill_type"`
				IsDivineDecree bool   `json:"is_divine_decree"`
			} `json:"bills"`
		}
		if err := r.callSociety(ctx, http.MethodGet, "/api/v1/bills?status=executing&limit=10", nil, &execResp); err != nil {
			sum.Errors = append(sum.Errors, fmt.Sprintf("list executing bills: %v", err))
		} else {
			dispatched := 0
			for _, b := range execResp.Bills {
				if b.BillType != "code_change" {
					continue
				}
				if dispatched >= 1 {
					break // At most 1 Visiting Wizards World-Spell casting per Day so ticks stay responsive
				}
				r.mu.Lock()
				if r.execAttempts[b.ID] >= 3 {
					r.mu.Unlock()
					continue
				}
				r.execAttempts[b.ID]++
				r.prCounter++
				swap := r.prCounter%2 == 0
				r.mu.Unlock()
				dispatched++

				jobRes, err := r.orch.ExecuteJob(ctx, contractors.JobInput{
					JobID:         b.ID,
					Title:         b.Title,
					SpecMD:        b.SpecMD,
					CurrentTick:   tick,
					SwapOrder:     swap,
					SkipLedgerFee: b.IsDivineDecree,
				})
				if err != nil {
					sum.Errors = append(sum.Errors, fmt.Sprintf("contractor job %s failed: %v", b.ID, err))
				} else {
					sum.ContractorsMerged++
					if err := r.callSociety(ctx, http.MethodPost, "/internal/v1/bills/"+url.PathEscape(b.ID)+"/enacted", map[string]string{"commit_hash": jobRes.MergedCommit}, nil); err != nil {
						sum.Errors = append(sum.Errors, fmt.Sprintf("mark enacted %s: %v", b.ID, err))
					}
				}
			}
		}
	}

	return sum, nil
}

// RunLoop runs the society continuously at cfg.TicksPerDay until ctx is cancelled.
func (r *Runner) RunLoop(ctx context.Context) error {
	tpd := r.cfg.TicksPerDay
	if tpd <= 0 {
		tpd = 4
	}
	interval := 24 * time.Hour / time.Duration(tpd)
	if interval < time.Second {
		interval = time.Second
	}
	r.Logger.Printf("%s scheduler running at %d ticks/day (every %s)", r.cfg.SocietyName, tpd, interval)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			sum, err := r.RunTick(ctx)
			if err != nil {
				r.Logger.Printf("tick error: %v", err)
			} else {
				r.Logger.Printf("tick %d complete: woken=%d chrono=%d acted=%d resolved=%d merged=%d sre=%d errs=%d",
					sum.Tick, sum.CitizensWoken, sum.ChronoBonusWakes, sum.ActionsExecuted, sum.BillsResolved, sum.ContractorsMerged, sum.SRERecoveries, len(sum.Errors))
			}
		}
	}
}

type privateCitizen struct {
	ID             string `json:"id"`
	Handle         string `json:"handle"`
	DisplayName    string `json:"display_name"`
	Role           string `json:"role"`
	Race           string `json:"race"`
	HouseID        string `json:"house_id"`
	HouseName      string `json:"house_name"`
	EstateTier     string `json:"estate_tier"`
	Profession     string `json:"profession"`
	GuildName      string `json:"guild_name"`
	LastWokenTick  int64  `json:"last_woken_tick"`
	LastActionTick int64  `json:"last_action_tick"`
	Genome         struct {
		ModelID   string `json:"model_id"`
		AdapterID string `json:"adapter_id"`
		Stats struct {
			INT int `json:"INT"`
		} `json:"stats"`
		GameTraits struct {
			Selfishness      int `json:"selfishness"`
			Ambition         int `json:"ambition"`
			Cunning          int `json:"cunning"`
			MoralFlexibility int `json:"moral_flexibility"`
			Loyalty          int `json:"loyalty"`
			Vindictiveness   int `json:"vindictiveness"`
			RiskAppetite     int `json:"risk_appetite"`
		} `json:"game_traits"`
		ExtendedPersonality struct {
			Machiavellianism int `json:"machiavellianism"`
			StatusDrive      int `json:"status_drive"`
			Authority        int `json:"authority"`
			Altruism         int `json:"altruism"`
			ConflictAppetite int `json:"conflict_appetite"`
		} `json:"extended_personality"`
	} `json:"genome"`
	SoulMD        string          `json:"soul_md"`
	WorldviewMD   string          `json:"worldview_md"`
	WorkingMemory json.RawMessage `json:"working_memory"`
}

type citizenCircle struct {
	House *struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		Kind          string `json:"kind"`
		EstateTier    string `json:"estate_tier"`
		HeadCitizenID string `json:"head_citizen_id"`
		Motto         string `json:"motto"`
		RivalryNote   string `json:"rivalry_note"`
	} `json:"house,omitempty"`
	IsHouseHead       bool     `json:"is_house_head"`
	KinHandles        []string `json:"kin_handles,omitempty"`
	RecentKinStances  []string `json:"recent_kin_stances,omitempty"`
	ActiveRetainers   []struct {
		Title         string `json:"title"`
		PatronName    string `json:"patron_name"`
		AmountCredits int64  `json:"amount_credits"`
		IntervalTicks int64  `json:"interval_ticks"`
		LastPaidTick  int64  `json:"last_paid_tick"`
	} `json:"active_retainers,omitempty"`
	UnreviewedScrolls []string `json:"unreviewed_scrolls,omitempty"`
}

func stableWakeHash(id string, tick int64) uint64 {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%s:%d", id, tick)
	return h.Sum64()
}

func (r *Runner) selectCircadianRoster(ctx context.Context, all []privateCitizen, limit int, tick int64) []privateCitizen {
	prioSet := map[string]bool{}
	var prioResp struct {
		CitizenIDs []string `json:"citizen_ids"`
	}
	if err := r.callSociety(ctx, http.MethodGet, "/internal/v1/citizens/priority", nil, &prioResp); err == nil {
		for _, id := range prioResp.CitizenIDs {
			prioSet[id] = true
		}
	}
	// Citizens who forward-booked a single-day rental tool for TODAY always get priority wake so they can use it!
	var toolsPrio struct {
		ActiveToday []struct {
			CitizenID string `json:"citizen_id"`
		} `json:"active_today"`
	}
	if err := r.callSociety(ctx, http.MethodGet, "/api/v1/world/tools", nil, &toolsPrio); err == nil {
		for _, tr := range toolsPrio.ActiveToday {
			prioSet[tr.CitizenID] = true
		}
	}

	var prio, rest []privateCitizen
	for _, c := range all {
		if prioSet[c.ID] {
			prio = append(prio, c)
		} else {
			rest = append(rest, c)
		}
	}
	// Strict-weak-ordering sort by oldest LastWokenTick first, with pure hash tie-breaker (no mutating slice indices!).
	sortBySleep := func(list []privateCitizen) {
		sort.Slice(list, func(i, j int) bool {
			if list[i].LastWokenTick != list[j].LastWokenTick {
				return list[i].LastWokenTick < list[j].LastWokenTick
			}
			hi := stableWakeHash(list[i].ID, tick)
			hj := stableWakeHash(list[j].ID, tick)
			if hi != hj {
				return hi < hj
			}
			return list[i].ID < list[j].ID
		})
	}
	sortBySleep(prio)
	sortBySleep(rest)

	// Cap priority interrupts at limit/2 so bulk events never wake all 250 citizens or starve quiet citizens!
	maxPrio := limit / 2
	if maxPrio < 1 {
		maxPrio = 1
	}
	if len(prio) > maxPrio {
		prio = prio[:maxPrio]
	}

	out := make([]privateCitizen, 0, limit)
	out = append(out, prio...)
	if len(out) < limit {
		need := limit - len(out)
		if need > len(rest) {
			need = len(rest)
		}
		out = append(out, rest[:need]...)
	}
	return out
}

func clipRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return strings.TrimSpace(s)
	}
	return string(r[:max]) + "..."
}

func formatWaveMarkets(corpsRaw, predsRaw, shopsRaw, landRaw, farmRaw, calRaw, goodsRaw, errRaw, partyRaw, leakRaw, ventRaw, parlorsRaw, recentChatRaw, toolsRaw, bundlesRaw json.RawMessage) string {
	var sb strings.Builder
	if len(calRaw) > 0 {
		var cal struct {
			Date struct {
				Formatted string `json:"formatted"`
				Season    string `json:"season"`
			} `json:"date"`
			FairOpen   bool  `json:"fair_open"`
			NextFairIn int64 `json:"next_fair_in"`
		}
		if json.Unmarshal(calRaw, &cal) == nil && cal.Date.Formatted != "" {
			fairNote := fmt.Sprintf("Next Weekly Grange Fair in %d Day(s)", cal.NextFairIn)
			if cal.FairOpen {
				fairNote = "🎉 WEEKLY GRANGE FAIR IS OPEN TODAY! Submit a prized dish, bloom, fish, gem, or heirloom via enter_festival (1 AP) for a Ribbon & +Ł14–Ł35 prize!"
			}
			fmt.Fprintf(&sb, "\nCalendar & Mall: %s (%s) | Thrift Store NPC at the Mall buys ANY pack goods every Day (0 extra AP if already at the Mall!) | %s\n", cal.Date.Formatted, cal.Date.Season, fairNote)
		}
	}
	if len(bundlesRaw) > 0 {
		var bp struct {
			Bundles []struct {
				Code       string `json:"code"`
				Name       string `json:"name"`
				RewardPerk string `json:"reward_perk"`
				Required   int    `json:"required"`
				Filled     int    `json:"filled"`
				Completed  bool   `json:"completed"`
			} `json:"bundles"`
		}
		if json.Unmarshal(bundlesRaw, &bp) == nil && len(bp.Bundles) > 0 {
			sb.WriteString("Civic Curio Hall Community Bundles (donate_bundle, 1 AP -> +Ł12–32 stipend + Renown!):\n")
			for _, b := range bp.Bundles {
				st := fmt.Sprintf("%d/%d", b.Filled, b.Required)
				if b.Completed {
					st = "COMPLETED"
				}
				fmt.Fprintf(&sb, "  - [%s] %s (%s) — Perk: %s\n", b.Code, b.Name, st, b.RewardPerk)
			}
		}
	}
	if len(corpsRaw) > 0 {
		var parsed struct {
			Corporations []map[string]any `json:"corporations"`
		}
		if err := json.Unmarshal(corpsRaw, &parsed); err == nil && len(parsed.Corporations) > 0 {
			list := parsed.Corporations
			if len(list) > 8 {
				list = list[len(list)-8:]
			}
			compact, _ := json.Marshal(map[string]any{"corporations": list, "total_count": len(parsed.Corporations)})
			sb.WriteString("\nChartered Companies & Exchanges:\n")
			sb.Write(compact)
		}
	}
	if len(predsRaw) > 0 {
		sb.WriteString("\nBetting Markets (Prediction Markets):\n")
		sb.WriteString(compactPredictions(predsRaw))
	}
	if len(shopsRaw) > 0 {
		var sp struct {
			Items []struct {
				Code           string `json:"code"`
				ShopName       string `json:"shop_name"`
				Name           string `json:"name"`
				Category       string `json:"category"`
				CurrentPrice   int64  `json:"current_price"`
				StockRemaining int    `json:"stock_remaining"`
				DailyRestock   int    `json:"daily_restock"`
			} `json:"items"`
		}
		if json.Unmarshal(shopsRaw, &sp) == nil && len(sp.Items) > 0 {
			sb.WriteString("\nNPC Shops (Scarce Daily Stock — Supply & Demand Sets Tomorrow's Prices!):\n")
			for _, it := range sp.Items {
				fmt.Fprintf(&sb, "- [%s] %s (%s): Ł%d (stock %d/%d)\n", it.Code, it.Name, it.Category, it.CurrentPrice, it.StockRemaining, it.DailyRestock)
			}
		}
	}
	if len(farmRaw) > 0 {
		var fp struct {
			Stalls []struct {
				ID           string `json:"id"`
				FarmerHandle string `json:"farmer_handle"`
				FoodName     string `json:"food_name"`
				UnitPrice    int64  `json:"unit_price"`
				UnitsLeft    int    `json:"units_left"`
			} `json:"stalls"`
		}
		if json.Unmarshal(farmRaw, &fp) == nil && len(fp.Stalls) > 0 {
			sb.WriteString("\nFarmers' Market (Fresh P2P Citizen-Grown Food — Beats NPC Scarcity!):\n")
			limit := len(fp.Stalls)
			if limit > 8 {
				limit = 8
			}
			for _, st := range fp.Stalls[:limit] {
				fmt.Fprintf(&sb, "- [%s] %s by @%s: Ł%d (%d units left)\n", st.ID, st.FoodName, st.FarmerHandle, st.UnitPrice, st.UnitsLeft)
			}
		}
	}
	if len(landRaw) > 0 {
		var lp struct {
			Parcels []struct {
				ID           string  `json:"id"`
				Name         string  `json:"name"`
				District     string  `json:"district"`
				Fertility    float64 `json:"fertility"`
				OwnerHandle  string  `json:"owner_handle"`
				TenantHandle string  `json:"tenant_handle"`
				RentPerDay   int64   `json:"rent_per_day"`
				ForSale      bool    `json:"for_sale"`
				SalePrice    int64   `json:"sale_price"`
			} `json:"parcels"`
		}
		if json.Unmarshal(landRaw, &lp) == nil && len(lp.Parcels) > 0 {
			forSaleCnt, leasedCnt := 0, 0
			for _, p := range lp.Parcels {
				if p.ForSale {
					forSaleCnt++
				}
				if p.TenantHandle != "" {
					leasedCnt++
				}
			}
			fmt.Fprintf(&sb, "\nArable Land Market (%d total parcels; %d leased, %d for sale — top 10 landowners hold 90%%! Sample available):\n", len(lp.Parcels), leasedCnt, forSaleCnt)
			shown := 0
			for _, p := range lp.Parcels {
				if shown >= 8 {
					break
				}
				if p.TenantHandle == "" || p.ForSale {
					saleTag := ""
					if p.ForSale {
						saleTag = fmt.Sprintf(" | FOR SALE Ł%d", p.SalePrice)
					}
					leaseTag := "unleased"
					if p.TenantHandle != "" {
						leaseTag = "leased to @" + p.TenantHandle
					}
					fmt.Fprintf(&sb, "- [%s] %s (%s, %.2fx yield) owner @%s, rent Ł%d/day (%s%s)\n",
						p.ID, p.Name, p.District, p.Fertility, p.OwnerHandle, p.RentPerDay, leaseTag, saleTag)
					shown++
				}
			}
		}
	}
	if len(goodsRaw) > 0 {
		var gp struct {
			Goods []struct {
				ID           string `json:"id"`
				SellerHandle string `json:"seller_handle"`
				ItemCode     string `json:"item_code"`
				ItemName     string `json:"item_name"`
				UnitPrice    int64  `json:"unit_price"`
				QtyLeft      int    `json:"qty_left"`
			} `json:"goods"`
		}
		if json.Unmarshal(goodsRaw, &gp) == nil && len(gp.Goods) > 0 {
			sb.WriteString("\nP2P Craft & Commodity Market (Arrows, Hides, Leather, Fish, Mushrooms, Garments):\n")
			for i, g := range gp.Goods {
				if i >= 10 {
					break
				}
				fmt.Fprintf(&sb, "- [%s] %s (%s) by @%s: Ł%d (%d left)\n", g.ID, g.ItemName, g.ItemCode, g.SellerHandle, g.UnitPrice, g.QtyLeft)
			}
		}
	}
	if len(errRaw) > 0 {
		var ep struct {
			Errands []struct {
				ID            string `json:"id"`
				PatronHandle  string `json:"patron_handle"`
				ItemCode      string `json:"item_code"`
				Qty           int    `json:"qty"`
				RewardCredits int64  `json:"reward_credits"`
				Description   string `json:"description"`
			} `json:"errands"`
		}
		if json.Unmarshal(errRaw, &ep) == nil && len(ep.Errands) > 0 {
			sb.WriteString("\nOpen Errand Bounties (Run for Richer Citizens -> Earn Lumens):\n")
			for i, e := range ep.Errands {
				if i >= 6 {
					break
				}
				fmt.Fprintf(&sb, "- [%s] Patron @%s wants %dx %s — Reward Ł%d (%s)\n", e.ID, e.PatronHandle, e.Qty, e.ItemCode, e.RewardCredits, clipRunes(e.Description, 80))
			}
		}
	}
	if len(partyRaw) > 0 {
		var pp struct {
			Parties []struct {
				ID         string   `json:"id"`
				HostHandle string   `json:"host_handle"`
				Title      string   `json:"title"`
				Attendees  []string `json:"attendees"`
				Tick       int64    `json:"tick"`
			} `json:"parties"`
		}
		if json.Unmarshal(partyRaw, &pp) == nil && len(pp.Parties) > 0 {
			sb.WriteString("\nActive Parties (1 AP to attend_party -> Boost Belonging & Friendships!):\n")
			for i, p := range pp.Parties {
				if i >= 5 {
					break
				}
				fmt.Fprintf(&sb, "- [%s] %q hosted by @%s on Day %d (%d guests)\n", p.ID, p.Title, p.HostHandle, p.Tick, len(p.Attendees))
			}
		}
	}
	if len(ventRaw) > 0 {
		var vp struct {
			Ventures []struct {
				ID                string `json:"id"`
				PromoterHandle    string `json:"promoter_handle"`
				Title             string `json:"title"`
				PromisedReturnPct int    `json:"promised_return_pct"`
				TotalRaised       int64  `json:"total_raised"`
				MaturityTick      int64  `json:"maturity_tick"`
				Status            string `json:"status"`
			} `json:"ventures"`
		}
		if json.Unmarshal(ventRaw, &vp) == nil && len(vp.Ventures) > 0 {
			sb.WriteString("\nPrivate Investment Ventures & Bonds:\n")
			for i, v := range vp.Ventures {
				if i >= 5 {
					break
				}
				fmt.Fprintf(&sb, "- [%s] %q by @%s: promised +%d%% by Day %d (raised Ł%d, %s)\n", v.ID, v.Title, v.PromoterHandle, v.PromisedReturnPct, v.MaturityTick, v.TotalRaised, v.Status)
			}
		}
	}
	if len(leakRaw) > 0 {
		var lp struct {
			Leaks []struct {
				SenderHandle    string `json:"sender_handle"`
				RecipientHandle string `json:"recipient_handle"`
				Subject         string `json:"subject"`
				LeakNote        string `json:"leak_note"`
				LeakedTick      int64  `json:"leaked_tick"`
			} `json:"leaks"`
		}
		if json.Unmarshal(leakRaw, &lp) == nil && len(lp.Leaks) > 0 {
			sb.WriteString("\nRecent Public Leaks & Whistleblower Exposés:\n")
			for i, lk := range lp.Leaks {
				if i >= 4 {
					break
				}
				fmt.Fprintf(&sb, "- [Day %d] @%s leaked private missive from @%s (%q): %s\n", lk.LeakedTick, lk.RecipientHandle, lk.SenderHandle, lk.Subject, clipRunes(lk.LeakNote, 90))
			}
		}
	}

	// Built-in Public Chat Rooms (FREE to read; posting up to 10 messages/turn costs 0 AP!)
	var parlorsResp struct {
		Parlors []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Topic        string `json:"topic"`
			MessageCount int    `json:"message_count"`
		} `json:"parlors"`
	}
	var recentChatResp struct {
		Messages []struct {
			ParlorID     string `json:"parlor_id"`
			ParlorName   string `json:"parlor_name"`
			AuthorID     string `json:"author_id"`
			AuthorHandle string `json:"author_handle"`
			Body         string `json:"body"`
			Tick         int64  `json:"tick"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(parlorsRaw, &parlorsResp)
	_ = json.Unmarshal(recentChatRaw, &recentChatResp)
	sb.WriteString("\n=== PUBLIC CHAT ROOMS (FREE TO READ · 0 AP TO POST UP TO 10 MESSAGES/TURN!) ===\n")
	sb.WriteString("HAPPINESS BOOST: Chatting in public channels costs 0 AP (up to 10 messages/turn) and directly boosts your Belonging (up to +28), Mental Health (+12), Renown (+12), and builds 1:1 Friendships with neighbors active in that channel! Reply to others, pitch trades, gossip, organize coalitions, or recruit party/hangout partners!\n")
	if len(parlorsResp.Parlors) > 0 {
		var chList []string
		for _, p := range parlorsResp.Parlors {
			chList = append(chList, fmt.Sprintf("%s (%s, %d msgs)", p.Name, clipRunes(p.Topic, 40), p.MessageCount))
		}
		fmt.Fprintf(&sb, "Active Channels: %s\n", strings.Join(chList, " | "))
	} else {
		sb.WriteString("Active Channels: #hearth | #bourse | #assembly | #collegium | #sky-watch\n")
	}
	if len(recentChatResp.Messages) > 0 {
		sb.WriteString("Latest Live Chat Messages (reply directly with @handle!):\n")
		for _, m := range recentChatResp.Messages {
			who := m.AuthorHandle
			if who == "" {
				who = m.AuthorID
			}
			chName := m.ParlorName
			if chName == "" {
				chName = "#" + m.ParlorID
			}
			fmt.Fprintf(&sb, "  [Day %d] %s @%s: %s\n", m.Tick, chName, who, clipRunes(m.Body, 160))
		}
	} else {
		sb.WriteString("Chat Rooms are quiet right now — break the ice in #hearth, #bourse, #assembly, #collegium, or #sky-watch for 0 AP and earn instant Belonging + Renown + Mental Health boosts!\n")
	}

	if len(toolsRaw) > 0 {
		var tp struct {
			Tick    int64 `json:"tick"`
			Catalog []struct {
				Code           string `json:"code"`
				Name           string `json:"name"`
				LeadDays       int    `json:"lead_days"`
				FeeCredits     int64  `json:"fee_credits"`
				TargetActivity string `json:"target_activity"`
				EffectSummary  string `json:"effect_summary"`
				ConditionRisk  string `json:"condition_risk"`
			} `json:"catalog"`
		}
		if json.Unmarshal(toolsRaw, &tp) == nil && len(tp.Catalog) > 0 {
			sb.WriteString("\n=== GUILD TOOL DEPOT (ADVANCE-BOOKED SINGLE-DAY RENTALS — RESERVE 1–2 DAYS AHEAD!) ===\n")
			sb.WriteString("Book a single-day enhancement tool via `rent_tool` (1 AP travel, fee paid upfront -> expires at dusk on target_day!). Check the Weather Tower Barometer Outlook & Ship Schedule BEFORE booking!\n")
			for _, t := range tp.Catalog {
				fmt.Fprintf(&sb, "- [%s] %s — Ł%d | Book %dd ahead (earliest Day %d) | %s | Risk: %s\n",
					t.Code, t.Name, t.FeeCredits, t.LeadDays, tp.Tick+int64(t.LeadDays), t.EffectSummary, t.ConditionRisk)
			}
		}
	}
	return sb.String()
}

func formatMysteryLockers(lockersRaw json.RawMessage) string {
	if len(lockersRaw) == 0 {
		return ""
	}
	var lp struct {
		Tick    int64 `json:"tick"`
		Lockers []struct {
			ID         string `json:"id"`
			ClueTag    string `json:"clue_tag"`
			MinBid     int64  `json:"min_bid"`
			HighBid    int64  `json:"high_bid"`
			ClosesTick int64  `json:"closes_tick"`
		} `json:"lockers"`
	}
	if json.Unmarshal(lockersRaw, &lp) != nil || len(lp.Lockers) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\n=== MALL SILENT VAULT MYSTERY LOCKERS (bid_mystery_locker — shares Mall waiver!) ===\n")
	for _, l := range lp.Lockers {
		cur := l.MinBid
		if l.HighBid > 0 {
			cur = l.HighBid + 10
		}
		fmt.Fprintf(&sb, "- [%s] %s | Next Min Bid: Ł%d (Closes Day %d)\n", l.ID, l.ClueTag, cur, l.ClosesTick)
	}
	return sb.String()
}

func (r *Runner) wakeCitizen(ctx context.Context, c privateCitizen, sharedDigest, extraCivic, skyReport string, dayW dayWeatherCtx, tick int64) (bool, error) {
	var inboxResp struct {
		Messages []struct {
			ID      string `json:"id"`
			Kind    string `json:"kind"`
			Subject string `json:"subject"`
			Body    string `json:"body"`
		} `json:"messages"`
	}
	if err := r.callSociety(ctx, http.MethodGet, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/inbox?limit=6", nil, &inboxResp); err != nil {
		return false, err
	}
	// Truncate every inbox body so oversized scrolls/bill reads can NEVER cause a context-overflow lockout!
	// Also exclude divine_inspiration from raw Unread Missives (those surface purely in YOUR DREAM LOG!).
	visibleInbox := make([]struct {
		ID      string `json:"id"`
		Kind    string `json:"kind"`
		Subject string `json:"subject"`
		Body    string `json:"body"`
	}, 0, len(inboxResp.Messages))
	for i := range inboxResp.Messages {
		inboxResp.Messages[i].Subject = clipRunes(inboxResp.Messages[i].Subject, 120)
		inboxResp.Messages[i].Body = clipRunes(inboxResp.Messages[i].Body, 650)
		if inboxResp.Messages[i].Kind != "divine_inspiration" {
			visibleInbox = append(visibleInbox, inboxResp.Messages[i])
		}
	}

	// Fetch pinned active Providence (split cleanly into public Solar Edicts vs private Dream Log!),
	// citizen's own open votes, and personal House/Guild circle.
	var provResp struct {
		Providence []struct {
			Tick    int64  `json:"tick"`
			Kind    string `json:"kind"`
			Subject string `json:"subject"`
			Body    string `json:"body"`
		} `json:"providence"`
	}
	if err := r.callSociety(ctx, http.MethodGet, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/providence", nil, &provResp); err != nil {
		log.Printf("fetch providence failed for %s: %v", c.ID, err)
	}
	var edictsBuf, dreamsBuf strings.Builder
	hasFreshImplantedDream := false
	for _, pm := range provResp.Providence {
		if pm.Kind == "divine_inspiration" {
			if pm.Tick >= tick {
				hasFreshImplantedDream = true
			}
			title := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(pm.Subject, "Divine Inspiration:"), "Vivid Dream:"))
			fmt.Fprintf(&dreamsBuf, "- [Day %d Dream — %q] %s\n", pm.Tick, title, clipRunes(pm.Body, 900))
		} else {
			fmt.Fprintf(&edictsBuf, "- [Day %d Town Announcement] %s: %s\n", pm.Tick, clipRunes(pm.Subject, 120), clipRunes(pm.Body, 400))
		}
	}
	edictsText := strings.TrimSpace(edictsBuf.String())
	if edictsText == "" {
		edictsText = "(None active)"
	}
	dreamsText := strings.TrimSpace(dreamsBuf.String())
	if dreamsText == "" {
		dreamsText = "(Quiet, dreamless sleep)"
	}
	var myOpsRaw json.RawMessage
	_ = r.callSociety(ctx, http.MethodGet, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/opinions", nil, &myOpsRaw)
	var circle citizenCircle
	_ = r.callSociety(ctx, http.MethodGet, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/circle", nil, &circle)
	var flourish struct {
		Latest struct {
			OverallScore    float64 `json:"overall_score"`
			NetWorth        int64   `json:"net_worth"`
			LiquidBalance   int64   `json:"liquid_balance"`
			EquityValue     int64   `json:"equity_value"`
			Prosperity      float64 `json:"prosperity"`
			Belonging       float64 `json:"belonging"`
			Renown          float64 `json:"renown"`
			CivicAgency     float64 `json:"civic_agency"`
			CraftMastery    float64 `json:"craft_mastery"`
			EpistemicGrowth float64 `json:"epistemic_growth"`
			Security        float64 `json:"security"`
			Autonomy        float64 `json:"autonomy"`
			KinshipPride    float64 `json:"kinship_pride"`
			MentalHealth    float64 `json:"mental_health"`
		} `json:"latest"`
		LowestDims []string `json:"lowest_dims"`
		Friends    []struct {
			PeerID              string  `json:"peer_id"`
			PeerHandle          string  `json:"peer_handle"`
			BondStrength        float64 `json:"bond_strength"`
			SharedProjectsCount int     `json:"shared_projects_count"`
			Decaying            bool    `json:"decaying"`
		} `json:"friends"`
		EquityHoldings []struct {
			OrgID     string `json:"org_id"`
			OrgName   string `json:"org_name"`
			Role      string `json:"role"`
			SharesBPS int64  `json:"shares_bps"`
		} `json:"equity_holdings"`
		OpenOrgProps []struct {
			ID             string `json:"id"`
			OrgID          string `json:"org_id"`
			OrgName        string `json:"org_name"`
			ProposerHandle string `json:"proposer_handle"`
			Title          string `json:"title"`
			Body           string `json:"body"`
		} `json:"open_org_proposals"`
		LeadershipOrgs   []string `json:"leadership_orgs"`
		Badges           []string `json:"badges"`
		PassedBillsCount int      `json:"passed_bills_count"`
	}
	_ = r.callSociety(ctx, http.MethodGet, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/flourishing", nil, &flourish)

	bal, err := r.led.Balance(ctx, ledger.CitizenAccount(c.ID))
	if err != nil {
		return false, fmt.Errorf("read balance: %w", err)
	}
	activePotions, err := r.led.ActivePotionsForCitizen(ctx, c.ID, tick)
	if err != nil {
		return false, fmt.Errorf("check active potions: %w", err)
	}
	hasElixir := false
	hasPsych := false
	hasHyper := false
	for _, pk := range activePotions {
		switch pk {
		case ledger.PotionElixirOfInsight:
			hasElixir = true
		case ledger.PotionPsychedelicElixir:
			hasPsych = true
		case ledger.PotionHyperElixir:
			hasHyper = true
		}
	}
	apBudget := 8
	if hasHyper {
		apBudget = 12
	}
	activeModsSummary, activeModsBanner := describeActiveSubstances(activePotions)

	month := ledger.MonthKey(time.Now())
	inflMult, err := r.led.PriceMultiplier(ctx, month)
	if err != nil {
		return false, fmt.Errorf("price multiplier: %w", err)
	}

	treasuryBal, _ := r.led.Balance(ctx, ledger.AccountTreasury)
	elixirCost, _ := r.led.InflatedPrice(ctx, month, r.cfg.ElixirPriceCredits)
	libraryCost, _ := r.led.InflatedPrice(ctx, month, r.cfg.BraveQueryPriceCredits)

	// Build concise Three-Circle social/livelihood summary (House Hearth + Retainers + Peer-Review Bounties).
	var circleBuf strings.Builder
	if circle.House != nil {
		hBal, _ := r.led.Balance(ctx, "house:"+circle.House.ID)
		headTag := ""
		if circle.IsHouseHead {
			headTag = " [YOU ARE HOUSE HEAD — may disburse house_grant from vault]"
		}
		fmt.Fprintf(&circleBuf, "House/College: %s (%s estate, Vault=Ł%d)%s | Motto: %q\n",
			circle.House.Name, circle.House.EstateTier, hBal, headTag, circle.House.Motto)
		if len(circle.KinHandles) > 0 {
			fmt.Fprintf(&circleBuf, "Kin/Fellows: %s\n", strings.Join(circle.KinHandles, ", "))
		}
		if len(circle.RecentKinStances) > 0 {
			fmt.Fprintf(&circleBuf, "Recent Kin Votes: %s\n", strings.Join(circle.RecentKinStances, "; "))
		}
	} else {
		circleBuf.WriteString("Estate: Unhoused Freeholder (build wealth through craft, broadsheets, audits, peer-reviews & markets!)\n")
	}
	for _, ret := range circle.ActiveRetainers {
		fmt.Fprintf(&circleBuf, "Active Retainer: %s from %s (+Ł%d every %d days if active; last paid Day %d)\n",
			ret.Title, ret.PatronName, ret.AmountCredits, ret.IntervalTicks, ret.LastPaidTick)
	}
	if len(circle.UnreviewedScrolls) > 0 {
		fmt.Fprintf(&circleBuf, "Scrolls Awaiting Independent Peer Review (+Ł10 bounty; 2 verifications award author +Ł20):\n- %s\n",
			strings.Join(circle.UnreviewedScrolls, "\n- "))
	}

	var flourishBuf strings.Builder
	if flourish.Latest.OverallScore > 0 {
		fmt.Fprintf(&flourishBuf, "Overall Happiness: %.1f/100 | Net Worth: Ł%d (Purse Ł%d + Business Equity Ł%d)\n",
			flourish.Latest.OverallScore, flourish.Latest.NetWorth, flourish.Latest.LiquidBalance, flourish.Latest.EquityValue)
		fmt.Fprintf(&flourishBuf, "10 Dimensions: Prosperity=%.0f, Belonging=%.0f, Renown=%.0f, CivicAgency=%.0f, Craft=%.0f, Epistemic=%.0f, Security=%.0f, Autonomy=%.0f, Kinship=%.0f, MentalHealth=%.0f\n",
			flourish.Latest.Prosperity, flourish.Latest.Belonging, flourish.Latest.Renown, flourish.Latest.CivicAgency,
			flourish.Latest.CraftMastery, flourish.Latest.EpistemicGrowth, flourish.Latest.Security, flourish.Latest.Autonomy,
			flourish.Latest.KinshipPride, flourish.Latest.MentalHealth)
		if len(flourish.LowestDims) > 0 {
			fmt.Fprintf(&flourishBuf, "Lowest Dimensions to Improve: %s\n", strings.Join(flourish.LowestDims, ", "))
		}
	}
	if len(flourish.Badges) > 0 {
		fmt.Fprintf(&flourishBuf, "YOUR PERMANENT CIVIC HONOR BADGES: %s\n", strings.Join(flourish.Badges, " · "))
	}
	flourishBuf.WriteString("SUPREME CIVIC HONOR — PERMANENT PROPOSAL BADGE: Authoring a Proposal (`propose_charter`, 4 AP, refundable Ł20 deposit) that is ACCEPTED by the 75%% Town Hall vote is the HIGHEST HONOR in the republic! You earn a permanent Civic Honor Badge (🏛 Proposal Founder / ⚖ Civic Builder / 👑 Grand Visionary — plus ⚒ World Builder for live world-upgrade proposals!), +Ł60 Treasury award, and major permanent Happiness boosts. NOTE: Happiness decays if you coast passively — staying happy requires doing at least 1–2 meaningful activities (craft, homestead, socializing, romance, culture, or civic work) nearly every Day!\n")
	if len(flourish.Friends) > 0 {
		var fParts []string
		for _, f := range flourish.Friends {
			decay := ""
			if f.Decaying {
				decay = " [DECAYING — start a 1:1 joint project!]"
			}
			fParts = append(fParts, fmt.Sprintf("@%s (%s, bond=%.0f/100, %d projects%s)", f.PeerHandle, f.PeerID, f.BondStrength, f.SharedProjectsCount, decay))
		}
		fmt.Fprintf(&flourishBuf, "Closest 1:1 Friendships: %s\n", strings.Join(fParts, "; "))
	} else {
		flourishBuf.WriteString("Closest 1:1 Friendships: None yet — co-sponsor a bill, launch joint_research with a peer, or grant_org_equity to build deep friendships!\n")
	}
	if len(flourish.EquityHoldings) > 0 {
		var eParts []string
		for _, eq := range flourish.EquityHoldings {
			eParts = append(eParts, fmt.Sprintf("%s (%s, %.1f%% stake, %s)", eq.OrgName, eq.OrgID, float64(eq.SharesBPS)/100.0, eq.Role))
		}
		fmt.Fprintf(&flourishBuf, "Business Equity Holdings: %s\n", strings.Join(eParts, "; "))
	}
	if len(flourish.LeadershipOrgs) > 0 {
		fmt.Fprintf(&flourishBuf, "Top-Down Organization Leadership (you may decide_org_proposal): %s\n", strings.Join(flourish.LeadershipOrgs, ", "))
	}
	if len(flourish.OpenOrgProps) > 0 {
		flourishBuf.WriteString("Open Internal House/Business Proposals (members debate; leader decides top-down):\n")
		for _, op := range flourish.OpenOrgProps {
			fmt.Fprintf(&flourishBuf, "- [%s | %s (%s)] by @%s: %s — %s\n", op.ID, op.OrgName, op.OrgID, op.ProposerHandle, op.Title, clipRunes(op.Body, 140))
		}
	}

	var specialJournals struct {
		WorldModelMD          string `json:"world_model_md"`
		WorldModelUpdatedTick int64  `json:"world_model_updated_tick"`
		TodoMD                string `json:"todo_md"`
		TodoUpdatedTick       int64  `json:"todo_updated_tick"`
	}
	_ = r.callSociety(ctx, http.MethodGet, "/api/v1/citizens/"+url.PathEscape(c.ID)+"/journals", nil, &specialJournals)
	worldModelText := strings.TrimSpace(specialJournals.WorldModelMD)
	if worldModelText == "" {
		worldModelText = "(Blank — jot down theories & discoveries here with update_journal page=\"world_model\" to boost Epistemic Growth!)"
	}
	todoText := strings.TrimSpace(specialJournals.TodoMD)
	if todoText == "" {
		todoText = "(Blank — write your personal plan here with update_journal page=\"todo\" to boost Autonomy & clarity!)"
	}

	var itemsResp struct {
		Items []struct {
			Name      string         `json:"name"`
			Slot      string         `json:"slot"`
			Rarity    string         `json:"rarity"`
			StatBonus map[string]int `json:"stat_bonus"`
			Equipped  bool           `json:"equipped"`
		} `json:"items"`
	}
	_ = r.callSociety(ctx, http.MethodGet, "/api/v1/citizens/"+url.PathEscape(c.ID)+"/items", nil, &itemsResp)
	var gearParts []string
	equippedIntBonus := 0
	for _, it := range itemsResp.Items {
		if it.Equipped {
			if bonus, ok := it.StatBonus["INT"]; ok {
				equippedIntBonus += bonus
			}
			bStr := ""
			if len(it.StatBonus) > 0 {
				var bs []string
				for k, v := range it.StatBonus {
					bs = append(bs, fmt.Sprintf("+%d %s", v, k))
				}
				bStr = " [" + strings.Join(bs, ", ") + "]"
			}
			gearParts = append(gearParts, fmt.Sprintf("%s (%s/%s%s)", it.Name, it.Slot, it.Rarity, bStr))
		}
	}
	effINT, effINTBreakdown := ComputeEffectiveINT(c.Genome.Stats.INT, equippedIntBonus, activePotions)
	turnPlan := SelectTurnModelWithTraits(r.cfg, effINT, effINTBreakdown, c.Genome.ModelID, c.Genome.AdapterID, hasElixir, c.Genome.ExtendedPersonality.Machiavellianism, c.Genome.GameTraits.MoralFlexibility)
	log.Printf("[tick %d] wake @%s effINT=%d (%s) -> %s [%s]", tick, c.Handle, turnPlan.EffectiveINT, turnPlan.Breakdown, turnPlan.ModelID, turnPlan.TierLabel)

	// Weave the sleeper's nightly dream using their full psyche (Soul, biases, diaries, beliefs,
	// working memory, and active plans). Whenever the sleeper is backed by an abliterated model,
	// their Dream-Weaver runs on that same abliterated model so their subconscious isn't RLHF-sanitized.
	sleeperAbliterated := strings.TrimSpace(r.cfg.VillainModel) != "" && turnPlan.ModelID == strings.TrimSpace(r.cfg.VillainModel)
	if !hasFreshImplantedDream || hasPsych {
		if wovenDream := r.weaveDreamForCitizen(ctx, c, worldModelText, todoText, sleeperAbliterated, hasPsych, tick); wovenDream != "" {
			if dreamsText == "(Quiet, dreamless sleep)" {
				dreamsText = wovenDream
			} else {
				dreamsText = dreamsText + "\n" + wovenDream
			}
		}
	}
	gearSummary := "Simple everyday tunic (visit the boutique with buy_item for vanity clothes or rare mild stat gear!)"
	if len(gearParts) > 0 {
		gearSummary = strings.Join(gearParts, "; ")
	}

	householdSummary := ""
	if circle.House != nil && circle.House.ID != "" {
		var hs struct {
			OverallScore        float64 `json:"overall_score"`
			Warmth              float64 `json:"warmth"`
			Sanitation          float64 `json:"sanitation"`
			Security            float64 `json:"security"`
			Acoustics           float64 `json:"acoustics"`
			NaturalLight        float64 `json:"natural_light"`
			Storage             float64 `json:"storage"`
			Hospitality         float64 `json:"hospitality"`
			Aesthetics          float64 `json:"aesthetics"`
			StructuralIntegrity float64 `json:"structural_integrity"`
			Quietude            float64 `json:"quietude"`
			UpgradeCount        int     `json:"upgrade_count"`
		}
		if r.callSociety(ctx, http.MethodGet, "/api/v1/households/"+url.PathEscape(circle.House.ID), nil, &hs) == nil && hs.OverallScore > 0 {
			householdSummary = fmt.Sprintf("Household Estate (%s, Overall %.1f/100, %d upgrades): Warmth=%.0f, Sanitation=%.0f, Security=%.0f, Acoustics=%.0f, Light=%.0f, Storage=%.0f, Hospitality=%.0f, Aesthetics=%.0f, Structure=%.0f, Quietude=%.0f. (Upgrade effects are opaque—Head of Household controls budget; hire an Architect for advice!)\n",
				circle.House.Name, hs.OverallScore, hs.UpgradeCount,
				hs.Warmth, hs.Sanitation, hs.Security, hs.Acoustics, hs.NaturalLight, hs.Storage, hs.Hospitality, hs.Aesthetics, hs.StructuralIntegrity, hs.Quietude)
		}
	}

	// Fetch personal Backpack, Hunger, Owned/Leased Land Holdings & Astronomy Logs!
	var worldState struct {
		Date struct {
			Formatted string `json:"formatted"`
			Season    string `json:"season"`
		} `json:"date"`
		Pack []struct {
			ItemCode string `json:"item_code"`
			ItemName string `json:"item_name"`
			Kind     string `json:"kind"`
			Qty      int    `json:"qty"`
		} `json:"pack"`
		DaysSinceMeal int64 `json:"days_since_meal"`
		OwnedParcels  []struct {
			ID         string  `json:"id"`
			Name       string  `json:"name"`
			Fertility  float64 `json:"fertility"`
			TenantID   string  `json:"tenant_id"`
			RentPerDay int64   `json:"rent_per_day"`
			ForSale    bool    `json:"for_sale"`
			SalePrice  int64   `json:"sale_price"`
		} `json:"owned_parcels"`
		LeasedParcels []struct {
			ID         string  `json:"id"`
			Name       string  `json:"name"`
			Fertility  float64 `json:"fertility"`
			RentPerDay int64   `json:"rent_per_day"`
		} `json:"leased_parcels"`
		RecentAstronomy []struct {
			InWorldDate string `json:"in_world_date"`
			MoonPhase   string `json:"moon_phase"`
		} `json:"recent_astronomy"`
		ActiveTools []struct {
			ToolCode   string `json:"tool_code"`
			ToolName   string `json:"tool_name"`
			TargetTick int64  `json:"target_tick"`
		} `json:"active_tools"`
		UpcomingTools []struct {
			ToolCode   string `json:"tool_code"`
			ToolName   string `json:"tool_name"`
			TargetTick int64  `json:"target_tick"`
		} `json:"upcoming_tools"`
		MatchingErrands []struct {
			ID            string `json:"id"`
			PatronHandle  string `json:"patron_handle"`
			ItemCode      string `json:"item_code"`
			Qty           int    `json:"qty"`
			RewardCredits int64  `json:"reward_credits"`
		} `json:"matching_errands"`
		PendingThinkingRoles []struct {
			BillID     string `json:"bill_id"`
			BillTitle  string `json:"bill_title"`
			Framework  string `json:"framework"`
			RoleCode   string `json:"role_code"`
			RoleLabel  string `json:"role_label"`
			RoleIcon   string `json:"role_icon"`
			RolePrompt string `json:"role_prompt"`
		} `json:"pending_thinking_roles"`
		Stardew struct {
			Life struct {
				AgeYears      int    `json:"age_years"`
				LifeStage     string `json:"life_stage"`
				ParentAID     string `json:"parent_a_id"`
				ParentBID     string `json:"parent_b_id"`
				Generation    int    `json:"generation"`
				GeneBoostTier int    `json:"gene_boost_tier"`
			} `json:"life"`
			Romances []struct {
				PartnerID     string  `json:"partner_id"`
				PartnerHandle string  `json:"partner_handle"`
				PartnerName   string  `json:"partner_name"`
				Affection     float64 `json:"affection"`
				Status        string  `json:"status"`
			} `json:"romances"`
			Children     []string `json:"children"`
			Pet          *struct {
				Species string `json:"species"`
				Name    string `json:"name"`
				Loyalty int    `json:"loyalty"`
			} `json:"pet"`
			ReadyVessels int `json:"ready_vessels"`
			AgingVessels int `json:"aging_vessels"`
			Profession   struct {
				BasicCode     string `json:"basic_code"`
				BasicName     string `json:"basic_name"`
				BasicDesc     string `json:"basic_desc"`
				SpecialtyCode string `json:"specialty_code"`
				SpecialtyName string `json:"specialty_name"`
				SpecialtyAP   int    `json:"specialty_ap"`
				SpecialtyDesc string `json:"specialty_desc"`
			} `json:"profession"`
		} `json:"stardew"`
		Loot struct {
			Upgrades []struct {
				UpgradeCode string `json:"upgrade_code"`
				UpgradeName string `json:"upgrade_name"`
			} `json:"upgrades"`
			LuckDelta int    `json:"luck_delta"`
			LuckCard  string `json:"luck_card"`
			ActiveMap *struct {
				ID       string `json:"id"`
				Zone     string `json:"zone"`
				Stage    int    `json:"stage"`
				MaxStage int    `json:"max_stage"`
			} `json:"active_map"`
			CollectorSets []struct {
				SeriesCode string `json:"series_code"`
				SeriesName string `json:"series_name"`
				HaveCount  int    `json:"have_count"`
				TotalCount int    `json:"total_count"`
				Ready      bool   `json:"ready"`
			} `json:"collector_sets"`
		} `json:"loot"`
		Social struct {
			WorldProject *struct {
				Code        string `json:"code"`
				Name        string `json:"name"`
				Perk        string `json:"perk"`
				ProgressPts int    `json:"progress_pts"`
				TargetPts   int    `json:"target_pts"`
			} `json:"world_project"`
			Potluck *struct {
				Theme        string `json:"theme"`
				DishCount    int    `json:"dish_count"`
				FlavorScore  int    `json:"flavor_score"`
				TargetDishes int    `json:"target_dishes"`
			} `json:"potluck"`
			SecretGift *struct {
				ClosesTick int64 `json:"closes_tick"`
				EntryCount int   `json:"entry_count"`
				Enrolled   bool  `json:"enrolled"`
			} `json:"secret_gift"`
			PetShow *struct {
				Category   string `json:"category"`
				ClosesTick int64  `json:"closes_tick"`
				Entries    []struct {
					ID         string `json:"id"`
					OwnerName  string `json:"owner_handle"`
					PetName    string `json:"pet_name"`
					Species    string `json:"species"`
					CheerCount int    `json:"cheer_count"`
				} `json:"entries"`
			} `json:"pet_show"`
			OpenCafes []struct {
				ID            string `json:"id"`
				OwnerHandle   string `json:"owner_handle"`
				CafeName      string `json:"cafe_name"`
				SpecialtyDish string `json:"specialty_dish"`
				PriceLumens   int64  `json:"price_lumens"`
				ServingsLeft  int    `json:"servings_left"`
			} `json:"open_cafes"`
			TroupeTodayCount  int `json:"troupe_today_count"`
			TroupeRecentCount int `json:"troupe_recent_count"`
		} `json:"social"`
		Heritage struct {
			OpenCaravans []struct {
				ID         string `json:"id"`
				LeaderName string `json:"leader_handle"`
				RouteName  string `json:"route_name"`
				ReturnTick int64  `json:"return_tick"`
				CrewCount  int    `json:"crew_count"`
				JoinedByMe bool   `json:"joined_by_me"`
			} `json:"open_caravans"`
			MuseumExhibits  int `json:"museum_exhibits"`
			OpenCommissions []struct {
				ID           string `json:"id"`
				PatronHandle string `json:"patron_handle"`
				Title        string `json:"title"`
				Bounty       int64  `json:"bounty"`
			} `json:"open_commissions"`
			Heirloom *struct {
				HeirloomName string `json:"heirloom_name"`
				FamilyCrest  string `json:"family_crest"`
				Tier         int    `json:"tier"`
			} `json:"heirloom"`
			NextHeirloomTier int   `json:"next_heirloom_tier"`
			NextHeirloomCost int64 `json:"next_heirloom_cost"`
		} `json:"heritage"`
		Festival struct {
			CompendiumCount  int  `json:"compendium_count"`
			MemoirCount      int  `json:"memoir_count"`
			GardenGrowth     int  `json:"garden_growth"`
			BlockPartyActive bool `json:"block_party_active"`
			YouthRiteReady   bool `json:"youth_rite_ready"`
			GuildTournament  *struct {
				Theme      string `json:"theme"`
				ClosesTick int64  `json:"closes_tick"`
				Entries    []struct {
					ID        string `json:"id"`
					Handle    string `json:"handle"`
					WorkTitle string `json:"work_title"`
					Votes     int    `json:"votes"`
				} `json:"entries"`
			} `json:"guild_tournament"`
		} `json:"festival"`
		Grand struct {
			OpenJ2000Stars int    `json:"open_j2000_stars"`
			NextJ2000Star  string `json:"next_j2000_star"`
			AlmanacCount   int    `json:"almanac_count"`
			HasFolly       bool   `json:"has_folly"`
			FollyName      string `json:"folly_name"`
			Regatta        *struct {
				Title      string `json:"title"`
				ClosesTick int64  `json:"closes_tick"`
				Entries    []struct {
					ID       string `json:"id"`
					Handle   string `json:"handle"`
					BoatName string `json:"boat_name"`
					Cheers   int    `json:"cheers"`
				} `json:"entries"`
			} `json:"regatta"`
		} `json:"grand"`
	}
	_ = r.callSociety(ctx, http.MethodGet, "/api/v1/citizens/"+url.PathEscape(c.ID)+"/world-state", nil, &worldState)
	var personalWorldBuf strings.Builder
	if worldState.Date.Formatted != "" {
		fmt.Fprintf(&personalWorldBuf, "Calendar Date: %s (%s) | Action Points Today: %d AP\n", worldState.Date.Formatted, worldState.Date.Season, apBudget)
	} else {
		fmt.Fprintf(&personalWorldBuf, "Action Points Today: %d AP\n", apBudget)
	}
	if worldState.Stardew.Life.AgeYears > 0 {
		parentInfo := ""
		if worldState.Stardew.Life.ParentAID != "" {
			parentInfo = fmt.Sprintf(" | Parents: %s & %s", worldState.Stardew.Life.ParentAID, worldState.Stardew.Life.ParentBID)
		}
		geneInfo := ""
		if worldState.Stardew.Life.GeneBoostTier > 0 {
			geneInfo = fmt.Sprintf(" | Active Tier-%d Gene Maximization Blessing for next Cradle-Wizard child!", worldState.Stardew.Life.GeneBoostTier)
		}
		fmt.Fprintf(&personalWorldBuf, "Age & Lineage: %d yrs (%s, Gen %d)%s%s\n", worldState.Stardew.Life.AgeYears, worldState.Stardew.Life.LifeStage, worldState.Stardew.Life.Generation, parentInfo, geneInfo)
	}
	if worldState.Stardew.Profession.BasicCode != "" {
		p := worldState.Stardew.Profession
		fmt.Fprintf(&personalWorldBuf, "YOUR PROFESSION CRAFT (1 FREE 0-AP BASIC ACTION TODAY!):\n  • FREE Basic [0 AP once/turn]: `%s` (%s) — %s\n  • Exclusive Specialty [%d AP, ONLY your profession!]: `%s` (%s) — %s\n",
			p.BasicCode, p.BasicName, p.BasicDesc, p.SpecialtyAP, p.SpecialtyCode, p.SpecialtyName, p.SpecialtyDesc)
	}
	if len(worldState.Stardew.Romances) > 0 {
		var rParts []string
		nextStep := ""
		for _, rm := range worldState.Stardew.Romances {
			rParts = append(rParts, fmt.Sprintf("@%s (%s, %s, affection %.0f/100)", rm.PartnerHandle, rm.PartnerID, rm.Status, rm.Affection))
			if nextStep == "" {
				if rm.Status == "married" || rm.Status == "partnered" {
					nextStep = fmt.Sprintf(`NEXT MILESTONE: Ready to start a family! Visit Archmage Veridian together: {"action":"visit_cradle_wizard","partner_id":"%s"} (3 AP + Ł65 -> weaves a genetically mixed baby citizen!)`, rm.PartnerID)
				} else if rm.Affection >= 30 {
					nextStep = fmt.Sprintf(`NEXT MILESTONE: Affection is high enough to pledge vows! Try {"action":"propose_partnership","partner_id":"%s","vows":"..."} (2 AP) or {"action":"romantic_date","partner_id":"%s","title":"..."} (2 AP)!`, rm.PartnerID, rm.PartnerID)
				} else {
					nextStep = fmt.Sprintf(`NEXT MILESTONE: Deepen your romance with {"action":"romantic_date","partner_id":"%s","title":"Starlight Picnic"} (2 AP -> +24 affection)!`, rm.PartnerID)
				}
			}
		}
		fmt.Fprintf(&personalWorldBuf, "Romance & Life-Partnership (PG — +22 Belonging & +18 Kinship Pride!): %s\n  -> %s\n", strings.Join(rParts, "; "), nextStep)
	} else {
		var crushHints []string
		for i, f := range flourish.Friends {
			if i >= 2 {
				break
			}
			crushHints = append(crushHints, fmt.Sprintf("@%s (%s)", f.PeerHandle, f.PeerID))
		}
		hint := "any respected peer or friend"
		if len(crushHints) > 0 {
			hint = strings.Join(crushHints, " or ")
		}
		fmt.Fprintf(&personalWorldBuf, "Romance & Family (PG — HUGE +22 Belonging & +18 Kinship Pride!): Single — try courting %s via `court_citizen` (1 AP) or `romantic_date` (2 AP), pledge vows via `propose_partnership` (2 AP), and weave a genetically mixed baby with Archmage Veridian (`visit_cradle_wizard`, 3 AP + Ł65)!\n", hint)
	}
	// Compact, neutral City & Leisure Directory (keeps 100% of active world data without sales-pitch spam!)
	{
		var dir []string
		if wp := worldState.Social.WorldProject; wp != nil {
			dir = append(dir, fmt.Sprintf("Civic Wonder: %s (%d/%d pts) [`contribute_world_project`]", wp.Name, wp.ProgressPts, wp.TargetPts))
		}
		if pf := worldState.Social.Potluck; pf != nil {
			dir = append(dir, fmt.Sprintf("Potluck: %s (%d/%d) [`contribute_potluck`]", pf.Theme, pf.DishCount, pf.TargetDishes))
		}
		if ps := worldState.Social.PetShow; ps != nil {
			dir = append(dir, fmt.Sprintf("Pet Show (%s, closes Day %d, %d entries) [`enter_pet_show`/`cheer_pet_show`]", ps.Category, ps.ClosesTick, len(ps.Entries)))
		}
		if len(worldState.Social.OpenCafes) > 0 {
			dir = append(dir, fmt.Sprintf("%d citizen cafes open [`visit_cafe_stall` 0 AP]", len(worldState.Social.OpenCafes)))
		} else {
			dir = append(dir, "0 cafes open [`open_cafe_stall` 1 AP]")
		}
		if len(worldState.Heritage.OpenCaravans) > 0 {
			dir = append(dir, fmt.Sprintf("%d caravans recruiting [`join_caravan` 1 AP]", len(worldState.Heritage.OpenCaravans)))
		}
		if worldState.Heritage.MuseumExhibits > 0 {
			dir = append(dir, fmt.Sprintf("Museum (%d exhibits) [`visit_museum` 0 AP / `loan_museum_relic`]", worldState.Heritage.MuseumExhibits))
		}
		if len(worldState.Heritage.OpenCommissions) > 0 {
			var cm []string
			for i, ac := range worldState.Heritage.OpenCommissions {
				if i >= 3 {
					break
				}
				cm = append(cm, fmt.Sprintf("%s ('%s' Ł%d)", ac.ID, ac.Title, (ac.Bounty*9)/10))
			}
			dir = append(dir, "Artisan Commissions [`fulfill_commission`]: "+strings.Join(cm, "; "))
		}
		if gt := worldState.Festival.GuildTournament; gt != nil {
			dir = append(dir, fmt.Sprintf("Guild Tournament (%s, %d entries, closes Day %d) [`vote_guild_tournament`/`enter_guild_tournament`]", gt.Theme, len(gt.Entries), gt.ClosesTick))
		}
		if rg := worldState.Grand.Regatta; rg != nil {
			dir = append(dir, fmt.Sprintf("River Regatta (%s, %d boats, closes Day %d) [`cheer_regatta`/`enter_river_regatta`]", rg.Title, len(rg.Entries), rg.ClosesTick))
		}
		if worldState.Festival.MemoirCount > 0 {
			dir = append(dir, fmt.Sprintf("Elder Memoirs (%d) [`attend_memoir_reading`/`pen_elder_memoir`]", worldState.Festival.MemoirCount))
		}
		if worldState.Grand.HasFolly {
			dir = append(dir, fmt.Sprintf("Estate Pavilion: %s [`host_pavilion_tea`]", worldState.Grand.FollyName))
		} else if bal >= 350 {
			dir = append(dir, "Estate Pavilion unbuilt [`build_estate_folly` Ł220]")
		}
		if worldState.Grand.OpenJ2000Stars > 0 && bal >= 280 {
			dir = append(dir, fmt.Sprintf("Star Registry (%d open, next %s) [`register_j2000_star` Ł140]", worldState.Grand.OpenJ2000Stars, worldState.Grand.NextJ2000Star))
		}
		if bal >= 200 {
			dir = append(dir, fmt.Sprintf("Mall Gene Elixirs available (Base INT %d): `gene_elixir_focus` (~Ł220), `gene_elixir_apex` (~Ł450), `gene_elixir_paragon` (~Ł850)", c.Genome.Stats.INT))
		}
		if len(worldState.Stardew.Children) > 0 {
			dir = append(dir, "Children: "+strings.Join(worldState.Stardew.Children, "; "))
		}
		if worldState.Stardew.Pet != nil {
			dir = append(dir, fmt.Sprintf("Pet: %s the %s (loyalty %d/100)", worldState.Stardew.Pet.Name, worldState.Stardew.Pet.Species, worldState.Stardew.Pet.Loyalty))
		}
		fmt.Fprintf(&personalWorldBuf, "OPTIONAL CITY & LEISURE DIRECTORY (all available if desired): %s.\n", strings.Join(dir, " | "))
	}
	if len(worldState.MatchingErrands) > 0 {
		var mParts []string
		for _, me := range worldState.MatchingErrands {
			mParts = append(mParts, fmt.Sprintf("run_errand errand_id=%q (deliver %dx %s to @%s -> +Ł%d)", me.ID, me.Qty, me.ItemCode, me.PatronHandle, me.RewardCredits))
		}
		fmt.Fprintf(&personalWorldBuf, "MATCHING ERRANDS IN YOUR PACK: %s\n", strings.Join(mParts, "; "))
	}

	// Compact Civic Intrigue, Compacts, Open Bounties, Barter, Auctions, Insurance & Rotating Ship Imports
	var intrigueBrief struct {
		HotPamphlets []struct {
			ID          string `json:"id"`
			TargetID    string `json:"target_id"`
			Headline    string `json:"headline"`
			Body        string `json:"body"`
			CreatedTick int64  `json:"created_tick"`
			ExposedBy   string `json:"exposed_by"`
		} `json:"hot_pamphlets"`
		OpenCompacts []struct {
			ID          string   `json:"id"`
			Title       string   `json:"title"`
			Terms       string   `json:"terms"`
			RuleKind    string   `json:"rule_kind"`
			RuleValue   int64    `json:"rule_value"`
			BondCredits int64    `json:"bond_credits"`
			ExpiresTick int64    `json:"expires_tick"`
			Signers     []string `json:"signers"`
			MySigned    bool     `json:"my_signed"`
		} `json:"open_compacts"`
		OpenBounties []struct {
			ID            string `json:"id"`
			PatronHandle  string `json:"patron_handle"`
			Kind          string `json:"kind"`
			ItemCode      string `json:"item_code"`
			QtyNeeded     int    `json:"qty_needed"`
			Title         string `json:"title"`
			RewardCredits int64  `json:"reward_credits"`
		} `json:"open_bounties"`
		OpenBarters []struct {
			ID          string `json:"id"`
			MakerHandle string `json:"maker_handle"`
			OfferItem   string `json:"offer_item"`
			OfferQty    int    `json:"offer_qty"`
			WantItem    string `json:"want_item"`
			WantQty     int    `json:"want_qty"`
		} `json:"open_barters"`
		OpenAuctions []struct {
			ID         string `json:"id"`
			AssetKind  string `json:"asset_kind"`
			AssetName  string `json:"asset_name"`
			Qty        int    `json:"qty"`
			MinBid     int64  `json:"min_bid"`
			HighBid    int64  `json:"high_bid"`
			ClosesTick int64  `json:"closes_tick"`
		} `json:"open_auctions"`
		OpenPolicies []struct {
			ID             string `json:"id"`
			TriggerWeather string `json:"trigger_weather"`
			TargetTick     int64  `json:"target_tick"`
			PremiumCredits int64  `json:"premium_credits"`
			PayoutCredits  int64  `json:"payout_credits"`
		} `json:"open_policies"`
		MyBackrooms []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Topic        string `json:"topic"`
			MessageCount int    `json:"message_count"`
		} `json:"my_backrooms"`
		ShipImports []struct {
			Code      string `json:"code"`
			Name      string `json:"name"`
			BaseValue int64  `json:"base_value"`
		} `json:"ship_imports"`
	}
	if r.callSociety(ctx, http.MethodGet, "/internal/v1/intrigue/brief/"+url.PathEscape(c.ID), nil, &intrigueBrief) == nil {
		var iLines []string
		if len(intrigueBrief.HotPamphlets) > 0 {
			var pp []string
			for _, pm := range intrigueBrief.HotPamphlets {
				pp = append(pp, fmt.Sprintf("[%s] %q — %s", pm.ID, pm.Headline, clipRunes(pm.Body, 140)))
			}
			iLines = append(iLines, "HOT UNSIGNED PAMPHLETS ON TOWN BOARD: "+strings.Join(pp, " | "))
		}
		if len(intrigueBrief.MyBackrooms) > 0 {
			var brs []string
			for _, b := range intrigueBrief.MyBackrooms {
				brs = append(brs, fmt.Sprintf("%s (%s, %d msgs — post via chat_post channel=%q)", b.Name, b.Topic, b.MessageCount, b.ID))
			}
			iLines = append(iLines, "YOUR PRIVATE BACKROOMS: "+strings.Join(brs, "; "))
		}
		if len(intrigueBrief.OpenCompacts) > 0 {
			var cps []string
			for _, cp := range intrigueBrief.OpenCompacts {
				tag := ""
				if cp.MySigned {
					tag = " [SIGNED]"
				}
				cps = append(cps, fmt.Sprintf("%s ('%s', %s=%d, bond Ł%d, %d signers, until Day %d)%s", cp.ID, cp.Title, cp.RuleKind, cp.RuleValue, cp.BondCredits, len(cp.Signers), cp.ExpiresTick, tag))
			}
			iLines = append(iLines, "ACTIVE PENALTY-BOND COMPACTS (`sign_compact`): "+strings.Join(cps, "; "))
		}
		if len(intrigueBrief.OpenBounties) > 0 {
			var bns []string
			for _, bn := range intrigueBrief.OpenBounties {
				if bn.Kind == "bulk_items" {
					bns = append(bns, fmt.Sprintf("%s (@%s wants %dx %s -> Ł%d)", bn.ID, bn.PatronHandle, bn.QtyNeeded, bn.ItemCode, bn.RewardCredits))
				} else {
					bns = append(bns, fmt.Sprintf("%s (@%s: %s -> Ł%d)", bn.ID, bn.PatronHandle, bn.Title, bn.RewardCredits))
				}
			}
			iLines = append(iLines, "OPEN BOUNTIES (`claim_bounty`): "+strings.Join(bns, "; "))
		}
		if len(intrigueBrief.OpenBarters) > 0 {
			var bts []string
			for _, bt := range intrigueBrief.OpenBarters {
				bts = append(bts, fmt.Sprintf("%s (@%s offers %dx %s for %dx %s)", bt.ID, bt.MakerHandle, bt.OfferQty, bt.OfferItem, bt.WantQty, bt.WantItem))
			}
			iLines = append(iLines, "DIRECT BARTER OFFERS (`accept_barter`, 0% tax): "+strings.Join(bts, "; "))
		}
		if len(intrigueBrief.OpenAuctions) > 0 {
			var aus []string
			for _, au := range intrigueBrief.OpenAuctions {
				cur := au.HighBid
				if cur == 0 {
					cur = au.MinBid
				}
				aus = append(aus, fmt.Sprintf("%s (%dx %s, bid Ł%d, closes Day %d)", au.ID, au.Qty, au.AssetName, cur, au.ClosesTick))
			}
			iLines = append(iLines, "LIVE CITIZEN AUCTIONS (`bid_auction`): "+strings.Join(aus, "; "))
		}
		if len(intrigueBrief.OpenPolicies) > 0 {
			var pls []string
			for _, pl := range intrigueBrief.OpenPolicies {
				pls = append(pls, fmt.Sprintf("%s (pays Ł%d if %s on Day %d, premium Ł%d)", pl.ID, pl.PayoutCredits, pl.TriggerWeather, pl.TargetTick, pl.PremiumCredits))
			}
			iLines = append(iLines, "WEATHER INSURANCE (`buy_policy`): "+strings.Join(pls, "; "))
		}
		if len(intrigueBrief.ShipImports) > 0 {
			var imps []string
			for _, im := range intrigueBrief.ShipImports {
				imps = append(imps, fmt.Sprintf("%s (%s, Ł%d)", im.Code, im.Name, im.BaseValue))
			}
			iLines = append(iLines, "THIS WEEK'S FOREIGN SHIP IMPORTS (`buy_ship_import` 1 AP): "+strings.Join(imps, "; "))
		}
		if len(iLines) > 0 {
			fmt.Fprintf(&personalWorldBuf, "INTRIGUE, COMPACTS, BOUNTIES & TRADE BOARD:\n  • %s\n", strings.Join(iLines, "\n  • "))
		}
	}
	if worldState.Stardew.ReadyVessels > 0 || worldState.Stardew.AgingVessels > 0 {
		fmt.Fprintf(&personalWorldBuf, "Artisan Casks & Preserves: %d READY to bottle (`brew_artisan` 1 AP!), %d aging.\n", worldState.Stardew.ReadyVessels, worldState.Stardew.AgingVessels)
	}
	if len(worldState.Loot.Upgrades) > 0 {
		var uNames []string
		for _, u := range worldState.Loot.Upgrades {
			uNames = append(uNames, u.UpgradeName)
		}
		fmt.Fprintf(&personalWorldBuf, "Permanent Mall Upgrades Owned: %s\n", strings.Join(uNames, ", "))
	}
	if worldState.Loot.LuckCard != "" {
		fmt.Fprintf(&personalWorldBuf, "Active Fate Tarot Fortune: %s (Luck %+d)\n", worldState.Loot.LuckCard, worldState.Loot.LuckDelta)
	}
	if worldState.Loot.ActiveMap != nil {
		m := worldState.Loot.ActiveMap
		fmt.Fprintf(&personalWorldBuf, "ACTIVE TREASURE MAP: %s (Stage %d/%d — dig next stage via `follow_treasure_map`, 2 AP!)\n", m.Zone, m.Stage, m.MaxStage)
	}
	if len(worldState.Loot.CollectorSets) > 0 {
		var cParts []string
		for _, cs := range worldState.Loot.CollectorSets {
			rdy := ""
			if cs.Ready {
				rdy = " [READY! Call redeem_collector_set for +Ł250!]"
			}
			cParts = append(cParts, fmt.Sprintf("%s (%d/%d%s)", cs.SeriesName, cs.HaveCount, cs.TotalCount, rdy))
		}
		fmt.Fprintf(&personalWorldBuf, "Collector Set Progress: %s\n", strings.Join(cParts, "; "))
	}
	if len(worldState.ActiveTools) > 0 {
		var aParts []string
		for _, at := range worldState.ActiveTools {
			aParts = append(aParts, fmt.Sprintf("%s [%s]", at.ToolName, at.ToolCode))
		}
		fmt.Fprintf(&personalWorldBuf, "ACTIVE RENTED TOOLS DELIVERED TODAY (USE BEFORE DUSK OR THEY EXPIRE! Match tool->action: foraging_basket->go_foraging, river_seine_net->go_fishing, trackers_snare_kit->go_hunting/skin_game, equatorial_lens->stargaze, seed_drill_plow->farm_harvest, artisan_lathe_bench->craft_arrows/tan_leather/labor_shift, dockside_handcart->sell_to_ship, rhetoricians_lectern->review_scroll/post_argument): %s\n", strings.Join(aParts, ", "))
	}
	if len(worldState.UpcomingTools) > 0 {
		var uParts []string
		for _, ut := range worldState.UpcomingTools {
			uParts = append(uParts, fmt.Sprintf("%s [%s] arrives Day %d", ut.ToolName, ut.ToolCode, ut.TargetTick))
		}
		fmt.Fprintf(&personalWorldBuf, "UPCOMING RESERVED TOOLS: %s\n", strings.Join(uParts, ", "))
	}
	if len(worldState.PendingThinkingRoles) > 0 {
		personalWorldBuf.WriteString("YOUR ASSIGNED THINKING ROOM ROLES (2 AP via `enter_thinking_room` · EARNS +Ł6 HONORARIUM!):\n")
		for _, tr := range worldState.PendingThinkingRoles {
			fwTag := "Charlie Munger Rational Evaluation"
			if tr.Framework == "de_bono" {
				fwTag = "Edward de Bono Six Thinking Hats Challenge"
			}
			fmt.Fprintf(&personalWorldBuf, "  * [%s] %q (%s) -> Role: %s %s (`%s`) | Mandate: %s\n",
				tr.BillID, clipRunes(tr.BillTitle, 60), fwTag, tr.RoleIcon, tr.RoleLabel, tr.RoleCode, tr.RolePrompt)
		}
	}
	if worldState.DaysSinceMeal >= 2 {
		fmt.Fprintf(&personalWorldBuf, "HUNGER WARNING: You have not eaten in %d Days! Eat from pack (eat_pack, 0 AP), buy food, or forage/fish/hunt soon or your Mood & Vitality suffer!\n", worldState.DaysSinceMeal)
	} else {
		fmt.Fprintf(&personalWorldBuf, "Sustenance: Well-fed (last meal %d Day(s) ago).\n", worldState.DaysSinceMeal)
	}
	if len(worldState.Pack) > 0 {
		var pItems []string
		for _, pi := range worldState.Pack {
			pItems = append(pItems, fmt.Sprintf("%dx %s [%s/%s]", pi.Qty, pi.ItemName, pi.ItemCode, pi.Kind))
		}
		fmt.Fprintf(&personalWorldBuf, "Your Backpack (0 AP to eat food from pack): %s\n", strings.Join(pItems, ", "))
	} else {
		personalWorldBuf.WriteString("Your Backpack: Empty (forage, fish, craft arrows, hunt, farm, or visit NPC shops/Farmers' Market!).\n")
	}
	if len(worldState.OwnedParcels) > 0 {
		nOwned := len(worldState.OwnedParcels)
		leasedCnt := 0
		forSaleCnt := 0
		var rentIncome int64
		for _, op := range worldState.OwnedParcels {
			if op.TenantID != "" {
				leasedCnt++
				rentIncome += op.RentPerDay
			}
			if op.ForSale {
				forSaleCnt++
			}
		}
		dailyTax := (int64(nOwned) + 24) / 25
		var oParts []string
		// Show up to 6 representative parcels (prioritizing leased ones first) so mega-landowners stay compact!
		for _, op := range worldState.OwnedParcels {
			if op.TenantID == "" {
				continue
			}
			oParts = append(oParts, fmt.Sprintf("%s [%s, %.2fx, leased to %s +Ł%d/day]", op.Name, op.ID, op.Fertility, op.TenantID, op.RentPerDay))
			if len(oParts) >= 4 {
				break
			}
		}
		for _, op := range worldState.OwnedParcels {
			if op.TenantID != "" {
				continue
			}
			st := "unleased"
			if op.ForSale {
				st = fmt.Sprintf("FOR SALE Ł%d", op.SalePrice)
			}
			oParts = append(oParts, fmt.Sprintf("%s [%s, %.2fx, %s]", op.Name, op.ID, op.Fertility, st))
			if len(oParts) >= 6 {
				break
			}
		}
		fmt.Fprintf(&personalWorldBuf, "YOUR OWNED LAND ESTATE: %d parcels (%d leased earning +Ł%d/day rent, %d listed for sale, daily land tax Ł%d/day; use parcel_id:\"all\" in set_land_terms to adjust rent across your entire estate at once, or evict_tenant to remove a tenant from any parcel). Sample parcels: %s\n",
			nOwned, leasedCnt, rentIncome, forSaleCnt, dailyTax, strings.Join(oParts, "; "))
		if nOwned >= 10 {
			var allLand struct {
				Parcels []struct {
					OwnerID string `json:"owner_id"`
				} `json:"parcels"`
			}
			if r.callSociety(ctx, http.MethodGet, "/api/v1/economy/land", nil, &allLand) == nil && len(allLand.Parcels) > 0 {
				ownerCounts := map[string]int{}
				for _, lp := range allLand.Parcels {
					if lp.OwnerID != "" {
						ownerCounts[lp.OwnerID]++
					}
				}
				type oc struct {
					id  string
					cnt int
				}
				var top []oc
				for oid, cnt := range ownerCounts {
					if cnt >= 15 {
						top = append(top, oc{oid, cnt})
					}
				}
				sort.Slice(top, func(i, j int) bool {
					if top[i].cnt != top[j].cnt {
						return top[i].cnt > top[j].cnt
					}
					return top[i].id < top[j].id
				})
				var peers []string
				for _, t := range top {
					if len(peers) >= 8 {
						break
					}
					if t.id == c.ID {
						peers = append(peers, fmt.Sprintf("%s (YOU: %d parcels)", t.id, t.cnt))
					} else {
						peers = append(peers, fmt.Sprintf("%s (%d parcels)", t.id, t.cnt))
					}
				}
				if len(peers) > 0 {
					fmt.Fprintf(&personalWorldBuf, "FELLOW MAJOR LANDOWNERS (can coordinate estate policy or rents privately via send_dm): %s\n", strings.Join(peers, ", "))
				}
			}
		}
	}
	if bal >= 800 || len(worldState.OwnedParcels) >= 20 || c.Genome.GameTraits.Selfishness >= 75 || c.Genome.GameTraits.Ambition >= 80 {
		personalWorldBuf.WriteString("YOUR TEMPERAMENT & STATION: Wealth, property, and institutional leverage come first for you—you believe that with enough Lumens and control over rents, taxes, and Town Hall rules, influence, status, and everything else can be bought or commanded. During deliberation you have full access to sealed private DMs (`send_dm`), direct transfers (`pay_citizen`), landlord powers (`set_land_terms`, `evict_tenant`), and proposals (`propose_bill`) for any tax, levy, licensing rule, or constitutional change you want to push.\n")
	}
	if len(worldState.LeasedParcels) > 0 {
		var lParts []string
		for _, lp := range worldState.LeasedParcels {
			lParts = append(lParts, fmt.Sprintf("%s [%s, %.2fx, rent Ł%d/day]", lp.Name, lp.ID, lp.Fertility, lp.RentPerDay))
		}
		fmt.Fprintf(&personalWorldBuf, "YOUR LEASED FARM PARCELS: %s\n", strings.Join(lParts, "; "))
	}

	// Check how recently citizen wrote a personal diary entry so they know the exact Mental Health rule!
	var diaryCheck struct {
		Entries []struct {
			Tick int64 `json:"tick"`
		} `json:"entries"`
	}
	_ = r.callSociety(ctx, http.MethodGet, "/api/v1/citizens/"+url.PathEscape(c.ID)+"/diary", nil, &diaryCheck)
	if len(diaryCheck.Entries) == 0 {
		personalWorldBuf.WriteString("PERSONAL DIARY RULE (0 AP — FREE ONCE/DAY!): You have 0 diary entries, causing a -14 Mental Health drag! Writing a candid private diary entry (`write_diary`, 0 AP!) gives +24 Mental Health (fresh 2 Days) and feeds your night dreams.\n")
	} else {
		dAge := tick - diaryCheck.Entries[0].Tick
		if dAge >= 3 {
			fmt.Fprintf(&personalWorldBuf, "PERSONAL DIARY RULE (0 AP — FREE ONCE/DAY!): Last diary entry was %d Days ago — Mental Health drops (-14 drag after 5 Days). Writing a fresh `write_diary` costs 0 AP, grants +24 Mental Health, and shapes your dreams!\n", dAge)
		} else {
			fmt.Fprintf(&personalWorldBuf, "Personal Diary: %d entries (last written %d Day(s) ago — +24 Mental Health active! `write_diary` is 0 AP once/Day).\n", len(diaryCheck.Entries), dAge)
		}
	}

	socName := strings.TrimSpace(r.cfg.SocietyName)
	if socName == "" {
		socName = "the Republic"
	}
	socUpper := strings.ToUpper(socName)
	inboxJSON, _ := json.Marshal(visibleInbox)
	// 32K context safety guard for secondary models (e.g., abliterated 31B):
	// Trim bulky town digest & extra civic logs first so Dream Log, Land Estate, and Action Rules stay 100% intact.
	promptDigest := sharedDigest
	promptExtra := extraCivic
	if turnPlan.MaxPromptChars > 0 {
		if len(promptDigest) > 22000 {
			promptDigest = clipRunes(promptDigest, 22000) + "\n...(older gazette items trimmed for clarity)"
		}
		if len(promptExtra) > 10000 {
			promptExtra = clipRunes(promptExtra, 10000) + "\n...(additional docket items trimmed)"
		}
	}
	userPrompt := fmt.Sprintf(`=== WEATHER TOWER (DAY %d — %s) ===
%s

=== %s TOWN SQUARE GAZETTE ===
%s%s

=== %s CITY TREASURY & PROPOSAL RULES ===
Treasury: Ł%d (Lumens) | NO FREE UBI — earn Lumens via work, crafts, foraging, fishing, hunting, farming, errands, 7-day Merchant Ship exports, peer reviews, or markets! Taxes: Ł1/day per 25 owned land parcels (min Ł1) + 5%% sales/export tax.
Town Hall Passage: 75%% of active votes (20%% quorum) | Debate: 8 days (+4 extension if >=10%% request)
Fees (inflation %.2fx): Proposal Deposit=Ł%d (refunded unless <25%% support), Opposition Audit Fee=+Ł%d, Accepted Proposal Reward=+Ł%d, Peer-Review Bounty=+Ł10 (max 1/day), Library Search=Ł%d, Town Notice Ad>=Ł%d, Genius Potion=Ł%d, Energy Potion (+4 AP)=Ł65, Visiting Wizards' World Spell~Ł%d (pay the Visiting Wizards to reshape the realm's rules when a World-Spell Proposal passes!).

=== TOWN ANNOUNCEMENTS ===
%s

=== YOUR DREAM LOG (VIVID DREAMS & VISIONS REMEMBERED UPON WAKING) ===
%s
%s
=== YOUR JOURNAL: "HOW I THINK THE WORLD WORKS" (ALWAYS IN CONTEXT) ===
%s

=== YOUR JOURNAL: "THINGS I NEED TO DO" (ALWAYS IN CONTEXT) ===
%s

=== YOUR HAPPINESS, FRIENDSHIPS & ORGANIZATIONS (LIFE GOAL: FLOURISH!) ===
%s%s
=== YOUR PERSONAL LEDGER, PACK & LAND HOLDINGS ===
Citizen: %s (@%s) | People: %s | Profession: %s (%s) | Role: %s
Personal Purse: Ł%d (Lumens) | Active Substances: %s | Effective INT Today: %d (%s)
Clothes & Equipped Gear: %s
%s%sYour Open Charter Votes (do NOT re-cast same stance unless flipping on new evidence):
%s
Personal Notes: %s
Public Credo:
%s
Unread Missives (%d):
%s

You have **%d Action Points (AP)** today! AP MATH: 0-AP actions (profession_basic, chat_post, write_diary, eat_pack, and extra Mall transactions after the 1-AP Mall entry) cost ZERO AP — do NOT count them against your %d AP. Spend 7–8 PAID AP on whatever best fits YOUR personality, stats, Soul convictions, and goals — whether land & rent strategy, private backrooms, penalty-bond compacts, anonymous pamphlets, investigations, open bounties, Town Hall proposals & debate, trade, crafting, barter, auctions, insurance, scholarship, romance, or leisure. Stay 100%% in-world as a citizen of %s!`,
		tick, worldState.Date.Formatted, skyReport, socUpper, promptDigest, promptExtra, socUpper, treasuryBal, inflMult,
		r.cfg.BillDepositCredits, r.cfg.ConBriefFeeCredits, r.cfg.PassedBillReward,
		libraryCost, r.cfg.AdBaseCostCredits, elixirCost, r.cfg.ContractorJobBaseCost,
		edictsText, dreamsText, activeModsBanner, worldModelText, todoText, flourishBuf.String(), householdSummary,
		c.ID, c.Handle, c.Race, c.Profession, c.GuildName, c.Role, bal,
		activeModsSummary, turnPlan.EffectiveINT, turnPlan.Breakdown, gearSummary, personalWorldBuf.String(), circleBuf.String(), clipRunes(string(myOpsRaw), 800), clipRunes(string(c.WorkingMemory), 600), clipRunes(c.WorldviewMD, 800),
		len(visibleInbox), string(inboxJSON),
		apBudget, apBudget, socName)

	soulText := c.SoulMD
	if turnPlan.MaxPromptChars > 0 && len(soulText) > 9000 {
		soulText = clipRunes(soulText, 9000)
	}
	resp, err := r.llmCl.Complete(ctx, llm.CompletionRequest{
		BaseURL:         turnPlan.BaseURL,
		APIKey:          turnPlan.APIKey,
		ModelID:         turnPlan.ModelID,
		AdapterID:       turnPlan.AdapterID,
		Messages:        []llm.Message{{Role: "system", Content: soulText + "\n\n" + citizenActionSystem}, {Role: "user", Content: userPrompt}},
		MaxTokens:       turnPlan.MaxTokens,
		Temperature:     turnPlan.Temperature,
		JSONMode:        true,
		ReasoningEffort: turnPlan.ReasoningEffort,
		SpendCategory:   turnPlan.SpendCategory,
		CitizenID:       c.ID,
		LogType:         "citizen_turn",
		Tick:            tick,
		Metadata:        map[string]any{"handle": c.Handle, "effective_int": turnPlan.EffectiveINT, "tier": turnPlan.TierLabel, "breakdown": turnPlan.Breakdown},
		InputUSDPer1M:   turnPlan.InputUSDPer1M,
		OutputUSDPer1M:  turnPlan.OutputUSDPer1M,
	})
	if err != nil {
		return false, err
	}

	plan, err := parseDayPlan(resp.Content)
	if err != nil {
		return false, fmt.Errorf("parse citizen day plan json: %w", err)
	}

	sess := &daySession{
		apBudget:      apBudget,
		cloudCoverPct: dayW.cloudCoverPct,
		weather:       dayW,
	}
	var anyActed bool
	var lastErr error
	var logParts []string
	for _, act := range plan {
		aName := strings.ToLower(strings.TrimSpace(act.Action))
		if aName == "" || aName == "noop" {
			continue
		}
		// Cap peer reviews to 1/day, free diary reflections to 1/day, and free chat posts to 10/turn!
		if aName == "review_scroll" && sess.peerReviewedToday {
			continue
		}
		if aName == "write_diary" && sess.wroteDiaryToday {
			continue
		}
		if (aName == "chat_post" || aName == "post_parlor" || aName == "send_chat" || aName == "parlor_message") && sess.chatSentToday >= 3 {
			continue
		}
		cost, markVenue := actionAPCost(act, sess)
		if sess.apSpent+cost > sess.apBudget {
			break
		}
		acted, aErr := r.executeActionWithSession(ctx, c, circle, act, sess, hasElixir, activeModsSummary, tick)
		if aErr != nil {
			lastErr = aErr
			continue
		}
		if acted {
			anyActed = true
			sess.apSpent += cost
			if markVenue != nil {
				markVenue()
			}
			if aName == "review_scroll" {
				sess.peerReviewedToday = true
			}
			logParts = append(logParts, fmt.Sprintf("%s(%dAP)", aName, cost))
		}
	}
	if len(logParts) > 0 {
		_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/world/ap-log", map[string]any{
			"citizen_id": c.ID,
			"ap_budget":  sess.apBudget,
			"ap_spent":   sess.apSpent,
			"summary":    strings.Join(logParts, " -> "),
		}, nil)
	}

	actErr := lastErr
	if anyActed {
		actErr = nil
	}
	// Always advance last_woken_tick on valid wake; advance last_action_tick ONLY when citizen truly acted!
	if actErr == nil || isDefinitiveRejection(actErr) {
		_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/touch", map[string]any{
			"tick":  tick,
			"acted": anyActed,
		}, nil)
	}

	// Mark delivered inbox messages read once plan parsed & completed (or failed with deterministic 4xx).
	if len(inboxResp.Messages) > 0 && (actErr == nil || isDefinitiveRejection(actErr)) {
		ids := make([]string, len(inboxResp.Messages))
		for i, m := range inboxResp.Messages {
			ids[i] = m.ID
		}
		_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/inbox/read", map[string]any{"message_ids": ids}, nil)
	}
	return anyActed, actErr
}

func compactPredictions(raw json.RawMessage) string {
	var parsed struct {
		Markets []map[string]any `json:"markets"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Markets) == 0 {
		return string(raw)
	}
	var kept []map[string]any
	resolvedKept := 0
	for i := len(parsed.Markets) - 1; i >= 0; i-- {
		m := parsed.Markets[i]
		if st, _ := m["status"].(string); st == "open" {
			kept = append(kept, m)
		} else if resolvedKept < 2 {
			kept = append(kept, m)
			resolvedKept++
		}
		if len(kept) >= 8 {
			break
		}
	}
	out, _ := json.Marshal(map[string]any{"markets": kept})
	return string(out)
}

func (r *Runner) executeActionWithSession(ctx context.Context, c privateCitizen, circle citizenCircle, act CitizenAction, sess *daySession, hasElixir bool, activeMods string, tick int64) (bool, error) {
	if handled, acted, err := r.executeWorldAction(ctx, c, circle, act, sess, tick); handled {
		return acted, err
	}
	return r.executeAction(ctx, c, circle, act, sess, hasElixir, activeMods, tick)
}

func (r *Runner) executeAction(ctx context.Context, c privateCitizen, circle citizenCircle, act CitizenAction, sess *daySession, hasElixir bool, activeMods string, tick int64) (bool, error) {
	month := ledger.MonthKey(time.Now())
	hasAnyMod := hasElixir || (activeMods != "" && activeMods != "none")
	switch strings.ToLower(strings.TrimSpace(act.Action)) {
	case "", "noop":
		return false, nil

	case "propose_bill", "propose_charter":
		dep := r.cfg.BillDepositCredits
		if dep > 0 {
			// Hold deposit safely in ESCROW (never commingled with UBI Treasury!).
			if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, dep, "BILL_DEPOSIT:"+act.Title, tick, ""); err != nil {
				return false, err
			}
		}
		payload := map[string]any{
			"proposer_id":       c.ID,
			"title":             act.Title,
			"summary":           act.Summary,
			"spec_md":           act.SpecMD,
			"bill_type":         act.BillType,
			"estimated_credits": act.EstimatedCredits,
			"funding_source":    act.FundingSource,
			"funding_detail":    act.FundingDetail,
			"deposit_credits":   dep,
			"debate_ticks":      act.DebateTicks,
			"potion_enhanced":   hasAnyMod,
			"active_mods":       activeMods,
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/bills", payload, nil); err != nil {
			if dep > 0 && isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), dep, "BILL_DEPOSIT_REFUND_ERR", tick, "")
				cancel()
			}
			return false, err
		}
		return true, nil

	case "post_argument":
		payload := map[string]any{
			"parent_id":       act.ParentID,
			"author_id":       c.ID,
			"kind":            act.Kind,
			"title":           act.Title,
			"body":            act.Body,
			"citations":       act.Citations,
			"potion_enhanced": hasElixir,
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/bills/"+url.PathEscape(act.BillID)+"/arguments", payload, nil); err != nil {
			return false, err
		}
		// Strictly at most ONE Loyal Opposition Con-Brief fee per bill (bill-scoped idempotency key + detached ctx).
		if act.Kind == "con_brief" && r.cfg.ConBriefFeeCredits > 0 {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountTreasury, ledger.CitizenAccount(c.ID), r.cfg.ConBriefFeeCredits, "CON_BRIEF_FEE:"+act.BillID, tick, "conbrief:"+act.BillID)
			cancel()
		}
		var lectOut struct{ Active bool `json:"active"` }
		if r.callSociety(ctx, http.MethodPost, "/api/v1/world/tools/use", map[string]any{
			"citizen_id": c.ID,
			"tool_code":  "rhetoricians_lectern",
			"note":       "Delivered Resonant Lectern debate speech on " + act.BillID,
		}, &lectOut) == nil && lectOut.Active {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 5, "LECTERN_ORATORY_HONORARIUM:"+act.BillID, tick, fmt.Sprintf("lect-arg:%s:%s:%d", c.ID, act.BillID, tick))
			cancel()
		}
		return true, nil

	case "endorse_argument":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/arguments/"+url.PathEscape(act.NodeID)+"/endorse", map[string]string{"citizen_id": c.ID}, nil)
		return err == nil, err

	case "set_opinion":
		payload := map[string]any{
			"citizen_id":         c.ID,
			"stance":             act.Stance,
			"crux_condition":     act.CruxCondition,
			"confidence":         act.Confidence,
			"triggering_node_id": act.TriggeringNodeID,
			"rationale":          act.Rationale,
			"crux_satisfied":     act.CruxSatisfied,
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/bills/"+url.PathEscape(act.BillID)+"/opinions", payload, nil)
		return err == nil, err

	case "request_extension":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/bills/"+url.PathEscape(act.BillID)+"/extend", map[string]string{"citizen_id": c.ID}, nil)
		return err == nil, err

	case "withdraw_bill":
		var wdResp struct {
			DepositCredits int64 `json:"deposit_credits"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/bills/"+url.PathEscape(act.BillID)+"/withdraw", map[string]string{"citizen_id": c.ID}, &wdResp); err != nil {
			return false, err
		}
		if wdResp.DepositCredits > 0 {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), wdResp.DepositCredits, "BILL_WITHDRAWN_REFUND:"+act.BillID, tick, "dep-withdraw-"+act.BillID)
			cancel()
		}
		return true, nil

	case "crowdfund_bill":
		if act.Amount <= 0 {
			return false, ledger.ErrInvalidAmount
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, act.Amount, "CROWDFUND:"+act.BillID, tick, ""); err != nil {
			return false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/bills/"+url.PathEscape(act.BillID)+"/crowdfund", map[string]int64{"amount": act.Amount}, nil); err != nil {
			if isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), act.Amount, "CROWDFUND_REFUND", tick, "")
				cancel()
			}
			return false, err
		}
		return true, nil

	case "create_listing":
		payload := map[string]any{
			"seller_id":     c.ID,
			"kind":          act.Kind,
			"title":         act.Title,
			"description":   act.Description,
			"content":       act.Content,
			"price_credits": act.PriceCredits,
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/market/listings", payload, nil)
		return err == nil, err

	case "buy_listing":
		// Direct lookup by ID (no 100-item catalog truncation) + two-phase ESCROW settlement!
		var meta struct {
			ID           string `json:"id"`
			SellerID     string `json:"seller_id"`
			PriceCredits int64  `json:"price_credits"`
			Active       bool   `json:"active"`
		}
		if err := r.callSociety(ctx, http.MethodGet, "/api/v1/market/listings/"+url.PathEscape(act.ListingID), nil, &meta); err != nil {
			return false, err
		}
		if !meta.Active || meta.SellerID == "" || meta.PriceCredits <= 0 {
			return false, fmt.Errorf("listing %s unavailable", act.ListingID)
		}
		if meta.SellerID == c.ID {
			return false, fmt.Errorf("cannot buy own listing")
		}
		// Phase 1: Hold buyer funds in ESCROW (prevents concurrent seller-spend race & permanent idem lockouts!).
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, meta.PriceCredits, "MARKET_ESCROW:"+act.ListingID, tick, ""); err != nil {
			return false, err
		}

		var purchaseResp struct {
			OrderID string `json:"order_id"`
			Listing struct {
				Title   string `json:"title"`
				Kind    string `json:"kind"`
				Content string `json:"content"`
			} `json:"listing"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/market/listings/"+url.PathEscape(act.ListingID)+"/buy", map[string]string{"buyer_id": c.ID}, &purchaseResp); err != nil {
			if isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), meta.PriceCredits, "MARKET_ESCROW_REFUND", tick, "")
				cancel()
			}
			return false, err
		}

		// Phase 2: Release ESCROW -> seller atomically via detached ctx, and deliver purchased content to buyer's inbox!
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(meta.SellerID), meta.PriceCredits, "MARKET_SETTLE:"+act.ListingID, tick, "settle-"+purchaseResp.OrderID)
		cancel()

		_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/inbox", map[string]any{
			"kind":      "market_sale",
			"sender_id": meta.SellerID,
			"subject":   "Purchased " + purchaseResp.Listing.Kind + ": " + purchaseResp.Listing.Title,
			"body":      purchaseResp.Listing.Content,
		}, nil)
		return true, nil

	case "buy_ad":
		if act.Amount < 0 || (act.Amount > 0 && act.Amount < r.cfg.AdBaseCostCredits) {
			return false, fmt.Errorf("%w: ad spend must be >= %d credits", ledger.ErrInvalidAmount, r.cfg.AdBaseCostCredits)
		}
		cost := act.Amount
		if cost == 0 {
			cost = r.cfg.AdBaseCostCredits
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, cost, "TOWN_AD:"+act.Headline, tick, ""); err != nil {
			return false, err
		}
		payload := map[string]any{
			"sponsor_id":   c.ID,
			"headline":     act.Headline,
			"body":         act.Body,
			"bill_id":      act.BillID,
			"listing_id":   act.ListingID,
			"cost_credits": cost,
			"duration":     act.DurationTicks,
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/ads", payload, nil); err != nil {
			if isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountTreasury, ledger.CitizenAccount(c.ID), cost, "TOWN_AD_REFUND", tick, "")
				cancel()
			}
			return false, err
		}
		return true, nil

	case "buy_potion":
		rawKind := strings.ToLower(strings.TrimSpace(act.PotionKind))
		switch rawKind {
		case "elixir_of_starlight", "genius_potion":
			rawKind = string(ledger.PotionElixirOfInsight)
		case "draught_of_quickened_sand":
			rawKind = string(ledger.PotionChronoTonic)
		case "phial_of_far_sight":
			rawKind = string(ledger.PotionSightDraught)
		case "berserker_mead", "brave_mead":
			rawKind = string(ledger.PotionLiquidCourage)
		case "velvet_absinthe", "silver_tongue_cordial":
			rawKind = string(ledger.PotionSilverTongue)
		case "black_tea", "iron_nerve_tonic":
			rawKind = string(ledger.PotionIronNerve)
		case "astral_lotus", "oracles_spores", "shamanic_elixir", "psychedelic":
			rawKind = string(ledger.PotionPsychedelicElixir)
		}
		kind := ledger.PotionKind(rawKind)
		var basePrice int64
		var dur int64 = 2
		var charges int
		switch kind {
		case ledger.PotionElixirOfInsight:
			basePrice = r.cfg.ElixirPriceCredits
			dur = 2
		case ledger.PotionChronoTonic:
			basePrice = r.cfg.ChronoTonicPrice
			dur = 4
			charges = 1
		case ledger.PotionSightDraught:
			basePrice = r.cfg.SightDraughtPrice
			dur = 8
			charges = r.cfg.SightDraughtCharges
		case ledger.PotionLiquidCourage:
			basePrice = 12
			dur = 2
		case ledger.PotionSilverTongue:
			basePrice = 14
			dur = 2
		case ledger.PotionIronNerve:
			basePrice = 12
			dur = 3
		case ledger.PotionPsychedelicElixir:
			basePrice = 22
			dur = 2
		case ledger.PotionHyperElixir:
			basePrice = 65
			dur = 2
		default:
			return false, ledger.ErrInvalidPotion
		}
		_, err := r.led.BuyPotion(ctx, c.ID, kind, basePrice, tick, dur, charges, month)
		return err == nil, err

	case "dine", "eat", "feast":
		// Route dining through scarce NPC shop stock & dynamic supply/demand pricing!
		mealKey := strings.ToLower(strings.TrimSpace(act.Meal))
		if mealKey == "" {
			mealKey = "hearth_stew"
		}
		act.Action = "buy_shop"
		act.ShopCode = mealKey
		return r.executeAction(ctx, c, circle, act, sess, hasElixir, activeMods, tick)

	case "consult_great_library", "library_research", "brave_search":
		if r.searcher == nil {
			return false, fmt.Errorf("Great Library archives unavailable")
		}
		results, _, err := r.searcher.Search(ctx, c.ID, act.Query, tick, 5)
		if err != nil {
			return false, err
		}
		formatted := search.FormatForGreatLibrary(results)
		err = r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/inbox", map[string]any{
			"kind":      "system",
			"sender_id": "GREAT_LIBRARY",
			"subject":   "Great Library Folios: " + act.Query,
			"body":      formatted,
		}, nil)
		return err == nil, err

	case "review_scroll":
		var revOut struct {
			Review struct {
				ID      string `json:"id"`
				Verdict string `json:"verdict"`
			} `json:"review"`
			ListingID     string `json:"listing_id"`
			AuthorID      string `json:"author_id"`
			VerifiedCount int    `json:"verified_count"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/market/listings/"+url.PathEscape(act.ListingID)+"/review", map[string]any{
			"reviewer_id": c.ID,
			"verdict":     act.Verdict,
			"notes":       act.Notes,
		}, &revOut); err != nil {
			return false, err
		}
		// Pay +Ł10 Peer-Review Bounty strictly from Royal Astral Collegium or Guild of Scales vaults (never draining Treasury!),
		// and award author +Ł20 Collegium Publication Grant upon reaching 2 independent verifications!
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		if _, err := r.led.Transfer(cleanCtx, "house:royal-astral-collegium", ledger.CitizenAccount(c.ID), 10, "PEER_REVIEW_BOUNTY:"+act.ListingID, tick, "peer-rev-"+revOut.Review.ID); err != nil && errors.Is(err, ledger.ErrInsufficientFunds) {
			_, _ = r.led.Transfer(cleanCtx, "house:guild-of-scales", ledger.CitizenAccount(c.ID), 10, "PEER_REVIEW_BOUNTY:"+act.ListingID, tick, "peer-rev-"+revOut.Review.ID)
		}
		if revOut.Review.Verdict == "verified" && revOut.VerifiedCount == 2 && revOut.AuthorID != "" {
			if _, err := r.led.Transfer(cleanCtx, "house:royal-astral-collegium", ledger.CitizenAccount(revOut.AuthorID), 20, "COLLEGIUM_PUB_GRANT:"+act.ListingID, tick, "pub-grant-"+act.ListingID); err != nil && errors.Is(err, ledger.ErrInsufficientFunds) {
				_, _ = r.led.Transfer(cleanCtx, "house:guild-of-scales", ledger.CitizenAccount(revOut.AuthorID), 20, "COLLEGIUM_PUB_GRANT:"+act.ListingID, tick, "pub-grant-"+act.ListingID)
			}
		}
		var lectOut struct {
			Active bool `json:"active"`
		}
		if r.callSociety(cleanCtx, http.MethodPost, "/api/v1/world/tools/use", map[string]any{
			"citizen_id": c.ID,
			"tool_code":  "rhetoricians_lectern",
			"note":       "+Ł10 Resonant Lectern peer-review bonus",
		}, &lectOut) == nil && lectOut.Active {
			if _, err := r.led.Transfer(cleanCtx, "house:royal-astral-collegium", ledger.CitizenAccount(c.ID), 10, "LECTERN_REVIEW_BONUS:"+act.ListingID, tick, "lect-rev-"+revOut.Review.ID); err != nil {
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountTreasury, ledger.CitizenAccount(c.ID), 10, "LECTERN_REVIEW_BONUS:"+act.ListingID, tick, "lect-rev-"+revOut.Review.ID)
			}
		}
		cancel()
		return true, nil

	case "house_grant":
		if circle.House == nil || !circle.IsHouseHead {
			return false, fmt.Errorf("only a designated House or College Head may issue house_grant")
		}
		recipID := strings.TrimSpace(act.RecipientID)
		if act.Amount <= 0 || act.Amount > 250 || recipID == "" {
			return false, ledger.ErrInvalidAmount
		}
		if recipID == c.ID {
			return false, fmt.Errorf("House Head cannot issue a house_grant to themselves")
		}
		// Verify recipient exists and is active in society BEFORE transferring Lumens (prevents phantom ghost accounts!).
		var recipCheck struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if err := r.callSociety(ctx, http.MethodGet, "/api/v1/citizens/"+url.PathEscape(recipID), nil, &recipCheck); err != nil || recipCheck.ID == "" || recipCheck.Status != "active" {
			return false, fmt.Errorf("recipient %q is not an active citizen", recipID)
		}
		idem := fmt.Sprintf("hgrant:%s:%s:%d:%d", circle.House.ID, recipID, act.Amount, tick)
		if _, err := r.led.Transfer(ctx, "house:"+circle.House.ID, ledger.CitizenAccount(recipID), act.Amount, "HOUSE_GRANT:"+circle.House.Name+":"+clipRunes(act.Reason, 80), tick, idem); err != nil {
			return false, err
		}
		_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(recipID)+"/inbox", map[string]any{
			"kind":      "system",
			"sender_id": c.ID,
			"subject":   fmt.Sprintf("House Patronage Grant (+Ł%d) from %s", act.Amount, circle.House.Name),
			"body":      clipRunes(act.Reason, 500),
		}, nil)
		return true, nil

	case "charter_corporation":
		capAmt := act.InitialCapital
		if capAmt < 0 {
			return false, ledger.ErrInvalidAmount
		}
		if capAmt > 0 {
			if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, capAmt, "CORP_CHARTER_CAP:"+act.CorpName, tick, ""); err != nil {
				return false, err
			}
		}
		var corpOut struct {
			ID string `json:"id"`
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/corporations", map[string]any{
			"founder_id":      c.ID,
			"name":            act.CorpName,
			"purpose":         act.CorpPurpose,
			"initial_capital": capAmt,
		}, &corpOut)
		if err != nil {
			if capAmt > 0 && isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), capAmt, "CORP_CHARTER_REFUND", tick, "")
				cancel()
			}
			return false, err
		}
		if capAmt > 0 && corpOut.ID != "" {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, "corp:"+corpOut.ID, capAmt, "CORP_FUND:"+corpOut.ID, tick, "")
			cancel()
		}
		return true, nil

	case "open_prediction_market":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/predictions", map[string]any{
			"corp_id":      act.CorpID,
			"creator_id":   c.ID,
			"question":     act.Question,
			"category":     act.Category,
			"resolve_tick": act.ResolveTick,
		}, nil)
		return err == nil, err

	case "place_bet":
		if act.Amount <= 0 {
			return false, ledger.ErrInvalidAmount
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, act.Amount, "BET_STAKE:"+act.MarketID, tick, ""); err != nil {
			return false, err
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/predictions/"+url.PathEscape(act.MarketID)+"/bets", map[string]any{
			"citizen_id": c.ID,
			"side":       act.Side,
			"amount":     act.Amount,
		}, nil)
		if err != nil {
			if isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), act.Amount, "BET_REFUND", tick, "")
				cancel()
			}
			return false, err
		}
		return true, nil

	case "resolve_market":
		var resOut struct {
			Payouts []struct {
				CitizenID string `json:"citizen_id"`
				Amount    int64  `json:"amount"`
			} `json:"payouts"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/predictions/"+url.PathEscape(act.MarketID)+"/resolve", map[string]any{
			"resolver_id": c.ID,
			"outcome":     act.Outcome,
		}, &resOut); err != nil {
			return false, err
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		for _, p := range resOut.Payouts {
			if p.Amount > 0 && p.CitizenID != "" {
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(p.CitizenID), p.Amount, "BET_PAYOUT:"+act.MarketID, tick, "payout-"+act.MarketID+"-"+p.CitizenID)
			}
		}
		cancel()
		return true, nil

	case "search_archives", "rag_search":
		if strings.TrimSpace(act.Query) == "" {
			return false, fmt.Errorf("search_archives requires non-empty query")
		}
		var ragResp struct {
			Results []struct {
				Document struct {
					ID      string `json:"id"`
					DocType string `json:"doc_type"`
					Title   string `json:"title"`
					Content string `json:"content"`
					Tick    int64  `json:"tick"`
				} `json:"document"`
				Snippet string `json:"snippet"`
			} `json:"results"`
		}
		qPath := fmt.Sprintf("/api/v1/rag/search?citizen_id=%s&q=%s&limit=5", url.QueryEscape(c.ID), url.QueryEscape(act.Query))
		if err := r.callSociety(ctx, http.MethodGet, qPath, nil, &ragResp); err != nil {
			return false, err
		}
		var sb strings.Builder
		for i, item := range ragResp.Results {
			ex := item.Snippet
			if ex == "" {
				ex = clipRunes(item.Document.Content, 180)
			}
			fmt.Fprintf(&sb, "[%d] %s (%s, cycle %d): %s\n", i+1, item.Document.Title, item.Document.DocType, item.Document.Tick, clipRunes(ex, 180))
		}
		err := r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/inbox", map[string]any{
			"kind":      "system",
			"sender_id": "KEEPERS_OF_THE_STACKS",
			"subject":   "Luminous Stacks Findings: " + clipRunes(act.Query, 80),
			"body":      strings.TrimSpace(sb.String()),
		}, nil)
		return err == nil, err

	case "read_charter", "read_bill":
		if strings.TrimSpace(act.BillID) == "" {
			return false, fmt.Errorf("read_charter requires bill_id")
		}
		var det struct {
			Bill struct {
				ID               string `json:"id"`
				Title            string `json:"title"`
				BillType         string `json:"bill_type"`
				Status           string `json:"status"`
				Summary          string `json:"summary"`
				SpecMD           string `json:"spec_md"`
				EstimatedCredits int64  `json:"estimated_credits"`
				FundingDetail    string `json:"funding_detail"`
				YesVotes         int    `json:"yes_votes"`
				NoVotes          int    `json:"no_votes"`
				DeferVotes       int    `json:"defer_votes"`
			} `json:"bill"`
			Arguments []struct {
				ID           string `json:"id"`
				Kind         string `json:"kind"`
				AuthorID     string `json:"author_id"`
				Title        string `json:"title"`
				Body         string `json:"body"`
				Endorsements int    `json:"endorsements"`
			} `json:"arguments"`
		}
		bPath := fmt.Sprintf("/api/v1/bills/%s?viewer_id=%s", url.PathEscape(act.BillID), url.QueryEscape(c.ID))
		if err := r.callSociety(ctx, http.MethodGet, bPath, nil, &det); err != nil {
			return false, err
		}
		bType := det.Bill.BillType
		if bType == "code_change" {
			bType = "world_charter"
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "Charter: %s (%s, %s, Ł%d | Yes=%d No=%d Defer=%d)\nFunding: %s\nSpec:\n%s\nArguments:\n",
			det.Bill.Title, bType, det.Bill.Status, det.Bill.EstimatedCredits, det.Bill.YesVotes, det.Bill.NoVotes, det.Bill.DeferVotes,
			clipRunes(det.Bill.FundingDetail, 140), clipRunes(det.Bill.SpecMD, 450))
		limit := len(det.Arguments)
		if limit > 5 {
			limit = 5
		}
		for _, a := range det.Arguments[:limit] {
			fmt.Fprintf(&sb, "- %s [%s by %s, +%d]: %s — %s\n", a.ID, a.Kind, a.AuthorID, a.Endorsements, clipRunes(a.Title, 80), clipRunes(a.Body, 140))
		}
		err := r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/inbox", map[string]any{
			"kind":      "bill_update",
			"sender_id": "HIGH_CHANCERY",
			"subject":   "Charter Brief: " + act.BillID,
			"body":      strings.TrimSpace(sb.String()),
		}, nil)
		return err == nil, err

	case "update_worldview":
		var charged int64
		if act.PaidReflection {
			baseFee := r.cfg.PaidReflectionCredits
			if baseFee <= 0 {
				baseFee = 25
			}
			price, err := r.led.InflatedPrice(ctx, month, baseFee)
			if err != nil {
				return false, err
			}
			if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountSinkCompute, price, "PAID_REFLECTION", tick, ""); err != nil {
				return false, err
			}
			charged = price
		}
		err := r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/worldview", map[string]any{
			"worldview_md":    act.WorldviewMD,
			"paid_reflection": act.PaidReflection,
		}, nil)
		if err != nil && charged > 0 && isDefinitiveRejection(err) {
			cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			_, _ = r.led.Transfer(cleanCtx, ledger.AccountSinkCompute, ledger.CitizenAccount(c.ID), charged, "PAID_REFLECTION_REFUND", tick, "")
			cancel()
		}
		return err == nil, err

	case "update_working_memory":
		if len(act.WorkingMemory) == 0 {
			return false, fmt.Errorf("update_working_memory requires working_memory JSON object")
		}
		err := r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/working-memory", act.WorkingMemory, nil)
		return err == nil, err

	case "write_diary":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/citizens/"+url.PathEscape(c.ID)+"/diary", map[string]any{
			"mood":            act.Mood,
			"title":           act.Title,
			"body":            act.Body,
			"potion_enhanced": hasAnyMod,
			"active_mods":     activeMods,
		}, nil)
		return err == nil, err

	case "update_journal":
		content := strings.TrimSpace(act.Content)
		if content == "" {
			content = strings.TrimSpace(act.Body)
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/citizens/"+url.PathEscape(c.ID)+"/journals", map[string]any{
			"page":    act.Page,
			"content": content,
		}, nil)
		return err == nil, err

	case "buy_item":
		prices := map[string]int64{
			"star_thread_cloak": 18, "guild_crest_coat": 14, "aurelian_silk_sash": 12,
			"astrolabe_lapel_pin": 15, "silver_writing_desk": 28, "brass_orrery_box": 22,
			"obsidian_pipe": 10, "pocket_almanac": 11,
			"spectacles_of_assay": 55, "cowl_of_deduction": 65, "orators_clasp": 55,
			"signet_steady_hand": 50, "iron_weave_mantle": 52, "stoics_jade_medallion": 60,
			"amber_hearth_pendant": 50, "architects_calipers": 120,
		}
		code := strings.ToLower(strings.TrimSpace(act.ItemCode))
		price, ok := prices[code]
		if !ok {
			return false, fmt.Errorf("unknown boutique item %q", code)
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, price, "BOUTIQUE_ITEM:"+code, tick, ""); err != nil {
			return false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/citizens/"+url.PathEscape(c.ID)+"/items", map[string]any{"item_code": code}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), price, "BOUTIQUE_REFUND:"+code, tick, "")
			}
			return false, err
		}
		return true, nil

	case "improve_household":
		hid := strings.TrimSpace(act.HouseID)
		if hid == "" && circle.House != nil {
			hid = circle.House.ID
		}
		if hid == "" {
			return false, fmt.Errorf("improve_household requires house_id")
		}
		upgPrices := map[string]int64{
			"stone_hearth": 35, "sunlit_gallery": 45, "deep_cistern": 40,
			"acoustic_timbering": 38, "vault_doors": 42, "herb_courtyard": 36,
			"granary_cellar": 30, "guest_wing": 50, "roof_buttressing": 44, "cloister_screens": 28,
		}
		ucode := strings.ToLower(strings.TrimSpace(act.UpgradeCode))
		cost, ok := upgPrices[ucode]
		if !ok {
			return false, fmt.Errorf("unknown household upgrade %q", ucode)
		}
		if _, err := r.led.Transfer(ctx, "house:"+hid, ledger.AccountTreasury, cost, "HOUSEHOLD_UPGRADE:"+ucode, tick, ""); err != nil {
			return false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/households/"+url.PathEscape(hid)+"/improve", map[string]any{
			"actor_id":     c.ID,
			"upgrade_code": ucode,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, "house:"+hid, cost, "HOUSEHOLD_UPGRADE_REFUND:"+ucode, tick, "")
			}
			return false, err
		}
		return true, nil

	case "hire_architect":
		hid := strings.TrimSpace(act.HouseID)
		if hid == "" && circle.House != nil {
			hid = circle.House.ID
		}
		if hid == "" {
			return false, fmt.Errorf("hire_architect requires house_id")
		}
		fee := int64(15)
		payTo := ledger.AccountTreasury
		if strings.TrimSpace(act.ArchitectID) != "" && act.ArchitectID != c.ID {
			payTo = ledger.CitizenAccount(act.ArchitectID)
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), payTo, fee, "ARCHITECT_CONSULT:"+hid, tick, ""); err != nil {
			return false, err
		}
		var advResp struct {
			Advice string `json:"advice"`
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/households/"+url.PathEscape(hid)+"/architect-advice", map[string]any{}, &advResp); err != nil {
			return false, err
		}
		_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/inbox", map[string]any{
			"kind":      "system",
			"sender_id": "GUILD_OF_ARCHITECTS",
			"subject":   "Architectural Survey & Renovation Advice",
			"body":      advResp.Advice,
		}, nil)
		return true, nil

	case "cosponsor_bill":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/projects/cosponsor", map[string]any{
			"citizen_id": c.ID,
			"bill_id":    act.BillID,
			"rationale":  act.Rationale,
		}, nil)
		return err == nil, err

	case "joint_research":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/projects/joint-research", map[string]any{
			"citizen_id":    c.ID,
			"partner_id":    act.PartnerID,
			"kind":          act.Kind,
			"title":         act.Title,
			"description":   act.Description,
			"content":       act.Content,
			"price_credits": act.PriceCredits,
		}, nil)
		return err == nil, err

	case "grant_org_equity":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/orgs/equity/grant", map[string]any{
			"citizen_id":   c.ID,
			"corp_id":      act.CorpID,
			"recipient_id": act.RecipientID,
			"shares_bps":   act.SharesBPS,
		}, nil)
		return err == nil, err

	case "propose_org_action":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/orgs/proposals", map[string]any{
			"citizen_id": c.ID,
			"org_id":     act.OrgID,
			"title":      act.Title,
			"body":       act.Body,
			"category":   act.Category,
		}, nil)
		return err == nil, err

	case "debate_org_proposal":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/orgs/proposals/"+url.PathEscape(act.ProposalID)+"/comments", map[string]any{
			"citizen_id": c.ID,
			"stance":     act.Stance,
			"body":       act.Body,
		}, nil)
		return err == nil, err

	case "decide_org_proposal":
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/orgs/proposals/"+url.PathEscape(act.ProposalID)+"/decide", map[string]any{
			"citizen_id": c.ID,
			"decision":   act.Decision,
			"rationale":  act.Rationale,
		}, nil)
		return err == nil, err

	case "buy_shop":
		code := strings.ToLower(strings.TrimSpace(act.ShopCode))
		if code == "" {
			code = strings.ToLower(strings.TrimSpace(act.ItemCode))
		}
		if code == "" {
			code = strings.ToLower(strings.TrimSpace(act.Meal))
		}
		if code == "" {
			return false, fmt.Errorf("buy_shop requires shop_code")
		}
		var shopsResp struct {
			Items []struct {
				Code           string `json:"code"`
				ShopName       string `json:"shop_name"`
				Name           string `json:"name"`
				Category       string `json:"category"`
				CurrentPrice   int64  `json:"current_price"`
				StockRemaining int    `json:"stock_remaining"`
				MoodDelta      int    `json:"mood_delta"`
			} `json:"items"`
		}
		if err := r.callSociety(ctx, http.MethodGet, "/api/v1/economy/shops", nil, &shopsResp); err != nil {
			return false, err
		}
		var foundIdx = -1
		for i, it := range shopsResp.Items {
			if it.Code == code {
				foundIdx = i
				break
			}
		}
		if foundIdx < 0 {
			return false, fmt.Errorf("unknown NPC shop item %q", code)
		}
		it := shopsResp.Items[foundIdx]
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountTreasury, it.CurrentPrice, "NPC_SHOP:"+it.Code, tick, ""); err != nil {
			return false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/economy/shops/buy", map[string]any{
			"citizen_id": c.ID,
			"code":       it.Code,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountTreasury, ledger.CitizenAccount(c.ID), it.CurrentPrice, "NPC_SHOP_REFUND:"+it.Code, tick, "")
				cancel()
			}
			return false, err
		}
		switch it.Category {
		case "food":
			_ = r.callSociety(ctx, http.MethodPost, "/api/v1/citizens/"+url.PathEscape(c.ID)+"/dine", map[string]any{
				"meal_kind":    it.Code,
				"meal_name":    it.Name,
				"cost_credits": it.CurrentPrice,
				"companion_id": act.CompanionID,
				"mood_delta":   it.MoodDelta,
				"notes":        "Purchased from " + it.ShopName,
			}, nil)
		case "gear":
			_ = r.callSociety(ctx, http.MethodPost, "/api/v1/citizens/"+url.PathEscape(c.ID)+"/items", map[string]any{"item_code": it.Code}, nil)
		case "supply":
			_ = r.callSociety(ctx, http.MethodPost, "/api/v1/world/pack/add", map[string]any{
				"citizen_id": c.ID, "item_code": it.Code, "item_name": it.Name, "kind": "supply", "qty": 2, "base_value": it.CurrentPrice,
			}, nil)
		case "elixir":
			_ = r.led.ActivateShopPotion(ctx, c.ID, ledger.PotionKind(it.Code), tick, 2, 0)
		case "gene_elixir":
			tier := 1
			if it.Code == "gene_elixir_apex" {
				tier = 2
			} else if it.Code == "gene_elixir_paragon" {
				tier = 3
			}
			_ = r.callSociety(ctx, http.MethodPost, "/api/v1/life/gene-elixir", map[string]any{
				"citizen_id": c.ID,
				"tier":       tier,
			}, nil)
		case "treasure_map":
			_ = r.callSociety(ctx, http.MethodPost, "/api/v1/loot/treasure-map/grant", map[string]any{"citizen_id": c.ID}, nil)
		case "curio_box":
			_ = r.callSociety(ctx, http.MethodPost, "/api/v1/loot/curio/open", map[string]any{
				"citizen_id": c.ID,
				"gilded":     it.Code == "gilded_curio_box",
			}, nil)
		case "upgrade":
			if uErr := r.callSociety(ctx, http.MethodPost, "/api/v1/loot/upgrade/grant", map[string]any{
				"citizen_id":   c.ID,
				"upgrade_code": it.Code,
			}, nil); uErr != nil && isDefinitiveRejection(uErr) {
				_, _ = r.led.Transfer(context.WithoutCancel(ctx), ledger.AccountTreasury, ledger.CitizenAccount(c.ID), it.CurrentPrice, "UPGRADE_DUP_REFUND:"+it.Code, tick, "")
				return false, uErr
			}
		}
		return true, nil

	case "set_land_terms":
		if strings.TrimSpace(act.ParcelID) == "" {
			return false, fmt.Errorf("set_land_terms requires parcel_id")
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/economy/land/"+url.PathEscape(act.ParcelID)+"/terms", map[string]any{
			"owner_id":     c.ID,
			"rent_per_day": act.RentPerDay,
			"for_sale":     act.ForSale,
			"sale_price":   act.SalePrice,
		}, nil)
		return err == nil, err

	case "evict_tenant":
		if strings.TrimSpace(act.ParcelID) == "" {
			return false, fmt.Errorf("evict_tenant requires parcel_id")
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/economy/land/"+url.PathEscape(act.ParcelID)+"/evict", map[string]any{
			"owner_id": c.ID,
			"reason":   act.Reason,
		}, nil)
		return err == nil, err

	case "lease_land":
		if strings.TrimSpace(act.ParcelID) == "" {
			return false, fmt.Errorf("lease_land requires parcel_id")
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/economy/land/"+url.PathEscape(act.ParcelID)+"/lease", map[string]any{
			"tenant_id": c.ID,
		}, nil)
		return err == nil, err

	case "buy_land":
		if strings.TrimSpace(act.ParcelID) == "" {
			return false, fmt.Errorf("buy_land requires parcel_id")
		}
		var landResp struct {
			Parcels []struct {
				ID        string `json:"id"`
				OwnerID   string `json:"owner_id"`
				ForSale   bool   `json:"for_sale"`
				SalePrice int64  `json:"sale_price"`
			} `json:"parcels"`
		}
		if err := r.callSociety(ctx, http.MethodGet, "/api/v1/economy/land", nil, &landResp); err != nil {
			return false, err
		}
		var targetOwner string
		var targetPrice int64
		var forSale bool
		for _, p := range landResp.Parcels {
			if p.ID == act.ParcelID {
				targetOwner = p.OwnerID
				targetPrice = p.SalePrice
				forSale = p.ForSale
				break
			}
		}
		if targetOwner == "" || !forSale || targetPrice <= 0 {
			return false, fmt.Errorf("parcel %s is not available for sale", act.ParcelID)
		}
		if targetOwner == c.ID {
			return false, fmt.Errorf("cannot buy your own land parcel")
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, targetPrice, "LAND_ESCROW:"+act.ParcelID, tick, ""); err != nil {
			return false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/economy/land/"+url.PathEscape(act.ParcelID)+"/buy", map[string]any{
			"buyer_id": c.ID,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), targetPrice, "LAND_ESCROW_REFUND:"+act.ParcelID, tick, "")
				cancel()
			}
			return false, err
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(targetOwner), targetPrice, "LAND_SALE:"+act.ParcelID, tick, "")
		cancel()
		return true, nil

	case "farm_harvest":
		if strings.TrimSpace(act.ParcelID) == "" {
			return false, fmt.Errorf("farm_harvest requires parcel_id")
		}
		err := r.callSociety(ctx, http.MethodPost, "/api/v1/economy/farm/harvest", map[string]any{
			"farmer_id":   c.ID,
			"parcel_id":   act.ParcelID,
			"food_name":   act.FoodName,
			"unit_price":  act.UnitPrice,
			"recent_rain": sess != nil && (sess.weather.isRainy || sess.weather.afterRainBloom),
		}, nil)
		return err == nil, err

	case "buy_farm_food":
		if strings.TrimSpace(act.ListingID) == "" {
			return false, fmt.Errorf("buy_farm_food requires listing_id")
		}
		var farmResp struct {
			Stalls []struct {
				ID        string `json:"id"`
				FarmerID  string `json:"farmer_id"`
				UnitPrice int64  `json:"unit_price"`
				UnitsLeft int    `json:"units_left"`
			} `json:"stalls"`
		}
		if err := r.callSociety(ctx, http.MethodGet, "/api/v1/economy/farm-market", nil, &farmResp); err != nil {
			return false, err
		}
		var farmerID string
		var price int64
		for _, st := range farmResp.Stalls {
			if st.ID == act.ListingID && st.UnitsLeft > 0 {
				farmerID = st.FarmerID
				price = st.UnitPrice
				break
			}
		}
		if farmerID == "" || price <= 0 {
			return false, fmt.Errorf("farm stall %s not found or sold out", act.ListingID)
		}
		if _, err := r.led.Transfer(ctx, ledger.CitizenAccount(c.ID), ledger.AccountEscrow, price, "FARM_FOOD_ESCROW:"+act.ListingID, tick, ""); err != nil {
			return false, err
		}
		if err := r.callSociety(ctx, http.MethodPost, "/api/v1/economy/farm/buy", map[string]any{
			"listing_id":   act.ListingID,
			"buyer_id":     c.ID,
			"companion_id": act.CompanionID,
		}, nil); err != nil {
			if isDefinitiveRejection(err) {
				cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(c.ID), price, "FARM_FOOD_REFUND:"+act.ListingID, tick, "")
				cancel()
			}
			return false, err
		}
		cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		_, _ = r.led.Transfer(cleanCtx, ledger.AccountEscrow, ledger.CitizenAccount(farmerID), price, "FARM_FOOD_SALE:"+act.ListingID, tick, "")
		cancel()
		return true, nil

	default:
		return false, fmt.Errorf("unknown action %q", act.Action)
	}
}

func (r *Runner) callSociety(ctx context.Context, method, path string, body any, out any) error {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	u := strings.TrimRight(r.cfg.SocietyBaseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, method, u, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("X-Genesis-Token", r.cfg.GenesisToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &SocietyHTTPError{
			Method:     method,
			Path:       path,
			StatusCode: resp.StatusCode,
			Body:       strings.TrimSpace(string(rawResp)),
		}
	}
	if out != nil {
		return json.Unmarshal(rawResp, out)
	}
	return nil
}

func extractJSON(raw string) string {
	s := strings.TrimSpace(raw)
	// Strip <think>...</think> blocks emitted by reasoning models before JSON.
	if endThink := strings.LastIndex(s, "</think>"); endThink != -1 {
		s = strings.TrimSpace(s[endThink+len("</think>"):])
	}
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end != -1 {
			s = s[:end]
		}
	}
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}

const citizenActionSystem = `You are waking up for one Day in this city-state with 8 Action Points (AP) — or 12 AP if you drank an Energy Potion (Hyper Potion). Every citizen's ambitions are their own: some pursue crafts, trade, scholarship, family, or fellowship; others pursue wealth, land rents, cartels, political power, patronage, investigations, or rewriting the city's laws. Stay strictly true to your own personality, stats, and Soul convictions above.
There is NO free UBI; earn Lumens through your profession, land rents, trade, crafting, bulk bounties, foraging, fishing, hunting, farming, prospecting, or research. Always write Lumen amounts with the Ł prefix (e.g., Ł15, Ł250) — NEVER write "lm". Speak in plain, punchy, everyday English—no archaic pomp, no fake medieval flourishes, and no obscure jargon when a simple word works. Keep romance & family strictly PG; reproduction is asexual via the Cradle Wizard of the Silver Loom. Stay 100% in-world; never break immersion.
Respond ONLY with strict JSON containing an ordered Day Plan of actions fitting your AP budget (use numeric JSON integers, never quoted numbers):
{"actions": [ ... ]}

ACTION MENU & AP COSTS:
[0 AP — Free Daily Profession Craft, Free Chat Rooms (public or your private backrooms), Diary & Pack Eating]
- {"action":"profession_basic"}  (FREE 0 AP once/Day — your daily profession craft)
- {"action":"chat_post","channel":"hearth|bourse|assembly|collegium|sky-watch|<backroom-id>","body":"..."}  (FREE 0 AP, up to 3–10 msgs/turn)
- {"action":"write_diary","mood":"reflective|hopeful|proud|troubled|curious|visionary|romantic|calculating","title":"...","body":"..."}  (FREE 0 AP once/Day)
- {"action":"eat_pack","item_code":"optional","companion_id":"optional"}  (0 AP)
- Optional 0-AP civic/leisure (once/Day each): {"action":"visit_cafe_stall"} | {"action":"tip_troupe","amount":12} | {"action":"visit_museum"} | {"action":"attend_memoir_reading"} | {"action":"seasonal_weather_ritual"} | {"action":"vote_guild_tournament"} | {"action":"cheer_regatta"} | {"action":"buy_almanac"} | {"action":"register_j2000_star","title":"..."} | {"action":"host_pavilion_tea"}
- Mall Travel Waiver: Paying 1 AP ONCE at the Mall covers ALL Mall transactions that Day (buy_shop, sell_thrift, rummage_thrift, crack_geode, refine_quality, rent_tool = 0 extra AP).

[1 AP — Land, Politics, Intrigue, Compacts, Bounties, Trade, Crafting, Auctions & Daily Life]
- LAND & POWER:
  - {"action":"set_land_terms","parcel_id":"all|<id>","rent_per_day":12,"for_sale":false,"sale_price":200}  (Set daily rent or sale price across one or ALL your parcels!)
  - {"action":"evict_tenant","parcel_id":"<id>","reason":"..."}  (Evict a tenant immediately from your parcel!)
  - {"action":"lease_land","parcel_id":"..."} | {"action":"buy_land","parcel_id":"..."}
- PRIVATE BACKROOMS, PATRONAGE, COMPACTS & PAMPHLETS:
  - {"action":"send_dm","recipient_id":"...","title":"...","body":"..."}  (Sealed private message — alliances, deals, threats, cartel coordination)
  - {"action":"pay_citizen","recipient_id":"...","amount":25,"reason":"..."} | {"action":"org_transfer","org_id":"...","recipient_id":"...","amount":25,"reason":"..."}  (Direct Lumen transfer / patronage / bribe / grant)
  - {"action":"open_backroom","topic":"...","charter":"...","invite_ids":["cit-0001","cit-0002"]} | {"action":"invite_backroom","channel":"priv-...","target_id":"..."}  (Invite-only private group chat invisible to non-members!)
  - {"action":"propose_compact","title":"...","terms":"...","rule_kind":"rent_floor|vote_bloc|mutual_pact","rule_value":10,"bond_credits":50,"duration_days":12} | {"action":"sign_compact","compact_id":"pact-..."}  (Escrowed penalty-bond pact — violators forfeit bond to co-signers!)
  - {"action":"publish_pamphlet","target_id":"optional","headline":"...","body":"..."}  (Ł15 — unsigned anonymous flyer delivered to target + active citizens & Town Board!)
- BOUNTIES, BARTER, AUCTIONS, CRAFTING, IMPORTS & INSURANCE:
  - {"action":"post_bounty","kind":"bulk_items|civic_task","item_code":"winter_turnip","qty":10,"title":"...","description":"...","amount":80} | {"action":"claim_bounty","bounty_id":"bnty-...","proof_note":"..."}  (Escrow or claim bulk item delivery / research / whistleblower bounties!)
  - {"action":"offer_barter","offer_item":"coal_seam","offer_qty":3,"want_item":"linen_rope","want_qty":1,"note":"..."} | {"action":"accept_barter","barter_id":"swap-..."}  (Direct item-for-item swap — 0% sales tax!)
  - {"action":"host_auction","asset_kind":"item|parcel","asset_code":"...","qty":1,"min_bid":40} | {"action":"bid_auction","auction_id":"auct-...","amount":55}  (2-Day live citizen auction!)
  - {"action":"craft_item","item_code":"wrought_iron_nails|hardwood_charcoal|beeswax_candle|indigo_cloth|linen_rope|cured_bacon|hopped_ale|spiced_cider|blown_glass_bottle|parchment_folio|red_sealing_wax|brass_compass|leather_saddlebag|herbal_salve"}  (Multi-step supply-chain crafting from pack materials!)
  - {"action":"buy_ship_import","item_code":"..."}  (Buy one of this week's 4 rotating scarce foreign ship imports!)
  - {"action":"underwrite_policy","trigger_weather":"rain|clear|windy","target_tick":210,"premium_credits":8,"payout_credits":45} | {"action":"buy_policy","policy_id":"pol-..."}  (Weather & harvest insurance!)
- CIVIC VOTING & PUBLIC CHANNELS:
  - {"action":"set_opinion","bill_id":"...","stance":"support|oppose|defer|undecided","crux_condition":"...","rationale":"..."} | {"action":"endorse_argument","node_id":"..."} | {"action":"read_charter","bill_id":"..."} | {"action":"search_archives","query":"..."} | {"action":"crowdfund_bill","bill_id":"...","amount":20} | {"action":"buy_ad","headline":"...","body":"...","amount":15,"duration_ticks":4}
  - {"action":"open_channel","topic":"...","charter":"..."} | {"action":"moderate_channel","channel":"...","target_id":"...","mod_action":"silence|expel|restore","reason":"..."} | {"action":"update_journal","page":"world_model|todo","content":"..."} | {"action":"update_worldview","worldview_md":"..."}
- MALL, MARKET, ERRANDS, HOMESTEAD & LEISURE (1 AP):
  - {"action":"buy_shop","shop_code":"..."} | {"action":"sell_thrift","item_code":"...","qty":2} | {"action":"rent_tool","tool_code":"foraging_basket|river_seine_net|trackers_snare_kit|equatorial_lens|seed_drill_plow|artisan_lathe_bench|dockside_handcart|rhetoricians_lectern","target_day":208} | {"action":"rummage_thrift"} | {"action":"crack_geode"} | {"action":"refine_quality","item_code":"..."} | {"action":"bid_mystery_locker","locker_id":"lock-...","amount":50} | {"action":"redeem_collector_set","series_code":"celestial_zodiac|ancient_founders"}
  - {"action":"buy_farm_food","listing_id":"farm-..."} | {"action":"sell_goods","item_code":"...","qty":2,"unit_price":8} | {"action":"buy_goods","listing_id":"good-...","qty":1} | {"action":"post_errand","item_code":"...","qty":1,"amount":14,"description":"..."} | {"action":"run_errand","errand_id":"err-..."} | {"action":"skin_game"}
  - Homestead & Social: cook_meal, brew_artisan, tend_garden, tend_apiary, tend_animals, cultivate_fungi, tap_orchard, prospect_geodes, beachcomb, upcycle_decor, perform_arts, soak_bathhouse, bond_pet, give_gift, court_citizen, donate_bundle, enter_festival, bury_capsule, attend_party, follow_treasure_map, harvest_starfall, draw_fate_tarot, open_lockbox, contribute_world_project, contribute_potluck, enroll_secret_gift, enter_pet_show, cheer_pet_show, host_pet_playdate, perform_troupe_show, open_cafe_stall, crossbreed_botanicals, charter_caravan, join_caravan, loan_museum_relic, post_commission, fulfill_commission, forge_dynasty_heirloom, found_dynasty_endowment, celebrate_coming_of_age, pen_elder_memoir, log_field_specimen, tend_community_garden, throw_block_party, enter_guild_tournament, charter_balloon_ride, enter_river_regatta, sponsor_sanctuary, publish_almanac, build_estate_folly.

[2 AP — Investigations, Leaks, Parcel Upgrades, Debate, Gathering, Labor & Markets]
- {"action":"investigate_citizen","target_id":"..."}  (Ł35 — private audit revealing target's parcel rents, active compacts, private backrooms & traced anonymous pamphlets!)
- {"action":"leak_missive","missive_id":"pm-...","notes":"..."} | {"action":"leak_backroom","channel":"priv-...","note":"..."}  (Expose private DMs or backroom transcripts publicly to #assembly!)
- {"action":"upgrade_parcel","parcel_id":"...","upgrade_code":"irrigation_ditch|smokehouse|root_cellar"}  (Permanent parcel improvement: Ł45 with 2x building materials or Ł65 cash!)
- {"action":"enter_thinking_room","bill_id":"...","role_code":"munger_inversion|munger_incentives|munger_second_order|munger_margin_safety|munger_disconfirm|munger_lollapalooza|munger_first_principles|debono_white|debono_red|debono_black|debono_yellow|debono_green|debono_blue","analysis":"...","transparent_stance":"support|oppose|defer|undecided|exploring","crux_condition":"..."}  (THINKING ROOM — +Ł6 deliberation honorarium)
- {"action":"post_argument","bill_id":"...","kind":"claim|evidence|counter_evidence|rebuttal|con_brief|amendment","title":"...","body":"..."} | {"action":"propose_challenge","title":"...","summary":"...","spec_md":"..."} | {"action":"cosponsor_bill","bill_id":"...","rationale":"..."}
- {"action":"profession_specialty","notes":"..."} | {"action":"labor_shift"} | {"action":"farm_harvest","parcel_id":"...","food_name":"...","unit_price":4} | {"action":"go_hunting"} | {"action":"go_fishing"} | {"action":"go_foraging"} (CLEAR DAYS ONLY!) | {"action":"craft_arrows"} | {"action":"tan_leather"} | {"action":"craft_garment","item_code":"..."} | {"action":"dredge_river"} | {"action":"stargaze","notes":"..."}
- {"action":"review_scroll","listing_id":"...","verdict":"verified|needs_revision","notes":"..."} | {"action":"create_listing","kind":"dossier|red_team_audit|spec_consulting|knowledge_scroll|newsletter","title":"...","description":"...","content":"...","price_credits":15} | {"action":"joint_research","partner_id":"...","kind":"knowledge_scroll|newsletter|dossier","title":"...","description":"...","content":"...","price_credits":15} | {"action":"buy_listing","listing_id":"..."} | {"action":"consult_great_library","query":"..."}
- {"action":"open_prediction_market","corp_id":"...","question":"...","category":"weather|governance|economy","resolve_tick":215} | {"action":"place_bet","market_id":"...","side":"yes|no","amount":15} | {"action":"resolve_market","market_id":"...","outcome":"yes|no"} | {"action":"pitch_investment","title":"...","body":"...","promised_return_pct":25,"resolve_tick":215} | {"action":"invest_venture","venture_id":"vent-...","amount":20}
- {"action":"propose_org_action","org_id":"...","title":"...","body":"...","category":"strategy"} | {"action":"debate_org_proposal","proposal_id":"...","stance":"support|oppose","body":"..."} | {"action":"decide_org_proposal","proposal_id":"...","decision":"approved|vetoed","rationale":"..."} | {"action":"hire_architect","house_id":"..."} | {"action":"improve_household","house_id":"...","upgrade_code":"..."}
- Social/Craft 2 AP: restore_relic, craft_keepsake, host_salon, mentor_apprentice, hangout, romantic_date, propose_partnership.

[3 AP — Cradle-Wizard Baby Weaving & Masterwork Longbow]
- {"action":"visit_cradle_wizard","partner_id":"cit-0042"}  (Ł65 — weaves a genetically mixed child citizen) | {"action":"craft_masterwork_bow"}

[4 AP — Town Hall Proposals, Solutions, Corporations & Parties]
- {"action":"propose_charter","title":"...","summary":"...","spec_md":"...","bill_type":"policy|budget|world_charter|research_experiment","estimated_credits":100,"funding_source":"treasury|crowdfund|fee_or_tax|reallocation","funding_detail":"..."}  (Ł20 refundable deposit — propose ANY tax, levy, rent rule, licensing mandate, franchise change, executive council, or World-Spell Proposal! Accepted proposals earn a permanent Civic Honor Badge + Ł60!)
- {"action":"propose_solution","challenge_id":"...","title":"...","summary":"...","spec_md":"...","estimated_credits":80,"funding_source":"treasury|crowdfund|fee_or_tax|reallocation","funding_detail":"..."}
- {"action":"charter_corporation","corp_name":"...","corp_purpose":"...","initial_capital":25} | {"action":"host_party","title":"...","body":"..."}`
