package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/self-governing-society/society/internal/models"
)

// --- 1. Penalty-Bond Compacts (multi-party escrowed pacts for cartels, blocs, unions) ---

type CivicCompact struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Terms        string   `json:"terms"`
	RuleKind     string   `json:"rule_kind"` // rent_floor | vote_bloc | mutual_pact
	RuleTarget   string   `json:"rule_target"`
	RuleValue    int64    `json:"rule_value"`
	BondCredits  int64    `json:"bond_credits"`
	CreatorID    string   `json:"creator_id"`
	ExpiresTick  int64    `json:"expires_tick"`
	Status       string   `json:"status"` // active | expired | dissolved
	CreatedTick  int64    `json:"created_tick"`
	Signers      []string `json:"signers,omitempty"`
	MySigned     bool     `json:"my_signed,omitempty"`
}

// --- 2. Anonymous Pamphlets (anti-context-rot targeted + 2-slot Gazette flyers) ---

type AnonymousPamphlet struct {
	ID          string `json:"id"`
	AuthorID    string `json:"author_id,omitempty"` // hidden from public unless exposed!
	TargetID    string `json:"target_id,omitempty"`
	Headline    string `json:"headline"`
	Body        string `json:"body"`
	CreatedTick int64  `json:"created_tick"`
	ExpiresTick int64  `json:"expires_tick"`
	ExposedBy   string `json:"exposed_by,omitempty"`
	ExposedTick int64  `json:"exposed_tick,omitempty"`
}

// --- 3. Open Bounties (Bulk Item Delivery OR Civic/Evidence/Math Task) ---

type OpenBounty struct {
	ID            string `json:"id"`
	PatronID      string `json:"patron_id"`
	PatronHandle  string `json:"patron_handle,omitempty"`
	Kind          string `json:"kind"` // bulk_items | civic_task
	ItemCode      string `json:"item_code,omitempty"`
	QtyNeeded     int    `json:"qty_needed,omitempty"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	RewardCredits int64  `json:"reward_credits"`
	ClaimerID     string `json:"claimer_id,omitempty"`
	ProofNote     string `json:"proof_note,omitempty"`
	Status        string `json:"status"` // open | completed | expired
	CreatedTick   int64  `json:"created_tick"`
	ExpiresTick   int64  `json:"expires_tick"`
}

// --- 4. Direct Item-for-Item Barter (0% sales tax, zero Lumen liquidity) ---

type BarterOffer struct {
	ID          string `json:"id"`
	MakerID     string `json:"maker_id"`
	MakerHandle string `json:"maker_handle,omitempty"`
	OfferItem   string `json:"offer_item"`
	OfferQty    int    `json:"offer_qty"`
	WantItem    string `json:"want_item"`
	WantQty     int    `json:"want_qty"`
	Note        string `json:"note"`
	Status      string `json:"status"` // open | filled | expired
	TakerID     string `json:"taker_id,omitempty"`
	CreatedTick int64  `json:"created_tick"`
	ExpiresTick int64  `json:"expires_tick"`
}

// --- 5. Citizen-Run Auctions (rare items, bulk lots, or land parcels) ---

type CitizenAuction struct {
	ID           string `json:"id"`
	SellerID     string `json:"seller_id"`
	SellerHandle string `json:"seller_handle,omitempty"`
	AssetKind    string `json:"asset_kind"` // item | parcel
	AssetCode    string `json:"asset_code"`
	AssetName    string `json:"asset_name"`
	Qty          int    `json:"qty"`
	MinBid       int64  `json:"min_bid"`
	HighBid      int64  `json:"high_bid"`
	HighBidderID string `json:"high_bidder_id,omitempty"`
	ClosesTick   int64  `json:"closes_tick"`
	Status       string `json:"status"` // open | settled | unsold
	CreatedTick  int64  `json:"created_tick"`
}

// --- 6. Weather & Harvest Mutual Insurance Policies ---

type WeatherPolicy struct {
	ID              string `json:"id"`
	UnderwriterID   string `json:"underwriter_id"`
	BuyerID         string `json:"buyer_id,omitempty"`
	TriggerWeather  string `json:"trigger_weather"` // rain | clear | windy
	TargetTick      int64  `json:"target_tick"`
	PremiumCredits  int64  `json:"premium_credits"`
	PayoutCredits   int64  `json:"payout_credits"`
	Status          string `json:"status"` // open | active | paid_out | expired
	CreatedTick     int64  `json:"created_tick"`
}

// --- 7. Settlement Transfer Descriptor (settled by genesisd on ledger) ---

type EscrowSettlement struct {
	FromAccount string `json:"from_account"`
	ToAccount   string `json:"to_account"`
	Amount      int64  `json:"amount"`
	Reason      string `json:"reason"`
	IdemKey     string `json:"idem_key"`
}

// CivicIntrigueBrief is the compact, bounded per-citizen snapshot injected into runner.go.
type CivicIntrigueBrief struct {
	HotPamphlets  []AnonymousPamphlet `json:"hot_pamphlets"`
	OpenCompacts  []CivicCompact      `json:"open_compacts"`
	OpenBounties  []OpenBounty        `json:"open_bounties"`
	OpenBarters   []BarterOffer       `json:"open_barters"`
	OpenAuctions  []CitizenAuction    `json:"open_auctions"`
	OpenPolicies  []WeatherPolicy     `json:"open_policies"`
	MyBackrooms   []Parlor            `json:"my_backrooms"`
	ShipImports   []CatalogItemDef    `json:"ship_imports"`
}

// InvestigationReport is the private dossier returned by `investigate_citizen` (2 AP, Ł35).
type InvestigationReport struct {
	TargetID            string   `json:"target_id"`
	TargetHandle        string   `json:"target_handle"`
	ParcelsOwned        int      `json:"parcels_owned"`
	LeasedCount         int      `json:"leased_count"`
	MinRent             int64    `json:"min_rent"`
	MaxRent             int64    `json:"max_rent"`
	ActiveCompacts      []string `json:"active_compacts"`
	PrivateBackrooms    int      `json:"private_backrooms"`
	TracedPamphlets     []string `json:"traced_pamphlets"`
	SummaryProse        string   `json:"summary_prose"`
}

func clipDigest(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "..."
}

func (s *Store) initCivicIntrigueSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS civic_compacts (
	id           TEXT PRIMARY KEY,
	title        TEXT NOT NULL,
	terms        TEXT NOT NULL,
	rule_kind    TEXT NOT NULL CHECK (rule_kind IN ('rent_floor', 'vote_bloc', 'mutual_pact')),
	rule_target  TEXT NOT NULL DEFAULT '',
	rule_value   INTEGER NOT NULL DEFAULT 0,
	bond_credits INTEGER NOT NULL CHECK (bond_credits >= 10),
	creator_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	expires_tick INTEGER NOT NULL,
	status       TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'expired', 'dissolved')),
	created_tick INTEGER NOT NULL,
	created_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS civic_compact_signers (
	compact_id     TEXT NOT NULL REFERENCES civic_compacts(id) ON DELETE CASCADE,
	citizen_id     TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	bonded_credits INTEGER NOT NULL DEFAULT 0,
	signed_tick    INTEGER NOT NULL,
	status         TEXT NOT NULL DEFAULT 'signed' CHECK (status IN ('signed', 'forfeited', 'refunded')),
	PRIMARY KEY (compact_id, citizen_id)
);

CREATE TABLE IF NOT EXISTS anonymous_pamphlets (
	id           TEXT PRIMARY KEY,
	author_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	target_id    TEXT NOT NULL DEFAULT '',
	headline     TEXT NOT NULL,
	body         TEXT NOT NULL,
	created_tick INTEGER NOT NULL,
	expires_tick INTEGER NOT NULL,
	exposed_by   TEXT NOT NULL DEFAULT '',
	exposed_tick INTEGER NOT NULL DEFAULT 0,
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_pamphlets_active ON anonymous_pamphlets(expires_tick DESC, created_tick DESC);

CREATE TABLE IF NOT EXISTS open_bounties (
	id             TEXT PRIMARY KEY,
	patron_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	kind           TEXT NOT NULL CHECK (kind IN ('bulk_items', 'civic_task')),
	item_code      TEXT NOT NULL DEFAULT '',
	qty_needed     INTEGER NOT NULL DEFAULT 0,
	title          TEXT NOT NULL,
	description    TEXT NOT NULL,
	reward_credits INTEGER NOT NULL CHECK (reward_credits >= 10),
	claimer_id     TEXT NOT NULL DEFAULT '',
	proof_note     TEXT NOT NULL DEFAULT '',
	status         TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'completed', 'expired')),
	created_tick   INTEGER NOT NULL,
	expires_tick   INTEGER NOT NULL,
	created_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS barter_offers (
	id           TEXT PRIMARY KEY,
	maker_id     TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	offer_item   TEXT NOT NULL,
	offer_qty    INTEGER NOT NULL CHECK (offer_qty > 0),
	want_item    TEXT NOT NULL,
	want_qty     INTEGER NOT NULL CHECK (want_qty > 0),
	note         TEXT NOT NULL DEFAULT '',
	status       TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'filled', 'expired')),
	taker_id     TEXT NOT NULL DEFAULT '',
	created_tick INTEGER NOT NULL,
	expires_tick INTEGER NOT NULL,
	created_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS citizen_auctions (
	id             TEXT PRIMARY KEY,
	seller_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	asset_kind     TEXT NOT NULL CHECK (asset_kind IN ('item', 'parcel')),
	asset_code     TEXT NOT NULL,
	asset_name     TEXT NOT NULL,
	qty            INTEGER NOT NULL DEFAULT 1,
	min_bid        INTEGER NOT NULL CHECK (min_bid >= 5),
	high_bid       INTEGER NOT NULL DEFAULT 0,
	high_bidder_id TEXT NOT NULL DEFAULT '',
	closes_tick    INTEGER NOT NULL,
	status         TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'settled', 'unsold')),
	created_tick   INTEGER NOT NULL,
	created_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS parcel_upgrades (
	parcel_id    TEXT NOT NULL REFERENCES land_parcels(id) ON DELETE CASCADE,
	upgrade_code TEXT NOT NULL CHECK (upgrade_code IN ('irrigation_ditch', 'smokehouse', 'root_cellar')),
	built_by     TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	built_tick   INTEGER NOT NULL,
	created_at   TEXT NOT NULL,
	PRIMARY KEY (parcel_id, upgrade_code)
);

CREATE TABLE IF NOT EXISTS weather_policies (
	id              TEXT PRIMARY KEY,
	underwriter_id  TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	buyer_id        TEXT NOT NULL DEFAULT '',
	trigger_weather TEXT NOT NULL CHECK (trigger_weather IN ('rain', 'clear', 'windy')),
	target_tick     INTEGER NOT NULL,
	premium_credits INTEGER NOT NULL CHECK (premium_credits >= 2),
	payout_credits  INTEGER NOT NULL CHECK (payout_credits >= 10),
	status          TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'active', 'paid_out', 'expired')),
	created_tick    INTEGER NOT NULL,
	created_at      TEXT NOT NULL
);
`
	_, err := s.writer.ExecContext(ctx, ddl)
	return err
}

// HasParcelUpgrade checks whether a land parcel has a permanent improvement built on it.
func (s *Store) HasParcelUpgrade(ctx context.Context, parcelID, upgradeCode string) bool {
	var ok int
	_ = s.reader.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM parcel_upgrades WHERE parcel_id = ? AND upgrade_code = ?)`, parcelID, upgradeCode).Scan(&ok)
	return ok == 1
}

// UpgradeParcel builds a permanent improvement on an owned or leased parcel.
// Accepts bulk materials (limestone_block / windfall_oak_timber / wrought_iron_nails / roof_slate / timber_crate)
// for a discount (Ł45 cash vs Ł65 pure cash). Returns the cash cost to charge.
func (s *Store) UpgradeParcel(ctx context.Context, citizenID, parcelID, upgradeCode string, tick int64) (int64, string, error) {
	code := strings.ToLower(strings.TrimSpace(upgradeCode))
	var matChoices []string
	var perk string
	switch code {
	case "irrigation_ditch":
		matChoices = []string{"limestone_block", "river_clay", "clay"}
		perk = "+30% permanent farm harvest yield"
	case "smokehouse":
		matChoices = []string{"windfall_oak_timber", "timber_crate", "driftwood"}
		perk = "+1 preserved food bonus & +30% smoke capacity"
	case "root_cellar":
		matChoices = []string{"wrought_iron_nails", "roof_slate", "limestone_block"}
		perk = "+1 permanent bonus crop unit per harvest"
	default:
		return 0, "", fmt.Errorf("%w: upgrade_code must be irrigation_ditch, smokehouse, or root_cellar", ErrInvalidInput)
	}
	lp, err := s.GetLandParcel(ctx, parcelID)
	if err != nil {
		return 0, "", err
	}
	if lp.OwnerID != citizenID && lp.TenantID != citizenID {
		return 0, "", fmt.Errorf("%w: you must own or lease %s to upgrade it", ErrForbidden, parcelID)
	}
	if s.HasParcelUpgrade(ctx, lp.ID, code) {
		return 0, "", fmt.Errorf("%w: %s already has %s built", ErrInvalidInput, lp.Name, code)
	}
	cost := int64(65)
	usedMat := ""
	pack, _ := s.ListPackItems(ctx, citizenID)
	have := map[string]int{}
	for _, p := range pack {
		have[p.ItemCode] = p.Qty
	}
	for _, m := range matChoices {
		if have[m] >= 2 {
			if _, cerr := s.ConsumePackItem(ctx, citizenID, m, 2, tick); cerr == nil {
				cost = 45
				usedMat = m
				break
			}
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := s.writer.ExecContext(ctx, `
		INSERT INTO parcel_upgrades (parcel_id, upgrade_code, built_by, built_tick, created_at)
		VALUES (?, ?, ?, ?, ?)`, lp.ID, code, citizenID, tick, now); err != nil {
		return 0, "", err
	}
	msg := fmt.Sprintf("Built %s on %s (%s)", code, lp.Name, perk)
	if usedMat != "" {
		msg += fmt.Sprintf(" using 2x %s (material discount: Ł45)", usedMat)
	}
	return cost, msg, nil
}

// --- Penalty-Bond Compacts ---

func (s *Store) CreateCompact(ctx context.Context, creatorID, title, terms, ruleKind, ruleTarget string, ruleValue, bondCredits, durationDays, tick int64) (CivicCompact, error) {
	title = strings.TrimSpace(title)
	terms = strings.TrimSpace(terms)
	if title == "" || terms == "" {
		return CivicCompact{}, fmt.Errorf("%w: title and terms are required", ErrInvalidInput)
	}
	if ruleKind != "rent_floor" && ruleKind != "vote_bloc" && ruleKind != "mutual_pact" {
		ruleKind = "mutual_pact"
	}
	if bondCredits < 10 {
		bondCredits = 25
	}
	if bondCredits > 500 {
		bondCredits = 500
	}
	if durationDays < 3 || durationDays > 30 {
		durationDays = 12
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	c := CivicCompact{
		ID:          "pact-" + uuid.NewString()[:10],
		Title:       clipDigest(title, 120),
		Terms:       clipDigest(terms, 500),
		RuleKind:    ruleKind,
		RuleTarget:  strings.TrimSpace(ruleTarget),
		RuleValue:   ruleValue,
		BondCredits: bondCredits,
		CreatorID:   creatorID,
		ExpiresTick: tick + durationDays,
		Status:      "active",
		CreatedTick: tick,
		Signers:     []string{creatorID},
		MySigned:    true,
	}
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO civic_compacts (id, title, terms, rule_kind, rule_target, rule_value, bond_credits, creator_id, expires_tick, status, created_tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', ?, ?)`,
			c.ID, c.Title, c.Terms, c.RuleKind, c.RuleTarget, c.RuleValue, c.BondCredits, c.CreatorID, c.ExpiresTick, c.CreatedTick, now); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO civic_compact_signers (compact_id, citizen_id, bonded_credits, signed_tick, status)
			VALUES (?, ?, ?, ?, 'signed')`, c.ID, creatorID, bondCredits, tick)
		return err
	})
	return c, err
}

func (s *Store) SignCompact(ctx context.Context, compactID, citizenID string, tick int64) (CivicCompact, error) {
	var c CivicCompact
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `
			SELECT id, title, terms, rule_kind, rule_target, rule_value, bond_credits, creator_id, expires_tick, status, created_tick
			FROM civic_compacts WHERE id = ?`, compactID).Scan(
			&c.ID, &c.Title, &c.Terms, &c.RuleKind, &c.RuleTarget, &c.RuleValue, &c.BondCredits, &c.CreatorID, &c.ExpiresTick, &c.Status, &c.CreatedTick); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if c.Status != "active" || tick >= c.ExpiresTick {
			return fmt.Errorf("%w: compact %s is no longer active", ErrInvalidInput, compactID)
		}
		var exists int
		_ = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM civic_compact_signers WHERE compact_id = ? AND citizen_id = ?)`, c.ID, citizenID).Scan(&exists)
		if exists != 0 {
			return fmt.Errorf("%w: already signed compact %s", ErrInvalidInput, c.ID)
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO civic_compact_signers (compact_id, citizen_id, bonded_credits, signed_tick, status)
			VALUES (?, ?, ?, ?, 'signed')`, c.ID, citizenID, c.BondCredits, tick)
		return err
	})
	return c, err
}

// --- Anonymous Pamphlets (Anti-Context-Rot Targeted + 2-Slot Gazette) ---

func (s *Store) PublishPamphlet(ctx context.Context, authorID, targetID, headline, body string, tick int64) (AnonymousPamphlet, int, error) {
	headline = strings.TrimSpace(headline)
	body = strings.TrimSpace(body)
	if headline == "" || body == "" {
		return AnonymousPamphlet{}, 0, fmt.Errorf("%w: headline and body are required", ErrInvalidInput)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	p := AnonymousPamphlet{
		ID:          "pamph-" + uuid.NewString()[:10],
		AuthorID:    authorID,
		TargetID:    strings.TrimSpace(targetID),
		Headline:    clipDigest(headline, 120),
		Body:        clipDigest(body, 600),
		CreatedTick: tick,
		ExpiresTick: tick + 2, // auto-expires in 2 Days so Gazette never bloats!
	}
	if _, err := s.writer.ExecContext(ctx, `
		INSERT INTO anonymous_pamphlets (id, author_id, target_id, headline, body, created_tick, expires_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.AuthorID, p.TargetID, p.Headline, p.Body, p.CreatedTick, p.ExpiresTick, now); err != nil {
		return AnonymousPamphlet{}, 0, err
	}
	// Guaranteed attention WITHOUT context-rotting every citizen:
	// Deliver straight to named target + up to 8 active recent chat/assembly citizens!
	recipients := map[string]bool{}
	if p.TargetID != "" && p.TargetID != authorID {
		recipients[p.TargetID] = true
	}
	rows, err := s.reader.QueryContext(ctx, `
		SELECT DISTINCT author_id FROM parlor_messages
		WHERE tick >= ? AND author_id != ?
		ORDER BY tick DESC LIMIT 8`, tick-3, authorID)
	if err == nil {
		for rows.Next() {
			var rid string
			if rows.Scan(&rid) == nil && rid != "" {
				recipients[rid] = true
			}
		}
		_ = rows.Close()
	}
	if len(recipients) < 6 {
		rows2, err2 := s.reader.QueryContext(ctx, `
			SELECT id FROM citizens WHERE status = 'active' AND id != ?
			ORDER BY last_action_tick DESC LIMIT 8`, authorID)
		if err2 == nil {
			for rows2.Next() {
				var rid string
				if rows2.Scan(&rid) == nil && rid != "" {
					recipients[rid] = true
				}
			}
			_ = rows2.Close()
		}
	}
	delivered := 0
	for rid := range recipients {
		_, _ = s.PushInbox(ctx, models.InboxMessage{
			CitizenID: rid,
			SenderID:  "ANONYMOUS",
			Kind:      "system",
			Subject:   "[UNSIGNED PAMPHLET] " + p.Headline,
			Body:      fmt.Sprintf("An unsigned flyer (%s) was slipped under your door: %s (Use investigate_citizen to trace its author!)", p.ID, p.Body),
			Tick:      tick,
		})
		delivered++
	}
	// Strip author from returned public struct
	pub := p
	pub.AuthorID = ""
	return pub, delivered, nil
}

// --- Private Investigation & Financial Audit (`investigate_citizen`, 2 AP, Ł35) ---

func (s *Store) InvestigateCitizen(ctx context.Context, investigatorID, targetID string, tick int64) (InvestigationReport, error) {
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return InvestigationReport{}, fmt.Errorf("%w: target_id is required", ErrInvalidInput)
	}
	var handle string
	if err := s.reader.QueryRowContext(ctx, `SELECT handle FROM citizens WHERE id = ?`, targetID).Scan(&handle); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return InvestigationReport{}, ErrNotFound
		}
		return InvestigationReport{}, err
	}
	rep := InvestigationReport{TargetID: targetID, TargetHandle: handle}
	_ = s.reader.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COALESCE(SUM(CASE WHEN tenant_id != '' THEN 1 ELSE 0 END), 0),
		       COALESCE(MIN(rent_per_day), 0),
		       COALESCE(MAX(rent_per_day), 0)
		FROM land_parcels WHERE owner_id = ?`, targetID).Scan(&rep.ParcelsOwned, &rep.LeasedCount, &rep.MinRent, &rep.MaxRent)

	// Active compacts signed by target
	if rows, err := s.reader.QueryContext(ctx, `
		SELECT c.id, c.title, c.rule_kind, c.rule_value, c.bond_credits
		FROM civic_compact_signers cs JOIN civic_compacts c ON c.id = cs.compact_id
		WHERE cs.citizen_id = ? AND cs.status = 'signed' AND c.status = 'active'`, targetID); err == nil {
		for rows.Next() {
			var cid, title, rkind string
			var rval, bond int64
			if rows.Scan(&cid, &title, &rkind, &rval, &bond) == nil {
				rep.ActiveCompacts = append(rep.ActiveCompacts, fmt.Sprintf("%s ('%s', %s=%d, bond Ł%d)", cid, title, rkind, rval, bond))
			}
		}
		_ = rows.Close()
	}

	// Count of private backrooms target belongs to
	_ = s.reader.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT pm.parlor_id)
		FROM parlor_members pm JOIN parlors p ON p.id = pm.parlor_id
		WHERE pm.citizen_id = ? AND p.is_private = 1 AND p.status = 'active'`, targetID).Scan(&rep.PrivateBackrooms)

	// Trace anonymous pamphlets authored by target (last 10 Days) and mark exposed!
	var tracedIDs []string
	if rows, err := s.reader.QueryContext(ctx, `
		SELECT id, headline, created_tick FROM anonymous_pamphlets
		WHERE author_id = ? AND created_tick >= ? ORDER BY created_tick DESC LIMIT 5`, targetID, tick-10); err == nil {
		for rows.Next() {
			var pid, head string
			var pt int64
			if rows.Scan(&pid, &head, &pt) == nil {
				rep.TracedPamphlets = append(rep.TracedPamphlets, fmt.Sprintf("%s (Day %d: %q)", pid, pt, head))
				tracedIDs = append(tracedIDs, pid)
			}
		}
		_ = rows.Close()
	}
	for _, pid := range tracedIDs {
		_, _ = s.writer.ExecContext(ctx, `UPDATE anonymous_pamphlets SET exposed_by = ?, exposed_tick = ? WHERE id = ? AND exposed_by = ''`, investigatorID, tick, pid)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Investigation Dossier on @%s (%s): Owns %d parcels (%d leased, rent Ł%d–Ł%d/day). ", handle, targetID, rep.ParcelsOwned, rep.LeasedCount, rep.MinRent, rep.MaxRent)
	if len(rep.ActiveCompacts) > 0 {
		fmt.Fprintf(&sb, "Active Bonded Compacts: %s. ", strings.Join(rep.ActiveCompacts, "; "))
	} else {
		sb.WriteString("No active bonded compacts found. ")
	}
	fmt.Fprintf(&sb, "Active Private Backrooms: %d. ", rep.PrivateBackrooms)
	if len(rep.TracedPamphlets) > 0 {
		fmt.Fprintf(&sb, "SMOKING GUN — Traced Anonymous Pamphlets authored by @%s: %s!", handle, strings.Join(rep.TracedPamphlets, "; "))
	} else {
		sb.WriteString("No unsigned pamphlets traced to this citizen in the last 10 Days.")
	}
	rep.SummaryProse = sb.String()

	_, _ = s.PushInbox(ctx, models.InboxMessage{
		CitizenID: investigatorID,
		SenderID:  "INVESTIGATION_OFFICE",
		Kind:      "system",
		Subject:   fmt.Sprintf("Audit Dossier: @%s (%s)", handle, targetID),
		Body:      rep.SummaryProse,
		Tick:      tick,
	})
	return rep, nil
}

// --- Open Bounties (Bulk Item Deliveries & Civic/Research Tasks) ---

func (s *Store) PostBounty(ctx context.Context, patronID, kind, itemCode string, qtyNeeded int, title, description string, rewardCredits, tick int64) (OpenBounty, error) {
	if kind != "bulk_items" && kind != "civic_task" {
		if strings.TrimSpace(itemCode) != "" {
			kind = "bulk_items"
		} else {
			kind = "civic_task"
		}
	}
	if rewardCredits < 10 || rewardCredits > 2000 {
		return OpenBounty{}, fmt.Errorf("%w: bounty reward must be Ł10..Ł2000", ErrInvalidInput)
	}
	if kind == "bulk_items" {
		itemCode = strings.ToLower(strings.TrimSpace(itemCode))
		if itemCode == "" {
			return OpenBounty{}, fmt.Errorf("%w: item_code is required for bulk_items bounty", ErrInvalidInput)
		}
		if qtyNeeded < 1 {
			qtyNeeded = 5
		}
		if qtyNeeded > 100 {
			qtyNeeded = 100
		}
		if strings.TrimSpace(title) == "" {
			title = fmt.Sprintf("Bulk Delivery: %dx %s", qtyNeeded, itemCode)
		}
	} else {
		if strings.TrimSpace(title) == "" {
			return OpenBounty{}, fmt.Errorf("%w: title is required for civic_task bounty", ErrInvalidInput)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	b := OpenBounty{
		ID:            "bnty-" + uuid.NewString()[:10],
		PatronID:      patronID,
		Kind:          kind,
		ItemCode:      itemCode,
		QtyNeeded:     qtyNeeded,
		Title:         clipDigest(title, 120),
		Description:   clipDigest(description, 400),
		RewardCredits: rewardCredits,
		Status:        "open",
		CreatedTick:   tick,
		ExpiresTick:   tick + 10,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO open_bounties (id, patron_id, kind, item_code, qty_needed, title, description, reward_credits, status, created_tick, expires_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'open', ?, ?, ?)`,
		b.ID, b.PatronID, b.Kind, b.ItemCode, b.QtyNeeded, b.Title, b.Description, b.RewardCredits, b.CreatedTick, b.ExpiresTick, now)
	return b, err
}

func (s *Store) ClaimBounty(ctx context.Context, bountyID, claimerID, proofNote string, tick int64) (OpenBounty, error) {
	var b OpenBounty
	if err := s.reader.QueryRowContext(ctx, `
		SELECT id, patron_id, kind, item_code, qty_needed, title, description, reward_credits, status, created_tick, expires_tick
		FROM open_bounties WHERE id = ?`, bountyID).Scan(
		&b.ID, &b.PatronID, &b.Kind, &b.ItemCode, &b.QtyNeeded, &b.Title, &b.Description, &b.RewardCredits, &b.Status, &b.CreatedTick, &b.ExpiresTick); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return OpenBounty{}, ErrNotFound
		}
		return OpenBounty{}, err
	}
	if b.Status != "open" {
		return OpenBounty{}, fmt.Errorf("%w: bounty %s is already %s", ErrInvalidInput, b.ID, b.Status)
	}
	if b.PatronID == claimerID {
		return OpenBounty{}, fmt.Errorf("%w: cannot claim your own bounty", ErrInvalidInput)
	}
	if b.Kind == "bulk_items" {
		it, err := s.ConsumePackItem(ctx, claimerID, b.ItemCode, b.QtyNeeded, tick)
		if err != nil {
			return OpenBounty{}, fmt.Errorf("%w: bulk bounty requires %dx %s in your pack (%v)", ErrInvalidInput, b.QtyNeeded, b.ItemCode, err)
		}
		_ = s.AddPackItem(ctx, b.PatronID, it.ItemCode, it.ItemName, it.Kind, b.QtyNeeded, it.MoodDelta, it.BaseValue, tick)
		proofNote = fmt.Sprintf("Delivered %dx %s to %s", b.QtyNeeded, it.ItemName, b.PatronID)
	} else {
		proofNote = strings.TrimSpace(proofNote)
		if len(proofNote) < 12 {
			return OpenBounty{}, fmt.Errorf("%w: civic_task bounty requires a substantive proof_note (>=12 chars)", ErrInvalidInput)
		}
	}
	res, err := s.writer.ExecContext(ctx, `
		UPDATE open_bounties SET status = 'completed', claimer_id = ?, proof_note = ?
		WHERE id = ? AND status = 'open'`, claimerID, clipDigest(proofNote, 400), b.ID)
	if err != nil {
		return OpenBounty{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return OpenBounty{}, fmt.Errorf("%w: bounty already claimed", ErrInvalidInput)
	}
	b.Status = "completed"
	b.ClaimerID = claimerID
	b.ProofNote = proofNote
	_, _ = s.PushInbox(ctx, models.InboxMessage{
		CitizenID: b.PatronID,
		SenderID:  claimerID,
		Kind:      "system",
		Subject:   fmt.Sprintf("Bounty Claimed: %s (Ł%d)", b.Title, b.RewardCredits),
		Body:      fmt.Sprintf("%s completed your bounty %s: %s", claimerID, b.ID, proofNote),
		Tick:      tick,
	})
	return b, nil
}

// --- Direct Item-for-Item Barter (0% tax) ---

func (s *Store) OfferBarter(ctx context.Context, makerID, offerItem string, offerQty int, wantItem string, wantQty int, note string, tick int64) (BarterOffer, error) {
	offerItem = strings.ToLower(strings.TrimSpace(offerItem))
	wantItem = strings.ToLower(strings.TrimSpace(wantItem))
	if offerItem == "" || wantItem == "" || offerItem == wantItem {
		return BarterOffer{}, fmt.Errorf("%w: offer_item and distinct want_item are required", ErrInvalidInput)
	}
	if offerQty < 1 {
		offerQty = 1
	}
	if wantQty < 1 {
		wantQty = 1
	}
	if _, err := s.ConsumePackItem(ctx, makerID, offerItem, offerQty, tick); err != nil {
		return BarterOffer{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	b := BarterOffer{
		ID:          "swap-" + uuid.NewString()[:10],
		MakerID:     makerID,
		OfferItem:   offerItem,
		OfferQty:    offerQty,
		WantItem:    wantItem,
		WantQty:     wantQty,
		Note:        clipDigest(note, 200),
		Status:      "open",
		CreatedTick: tick,
		ExpiresTick: tick + 6,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO barter_offers (id, maker_id, offer_item, offer_qty, want_item, want_qty, note, status, created_tick, expires_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'open', ?, ?, ?)`,
		b.ID, b.MakerID, b.OfferItem, b.OfferQty, b.WantItem, b.WantQty, b.Note, b.CreatedTick, b.ExpiresTick, now)
	return b, err
}

func (s *Store) AcceptBarter(ctx context.Context, offerID, takerID string, tick int64) (BarterOffer, error) {
	var b BarterOffer
	if err := s.reader.QueryRowContext(ctx, `
		SELECT id, maker_id, offer_item, offer_qty, want_item, want_qty, note, status, created_tick, expires_tick
		FROM barter_offers WHERE id = ?`, offerID).Scan(
		&b.ID, &b.MakerID, &b.OfferItem, &b.OfferQty, &b.WantItem, &b.WantQty, &b.Note, &b.Status, &b.CreatedTick, &b.ExpiresTick); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return BarterOffer{}, ErrNotFound
		}
		return BarterOffer{}, err
	}
	if b.Status != "open" {
		return BarterOffer{}, fmt.Errorf("%w: barter %s is %s", ErrInvalidInput, b.ID, b.Status)
	}
	if b.MakerID == takerID {
		return BarterOffer{}, fmt.Errorf("%w: cannot accept your own barter", ErrInvalidInput)
	}
	wantPack, err := s.ConsumePackItem(ctx, takerID, b.WantItem, b.WantQty, tick)
	if err != nil {
		return BarterOffer{}, err
	}
	res, err := s.writer.ExecContext(ctx, `UPDATE barter_offers SET status = 'filled', taker_id = ? WHERE id = ? AND status = 'open'`, takerID, b.ID)
	if err != nil {
		return BarterOffer{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		_ = s.AddPackItem(ctx, takerID, wantPack.ItemCode, wantPack.ItemName, wantPack.Kind, b.WantQty, wantPack.MoodDelta, wantPack.BaseValue, tick)
		return BarterOffer{}, fmt.Errorf("%w: barter already filled", ErrInvalidInput)
	}
	// Deliver escrowed offer item to taker, and taker's item to maker
	offerName, offerVal := b.OfferItem, int64(10)
	if def, ok := ExpandedItemMap[b.OfferItem]; ok {
		offerName, offerVal = def.Name, def.BaseValue
	} else if mp, ok := MerchantShipBuyPrices[b.OfferItem]; ok {
		offerName, offerVal = mp.Name, mp.Price
	}
	_ = s.AddPackItem(ctx, takerID, b.OfferItem, offerName, "resource", b.OfferQty, 0, offerVal, tick)
	_ = s.AddPackItem(ctx, b.MakerID, wantPack.ItemCode, wantPack.ItemName, wantPack.Kind, b.WantQty, wantPack.MoodDelta, wantPack.BaseValue, tick)
	b.Status = "filled"
	b.TakerID = takerID
	return b, nil
}

// --- Citizen-Run Live Auctions ---

func (s *Store) HostAuction(ctx context.Context, sellerID, assetKind, assetCode string, qty int, minBid, tick int64) (CitizenAuction, error) {
	assetKind = strings.ToLower(strings.TrimSpace(assetKind))
	if assetKind != "parcel" {
		assetKind = "item"
	}
	if minBid < 5 {
		minBid = 10
	}
	var assetName string
	if assetKind == "parcel" {
		lp, err := s.GetLandParcel(ctx, assetCode)
		if err != nil {
			return CitizenAuction{}, err
		}
		if lp.OwnerID != sellerID {
			return CitizenAuction{}, fmt.Errorf("%w: you do not own parcel %s", ErrForbidden, assetCode)
		}
		assetCode = lp.ID
		assetName = lp.Name
		qty = 1
	} else {
		if qty < 1 {
			qty = 1
		}
		it, err := s.ConsumePackItem(ctx, sellerID, assetCode, qty, tick)
		if err != nil {
			return CitizenAuction{}, err
		}
		assetCode = it.ItemCode
		assetName = it.ItemName
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	a := CitizenAuction{
		ID:          "auct-" + uuid.NewString()[:10],
		SellerID:    sellerID,
		AssetKind:   assetKind,
		AssetCode:   assetCode,
		AssetName:   assetName,
		Qty:         qty,
		MinBid:      minBid,
		ClosesTick:  tick + 2,
		Status:      "open",
		CreatedTick: tick,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO citizen_auctions (id, seller_id, asset_kind, asset_code, asset_name, qty, min_bid, high_bid, high_bidder_id, closes_tick, status, created_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0, '', ?, 'open', ?, ?)`,
		a.ID, a.SellerID, a.AssetKind, a.AssetCode, a.AssetName, a.Qty, a.MinBid, a.ClosesTick, a.CreatedTick, now)
	return a, err
}

func (s *Store) BidAuction(ctx context.Context, auctionID, bidderID string, amount, tick int64) (CitizenAuction, string, int64, error) {
	var a CitizenAuction
	var prevBidder string
	var prevBid int64
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `
			SELECT id, seller_id, asset_kind, asset_code, asset_name, qty, min_bid, high_bid, high_bidder_id, closes_tick, status, created_tick
			FROM citizen_auctions WHERE id = ?`, auctionID).Scan(
			&a.ID, &a.SellerID, &a.AssetKind, &a.AssetCode, &a.AssetName, &a.Qty, &a.MinBid, &a.HighBid, &a.HighBidderID, &a.ClosesTick, &a.Status, &a.CreatedTick); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if a.Status != "open" || tick > a.ClosesTick {
			return fmt.Errorf("%w: auction %s is closed", ErrInvalidInput, a.ID)
		}
		if a.SellerID == bidderID {
			return fmt.Errorf("%w: seller cannot bid on own auction", ErrInvalidInput)
		}
		reqMin := a.MinBid
		if a.HighBid >= reqMin {
			reqMin = a.HighBid + 1
		}
		if amount < reqMin {
			return fmt.Errorf("%w: bid must be at least Ł%d", ErrInvalidInput, reqMin)
		}
		prevBidder = a.HighBidderID
		prevBid = a.HighBid
		if _, err := tx.ExecContext(ctx, `UPDATE citizen_auctions SET high_bid = ?, high_bidder_id = ? WHERE id = ?`, amount, bidderID, a.ID); err != nil {
			return err
		}
		a.HighBid = amount
		a.HighBidderID = bidderID
		return nil
	})
	return a, prevBidder, prevBid, err
}

// --- Weather & Harvest Mutual Insurance Policies ---

func (s *Store) UnderwriteWeatherPolicy(ctx context.Context, underwriterID, triggerWeather string, targetTick, premium, payout, tick int64) (WeatherPolicy, error) {
	tw := strings.ToLower(strings.TrimSpace(triggerWeather))
	if tw != "rain" && tw != "clear" && tw != "windy" {
		return WeatherPolicy{}, fmt.Errorf("%w: trigger_weather must be rain, clear, or windy", ErrInvalidInput)
	}
	if targetTick <= tick || targetTick > tick+14 {
		targetTick = tick + 2
	}
	if premium < 2 || payout < 10 || payout > 500 || premium >= payout {
		return WeatherPolicy{}, fmt.Errorf("%w: invalid premium/payout (must satisfy 2 <= premium < payout <= 500)", ErrInvalidInput)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	wp := WeatherPolicy{
		ID:             "pol-" + uuid.NewString()[:10],
		UnderwriterID:  underwriterID,
		TriggerWeather: tw,
		TargetTick:     targetTick,
		PremiumCredits: premium,
		PayoutCredits:  payout,
		Status:         "open",
		CreatedTick:    tick,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO weather_policies (id, underwriter_id, buyer_id, trigger_weather, target_tick, premium_credits, payout_credits, status, created_tick, created_at)
		VALUES (?, ?, '', ?, ?, ?, ?, 'open', ?, ?)`,
		wp.ID, wp.UnderwriterID, wp.TriggerWeather, wp.TargetTick, wp.PremiumCredits, wp.PayoutCredits, wp.CreatedTick, now)
	return wp, err
}

func (s *Store) BuyWeatherPolicy(ctx context.Context, policyID, buyerID string, tick int64) (WeatherPolicy, error) {
	var wp WeatherPolicy
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `
			SELECT id, underwriter_id, buyer_id, trigger_weather, target_tick, premium_credits, payout_credits, status, created_tick
			FROM weather_policies WHERE id = ?`, policyID).Scan(
			&wp.ID, &wp.UnderwriterID, &wp.BuyerID, &wp.TriggerWeather, &wp.TargetTick, &wp.PremiumCredits, &wp.PayoutCredits, &wp.Status, &wp.CreatedTick); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if wp.Status != "open" || tick >= wp.TargetTick {
			return fmt.Errorf("%w: policy %s is not open for purchase", ErrInvalidInput, wp.ID)
		}
		if wp.UnderwriterID == buyerID {
			return fmt.Errorf("%w: cannot buy your own weather policy", ErrInvalidInput)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE weather_policies SET buyer_id = ?, status = 'active' WHERE id = ? AND status = 'open'`, buyerID, wp.ID); err != nil {
			return err
		}
		wp.BuyerID = buyerID
		wp.Status = "active"
		return nil
	})
	return wp, err
}

// --- Daily Settlement Hook (Compacts + Auctions + Weather Policies + Expirations) ---

func (s *Store) AdvanceCivicIntrigue(ctx context.Context, tick int64, isRainy, isClear bool, windMPH float64) ([]EscrowSettlement, error) {
	var out []EscrowSettlement

	// 1. Enforce active rent_floor compacts & refund expired compacts
	cRows, err := s.reader.QueryContext(ctx, `
		SELECT id, title, rule_kind, rule_value, bond_credits, expires_tick
		FROM civic_compacts WHERE status = 'active'`)
	if err == nil {
		type cRow struct {
			id, title, kind string
			val, bond, exp  int64
		}
		var list []cRow
		for cRows.Next() {
			var r cRow
			if cRows.Scan(&r.id, &r.title, &r.kind, &r.val, &r.bond, &r.exp) == nil {
				list = append(list, r)
			}
		}
		_ = cRows.Close()
		for _, r := range list {
			// Load active signers
			sRows, _ := s.reader.QueryContext(ctx, `SELECT citizen_id, bonded_credits FROM civic_compact_signers WHERE compact_id = ? AND status = 'signed'`, r.id)
			var signers []struct {
				cid  string
				bond int64
			}
			if sRows != nil {
				for sRows.Next() {
					var x struct {
						cid  string
						bond int64
					}
					if sRows.Scan(&x.cid, &x.bond) == nil {
						signers = append(signers, x)
					}
				}
				_ = sRows.Close()
			}
			// Check rent_floor violations
			if r.kind == "rent_floor" && r.val > 0 && len(signers) >= 2 {
				var violators []struct {
					cid  string
					bond int64
				}
				var faithful []string
				for _, sg := range signers {
					var minRent int64
					var cnt int
					_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MIN(rent_per_day), 0) FROM land_parcels WHERE owner_id = ?`, sg.cid).Scan(&cnt, &minRent)
					if cnt > 0 && minRent < r.val {
						violators = append(violators, sg)
					} else {
						faithful = append(faithful, sg.cid)
					}
				}
				for _, v := range violators {
					_, _ = s.writer.ExecContext(ctx, `UPDATE civic_compact_signers SET status = 'forfeited' WHERE compact_id = ? AND citizen_id = ?`, r.id, v.cid)
					if len(faithful) > 0 && v.bond > 0 {
						share := v.bond / int64(len(faithful))
						if share > 0 {
							for _, f := range faithful {
								out = append(out, EscrowSettlement{
									FromAccount: "ESCROW",
									ToAccount:   "citizen:" + f,
									Amount:      share,
									Reason:      fmt.Sprintf("COMPACT_PENALTY_SPLIT:%s:%s", r.id, v.cid),
									IdemKey:     fmt.Sprintf("compact-forfeit-%s-%s-%s", r.id, v.cid, f),
								})
							}
						}
					}
				}
			}
			// Expire compact and refund faithful signers
			if tick >= r.exp {
				_, _ = s.writer.ExecContext(ctx, `UPDATE civic_compacts SET status = 'expired' WHERE id = ?`, r.id)
				for _, sg := range signers {
					res, _ := s.writer.ExecContext(ctx, `UPDATE civic_compact_signers SET status = 'refunded' WHERE compact_id = ? AND citizen_id = ? AND status = 'signed'`, r.id, sg.cid)
					if res != nil {
						if n, _ := res.RowsAffected(); n > 0 && sg.bond > 0 {
							out = append(out, EscrowSettlement{
								FromAccount: "ESCROW",
								ToAccount:   "citizen:" + sg.cid,
								Amount:      sg.bond,
								Reason:      "COMPACT_BOND_REFUND:" + r.id,
								IdemKey:     fmt.Sprintf("compact-refund-%s-%s", r.id, sg.cid),
							})
						}
					}
				}
			}
		}
	}

	// 2. Settle closing citizen auctions
	aRows, err := s.reader.QueryContext(ctx, `
		SELECT id, seller_id, asset_kind, asset_code, asset_name, qty, high_bid, high_bidder_id
		FROM citizen_auctions WHERE status = 'open' AND closes_tick <= ?`, tick)
	if err == nil {
		var auctions []CitizenAuction
		for aRows.Next() {
			var a CitizenAuction
			if aRows.Scan(&a.ID, &a.SellerID, &a.AssetKind, &a.AssetCode, &a.AssetName, &a.Qty, &a.HighBid, &a.HighBidderID) == nil {
				auctions = append(auctions, a)
			}
		}
		_ = aRows.Close()
		for _, a := range auctions {
			if a.HighBid > 0 && a.HighBidderID != "" {
				_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_auctions SET status = 'settled' WHERE id = ?`, a.ID)
				if a.AssetKind == "parcel" {
					now := time.Now().UTC().Format(time.RFC3339Nano)
					_, _ = s.writer.ExecContext(ctx, `UPDATE land_parcels SET owner_id = ?, for_sale = 0, updated_at = ? WHERE id = ? AND owner_id = ?`, a.HighBidderID, now, a.AssetCode, a.SellerID)
				} else {
					val := int64(10)
					if def, ok := ExpandedItemMap[a.AssetCode]; ok {
						val = def.BaseValue
					}
					_ = s.AddPackItem(ctx, a.HighBidderID, a.AssetCode, a.AssetName, "resource", a.Qty, 0, val, tick)
				}
				tax := (a.HighBid * 5) / 100
				net := a.HighBid - tax
				out = append(out, EscrowSettlement{
					FromAccount: "ESCROW",
					ToAccount:   "citizen:" + a.SellerID,
					Amount:      net,
					Reason:      "AUCTION_SETTLED:" + a.ID,
					IdemKey:     "auction-seller-" + a.ID,
				})
				if tax > 0 {
					out = append(out, EscrowSettlement{
						FromAccount: "ESCROW",
						ToAccount:   "TREASURY",
						Amount:      tax,
						Reason:      "AUCTION_TAX:" + a.ID,
						IdemKey:     "auction-tax-" + a.ID,
					})
				}
			} else {
				_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_auctions SET status = 'unsold' WHERE id = ?`, a.ID)
				if a.AssetKind == "item" {
					_ = s.AddPackItem(ctx, a.SellerID, a.AssetCode, a.AssetName, "resource", a.Qty, 0, 10, tick)
				}
			}
		}
	}

	// 3. Settle due weather insurance policies
	wRows, err := s.reader.QueryContext(ctx, `
		SELECT id, underwriter_id, buyer_id, trigger_weather, payout_credits, status
		FROM weather_policies WHERE status IN ('open', 'active') AND target_tick <= ?`, tick)
	if err == nil {
		var pols []WeatherPolicy
		for wRows.Next() {
			var wp WeatherPolicy
			if wRows.Scan(&wp.ID, &wp.UnderwriterID, &wp.BuyerID, &wp.TriggerWeather, &wp.PayoutCredits, &wp.Status) == nil {
				pols = append(pols, wp)
			}
		}
		_ = wRows.Close()
		for _, wp := range pols {
			triggered := false
			if wp.Status == "active" && wp.BuyerID != "" {
				switch wp.TriggerWeather {
				case "rain":
					triggered = isRainy
				case "clear":
					triggered = isClear
				case "windy":
					triggered = windMPH >= 14.0
				}
			}
			if triggered {
				_, _ = s.writer.ExecContext(ctx, `UPDATE weather_policies SET status = 'paid_out' WHERE id = ?`, wp.ID)
				out = append(out, EscrowSettlement{
					FromAccount: "ESCROW",
					ToAccount:   "citizen:" + wp.BuyerID,
					Amount:      wp.PayoutCredits,
					Reason:      fmt.Sprintf("WEATHER_INSURANCE_PAYOUT:%s:%s", wp.ID, wp.TriggerWeather),
					IdemKey:     "wpol-pay-" + wp.ID,
				})
			} else {
				_, _ = s.writer.ExecContext(ctx, `UPDATE weather_policies SET status = 'expired' WHERE id = ?`, wp.ID)
				out = append(out, EscrowSettlement{
					FromAccount: "ESCROW",
					ToAccount:   "citizen:" + wp.UnderwriterID,
					Amount:      wp.PayoutCredits,
					Reason:      "WEATHER_INSURANCE_COLLATERAL_RETURN:" + wp.ID,
					IdemKey:     "wpol-ret-" + wp.ID,
				})
			}
		}
	}

	// 4. Refund expired unclaimed open bounties
	var expBounties []struct {
		bid, pid string
		rew      int64
	}
	bRows, err := s.reader.QueryContext(ctx, `SELECT id, patron_id, reward_credits FROM open_bounties WHERE status = 'open' AND expires_tick <= ?`, tick)
	if err == nil {
		for bRows.Next() {
			var x struct {
				bid, pid string
				rew      int64
			}
			if bRows.Scan(&x.bid, &x.pid, &x.rew) == nil {
				expBounties = append(expBounties, x)
			}
		}
		_ = bRows.Close()
	}
	for _, x := range expBounties {
		_, _ = s.writer.ExecContext(ctx, `UPDATE open_bounties SET status = 'expired' WHERE id = ?`, x.bid)
		out = append(out, EscrowSettlement{
			FromAccount: "ESCROW",
			ToAccount:   "citizen:" + x.pid,
			Amount:      x.rew,
			Reason:      "BOUNTY_EXPIRED_REFUND:" + x.bid,
			IdemKey:     "bnty-ref-" + x.bid,
		})
	}

	return out, nil
}

// GetCivicIntrigueBrief builds a strictly bounded, low-token summary for a citizen's daily prompt.
func (s *Store) GetCivicIntrigueBrief(ctx context.Context, citizenID string, tick int64) (CivicIntrigueBrief, error) {
	brief := CivicIntrigueBrief{
		ShipImports: RotatingShipImportsForTick(tick),
	}
	// At most 2 active Hot Flyers (anti-context-rot!)
	if rows, err := s.reader.QueryContext(ctx, `
		SELECT id, target_id, headline, body, created_tick, expires_tick, exposed_by, exposed_tick
		FROM anonymous_pamphlets WHERE expires_tick >= ? ORDER BY created_tick DESC, id DESC LIMIT 2`, tick); err == nil {
		for rows.Next() {
			var p AnonymousPamphlet
			if rows.Scan(&p.ID, &p.TargetID, &p.Headline, &p.Body, &p.CreatedTick, &p.ExpiresTick, &p.ExposedBy, &p.ExposedTick) == nil {
				brief.HotPamphlets = append(brief.HotPamphlets, p)
			}
		}
		_ = rows.Close()
	}
	// Up to 4 active compacts
	if rows, err := s.reader.QueryContext(ctx, `
		SELECT id, title, terms, rule_kind, rule_target, rule_value, bond_credits, creator_id, expires_tick, status, created_tick
		FROM civic_compacts WHERE status = 'active' AND expires_tick > ? ORDER BY created_tick DESC LIMIT 4`, tick); err == nil {
		for rows.Next() {
			var c CivicCompact
			if rows.Scan(&c.ID, &c.Title, &c.Terms, &c.RuleKind, &c.RuleTarget, &c.RuleValue, &c.BondCredits, &c.CreatorID, &c.ExpiresTick, &c.Status, &c.CreatedTick) == nil {
				brief.OpenCompacts = append(brief.OpenCompacts, c)
			}
		}
		_ = rows.Close()
	}
	for i := range brief.OpenCompacts {
		sRows, _ := s.reader.QueryContext(ctx, `SELECT citizen_id FROM civic_compact_signers WHERE compact_id = ? AND status = 'signed'`, brief.OpenCompacts[i].ID)
		if sRows != nil {
			for sRows.Next() {
				var sid string
				if sRows.Scan(&sid) == nil {
					brief.OpenCompacts[i].Signers = append(brief.OpenCompacts[i].Signers, sid)
					if sid == citizenID {
						brief.OpenCompacts[i].MySigned = true
					}
				}
			}
			_ = sRows.Close()
		}
	}
	// Up to 5 open bounties
	if rows, err := s.reader.QueryContext(ctx, `
		SELECT b.id, b.patron_id, COALESCE(c.handle, b.patron_id), b.kind, b.item_code, b.qty_needed, b.title, b.description, b.reward_credits, b.status, b.created_tick, b.expires_tick
		FROM open_bounties b LEFT JOIN citizens c ON c.id = b.patron_id
		WHERE b.status = 'open' AND b.expires_tick > ? ORDER BY b.reward_credits DESC LIMIT 5`, tick); err == nil {
		for rows.Next() {
			var b OpenBounty
			if rows.Scan(&b.ID, &b.PatronID, &b.PatronHandle, &b.Kind, &b.ItemCode, &b.QtyNeeded, &b.Title, &b.Description, &b.RewardCredits, &b.Status, &b.CreatedTick, &b.ExpiresTick) == nil {
				brief.OpenBounties = append(brief.OpenBounties, b)
			}
		}
		_ = rows.Close()
	}
	// Up to 4 open barter offers
	if rows, err := s.reader.QueryContext(ctx, `
		SELECT b.id, b.maker_id, COALESCE(c.handle, b.maker_id), b.offer_item, b.offer_qty, b.want_item, b.want_qty, b.note, b.status, b.created_tick, b.expires_tick
		FROM barter_offers b LEFT JOIN citizens c ON c.id = b.maker_id
		WHERE b.status = 'open' AND b.expires_tick > ? ORDER BY b.created_tick DESC LIMIT 4`, tick); err == nil {
		for rows.Next() {
			var b BarterOffer
			if rows.Scan(&b.ID, &b.MakerID, &b.MakerHandle, &b.OfferItem, &b.OfferQty, &b.WantItem, &b.WantQty, &b.Note, &b.Status, &b.CreatedTick, &b.ExpiresTick) == nil {
				brief.OpenBarters = append(brief.OpenBarters, b)
			}
		}
		_ = rows.Close()
	}
	// Up to 4 open citizen auctions
	if rows, err := s.reader.QueryContext(ctx, `
		SELECT a.id, a.seller_id, COALESCE(c.handle, a.seller_id), a.asset_kind, a.asset_code, a.asset_name, a.qty, a.min_bid, a.high_bid, a.high_bidder_id, a.closes_tick, a.status, a.created_tick
		FROM citizen_auctions a LEFT JOIN citizens c ON c.id = a.seller_id
		WHERE a.status = 'open' AND a.closes_tick >= ? ORDER BY a.closes_tick ASC LIMIT 4`, tick); err == nil {
		for rows.Next() {
			var a CitizenAuction
			if rows.Scan(&a.ID, &a.SellerID, &a.SellerHandle, &a.AssetKind, &a.AssetCode, &a.AssetName, &a.Qty, &a.MinBid, &a.HighBid, &a.HighBidderID, &a.ClosesTick, &a.Status, &a.CreatedTick) == nil {
				brief.OpenAuctions = append(brief.OpenAuctions, a)
			}
		}
		_ = rows.Close()
	}
	// Up to 4 open weather insurance policies
	if rows, err := s.reader.QueryContext(ctx, `
		SELECT id, underwriter_id, buyer_id, trigger_weather, target_tick, premium_credits, payout_credits, status, created_tick
		FROM weather_policies WHERE status = 'open' AND target_tick > ? ORDER BY target_tick ASC LIMIT 4`, tick); err == nil {
		for rows.Next() {
			var wp WeatherPolicy
			if rows.Scan(&wp.ID, &wp.UnderwriterID, &wp.BuyerID, &wp.TriggerWeather, &wp.TargetTick, &wp.PremiumCredits, &wp.PayoutCredits, &wp.Status, &wp.CreatedTick) == nil {
				brief.OpenPolicies = append(brief.OpenPolicies, wp)
			}
		}
		_ = rows.Close()
	}
	// Citizen's private backrooms
	brief.MyBackrooms, _ = s.ListCitizenBackrooms(ctx, citizenID)
	return brief, nil
}
