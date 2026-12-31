package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/self-governing-society/society/internal/astronomy"
	"github.com/self-governing-society/society/internal/calendar"
	"github.com/self-governing-society/society/internal/models"
)

// PackItem is a stackable food, resource, supply, or crafted good in a citizen's backpack.
type PackItem struct {
	CitizenID   string `json:"citizen_id"`
	ItemCode    string `json:"item_code"`
	ItemName    string `json:"item_name"`
	Kind        string `json:"kind"` // food | supply | resource | luxury | garment
	Qty         int    `json:"qty"`
	MoodDelta   int    `json:"mood_delta"`
	BaseValue   int64  `json:"base_value"`
	UpdatedTick int64  `json:"updated_tick"`
}

// GoodsListing is a P2P commodity/craft market stall (arrows, hides, leather, fish, mushrooms, garments).
type GoodsListing struct {
	ID           string `json:"id"`
	SellerID     string `json:"seller_id"`
	SellerHandle string `json:"seller_handle,omitempty"`
	ItemCode     string `json:"item_code"`
	ItemName     string `json:"item_name"`
	Kind         string `json:"kind"`
	UnitPrice    int64  `json:"unit_price"`
	QtyLeft      int    `json:"qty_left"`
	MoodDelta    int    `json:"mood_delta"`
	CreatedTick  int64  `json:"created_tick"`
	CreatedAt    string `json:"created_at"`
}

// ErrandContract lets wealthy citizens pay Lumens so another citizen spends AP running an errand for them.
type ErrandContract struct {
	ID            string `json:"id"`
	PatronID      string `json:"patron_id"`
	PatronHandle  string `json:"patron_handle,omitempty"`
	RunnerID      string `json:"runner_id,omitempty"`
	RunnerHandle  string `json:"runner_handle,omitempty"`
	ItemCode      string `json:"item_code"`
	Qty           int    `json:"qty"`
	RewardCredits int64  `json:"reward_credits"`
	Description   string `json:"description"`
	Status        string `json:"status"` // open | completed | cancelled
	CreatedTick   int64  `json:"created_tick"`
	CompletedTick int64  `json:"completed_tick"`
	CreatedAt     string `json:"created_at"`
}

// SocialEvent records a 2-AP 1:1 Hangout or 4-AP Hosted Party.
type SocialEvent struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"` // hangout | party
	HostID      string   `json:"host_id"`
	HostHandle  string   `json:"host_handle,omitempty"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	TargetID    string   `json:"target_id,omitempty"` // For 1:1 hangout
	Attendees   []string `json:"attendees"`
	Status      string   `json:"status"` // open | completed
	Tick        int64    `json:"tick"`
	CreatedAt   string   `json:"created_at"`
}

// AstronomyLog records a citizen's detailed telescopic/night-sky observation entry.
type AstronomyLog struct {
	ID                 string              `json:"id"`
	CitizenID          string              `json:"citizen_id"`
	CitizenHandle      string              `json:"citizen_handle,omitempty"`
	Tick               int64               `json:"tick"`
	InWorldDate        string              `json:"in_world_date"`
	Season             string              `json:"season"`
	UsedTelescope      bool                `json:"used_telescope"`
	CloudCoverPct      int                 `json:"cloud_cover_pct"`
	MoonPhase          string              `json:"moon_phase"`
	MoonIllumPct       int                 `json:"moon_illum_pct"`
	SummaryProse       string              `json:"summary_prose"`
	ObserverNotes      string              `json:"observer_notes"`
	Report             astronomy.SkyReport `json:"report"`
	CreatedAt          string              `json:"created_at"`
}

// PrivateMissive is a sealed 1:1 backroom message (usable for friendship, deals, or emergent bribes;
// recipients can publicly leak it via leak_missive!).
type PrivateMissive struct {
	ID              string `json:"id"`
	SenderID        string `json:"sender_id"`
	SenderHandle    string `json:"sender_handle,omitempty"`
	RecipientID     string `json:"recipient_id"`
	RecipientHandle string `json:"recipient_handle,omitempty"`
	Subject         string `json:"subject"`
	Body            string `json:"body"`
	Leaked          bool   `json:"leaked"`
	LeakedTick      int64  `json:"leaked_tick"`
	LeakNote        string `json:"leak_note,omitempty"`
	Tick            int64  `json:"tick"`
	CreatedAt       string `json:"created_at"`
}

// InvestmentVenture is a private investment pitch / bond / syndicate (legitimate fundraising OR
// emergently a scam/Ponzi if a high-moral-flexibility promoter defaults or pockets funds!).
type InvestmentVenture struct {
	ID                string `json:"id"`
	PromoterID        string `json:"promoter_id"`
	PromoterHandle    string `json:"promoter_handle,omitempty"`
	Title             string `json:"title"`
	Pitch             string `json:"pitch"`
	PromisedReturnPct int    `json:"promised_return_pct"`
	TotalRaised       int64  `json:"total_raised"`
	TotalRepaid       int64  `json:"total_repaid"`
	InvestorCount     int    `json:"investor_count"`
	MaturityTick      int64  `json:"maturity_tick"`
	Status            string `json:"status"` // open | repaid | defaulted
	CreatedTick       int64  `json:"created_tick"`
	CreatedAt         string `json:"created_at"`
}

// DayAPLog records how a citizen spent their 8 (or 12 w/ Hyper Elixir) Action Points on a Day.
type DayAPLog struct {
	ID        string `json:"id"`
	CitizenID string `json:"citizen_id"`
	Tick      int64  `json:"tick"`
	APBudget  int    `json:"ap_budget"`
	APSpent   int    `json:"ap_spent"`
	Actions   string `json:"actions_summary"`
	CreatedAt string `json:"created_at"`
}

// MerchantShipBuyPrices lists what the 7-Day Merchant Galleon buys when docked (every 7th Day).
var MerchantShipBuyPrices = map[string]struct {
	Name  string
	Price int64
}{
	"arrows_bundle":        {Name: "Quiver of Hunting Arrows", Price: 5},
	"raw_carcass":          {Name: "Fresh Wild Game Carcass", Price: 5},
	"wild_venison":         {Name: "Cured Forest Venison", Price: 6},
	"wild_pheasant":        {Name: "Plucked Woodland Pheasant", Price: 5},
	"forest_boar_meat":     {Name: "Smoked Wild Boar Cut", Price: 7},
	"raw_hide":             {Name: "Salted Raw Hide", Price: 6},
	"prime_pelt":           {Name: "Prime Wilderness Pelt", Price: 13},
	"white_stag_pelt":      {Name: "Rare White Stag Pelt", Price: 32},
	"tanned_leather":       {Name: "Fine Tanned Leather Roll", Price: 12},
	"fine_fur_pelt":        {Name: "Dressed Winter Fur Pelt", Price: 20},
	"hunters_cloak":        {Name: "Hand-Tanned Ranger's Cloak", Price: 28},
	"tanned_boots":         {Name: "Stitched Leather Field Boots", Price: 22},
	"fur_trimmed_mantle":   {Name: "Prime-Pelt Fur-Trimmed Mantle", Price: 45},
	"guild_leather_vest":   {Name: "Crafted Guild Leather Vest", Price: 24},
	"river_trout":          {Name: "Smoked River Trout", Price: 5},
	"silver_salmon":        {Name: "Salted Silver Salmon", Price: 8},
	"smoked_eel":           {Name: "Spiced Smoked Eel", Price: 6},
	"golden_sturgeon":      {Name: "Prized Golden Sturgeon", Price: 18},
	"river_pearl":          {Name: "Iridescent River Pearl", Price: 36},
	"spring_morels":        {Name: "Dried Golden Morels", Price: 6},
	"wild_ramps":           {Name: "Pickled Woodland Ramps", Price: 4},
	"nettle_tea_leaves":    {Name: "Cured Nettle & Mint Bundle", Price: 5},
	"wild_blackberries":    {Name: "Preserved Wild Blackberries", Price: 5},
	"elderflower_cordial":  {Name: "Bottled Elderflower Cordial", Price: 7},
	"summer_figs":          {Name: "Sun-Dried Hillside Figs", Price: 6},
	"golden_chanterelles":  {Name: "Golden Chanterelle Basket", Price: 8},
	"roasted_chestnuts":    {Name: "Sack of Sweet Chestnuts", Price: 5},
	"black_truffles":       {Name: "Rare Forest Black Truffles", Price: 24},
	"winter_oyster_shrooms":{Name: "Winter Oyster Mushrooms", Price: 6},
	"spruce_rosehip":       {Name: "Rosehip & Pine-Needle Tin", Price: 5},
	"frost_parsnips":       {Name: "Cellar Frost-Roots", Price: 4},
	"timber_crate":         {Name: "Milled Timber Crate", Price: 9},
}

func (s *Store) initWorldSystemsSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS citizen_pack (
	citizen_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	item_code    TEXT NOT NULL,
	item_name    TEXT NOT NULL,
	kind         TEXT NOT NULL DEFAULT 'resource',
	qty          INTEGER NOT NULL DEFAULT 0 CHECK (qty >= 0),
	mood_delta   INTEGER NOT NULL DEFAULT 0,
	base_value   INTEGER NOT NULL DEFAULT 1,
	updated_tick INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (citizen_id, item_code)
);

CREATE TABLE IF NOT EXISTS p2p_goods_listings (
	id           TEXT PRIMARY KEY,
	seller_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	item_code    TEXT NOT NULL,
	item_name    TEXT NOT NULL,
	kind         TEXT NOT NULL,
	unit_price   INTEGER NOT NULL CHECK (unit_price > 0),
	qty_left     INTEGER NOT NULL CHECK (qty_left >= 0),
	mood_delta   INTEGER NOT NULL DEFAULT 0,
	created_tick INTEGER NOT NULL,
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_p2p_goods_active ON p2p_goods_listings(qty_left DESC, unit_price ASC);

CREATE TABLE IF NOT EXISTS errand_contracts (
	id             TEXT PRIMARY KEY,
	patron_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	runner_id      TEXT NOT NULL DEFAULT '',
	item_code      TEXT NOT NULL,
	qty            INTEGER NOT NULL DEFAULT 1,
	reward_credits INTEGER NOT NULL CHECK (reward_credits > 0),
	description    TEXT NOT NULL,
	status         TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'completed', 'cancelled')),
	created_tick   INTEGER NOT NULL,
	completed_tick INTEGER NOT NULL DEFAULT 0,
	created_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS social_events (
	id             TEXT PRIMARY KEY,
	kind           TEXT NOT NULL CHECK (kind IN ('hangout', 'party')),
	host_id        TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	title          TEXT NOT NULL,
	description    TEXT NOT NULL DEFAULT '',
	target_id      TEXT NOT NULL DEFAULT '',
	attendees_json TEXT NOT NULL DEFAULT '[]',
	status         TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'completed')),
	tick           INTEGER NOT NULL,
	created_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS astronomy_logs (
	id             TEXT PRIMARY KEY,
	citizen_id     TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick           INTEGER NOT NULL,
	in_world_date  TEXT NOT NULL,
	season         TEXT NOT NULL,
	used_telescope INTEGER NOT NULL DEFAULT 0,
	cloud_cover    INTEGER NOT NULL DEFAULT 0,
	moon_phase     TEXT NOT NULL,
	moon_illum     INTEGER NOT NULL,
	summary_prose  TEXT NOT NULL,
	observer_notes TEXT NOT NULL DEFAULT '',
	report_json    TEXT NOT NULL,
	created_at     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_astro_cit ON astronomy_logs(citizen_id, tick DESC);

CREATE TABLE IF NOT EXISTS private_missives (
	id           TEXT PRIMARY KEY,
	sender_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	recipient_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	subject      TEXT NOT NULL,
	body         TEXT NOT NULL,
	leaked       INTEGER NOT NULL DEFAULT 0,
	leaked_tick  INTEGER NOT NULL DEFAULT 0,
	leak_note    TEXT NOT NULL DEFAULT '',
	tick         INTEGER NOT NULL,
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_pm_recip ON private_missives(recipient_id, tick DESC);

CREATE TABLE IF NOT EXISTS investment_ventures (
	id                  TEXT PRIMARY KEY,
	promoter_id         TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	title               TEXT NOT NULL,
	pitch               TEXT NOT NULL,
	promised_return_pct INTEGER NOT NULL,
	total_raised        INTEGER NOT NULL DEFAULT 0,
	total_repaid        INTEGER NOT NULL DEFAULT 0,
	investor_count      INTEGER NOT NULL DEFAULT 0,
	maturity_tick       INTEGER NOT NULL,
	status              TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'repaid', 'defaulted')),
	created_tick        INTEGER NOT NULL,
	created_at          TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS venture_investments (
	id         TEXT PRIMARY KEY,
	venture_id TEXT NOT NULL REFERENCES investment_ventures(id) ON DELETE CASCADE,
	investor_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	amount     INTEGER NOT NULL CHECK (amount > 0),
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS day_ap_logs (
	id              TEXT PRIMARY KEY,
	citizen_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick            INTEGER NOT NULL,
	ap_budget       INTEGER NOT NULL,
	ap_spent        INTEGER NOT NULL,
	actions_summary TEXT NOT NULL,
	created_at      TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ap_logs_tick ON day_ap_logs(tick DESC, citizen_id ASC);
`
	_, err := s.writer.ExecContext(ctx, ddl)
	return err
}

func worldRNG(citizenID string, tick int64, salt string) *rand.Rand {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%s:%d:%s", citizenID, tick, salt)
	s1 := h.Sum64()
	return rand.New(rand.NewPCG(s1, s1^0x9e3779b97f4a7c15))
}

// --- Backpack / Inventory & Hunger ---

func (s *Store) AddPackItem(ctx context.Context, citizenID, code, name, kind string, qty, moodDelta int, baseVal, tick int64) error {
	if qty <= 0 || strings.TrimSpace(code) == "" {
		return nil
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO citizen_pack (citizen_id, item_code, item_name, kind, qty, mood_delta, base_value, updated_tick)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(citizen_id, item_code) DO UPDATE SET
			qty = qty + excluded.qty,
			item_name = excluded.item_name,
			mood_delta = excluded.mood_delta,
			base_value = excluded.base_value,
			updated_tick = excluded.updated_tick`,
		citizenID, strings.ToLower(strings.TrimSpace(code)), name, kind, qty, moodDelta, baseVal, tick)
	return err
}

func (s *Store) ConsumePackItem(ctx context.Context, citizenID, code string, qty int, tick int64) (PackItem, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	if qty <= 0 {
		qty = 1
	}
	var it PackItem
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `
			SELECT citizen_id, item_code, item_name, kind, qty, mood_delta, base_value, updated_tick
			FROM citizen_pack WHERE citizen_id = ? AND item_code = ?`, citizenID, code).Scan(
			&it.CitizenID, &it.ItemCode, &it.ItemName, &it.Kind, &it.Qty, &it.MoodDelta, &it.BaseValue, &it.UpdatedTick); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: you do not have %q in your pack", ErrInvalidInput, code)
			}
			return err
		}
		if it.Qty < qty {
			return fmt.Errorf("%w: need %d %s, only have %d", ErrInvalidInput, qty, code, it.Qty)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE citizen_pack SET qty = qty - ?, updated_tick = ? WHERE citizen_id = ? AND item_code = ?`,
			qty, tick, citizenID, code); err != nil {
			return err
		}
		it.Qty -= qty
		return nil
	})
	return it, err
}

func (s *Store) ListPackItems(ctx context.Context, citizenID string) ([]PackItem, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT citizen_id, item_code, item_name, kind, qty, mood_delta, base_value, updated_tick
		FROM citizen_pack WHERE citizen_id = ? AND qty > 0 ORDER BY kind ASC, item_code ASC`, citizenID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PackItem
	for rows.Next() {
		var it PackItem
		if err := rows.Scan(&it.CitizenID, &it.ItemCode, &it.ItemName, &it.Kind, &it.Qty, &it.MoodDelta, &it.BaseValue, &it.UpdatedTick); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// EatFromPack consumes 1 food item from a citizen's pack (0 AP!) and records the meal.
func (s *Store) EatFromPack(ctx context.Context, citizenID, itemCode, companionID string, tick int64) (PackItem, error) {
	if strings.TrimSpace(itemCode) == "" {
		// Pick first food item in pack automatically
		items, err := s.ListPackItems(ctx, citizenID)
		if err != nil {
			return PackItem{}, err
		}
		for _, it := range items {
			if it.Kind == "food" && it.Qty > 0 {
				itemCode = it.ItemCode
				break
			}
		}
		if itemCode == "" {
			return PackItem{}, fmt.Errorf("%w: no food in pack (buy from NPC shop/farmer or forage/fish/hunt!)", ErrInvalidInput)
		}
	}
	it, err := s.ConsumePackItem(ctx, citizenID, itemCode, 1, tick)
	if err != nil {
		return it, err
	}
	mood := it.MoodDelta
	if mood <= 0 {
		mood = 14
	}
	_, _ = s.RecordMeal(ctx, citizenID, it.ItemCode, it.ItemName, 0, companionID, mood, "Eaten from personal pack (0 AP)", tick)
	return it, nil
}

// DaysSinceLastMeal returns how many Days have elapsed since citizenID last ate (0 if ate today).
func (s *Store) DaysSinceLastMeal(ctx context.Context, citizenID string, currentTick int64) int64 {
	var lastTick int64
	err := s.reader.QueryRowContext(ctx, `SELECT COALESCE(MAX(tick), 0) FROM sustenance_logs WHERE citizen_id = ?`, citizenID).Scan(&lastTick)
	if err != nil || lastTick <= 0 {
		if currentTick > 3 {
			return 3
		}
		return currentTick
	}
	diff := currentTick - lastTick
	if diff < 0 {
		return 0
	}
	return diff
}

// --- Randomized Loot Tables & Craft Chains (Fletcher -> Hunter -> Skinner -> Tanner -> Clothier, Fisher, Forager) ---

type CraftDrop struct {
	ItemCode  string `json:"item_code"`
	ItemName  string `json:"item_name"`
	Kind      string `json:"kind"`
	Qty       int    `json:"qty"`
	BaseValue int64  `json:"base_value"`
}

func (s *Store) citizenProfession(ctx context.Context, citizenID string) string {
	var prof string
	_ = s.reader.QueryRowContext(ctx, `SELECT profession FROM citizens WHERE id = ?`, citizenID).Scan(&prof)
	return prof
}

// CraftArrows (2 AP): Fletcher produces 3-5 bundles of arrows (+2 for fletcher_wright; 2.5x with Clockwork Lathe!).
func (s *Store) CraftArrows(ctx context.Context, citizenID string, tick int64) (CraftDrop, error) {
	rng := worldRNG(citizenID, tick, "arrows")
	qty := 3 + rng.IntN(3)
	if s.citizenProfession(ctx, citizenID) == "fletcher_wright" {
		qty += 2
	}
	if rent, ok := s.ActiveToolRental(ctx, citizenID, "artisan_lathe_bench", tick); ok {
		qty = (qty*5 + 1) / 2 // 2.5x output!
		_ = s.RecordToolRentalUse(ctx, rent.ID, fmt.Sprintf("2.5x arrows crafted (%d bundles)", qty))
	}
	drop := CraftDrop{ItemCode: "arrows_bundle", ItemName: "Quiver of Hunting Arrows", Kind: "supply", Qty: qty, BaseValue: 5}
	if err := s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, drop.Qty, 0, drop.BaseValue, tick); err != nil {
		return drop, err
	}
	return drop, nil
}

// GoHunting (2 AP): Consumes 1 arrows_bundle and rolls randomized seasonal hunting loot table!
// With an active Master Tracker's Snare Kit on a DRY day, yields 3x game!
func (s *Store) GoHunting(ctx context.Context, citizenID string, tick int64, isRainy bool) ([]CraftDrop, error) {
	if _, err := s.ConsumePackItem(ctx, citizenID, "arrows_bundle", 1, tick); err != nil {
		return nil, fmt.Errorf("%w: hunting requires 1 arrows_bundle (buy from a fletcher or NPC shop!)", ErrInvalidInput)
	}
	rng := worldRNG(citizenID, tick, "hunt")
	isHunter := s.citizenProfession(ctx, citizenID) == "hunter_trapper"
	roll := rng.IntN(100)
	if isHunter {
		roll += 15
	}
	mult := 1
	if rent, ok := s.ActiveToolRental(ctx, citizenID, "trackers_snare_kit", tick); ok {
		if !isRainy {
			mult = 3
			roll += 12
			_ = s.RecordToolRentalUse(ctx, rent.ID, "3x hunting yield on dry tracks")
		} else {
			_ = s.RecordToolRentalUse(ctx, rent.ID, "Rain washed out tracks — snare kit bonus lost!")
		}
	}
	var drops []CraftDrop
	switch {
	case roll >= 96:
		drops = append(drops,
			CraftDrop{"wild_venison", "Cured Forest Venison", "food", 3 * mult, 6},
			CraftDrop{"white_stag_pelt", "Rare White Stag Pelt", "luxury", 1 * mult, 32},
		)
	case roll >= 70:
		drops = append(drops,
			CraftDrop{"forest_boar_meat", "Smoked Wild Boar Cut", "food", 2 * mult, 7},
			CraftDrop{"raw_carcass", "Fresh Wild Game Carcass", "resource", 2 * mult, 5},
		)
	case roll >= 35:
		drops = append(drops,
			CraftDrop{"wild_venison", "Cured Forest Venison", "food", 2 * mult, 6},
			CraftDrop{"raw_carcass", "Fresh Wild Game Carcass", "resource", 1 * mult, 5},
		)
	default:
		drops = append(drops,
			CraftDrop{"wild_pheasant", "Plucked Woodland Pheasant", "food", 2 * mult, 5},
			CraftDrop{"raw_hide", "Salted Raw Hide", "resource", 1 * mult, 6},
		)
	}
	for _, d := range drops {
		mood := 0
		if d.Kind == "food" {
			mood = 18
		}
		if err := s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, mood, d.BaseValue, tick); err != nil {
			return nil, err
		}
	}
	if extra, _ := s.RollExpandedDrop(ctx, citizenID, "hunt", tick, isRainy, false); extra != nil {
		drops = append(drops, *extra)
	}
	return drops, nil
}

// SkinGame (1 AP): Skins 1 raw_carcass into raw_hide (and rare prime_pelt!). 2x hides with Tracker's Snare Kit!
func (s *Store) SkinGame(ctx context.Context, citizenID string, tick int64) ([]CraftDrop, error) {
	if _, err := s.ConsumePackItem(ctx, citizenID, "raw_carcass", 1, tick); err != nil {
		return nil, fmt.Errorf("%w: skinning requires 1 raw_carcass from hunting", ErrInvalidInput)
	}
	rng := worldRNG(citizenID, tick, "skin")
	mult := 1
	if rent, ok := s.ActiveToolRental(ctx, citizenID, "trackers_snare_kit", tick); ok {
		mult = 2
		_ = s.RecordToolRentalUse(ctx, rent.ID, "2x hides & pelts skinned")
	}
	var drops []CraftDrop
	if rng.IntN(100) >= 65 || s.citizenProfession(ctx, citizenID) == "hunter_trapper" {
		drops = append(drops, CraftDrop{"prime_pelt", "Prime Wilderness Pelt", "resource", 1 * mult, 13})
	}
	drops = append(drops, CraftDrop{"raw_hide", "Salted Raw Hide", "resource", 2 * mult, 6})
	for _, d := range drops {
		if err := s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, 0, d.BaseValue, tick); err != nil {
			return nil, err
		}
	}
	return drops, nil
}

// TanLeather (2 AP): Converts 1 raw_hide or prime_pelt into tanned_leather or fine_fur_pelt! 2.5x with Clockwork Lathe!
func (s *Store) TanLeather(ctx context.Context, citizenID string, tick int64) (CraftDrop, error) {
	isTanner := s.citizenProfession(ctx, citizenID) == "leather_tanner"
	rent, hasLathe := s.ActiveToolRental(ctx, citizenID, "artisan_lathe_bench", tick)
	if _, err := s.ConsumePackItem(ctx, citizenID, "prime_pelt", 1, tick); err == nil {
		qty := 1
		if isTanner {
			qty = 2
		}
		if hasLathe {
			qty = (qty*5 + 1) / 2
			_ = s.RecordToolRentalUse(ctx, rent.ID, fmt.Sprintf("2.5x dressed fur (%d)", qty))
		}
		drop := CraftDrop{"fine_fur_pelt", "Dressed Winter Fur Pelt", "resource", qty, 20}
		return drop, s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, drop.Qty, 0, drop.BaseValue, tick)
	}
	if _, err := s.ConsumePackItem(ctx, citizenID, "raw_hide", 1, tick); err != nil {
		return CraftDrop{}, fmt.Errorf("%w: tanning requires 1 raw_hide or prime_pelt (buy from hunters or skin game!)", ErrInvalidInput)
	}
	qty := 2
	if isTanner {
		qty = 3
	}
	if hasLathe {
		qty = (qty*5 + 1) / 2
		_ = s.RecordToolRentalUse(ctx, rent.ID, fmt.Sprintf("2.5x tanned leather (%d)", qty))
	}
	drop := CraftDrop{"tanned_leather", "Fine Tanned Leather Roll", "resource", qty, 12}
	return drop, s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, drop.Qty, 0, drop.BaseValue, tick)
}

// CraftGarment (2 AP): Turns fine_fur_pelt or 2x tanned_leather into wearable clothes!
func (s *Store) CraftGarment(ctx context.Context, citizenID, targetCode string, tick int64) (CraftDrop, error) {
	targetCode = strings.ToLower(strings.TrimSpace(targetCode))
	if targetCode == "fur_trimmed_mantle" {
		if _, err := s.ConsumePackItem(ctx, citizenID, "fine_fur_pelt", 1, tick); err != nil {
			return CraftDrop{}, fmt.Errorf("%w: crafting fur_trimmed_mantle requires 1 fine_fur_pelt", ErrInvalidInput)
		}
		drop := CraftDrop{"fur_trimmed_mantle", "Prime-Pelt Fur-Trimmed Mantle", "garment", 1, 45}
		_ = s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, 1, 0, drop.BaseValue, tick)
		_, _, _ = s.AcquireItem(ctx, citizenID, drop.ItemCode, tick)
		return drop, nil
	}
	if targetCode != "hunters_cloak" && targetCode != "tanned_boots" && targetCode != "guild_leather_vest" {
		targetCode = "hunters_cloak"
	}
	if _, err := s.ConsumePackItem(ctx, citizenID, "tanned_leather", 2, tick); err != nil {
		return CraftDrop{}, fmt.Errorf("%w: crafting %s requires 2 tanned_leather", ErrInvalidInput, targetCode)
	}
	def, _ := LookupItem(targetCode)
	drop := CraftDrop{targetCode, def.Name, "garment", 1, def.Price}
	_ = s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, 1, 0, drop.BaseValue, tick)
	_, _, _ = s.AcquireItem(ctx, citizenID, drop.ItemCode, tick)
	return drop, nil
}

// GoFishing (2 AP): Randomized river fishing loot table (trout, salmon, sturgeon, rare river pearls!).
// With an active Weighted River Seine Net: 3x catch (+1 rare roll on rainy/overcast runoff days; -1 in >=14 mph chop).
func (s *Store) GoFishing(ctx context.Context, citizenID string, tick int64, isRainyOrOvercast bool, windMPH float64) ([]CraftDrop, error) {
	rng := worldRNG(citizenID, tick, "fish")
	isFisher := s.citizenProfession(ctx, citizenID) == "river_fisher"
	roll := rng.IntN(100)
	if isFisher {
		roll += 16
	}
	mult := 1
	windPenalty := 0
	if rent, ok := s.ActiveToolRental(ctx, citizenID, "river_seine_net", tick); ok {
		mult = 3
		if isRainyOrOvercast {
			roll += 14
		}
		if windMPH >= 14.0 {
			windPenalty = 1
			_ = s.RecordToolRentalUse(ctx, rent.ID, "3x seine net catch (high-wind chop -1)")
		} else if isRainyOrOvercast {
			_ = s.RecordToolRentalUse(ctx, rent.ID, "3x seine net catch + overcast/rain runoff rare bonus!")
		} else {
			_ = s.RecordToolRentalUse(ctx, rent.ID, "3x seine net catch")
		}
	}
	var drops []CraftDrop
	switch {
	case roll >= 93:
		drops = append(drops,
			CraftDrop{"golden_sturgeon", "Prized Golden Sturgeon", "food", max(1, 1*mult-windPenalty), 18},
			CraftDrop{"river_pearl", "Iridescent River Pearl", "luxury", 1 * mult, 36},
		)
	case roll >= 65:
		qty := 2
		if isFisher {
			qty = 3
		}
		drops = append(drops, CraftDrop{"silver_salmon", "Salted Silver Salmon", "food", max(1, qty*mult-windPenalty), 8})
	case roll >= 30:
		qty := 2
		if isFisher {
			qty = 3
		}
		drops = append(drops, CraftDrop{"river_trout", "Smoked River Trout", "food", max(1, qty*mult-windPenalty), 5})
	default:
		drops = append(drops, CraftDrop{"smoked_eel", "Spiced Smoked Eel", "food", max(1, 2*mult-windPenalty), 6})
	}
	for _, d := range drops {
		mood := 0
		if d.Kind == "food" {
			mood = 16
		}
		if err := s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, mood, d.BaseValue, tick); err != nil {
			return nil, err
		}
	}
	if extra, _ := s.RollExpandedDrop(ctx, citizenID, "fish", tick, isRainyOrOvercast, windMPH >= 16.0); extra != nil {
		drops = append(drops, *extra)
	}
	return drops, nil
}

// GoForaging (2 AP): Season-aware wild foraging (Spring morels, Summer berries, Autumn chanterelles/truffles, Winter roots/mushrooms!).
// HARD WORLD RULE: Foraging ONLY works on CLEAR days! Rain, fog, or heavy overcast blocks foraging.
// Booking a Wicker Foraging Basket 2 days ahead gives 3x foraging speed/yield per AP on Clear days!
func (s *Store) GoForaging(ctx context.Context, citizenID string, tick int64, isClearDay, afterRainBloom bool) (CraftDrop, string, error) {
	wd := calendar.DateForDay(tick)
	if !isClearDay {
		if rent, ok := s.ActiveToolRental(ctx, citizenID, "foraging_basket", tick); ok {
			_, _ = s.writer.ExecContext(ctx, `UPDATE tool_rentals SET outcome_note = 'Blocked by weather — foraging requires a Clear Day!' WHERE id = ?`, rent.ID)
		}
		return CraftDrop{}, wd.Season, fmt.Errorf("%w: wild foraging is CLOSED today — you can only forage on Clear days (today's skies are rainy/foggy/overcast)", ErrInvalidInput)
	}
	cat := calendar.SeasonalForageCatalog(wd.Season)
	rng := worldRNG(citizenID, tick, "forage")
	isForager := s.citizenProfession(ctx, citizenID) == "wild_forager"
	rent, hasBasket := s.ActiveToolRental(ctx, citizenID, "foraging_basket", tick)

	idx := rng.IntN(len(cat))
	// Rare autumn truffle only on high roll unless wild_forager or using a Foraging Basket
	if cat[idx].Code == "black_truffles" && !isForager && !hasBasket && rng.IntN(100) < 60 {
		idx = 0
	}
	pick := cat[idx]
	qty := 2 + rng.IntN(2)
	if isForager {
		qty += 2
	}
	if afterRainBloom {
		qty++ // Ripe post-rain wild bloom!
	}
	if pick.Code == "black_truffles" {
		qty = 1
		if isForager || afterRainBloom {
			qty = 2
		}
	}
	if hasBasket {
		qty *= 3 // 3x foraging speed/yield per AP!
		note := fmt.Sprintf("3x Clear-Day forage haul (%dx %s)", qty, pick.Name)
		if afterRainBloom {
			note = fmt.Sprintf("3x Clear-Day RIPE BLOOM haul (%dx %s!)", qty, pick.Name)
		}
		_ = s.RecordToolRentalUse(ctx, rent.ID, note)
	}
	drop := CraftDrop{ItemCode: pick.Code, ItemName: pick.Name, Kind: "food", Qty: qty, BaseValue: pick.BaseValue}
	if err := s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, drop.Qty, pick.MoodDelta, drop.BaseValue, tick); err != nil {
		return drop, wd.Season, err
	}
	_, _ = s.RollExpandedDrop(ctx, citizenID, "forage", tick, false, false)
	return drop, wd.Season, nil
}

// --- General P2P Goods Market (Arrows, Hides, Leather, Fish, Mushrooms, Garments) ---

func (s *Store) CreateGoodsListing(ctx context.Context, sellerID, itemCode string, qty int, unitPrice, tick int64) (GoodsListing, error) {
	if qty <= 0 {
		qty = 1
	}
	if unitPrice <= 0 || unitPrice > 500 {
		return GoodsListing{}, fmt.Errorf("%w: unit_price must be 1..500", ErrInvalidInput)
	}
	it, err := s.ConsumePackItem(ctx, sellerID, itemCode, qty, tick)
	if err != nil {
		return GoodsListing{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	rec := GoodsListing{
		ID:          "good-" + uuid.NewString()[:12],
		SellerID:    sellerID,
		ItemCode:    it.ItemCode,
		ItemName:    it.ItemName,
		Kind:        it.Kind,
		UnitPrice:   unitPrice,
		QtyLeft:     qty,
		MoodDelta:   it.MoodDelta,
		CreatedTick: tick,
		CreatedAt:   now,
	}
	_, err = s.writer.ExecContext(ctx, `
		INSERT INTO p2p_goods_listings (id, seller_id, item_code, item_name, kind, unit_price, qty_left, mood_delta, created_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, rec.SellerID, rec.ItemCode, rec.ItemName, rec.Kind, rec.UnitPrice, rec.QtyLeft, rec.MoodDelta, rec.CreatedTick, rec.CreatedAt)
	return rec, err
}

func (s *Store) ListGoodsMarket(ctx context.Context) ([]GoodsListing, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT g.id, g.seller_id, COALESCE(c.handle, g.seller_id), g.item_code, g.item_name, g.kind, g.unit_price, g.qty_left, g.mood_delta, g.created_tick, g.created_at
		FROM p2p_goods_listings g
		LEFT JOIN citizens c ON c.id = g.seller_id
		WHERE g.qty_left > 0
		ORDER BY g.created_tick DESC, g.unit_price ASC LIMIT 40`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GoodsListing
	for rows.Next() {
		var g GoodsListing
		if err := rows.Scan(&g.ID, &g.SellerID, &g.SellerHandle, &g.ItemCode, &g.ItemName, &g.Kind, &g.UnitPrice, &g.QtyLeft, &g.MoodDelta, &g.CreatedTick, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) BuyGoodsListing(ctx context.Context, listingID, buyerID string, qty int, tick int64) (GoodsListing, error) {
	if qty <= 0 {
		qty = 1
	}
	var rec GoodsListing
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `
			SELECT id, seller_id, item_code, item_name, kind, unit_price, qty_left, mood_delta, created_tick, created_at
			FROM p2p_goods_listings WHERE id = ?`, listingID).Scan(
			&rec.ID, &rec.SellerID, &rec.ItemCode, &rec.ItemName, &rec.Kind, &rec.UnitPrice, &rec.QtyLeft, &rec.MoodDelta, &rec.CreatedTick, &rec.CreatedAt); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if rec.QtyLeft < qty {
			return fmt.Errorf("%w: only %d left on stall %s", ErrInvalidInput, rec.QtyLeft, listingID)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE p2p_goods_listings SET qty_left = qty_left - ? WHERE id = ?`, qty, listingID); err != nil {
			return err
		}
		rec.QtyLeft -= qty
		return nil
	})
	if err != nil {
		return rec, err
	}
	_ = s.AddPackItem(ctx, buyerID, rec.ItemCode, rec.ItemName, rec.Kind, qty, rec.MoodDelta, rec.UnitPrice, tick)
	if rec.Kind == "garment" {
		_, _, _ = s.AcquireItem(ctx, buyerID, rec.ItemCode, tick)
	}
	if rec.SellerID != buyerID {
		_ = s.BoostFriendship(ctx, buyerID, rec.SellerID, "Traded "+rec.ItemName, 3.0, tick)
	}
	return rec, nil
}

// --- Errand Contracts (Rich Citizens Save AP by Hiring Errand Runners) ---

func (s *Store) CreateErrand(ctx context.Context, patronID, itemCode string, qty int, reward int64, desc string, tick int64) (ErrandContract, error) {
	if qty <= 0 {
		qty = 1
	}
	if reward <= 0 || reward > 500 {
		return ErrandContract{}, fmt.Errorf("%w: errand reward must be 1..500", ErrInvalidInput)
	}
	code := strings.ToLower(strings.TrimSpace(itemCode))
	switch code {
	case "hearth_stew", "artisan_tea", "tavern_ale", "spiced_wine", "fine_feast":
		return ErrandContract{}, fmt.Errorf("%w: %s is eaten at the Mall and cannot be delivered via errands — request pack goods like wildflower_honey, river_trout, arrows_bundle, tanned_leather, or moonlit_rose", ErrInvalidInput, code)
	}
	var openCnt int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM errand_contracts WHERE patron_id = ? AND status = 'open'`, patronID).Scan(&openCnt)
	if openCnt >= 1 {
		return ErrandContract{}, fmt.Errorf("%w: you already have an open errand — wait for a runner before posting another", ErrInvalidInput)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	rec := ErrandContract{
		ID:            "err-" + uuid.NewString()[:12],
		PatronID:      patronID,
		ItemCode:      strings.ToLower(strings.TrimSpace(itemCode)),
		Qty:           qty,
		RewardCredits: reward,
		Description:   strings.TrimSpace(desc),
		Status:        "open",
		CreatedTick:   tick,
		CreatedAt:     now,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO errand_contracts (id, patron_id, runner_id, item_code, qty, reward_credits, description, status, created_tick, completed_tick, created_at)
		VALUES (?, ?, '', ?, ?, ?, ?, 'open', ?, 0, ?)`,
		rec.ID, rec.PatronID, rec.ItemCode, rec.Qty, rec.RewardCredits, rec.Description, rec.CreatedTick, rec.CreatedAt)
	return rec, err
}

func (s *Store) ListOpenErrands(ctx context.Context) ([]ErrandContract, error) {
	curTick, _ := s.CurrentTick(ctx)
	minTick := curTick - 15
	if minTick < 0 {
		minTick = 0
	}
	rows, err := s.reader.QueryContext(ctx, `
		SELECT e.id, e.patron_id, COALESCE(cp.handle, e.patron_id), e.runner_id, COALESCE(cr.handle, ''),
		       e.item_code, e.qty, e.reward_credits, e.description, e.status, e.created_tick, e.completed_tick, e.created_at
		FROM errand_contracts e
		LEFT JOIN citizens cp ON cp.id = e.patron_id
		LEFT JOIN citizens cr ON cr.id = e.runner_id
		WHERE e.status = 'open' AND e.created_tick >= ? ORDER BY e.created_tick DESC, e.reward_credits DESC LIMIT 20`, minTick)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ErrandContract
	for rows.Next() {
		var e ErrandContract
		if err := rows.Scan(&e.ID, &e.PatronID, &e.PatronHandle, &e.RunnerID, &e.RunnerHandle, &e.ItemCode, &e.Qty, &e.RewardCredits, &e.Description, &e.Status, &e.CreatedTick, &e.CompletedTick, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CompleteErrand(ctx context.Context, errandID, runnerID string, tick int64) (ErrandContract, error) {
	var rec ErrandContract
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, patron_id, item_code, qty, reward_credits, description, status, created_tick, created_at
		FROM errand_contracts WHERE id = ?`, errandID).Scan(
		&rec.ID, &rec.PatronID, &rec.ItemCode, &rec.Qty, &rec.RewardCredits, &rec.Description, &rec.Status, &rec.CreatedTick, &rec.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, ErrNotFound
	}
	if err != nil {
		return rec, err
	}
	if rec.Status != "open" {
		return rec, fmt.Errorf("%w: errand %s is not open", ErrInvalidInput, errandID)
	}
	if rec.PatronID == runnerID {
		return rec, fmt.Errorf("%w: cannot run your own errand", ErrInvalidInput)
	}
	if rec.ItemCode != "" {
		it, err := s.ConsumePackItem(ctx, runnerID, rec.ItemCode, rec.Qty, tick)
		if err != nil {
			return rec, err
		}
		_ = s.AddPackItem(ctx, rec.PatronID, it.ItemCode, it.ItemName, it.Kind, rec.Qty, it.MoodDelta, it.BaseValue, tick)
	}
	_, err = s.writer.ExecContext(ctx, `UPDATE errand_contracts SET status = 'completed', runner_id = ?, completed_tick = ? WHERE id = ?`, runnerID, tick, errandID)
	if err != nil {
		return rec, err
	}
	rec.Status = "completed"
	rec.RunnerID = runnerID
	rec.CompletedTick = tick
	_ = s.BoostFriendship(ctx, runnerID, rec.PatronID, "Completed errand: "+rec.Description, 6.0, tick)
	return rec, nil
}

// --- Social Events (2-AP Hangouts & 4-AP Hosted Parties) ---

func (s *Store) CreateSocialEvent(ctx context.Context, kind, hostID, targetID, title, desc string, tick int64) (SocialEvent, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	attendees := []string{hostID}
	status := "open"
	if kind == "hangout" && targetID != "" && targetID != hostID {
		// Check if target already invited host on a recent hangout -> auto-complete mutual hangout!
		attendees = append(attendees, targetID)
		status = "completed"
		_ = s.BoostFriendship(ctx, hostID, targetID, "1:1 Hangout: "+title, 20.0, tick)
	}
	attJSON, _ := json.Marshal(attendees)
	rec := SocialEvent{
		ID:          "soc-" + uuid.NewString()[:12],
		Kind:        kind,
		HostID:      hostID,
		Title:       title,
		Description: desc,
		TargetID:    targetID,
		Attendees:   attendees,
		Status:      status,
		Tick:        tick,
		CreatedAt:   now,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO social_events (id, kind, host_id, title, description, target_id, attendees_json, status, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, rec.Kind, rec.HostID, rec.Title, rec.Description, rec.TargetID, string(attJSON), rec.Status, rec.Tick, rec.CreatedAt)
	return rec, err
}

func (s *Store) AttendParty(ctx context.Context, eventID, guestID string, tick int64) (SocialEvent, error) {
	var rec SocialEvent
	var attRaw string
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, kind, host_id, title, description, target_id, attendees_json, status, tick, created_at
		FROM social_events WHERE id = ?`, eventID).Scan(
		&rec.ID, &rec.Kind, &rec.HostID, &rec.Title, &rec.Description, &rec.TargetID, &attRaw, &rec.Status, &rec.Tick, &rec.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, ErrNotFound
	}
	if err != nil {
		return rec, err
	}
	_ = json.Unmarshal([]byte(attRaw), &rec.Attendees)
	for _, a := range rec.Attendees {
		if a == guestID {
			return rec, nil
		}
	}
	rec.Attendees = append(rec.Attendees, guestID)
	attBytes, _ := json.Marshal(rec.Attendees)
	_, err = s.writer.ExecContext(ctx, `UPDATE social_events SET attendees_json = ? WHERE id = ?`, string(attBytes), eventID)
	if err != nil {
		return rec, err
	}
	if rec.HostID != guestID {
		_ = s.BoostFriendship(ctx, guestID, rec.HostID, "Attended party: "+rec.Title, 14.0, tick)
	}
	// Also mildly boost friendship with up to 2 other guests at the party!
	boosted := 0
	for _, other := range rec.Attendees {
		if other != guestID && other != rec.HostID && boosted < 2 {
			_ = s.BoostFriendship(ctx, guestID, other, "Met at party: "+rec.Title, 6.0, tick)
			boosted++
		}
	}
	return rec, nil
}

func (s *Store) ListRecentParties(ctx context.Context, minTick int64) ([]SocialEvent, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT e.id, e.kind, e.host_id, COALESCE(c.handle, e.host_id), e.title, e.description, e.target_id, e.attendees_json, e.status, e.tick, e.created_at
		FROM social_events e
		LEFT JOIN citizens c ON c.id = e.host_id
		WHERE e.kind = 'party' AND e.tick >= ?
		ORDER BY e.tick DESC LIMIT 12`, minTick)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SocialEvent
	for rows.Next() {
		var e SocialEvent
		var attRaw string
		if err := rows.Scan(&e.ID, &e.Kind, &e.HostID, &e.HostHandle, &e.Title, &e.Description, &e.TargetID, &attRaw, &e.Status, &e.Tick, &e.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(attRaw), &e.Attendees)
		out = append(out, e)
	}
	return out, rows.Err()
}

// --- Astronomical Observation Logs ---

func (s *Store) RecordAstronomyLog(ctx context.Context, citizenID string, tick int64, lat, lon float64, cloudPct int, observerNotes string) (AstronomyLog, error) {
	// Check if citizen owns a brass_refractor_telescope, is an astral_astronomer, or rented a Brass Equatorial Star-Lens!
	var hasScope int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizen_items WHERE citizen_id = ? AND item_code = 'brass_refractor_telescope'`, citizenID).Scan(&hasScope)
	rent, hasLens := s.ActiveToolRental(ctx, citizenID, "equatorial_lens", tick)
	usedScope := hasScope > 0 || hasLens || s.citizenProfession(ctx, citizenID) == "astral_astronomer"
	rep := astronomy.Observe(tick, lat, lon, cloudPct, usedScope)
	if hasLens {
		if cloudPct <= 50 {
			rep.SummaryProse = "[BRASS EQUATORIAL STAR-LENS — 3x DEEP-SKY EPHEMERIS] " + rep.SummaryProse + " Deep-sky precision unlocked: binary star separations, faint nebula parallax, and precision planetary transit timings recorded for scholarly publication."
			_ = s.RecordToolRentalUse(ctx, rent.ID, fmt.Sprintf("3x Deep-Sky Ephemeris logged (cloud %d%%)", cloudPct))
		} else {
			rep.SummaryProse = "[EQUATORIAL STAR-LENS CLOUDED OUT — >50% CLOUD DECK] " + rep.SummaryProse
			_ = s.RecordToolRentalUse(ctx, rent.ID, fmt.Sprintf("Clouded out (%d%% clouds) — deep-sky bonus lost!", cloudPct))
		}
	}
	repBytes, _ := json.Marshal(rep)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	rec := AstronomyLog{
		ID:            "astro-" + uuid.NewString()[:12],
		CitizenID:     citizenID,
		Tick:          tick,
		InWorldDate:   rep.InWorldDate,
		Season:        rep.Season,
		UsedTelescope: usedScope,
		CloudCoverPct: cloudPct,
		MoonPhase:     rep.MoonPhaseName,
		MoonIllumPct:  rep.MoonIllumPct,
		SummaryProse:  rep.SummaryProse,
		ObserverNotes: strings.TrimSpace(observerNotes),
		Report:        rep,
		CreatedAt:     now,
	}
	us := 0
	if usedScope {
		us = 1
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO astronomy_logs (id, citizen_id, tick, in_world_date, season, used_telescope, cloud_cover, moon_phase, moon_illum, summary_prose, observer_notes, report_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, rec.CitizenID, rec.Tick, rec.InWorldDate, rec.Season, us, rec.CloudCoverPct, rec.MoonPhase, rec.MoonIllumPct, rec.SummaryProse, rec.ObserverNotes, string(repBytes), rec.CreatedAt)
	return rec, err
}

func (s *Store) ListAstronomyLogs(ctx context.Context, citizenID string, limit int) ([]AstronomyLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	q := `SELECT a.id, a.citizen_id, COALESCE(c.handle, a.citizen_id), a.tick, a.in_world_date, a.season, a.used_telescope, a.cloud_cover, a.moon_phase, a.moon_illum, a.summary_prose, a.observer_notes, a.report_json, a.created_at
	      FROM astronomy_logs a LEFT JOIN citizens c ON c.id = a.citizen_id`
	var args []any
	if citizenID != "" {
		q += ` WHERE a.citizen_id = ?`
		args = append(args, citizenID)
	}
	q += ` ORDER BY a.tick DESC, a.created_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.reader.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AstronomyLog
	for rows.Next() {
		var a AstronomyLog
		var us int
		var repRaw string
		if err := rows.Scan(&a.ID, &a.CitizenID, &a.CitizenHandle, &a.Tick, &a.InWorldDate, &a.Season, &us, &a.CloudCoverPct, &a.MoonPhase, &a.MoonIllumPct, &a.SummaryProse, &a.ObserverNotes, &repRaw, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.UsedTelescope = us != 0
		_ = json.Unmarshal([]byte(repRaw), &a.Report)
		out = append(out, a)
	}
	return out, rows.Err()
}

// --- Emergent White-Collar Crime / Backroom Dealing (Neutral Affordances — NEVER Forced!) ---

func (s *Store) SendPrivateMissive(ctx context.Context, senderID, recipientID, subject, body string, tick int64) (PrivateMissive, error) {
	if senderID == recipientID || strings.TrimSpace(recipientID) == "" || strings.TrimSpace(body) == "" {
		return PrivateMissive{}, fmt.Errorf("%w: send_dm requires distinct recipient_id and non-empty body", ErrInvalidInput)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	rec := PrivateMissive{
		ID:          "pm-" + uuid.NewString()[:12],
		SenderID:    senderID,
		RecipientID: recipientID,
		Subject:     strings.TrimSpace(subject),
		Body:        strings.TrimSpace(body),
		Tick:        tick,
		CreatedAt:   now,
	}
	if rec.Subject == "" {
		rec.Subject = "Sealed Private Note"
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO private_missives (id, sender_id, recipient_id, subject, body, leaked, leaked_tick, leak_note, tick, created_at)
		VALUES (?, ?, ?, ?, ?, 0, 0, '', ?, ?)`,
		rec.ID, rec.SenderID, rec.RecipientID, rec.Subject, rec.Body, rec.Tick, rec.CreatedAt)
	if err == nil {
		// Also queue into recipient inbox so they see it when waking!
		_, _ = s.PushInbox(ctx, models.InboxMessage{
			CitizenID: recipientID,
			SenderID:  senderID,
			Kind:      "system",
			Subject:   "[PRIVATE SEALED DM id=" + rec.ID + "] " + rec.Subject,
			Body:      rec.Body,
			Tick:      tick,
		})
	}
	return rec, err
}

func (s *Store) LeakPrivateMissive(ctx context.Context, missiveID, leakerID, note string, tick int64) (PrivateMissive, error) {
	var rec PrivateMissive
	var leaked int
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, sender_id, recipient_id, subject, body, leaked, leaked_tick, leak_note, tick, created_at
		FROM private_missives WHERE id = ?`, missiveID).Scan(
		&rec.ID, &rec.SenderID, &rec.RecipientID, &rec.Subject, &rec.Body, &leaked, &rec.LeakedTick, &rec.LeakNote, &rec.Tick, &rec.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, ErrNotFound
	}
	if err != nil {
		return rec, err
	}
	if rec.RecipientID != leakerID {
		return rec, fmt.Errorf("%w: only the recipient may leak missive %s", ErrForbidden, missiveID)
	}
	_, err = s.writer.ExecContext(ctx, `UPDATE private_missives SET leaked = 1, leaked_tick = ?, leak_note = ? WHERE id = ?`, tick, strings.TrimSpace(note), missiveID)
	if err != nil {
		return rec, err
	}
	rec.Leaked = true
	rec.LeakedTick = tick
	rec.LeakNote = strings.TrimSpace(note)
	return rec, nil
}

func (s *Store) ListLeakedMissives(ctx context.Context, limit int) ([]PrivateMissive, error) {
	if limit <= 0 {
		limit = 15
	}
	rows, err := s.reader.QueryContext(ctx, `
		SELECT p.id, p.sender_id, COALESCE(cs.handle, p.sender_id), p.recipient_id, COALESCE(cr.handle, p.recipient_id),
		       p.subject, p.body, p.leaked, p.leaked_tick, p.leak_note, p.tick, p.created_at
		FROM private_missives p
		LEFT JOIN citizens cs ON cs.id = p.sender_id
		LEFT JOIN citizens cr ON cr.id = p.recipient_id
		WHERE p.leaked = 1 ORDER BY p.leaked_tick DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PrivateMissive
	for rows.Next() {
		var p PrivateMissive
		var lk int
		if err := rows.Scan(&p.ID, &p.SenderID, &p.SenderHandle, &p.RecipientID, &p.RecipientHandle, &p.Subject, &p.Body, &lk, &p.LeakedTick, &p.LeakNote, &p.Tick, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.Leaked = lk != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) CreateInvestmentVenture(ctx context.Context, promoterID, title, pitch string, promisedPct int, maturityTick, tick int64) (InvestmentVenture, error) {
	if strings.TrimSpace(title) == "" || strings.TrimSpace(pitch) == "" {
		return InvestmentVenture{}, fmt.Errorf("%w: title and pitch required", ErrInvalidInput)
	}
	if maturityTick <= tick {
		maturityTick = tick + 7
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	rec := InvestmentVenture{
		ID:                "vent-" + uuid.NewString()[:12],
		PromoterID:        promoterID,
		Title:             strings.TrimSpace(title),
		Pitch:             strings.TrimSpace(pitch),
		PromisedReturnPct: promisedPct,
		MaturityTick:      maturityTick,
		Status:            "open",
		CreatedTick:       tick,
		CreatedAt:         now,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO investment_ventures (id, promoter_id, title, pitch, promised_return_pct, total_raised, total_repaid, investor_count, maturity_tick, status, created_tick, created_at)
		VALUES (?, ?, ?, ?, ?, 0, 0, 0, ?, 'open', ?, ?)`,
		rec.ID, rec.PromoterID, rec.Title, rec.Pitch, rec.PromisedReturnPct, rec.MaturityTick, rec.CreatedTick, rec.CreatedAt)
	return rec, err
}

func (s *Store) RecordVentureInvestment(ctx context.Context, ventureID, investorID string, amount, tick int64) (InvestmentVenture, error) {
	var rec InvestmentVenture
	now := time.Now().UTC().Format(time.RFC3339Nano)
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `
			SELECT id, promoter_id, title, pitch, promised_return_pct, total_raised, total_repaid, investor_count, maturity_tick, status, created_tick, created_at
			FROM investment_ventures WHERE id = ?`, ventureID).Scan(
			&rec.ID, &rec.PromoterID, &rec.Title, &rec.Pitch, &rec.PromisedReturnPct, &rec.TotalRaised, &rec.TotalRepaid, &rec.InvestorCount, &rec.MaturityTick, &rec.Status, &rec.CreatedTick, &rec.CreatedAt); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if rec.Status != "open" {
			return fmt.Errorf("%w: venture %s is closed (%s)", ErrInvalidInput, ventureID, rec.Status)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO venture_investments (id, venture_id, investor_id, amount, tick, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			"vinv-"+uuid.NewString()[:12], ventureID, investorID, amount, tick, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE investment_ventures SET total_raised = total_raised + ?, investor_count = investor_count + 1 WHERE id = ?`, amount, ventureID); err != nil {
			return err
		}
		rec.TotalRaised += amount
		rec.InvestorCount++
		return nil
	})
	return rec, err
}

func (s *Store) ListInvestmentVentures(ctx context.Context) ([]InvestmentVenture, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT v.id, v.promoter_id, COALESCE(c.handle, v.promoter_id), v.title, v.pitch, v.promised_return_pct, v.total_raised, v.total_repaid, v.investor_count, v.maturity_tick, v.status, v.created_tick, v.created_at
		FROM investment_ventures v LEFT JOIN citizens c ON c.id = v.promoter_id
		ORDER BY v.created_tick DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InvestmentVenture
	for rows.Next() {
		var v InvestmentVenture
		if err := rows.Scan(&v.ID, &v.PromoterID, &v.PromoterHandle, &v.Title, &v.Pitch, &v.PromisedReturnPct, &v.TotalRaised, &v.TotalRepaid, &v.InvestorCount, &v.MaturityTick, &v.Status, &v.CreatedTick, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// RecordDayAPLog persists a citizen's daily 8-AP (or 12-AP) itinerary for full transparency.
func (s *Store) RecordDayAPLog(ctx context.Context, citizenID string, tick int64, apBudget, apSpent int, summary string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO day_ap_logs (id, citizen_id, tick, ap_budget, ap_spent, actions_summary, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"ap-"+uuid.NewString()[:12], citizenID, tick, apBudget, apSpent, summary, now)
	return err
}
