package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// --- Expansion Pack #2: Treasure, Starfall, Quality Grading, Curio Sets, Luck, Auctions & Permanent Mall Upgrades ---

type CitizenUpgrade struct {
	CitizenID    string `json:"citizen_id"`
	UpgradeCode  string `json:"upgrade_code"`
	UpgradeName  string `json:"upgrade_name"`
	AcquiredTick int64  `json:"acquired_tick"`
}

type TreasureMap struct {
	ID          string `json:"id"`
	OwnerID     string `json:"owner_id"`
	Zone        string `json:"zone"`
	Stage       int    `json:"stage"`
	MaxStage    int    `json:"max_stage"`
	Status      string `json:"status"` // active | completed | flooded
	CreatedTick int64  `json:"created_tick"`
	ExpiresTick int64  `json:"expires_tick"`
}

type MysteryLocker struct {
	ID           string `json:"id"`
	ClueTag      string `json:"clue_tag"`
	MinBid       int64  `json:"min_bid"`
	HighBidderID string `json:"high_bidder_id"`
	HighBid      int64  `json:"high_bid"`
	ClosesTick   int64  `json:"closes_tick"`
	Status       string `json:"status"` // open | settled
}

type CollectorSeriesProgress struct {
	SeriesCode string   `json:"series_code"`
	SeriesName string   `json:"series_name"`
	HaveCount  int      `json:"have_count"`
	TotalCount int      `json:"total_count"`
	Pieces     []string `json:"pieces"`
	Ready      bool     `json:"ready"`
}

var CollectorSeriesCatalog = map[string]struct {
	Name   string
	Pieces []struct {
		Code   string
		Name   string
		Rarity string
		Value  int64
	}
}{
	"celestial_zodiac": {
		Name: "Celestial Zodiac Figurines",
		Pieces: []struct {
			Code   string
			Name   string
			Rarity string
			Value  int64
		}{
			{"zodiac_lantern", "Brass Lantern Figurine", "common", 14},
			{"zodiac_owl", "Silver Owl Figurine", "common", 14},
			{"zodiac_stag", "Gilded Stag Figurine", "uncommon", 22},
			{"zodiac_whale", "Tidepool Whale Figurine", "uncommon", 24},
			{"zodiac_phoenix", "Amber Sunbird Figurine", "rare", 38},
			{"zodiac_orrery", "Mythic Starlight Orrery Figurine", "mythic", 95},
		},
	},
	"ancient_founders": {
		Name: "Ancient Founders Reliquary",
		Pieces: []struct {
			Code   string
			Name   string
			Rarity string
			Value  int64
		}{
			{"founder_quill", "Founders' Silver Quill", "common", 14},
			{"founder_compass", "Founders' Brass Compass", "common", 14},
			{"founder_scale", "Founders' Assay Scale", "uncommon", 22},
			{"founder_key", "Founders' Vault Key", "uncommon", 24},
			{"founder_seal", "Founders' Ruby Signet", "rare", 38},
			{"founder_crown", "Mythic Founders' Star-Diadem", "mythic", 95},
		},
	},
}

// PermanentUpgradeCatalog defines high-ticket permanent Mall upgrades (Ł130–Ł260 wealth sinks!).
var PermanentUpgradeCatalog = map[string]struct {
	Name   string
	Price  int64
	Effect string
}{
	"greenhouse_dome":     {Name: "Glass Greenhouse Dome", Price: 140, Effect: "+1 bonus blooms & rare Moonlit Rose boost in tend_garden & cultivate_fungi"},
	"golden_fishing_rod":  {Name: "Masterwork Golden Fishing Rod", Price: 160, Effect: "+20 rare luck in go_fishing & dredge_river (more pearls & sunken chests!)"},
	"meteor_compass":      {Name: "Astral Meteorite Compass", Price: 130, Effect: "+25 rare luck in harvest_starfall & stargaze (unlocks Starlight Shards!)"},
	"dowsing_crystal_rod": {Name: "Crystal Dowsing Rod", Price: 150, Effect: "+20 rare luck in prospect_geodes, beachcomb & follow_treasure_map"},
	"heirloom_vault":      {Name: "Gilded Family Heirloom Vault", Price: 260, Effect: "Protects refine_quality from flaws + permanent +12 Kinship Pride & Security"},
}

func (s *Store) initLootExpansionSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS citizen_upgrades (
	citizen_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	upgrade_code  TEXT NOT NULL,
	upgrade_name  TEXT NOT NULL,
	acquired_tick INTEGER NOT NULL,
	created_at    TEXT NOT NULL,
	PRIMARY KEY (citizen_id, upgrade_code)
);

CREATE TABLE IF NOT EXISTS treasure_maps (
	id           TEXT PRIMARY KEY,
	owner_id     TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	zone         TEXT NOT NULL,
	stage        INTEGER NOT NULL DEFAULT 0,
	max_stage    INTEGER NOT NULL DEFAULT 3,
	status       TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'completed', 'flooded')),
	created_tick INTEGER NOT NULL,
	expires_tick INTEGER NOT NULL,
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tmaps_owner ON treasure_maps(owner_id, status);

CREATE TABLE IF NOT EXISTS collector_pieces (
	citizen_id  TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	series_code TEXT NOT NULL,
	piece_code  TEXT NOT NULL,
	qty         INTEGER NOT NULL DEFAULT 1,
	updated_tick INTEGER NOT NULL,
	PRIMARY KEY (citizen_id, series_code, piece_code)
);

CREATE TABLE IF NOT EXISTS collector_redemptions (
	id          TEXT PRIMARY KEY,
	citizen_id  TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	series_code TEXT NOT NULL,
	tick        INTEGER NOT NULL,
	created_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS citizen_luck_buffs (
	citizen_id   TEXT PRIMARY KEY REFERENCES citizens(id) ON DELETE RESTRICT,
	card_name    TEXT NOT NULL,
	luck_delta   INTEGER NOT NULL DEFAULT 0,
	last_draw_tick INTEGER NOT NULL DEFAULT 0,
	expires_tick INTEGER NOT NULL DEFAULT 0,
	updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS mystery_lockers (
	id             TEXT PRIMARY KEY,
	clue_tag       TEXT NOT NULL,
	min_bid        INTEGER NOT NULL DEFAULT 35,
	high_bidder_id TEXT NOT NULL DEFAULT '',
	high_bid       INTEGER NOT NULL DEFAULT 0,
	closes_tick    INTEGER NOT NULL,
	status         TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'settled')),
	created_at     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_lockers_status ON mystery_lockers(status, closes_tick);
`
	if _, err := s.writer.ExecContext(ctx, ddl); err != nil {
		return err
	}

	// Register Expansion Pack #2 items in ThriftStoreExtraPrices so EVERYTHING is sellable at the Mall Thrift Store!
	extraThrift := map[string]struct {
		Name  string
		Price int64
	}{
		"tattered_treasure_map":   {Name: "Cartographer's Tattered Treasure Map", Price: 24},
		"brass_skeleton_key":      {Name: "Mall Locksmith's Brass Skeleton Key", Price: 12},
		"barnacle_salvage":        {Name: "Dredged Barnacle Brass Salvage", Price: 9},
		"lost_jewelry":            {Name: "Riverbed Lost Filigree Ring", Price: 28},
		"sunken_lockbox":          {Name: "Barnacled Sunken Lockbox", Price: 22},
		"abyssal_sovereign_chest": {Name: "Abyssal Sovereign Treasure Chest", Price: 175},
		"sunken_gold_chalice":     {Name: "Sunken Gilded Harbor Chalice", Price: 75},
		"meteoric_dust":           {Name: "Glittering Meteoric Iron Dust", Price: 10},
		"warm_chondrite":          {Name: "Warm Starfall Chondrite Stone", Price: 18},
		"astral_quartz":           {Name: "Luminous Astral Quartz Cluster", Price: 42},
		"iridium_core":            {Name: "Meteoritic Iridium Core", Price: 85},
		"starlight_shard":         {Name: "Prismatic Starlight Shard", Price: 180},
		"buried_coin_pouch":       {Name: "Ancient Buried Coin Pouch", Price: 55},
		"veridian_astral_chest":   {Name: "Veridian Astral Relic Chest", Price: 240},
		"antique_astrolabe":       {Name: "Engraved Navigator's Astrolabe", Price: 95},
		"zodiac_lantern":          {Name: "Brass Lantern Figurine", Price: 14},
		"zodiac_owl":              {Name: "Silver Owl Figurine", Price: 14},
		"zodiac_stag":             {Name: "Gilded Stag Figurine", Price: 22},
		"zodiac_whale":            {Name: "Tidepool Whale Figurine", Price: 24},
		"zodiac_phoenix":          {Name: "Amber Sunbird Figurine", Price: 38},
		"zodiac_orrery":           {Name: "Mythic Starlight Orrery Figurine", Price: 95},
		"founder_quill":           {Name: "Founders' Silver Quill", Price: 14},
		"founder_compass":         {Name: "Founders' Brass Compass", Price: 14},
		"founder_scale":           {Name: "Founders' Assay Scale", Price: 22},
		"founder_key":             {Name: "Founders' Vault Key", Price: 24},
		"founder_seal":            {Name: "Founders' Ruby Signet", Price: 38},
		"founder_crown":           {Name: "Mythic Founders' Star-Diadem", Price: 95},
	}
	for k, v := range extraThrift {
		ThriftStoreExtraPrices[k] = v
	}

	// Idempotently seed new Expansion Pack #2 Mall Shop items into npc_shop_items!
	shopAdditions := []NPCShopItem{
		{Code: "tattered_treasure_map", ShopName: "Loom & Brass Boutique", Name: "Cartographer's Tattered Treasure Map (3-stage dig!)", Category: "treasure_map", BasePrice: 40, CurrentPrice: 40, DailyRestock: 4, StockRemaining: 4},
		{Code: "brass_skeleton_key", ShopName: "Loom & Brass Boutique", Name: "Brass Skeleton Key (100% pristine Sunken Lockbox opening!)", Category: "supply", BasePrice: 20, CurrentPrice: 20, DailyRestock: 5, StockRemaining: 5},
		{Code: "blind_curio_box", ShopName: "Loom & Brass Boutique", Name: "Mall Blind Curio Capsule (6-Piece Collector Set -> Ł250 Bounty!)", Category: "curio_box", BasePrice: 30, CurrentPrice: 30, DailyRestock: 8, StockRemaining: 8},
		{Code: "gilded_curio_box", ShopName: "Loom & Brass Boutique", Name: "Gilded Collector's Curio Box (High Rare/Mythic Pull Odds!)", Category: "curio_box", BasePrice: 95, CurrentPrice: 95, DailyRestock: 3, StockRemaining: 3},
		{Code: "greenhouse_dome", ShopName: "Loom & Brass Boutique", Name: "Glass Greenhouse Dome (Permanent +Blooms & Moonlit Roses!)", Category: "upgrade", BasePrice: 140, CurrentPrice: 140, DailyRestock: 2, StockRemaining: 2},
		{Code: "golden_fishing_rod", ShopName: "Loom & Brass Boutique", Name: "Masterwork Golden Fishing Rod (Permanent +20 River/Dredge Luck!)", Category: "upgrade", BasePrice: 160, CurrentPrice: 160, DailyRestock: 2, StockRemaining: 2},
		{Code: "meteor_compass", ShopName: "Loom & Brass Boutique", Name: "Astral Meteorite Compass (Permanent +25 Starfall Shard Luck!)", Category: "upgrade", BasePrice: 130, CurrentPrice: 130, DailyRestock: 2, StockRemaining: 2},
		{Code: "dowsing_crystal_rod", ShopName: "Loom & Brass Boutique", Name: "Crystal Dowsing Rod (Permanent +20 Geode/Map/Beachcomb Luck!)", Category: "upgrade", BasePrice: 150, CurrentPrice: 150, DailyRestock: 2, StockRemaining: 2},
		{Code: "heirloom_vault", ShopName: "Loom & Brass Boutique", Name: "Gilded Family Heirloom Vault (Permanent Refinement Shield +12 Kinship!)", Category: "upgrade", BasePrice: 260, CurrentPrice: 260, DailyRestock: 1, StockRemaining: 1},
	}
	for _, it := range shopAdditions {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO npc_shop_items (code, shop_name, name, category, base_price, current_price, daily_restock, stock_remaining, demand_this_tick, total_sold, mood_delta, updated_tick)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, 0, 0)`,
			it.Code, it.ShopName, it.Name, it.Category, it.BasePrice, it.CurrentPrice, it.DailyRestock, it.StockRemaining)
	}
	// Seed 2 Tier-2 Expansion Community Bundles so collectors always have fresh civic halls to fill!
	for _, b := range []struct {
		code, name, perk, ex string
		req                  int
	}{
		{"starfall_and_depths", "Starfall & Sunken Depths Hall", "Town-wide +10% Starfall & River Dredge fortune", "warm_chondrite, astral_quartz, iridium_core, starlight_shard, sunken_gold_chalice, abyssal_sovereign_chest, antique_astrolabe", 10},
		{"starlight_heirlooms", "Starlight Masterwork Vault", "Town-wide +10 Renown & Anvil Precision", "restored_heirloom, veridian_astral_chest, buried_coin_pouch, zodiac_orrery, founder_crown, pearl_locket, moonstone_ring", 10},
	} {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO civic_bundles (code, name, reward_perk, required_count, completed, completed_tick, accepted_examples)
			VALUES (?, ?, ?, ?, 0, 0, ?)`, b.code, b.name, b.perk, b.req, b.ex)
	}
	return nil
}

// HasCitizenUpgrade checks whether a citizen owns a permanent Mall upgrade.
func (s *Store) HasCitizenUpgrade(ctx context.Context, citizenID, upgradeCode string) bool {
	var cnt int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizen_upgrades WHERE citizen_id = ? AND upgrade_code = ?`, citizenID, upgradeCode).Scan(&cnt)
	return cnt > 0
}

// ListCitizenUpgrades returns all permanent Mall upgrades owned by a citizen.
func (s *Store) ListCitizenUpgrades(ctx context.Context, citizenID string) []CitizenUpgrade {
	rows, err := s.reader.QueryContext(ctx, `SELECT citizen_id, upgrade_code, upgrade_name, acquired_tick FROM citizen_upgrades WHERE citizen_id = ? ORDER BY acquired_tick DESC`, citizenID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []CitizenUpgrade
	for rows.Next() {
		var u CitizenUpgrade
		if rows.Scan(&u.CitizenID, &u.UpgradeCode, &u.UpgradeName, &u.AcquiredTick) == nil {
			out = append(out, u)
		}
	}
	return out
}

// GrantPermanentUpgrade awards a purchased permanent Mall upgrade (idempotent rejection if already owned).
func (s *Store) GrantPermanentUpgrade(ctx context.Context, citizenID, code string, tick int64) (CitizenUpgrade, error) {
	c := strings.ToLower(strings.TrimSpace(code))
	spec, ok := PermanentUpgradeCatalog[c]
	if !ok {
		return CitizenUpgrade{}, fmt.Errorf("%w: unknown permanent upgrade %q", ErrInvalidInput, code)
	}
	if s.HasCitizenUpgrade(ctx, citizenID, c) {
		return CitizenUpgrade{}, fmt.Errorf("%w: you already own %s", ErrInvalidInput, spec.Name)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `INSERT INTO citizen_upgrades (citizen_id, upgrade_code, upgrade_name, acquired_tick, created_at) VALUES (?, ?, ?, ?, ?)`,
		citizenID, c, spec.Name, tick, now)
	if err != nil {
		return CitizenUpgrade{}, err
	}
	s.recordLifeActivity(ctx, citizenID, "craft", "buy_upgrade:"+c, "Acquired permanent "+spec.Name, tick)
	return CitizenUpgrade{CitizenID: citizenID, UpgradeCode: c, UpgradeName: spec.Name, AcquiredTick: tick}, nil
}

// CitizenLuckBonus returns active Fate Tarot luck delta for citizenID on tick.
func (s *Store) CitizenLuckBonus(ctx context.Context, citizenID string, tick int64) (int, string) {
	var delta int
	var card string
	var exp int64
	if err := s.reader.QueryRowContext(ctx, `SELECT luck_delta, card_name, expires_tick FROM citizen_luck_buffs WHERE citizen_id = ?`, citizenID).Scan(&delta, &card, &exp); err == nil && exp >= tick {
		return delta, card
	}
	return 0, ""
}

// 1. CreateTreasureMap issues a new 3-stage push-your-luck treasure map!
func (s *Store) CreateTreasureMap(ctx context.Context, citizenID string, tick int64) (TreasureMap, error) {
	zones := []string{"Whispering Pines Ridge", "Old Aqueduct Sluice", "Sunken Millrace Cove", "Starfall Basalt Hollow", "Lantern-Road Quarry"}
	rng := worldRNG(citizenID, tick, "tmap-new")
	tm := TreasureMap{
		ID:          "tmap-" + uuid.NewString()[:10],
		OwnerID:     citizenID,
		Zone:        zones[rng.IntN(len(zones))],
		Stage:       0,
		MaxStage:    3,
		Status:      "active",
		CreatedTick: tick,
		ExpiresTick: tick + 12,
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO treasure_maps (id, owner_id, zone, stage, max_stage, status, created_tick, expires_tick, created_at)
		VALUES (?, ?, ?, 0, 3, 'active', ?, ?, ?)`,
		tm.ID, tm.OwnerID, tm.Zone, tm.CreatedTick, tm.ExpiresTick, now)
	return tm, err
}

// FollowTreasureMap advances a citizen's active treasure map (or creates one if they hold tattered_treasure_map in pack).
func (s *Store) FollowTreasureMap(ctx context.Context, citizenID string, tick int64) (string, []CraftDrop, error) {
	var tm TreasureMap
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, owner_id, zone, stage, max_stage, status, created_tick, expires_tick
		FROM treasure_maps WHERE owner_id = ? AND status = 'active' AND expires_tick >= ?
		ORDER BY stage DESC, created_tick ASC LIMIT 1`, citizenID, tick).Scan(
		&tm.ID, &tm.OwnerID, &tm.Zone, &tm.Stage, &tm.MaxStage, &tm.Status, &tm.CreatedTick, &tm.ExpiresTick)
	if errors.Is(err, sql.ErrNoRows) {
		// Check if they have a tattered_treasure_map item in pack to activate!
		if _, cerr := s.ConsumePackItem(ctx, citizenID, "tattered_treasure_map", 1, tick); cerr != nil {
			return "", nil, fmt.Errorf("%w: no active treasure map (buy tattered_treasure_map at the Mall for Ł40!)", ErrInvalidInput)
		}
		tm, err = s.CreateTreasureMap(ctx, citizenID, tick)
		if err != nil {
			return "", nil, err
		}
	} else if err != nil {
		return "", nil, err
	}

	luck, _ := s.CitizenLuckBonus(ctx, citizenID, tick)
	if s.HasCitizenUpgrade(ctx, citizenID, "dowsing_crystal_rod") {
		luck += 20
	}
	rng := worldRNG(citizenID, tick, fmt.Sprintf("tmap-%s-%d", tm.ID, tm.Stage))
	nextStage := tm.Stage + 1
	var drops []CraftDrop
	msg := ""

	switch nextStage {
	case 1:
		drops = append(drops, CraftDrop{"sealed_geode", "Unopened Mineral Geode", "resource", 1, 9}, CraftDrop{"ancient_coin", "Pre-Republic Silver Coin", "luxury", 1, 20})
		_, _ = s.writer.ExecContext(ctx, `UPDATE treasure_maps SET stage = 1 WHERE id = ?`, tm.ID)
		msg = fmt.Sprintf("Stage 1/3 at %s: uncovered trail markers, a geode & silver coin!", tm.Zone)
	case 2:
		drops = append(drops, CraftDrop{"buried_coin_pouch", "Ancient Buried Coin Pouch", "luxury", 1, 55})
		if rng.IntN(100)+luck >= 60 {
			drops = append(drops, CraftDrop{"amber_shard", "Fossilized Golden Amber Shard", "resource", 1, 14})
		}
		_, _ = s.writer.ExecContext(ctx, `UPDATE treasure_maps SET stage = 2 WHERE id = ?`, tm.ID)
		msg = fmt.Sprintf("Stage 2/3 at %s: unearthed an Ancient Buried Coin Pouch (Ł55)! One final dig remains!", tm.Zone)
	default:
		roll := rng.IntN(100) + luck
		switch {
		case roll >= 78:
			drops = append(drops, CraftDrop{"veridian_astral_chest", "Veridian Astral Relic Chest", "luxury", 1, 240})
			msg = fmt.Sprintf("JACKPOT Stage 3/3 at %s: unearthed a Veridian Astral Relic Chest (Ł240)!!", tm.Zone)
		case roll >= 22:
			drops = append(drops, CraftDrop{"antique_astrolabe", "Engraved Navigator's Astrolabe", "luxury", 1, 95}, CraftDrop{"star_sapphire", "Celestial Star Sapphire", "luxury", 1, 36})
			msg = fmt.Sprintf("Stage 3/3 at %s: unearthed an Engraved Navigator's Astrolabe & Star Sapphire!", tm.Zone)
		default:
			drops = append(drops, CraftDrop{"barnacle_salvage", "Waterlogged Brass Salvage", "resource", 2, 9})
			msg = fmt.Sprintf("Stage 3/3 at %s: groundwater seeped into the pit — salvaged brass relics!", tm.Zone)
		}
		_, _ = s.writer.ExecContext(ctx, `UPDATE treasure_maps SET stage = 3, status = 'completed' WHERE id = ?`, tm.ID)
	}
	for _, d := range drops {
		_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, 0, d.BaseValue, tick)
	}
	s.recordLifeActivity(ctx, citizenID, "gathering", "follow_treasure_map", msg, tick)
	return msg, drops, nil
}

// 2. DredgeRiver (2 AP + Ł10 winch fee): Non-combat magnet fishing & sunken lockbox dredging!
func (s *Store) DredgeRiver(ctx context.Context, citizenID string, tick int64) ([]CraftDrop, error) {
	luck, _ := s.CitizenLuckBonus(ctx, citizenID, tick)
	if s.HasCitizenUpgrade(ctx, citizenID, "golden_fishing_rod") {
		luck += 20
	}
	rng := worldRNG(citizenID, tick, "dredge-river")
	roll := rng.IntN(100) + luck
	var drops []CraftDrop
	switch {
	case roll >= 94:
		drops = append(drops, CraftDrop{"abyssal_sovereign_chest", "Abyssal Sovereign Treasure Chest", "luxury", 1, 175})
	case roll >= 62:
		drops = append(drops, CraftDrop{"sunken_lockbox", "Barnacled Sunken Lockbox", "luxury", 1, 22})
		if rng.IntN(100) >= 75 {
			drops = append(drops, CraftDrop{"tattered_treasure_map", "Waterproof Tattered Treasure Map", "resource", 1, 24})
		}
	case roll >= 32:
		drops = append(drops, CraftDrop{"lost_jewelry", "Riverbed Lost Filigree Ring", "luxury", 1, 28})
	default:
		drops = append(drops, CraftDrop{"barnacle_salvage", "Dredged Barnacle Brass Salvage", "resource", 2, 9})
	}
	for _, d := range drops {
		_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, 0, d.BaseValue, tick)
	}
	s.recordLifeActivity(ctx, citizenID, "gathering", "dredge_river", "Dredged river depths", tick)
	return drops, nil
}

// OpenLockbox (1 AP): Opens a sunken_lockbox (uses brass_skeleton_key if in pack for 100% pristine jackpot, else 70/30 lockpick!).
func (s *Store) OpenLockbox(ctx context.Context, citizenID string, tick int64) (string, []CraftDrop, error) {
	if _, err := s.ConsumePackItem(ctx, citizenID, "sunken_lockbox", 1, tick); err != nil {
		return "", nil, fmt.Errorf("%w: open_lockbox requires 1 sunken_lockbox (use dredge_river!)", ErrInvalidInput)
	}
	usedKey := false
	if _, err := s.ConsumePackItem(ctx, citizenID, "brass_skeleton_key", 1, tick); err == nil {
		usedKey = true
	}
	luck, _ := s.CitizenLuckBonus(ctx, citizenID, tick)
	rng := worldRNG(citizenID, tick, "open-lockbox")
	roll := rng.IntN(100) + luck
	if usedKey {
		roll += 35
	}
	var drops []CraftDrop
	msg := ""
	switch {
	case roll >= 85:
		drops = append(drops, CraftDrop{"sunken_gold_chalice", "Sunken Gilded Harbor Chalice", "luxury", 1, 75}, CraftDrop{"emerald_shard", "Deep Forest Emerald", "luxury", 1, 28})
		msg = "Pristine lockbox opened -> Sunken Gilded Harbor Chalice & Emerald!"
	case roll >= 35 || usedKey:
		drops = append(drops, CraftDrop{"buried_coin_pouch", "Ancient Buried Coin Pouch", "luxury", 1, 55})
		msg = "Lockbox opened cleanly -> Ancient Buried Coin Pouch (Ł55)!"
	default:
		drops = append(drops, CraftDrop{"ancient_coin", "Pre-Republic Silver Coin", "luxury", 1, 20})
		msg = "Rusty lock jammed slightly — salvaged a Silver Coin (tip: buy a Brass Skeleton Key at the Mall for guaranteed pristine openings!)"
	}
	for _, d := range drops {
		_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, 0, d.BaseValue, tick)
	}
	s.recordLifeActivity(ctx, citizenID, "gathering", "open_lockbox", msg, tick)
	return msg, drops, nil
}

// 3. HarvestStarfall (1 AP, 3-Day cooldown): J2000 night-sky meteorite & Starlight Shard salvage!
func (s *Store) HarvestStarfall(ctx context.Context, citizenID string, tick int64, isClear bool) ([]CraftDrop, error) {
	var lastTick int64
	_ = s.reader.QueryRowContext(ctx, `SELECT COALESCE(MAX(tick), 0) FROM life_activity_log WHERE citizen_id = ? AND action = 'harvest_starfall'`, citizenID).Scan(&lastTick)
	if lastTick > 0 && tick-lastTick < 3 {
		return nil, fmt.Errorf("%w: meteorite fields need 3 Days to replenish (next starfall salvage Day %d)", ErrInvalidInput, lastTick+3)
	}
	luck, _ := s.CitizenLuckBonus(ctx, citizenID, tick)
	if s.HasCitizenUpgrade(ctx, citizenID, "meteor_compass") {
		luck += 25
	}
	if isClear {
		luck += 12
	}
	rng := worldRNG(citizenID, tick, "starfall")
	roll := rng.IntN(100) + luck
	var drops []CraftDrop
	switch {
	case roll >= 98:
		drops = append(drops, CraftDrop{"starlight_shard", "Prismatic Starlight Shard", "luxury", 1, 180})
	case roll >= 86:
		drops = append(drops, CraftDrop{"iridium_core", "Meteoritic Iridium Core", "luxury", 1, 85})
	case roll >= 62:
		drops = append(drops, CraftDrop{"astral_quartz", "Luminous Astral Quartz Cluster", "luxury", 1, 42})
	case roll >= 30:
		drops = append(drops, CraftDrop{"warm_chondrite", "Warm Starfall Chondrite Stone", "resource", 1, 18})
	default:
		drops = append(drops, CraftDrop{"meteoric_dust", "Glittering Meteoric Iron Dust", "resource", 1, 10})
	}
	for _, d := range drops {
		_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, 0, d.BaseValue, tick)
	}
	s.recordLifeActivity(ctx, citizenID, "gathering", "harvest_starfall", "Salvaged "+drops[0].ItemName, tick)
	return drops, nil
}

// 4. OpenCurioBox unboxes a Mall Blind or Gilded Curio Box into a 6-Piece Collector Set + backpack!
func (s *Store) OpenCurioBox(ctx context.Context, citizenID string, gilded bool, tick int64) (string, CraftDrop, error) {
	rng := worldRNG(citizenID, tick, fmt.Sprintf("curio-%v-%d", gilded, time.Now().UnixNano()%997))
	seriesKeys := []string{"celestial_zodiac", "ancient_founders"}
	sKey := seriesKeys[rng.IntN(len(seriesKeys))]
	series := CollectorSeriesCatalog[sKey]

	roll := rng.IntN(100)
	if gilded {
		roll += 28
	}
	idx := 0
	switch {
	case roll >= 95:
		idx = 5 // Mythic #6!
	case roll >= 78:
		idx = 4 // Rare #5
	case roll >= 58:
		idx = 3 // Uncommon #4
	case roll >= 38:
		idx = 2 // Uncommon #3
	case roll >= 19:
		idx = 1 // Common #2
	default:
		idx = 0 // Common #1
	}
	p := series.Pieces[idx]
	drop := CraftDrop{p.Code, p.Name, "luxury", 1, p.Value}
	_ = s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, 1, 0, drop.BaseValue, tick)
	_, _ = s.writer.ExecContext(ctx, `
		INSERT INTO collector_pieces (citizen_id, series_code, piece_code, qty, updated_tick)
		VALUES (?, ?, ?, 1, ?)
		ON CONFLICT(citizen_id, series_code, piece_code) DO UPDATE SET qty = qty + 1, updated_tick = excluded.updated_tick`,
		citizenID, sKey, p.Code, tick)
	s.recordLifeActivity(ctx, citizenID, "culture", "open_curio_box", fmt.Sprintf("Pulled %s (%s) from %s", p.Name, p.Rarity, series.Name), tick)
	return series.Name, drop, nil
}

// RedeemCollectorSet (1 AP): Turns in all 6 unique pieces of a collector series for Ł250 Bounty + Master Curator honor!
func (s *Store) RedeemCollectorSet(ctx context.Context, citizenID, seriesCode string, tick int64) (string, int64, error) {
	sKey := strings.ToLower(strings.TrimSpace(seriesCode))
	if sKey == "" {
		// Auto-detect any completed series!
		for k := range CollectorSeriesCatalog {
			var cnt int
			_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM collector_pieces WHERE citizen_id = ? AND series_code = ? AND qty > 0`, citizenID, k).Scan(&cnt)
			if cnt >= 6 {
				sKey = k
				break
			}
		}
	}
	series, ok := CollectorSeriesCatalog[sKey]
	if !ok {
		return "", 0, fmt.Errorf("%w: no completed collector series found (collect all 6 unique pieces of celestial_zodiac or ancient_founders!)", ErrInvalidInput)
	}
	var cnt int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM collector_pieces WHERE citizen_id = ? AND series_code = ? AND qty > 0`, citizenID, sKey).Scan(&cnt)
	if cnt < 6 {
		return "", 0, fmt.Errorf("%w: %s has only %d/6 unique pieces so far", ErrInvalidInput, series.Name, cnt)
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE collector_pieces SET qty = qty - 1 WHERE citizen_id = ? AND series_code = ? AND qty > 0`, citizenID, sKey)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = s.writer.ExecContext(ctx, `INSERT INTO collector_redemptions (id, citizen_id, series_code, tick, created_at) VALUES (?, ?, ?, ?, ?)`,
		"cred-"+uuid.NewString()[:10], citizenID, sKey, tick, now)
	_, _ = s.SpeakInParlor(ctx, "hearth", citizenID, fmt.Sprintf("🏆 Master Curator! %s just completed and redeemed the full 6-piece **%s** Collector Set for Ł250!", citizenID, series.Name))
	s.recordLifeActivity(ctx, citizenID, "culture", "redeem_collector_set", "Completed "+series.Name, tick)
	return series.Name, 250, nil
}

// 5. RefineQuality (1 AP + Ł18 Mall Anvil fee): Star-Tier Quality Grading (Silver 1.4x / Gold 2.0x / Starlight 3.2x)!
func (s *Store) RefineQuality(ctx context.Context, citizenID, itemCode string, tick int64) (string, CraftDrop, error) {
	items, _ := s.ListPackItems(ctx, citizenID)
	var chosen PackItem
	for _, it := range items {
		if itemCode != "" && strings.EqualFold(it.ItemCode, itemCode) && it.Qty > 0 {
			chosen = it
			break
		}
		if itemCode == "" && it.Qty > 0 && !strings.HasPrefix(it.ItemCode, "starlight_") && !strings.HasPrefix(it.ItemCode, "gold_") && it.BaseValue >= 8 {
			chosen = it
			break
		}
	}
	if chosen.ItemCode == "" {
		return "", CraftDrop{}, fmt.Errorf("%w: refine_quality needs a craft, gem, fish, or relic in your pack", ErrInvalidInput)
	}
	if _, err := s.ConsumePackItem(ctx, citizenID, chosen.ItemCode, 1, tick); err != nil {
		return "", CraftDrop{}, err
	}
	luck, _ := s.CitizenLuckBonus(ctx, citizenID, tick)
	hasVault := s.HasCitizenUpgrade(ctx, citizenID, "heirloom_vault")
	usedShard := false
	if chosen.ItemCode != "starlight_shard" {
		if _, err := s.ConsumePackItem(ctx, citizenID, "starlight_shard", 1, tick); err == nil {
			usedShard = true
		}
	}
	_, rawVal := LookupThriftBuyPrice(chosen.ItemCode, chosen.BaseValue, chosen.ItemName)
	rng := worldRNG(citizenID, tick, "refine-"+chosen.ItemCode)
	roll := rng.IntN(100) + luck
	var tierPrefix, codePrefix string
	var mult float64
	switch {
	case usedShard || roll >= 90:
		tierPrefix, codePrefix, mult = "[★★★ Starlight] ", "starlight_", 3.2
	case roll >= 65:
		tierPrefix, codePrefix, mult = "[★★ Gold] ", "gold_", 2.0
	case roll >= 12 || hasVault:
		tierPrefix, codePrefix, mult = "[★ Silver] ", "silver_", 1.45
	default:
		tierPrefix, codePrefix, mult = "[Flawed] ", "flawed_", 0.65
	}
	newVal := max(int64(4), int64(float64(rawVal)*mult))
	out := CraftDrop{
		ItemCode:  codePrefix + chosen.ItemCode,
		ItemName:  tierPrefix + chosen.ItemName,
		Kind:      "luxury",
		Qty:       1,
		BaseValue: newVal,
	}
	_ = s.AddPackItem(ctx, citizenID, out.ItemCode, out.ItemName, out.Kind, 1, chosen.MoodDelta+6, out.BaseValue, tick)
	s.recordLifeActivity(ctx, citizenID, "craft", "refine_quality", fmt.Sprintf("Graded %s (Ł%d)", out.ItemName, out.BaseValue), tick)
	return fmt.Sprintf("Graded into %s (Thrift value ~Ł%d!)", out.ItemName, (newVal*85)/100), out, nil
}

// 6. DrawFateTarot (1 AP, 3-day cooldown): Roll a Fortune Card affecting all loot rolls!
func (s *Store) DrawFateTarot(ctx context.Context, citizenID string, tick int64) (string, int, int64, error) {
	var lastDraw int64
	_ = s.reader.QueryRowContext(ctx, `SELECT COALESCE(last_draw_tick, 0) FROM citizen_luck_buffs WHERE citizen_id = ?`, citizenID).Scan(&lastDraw)
	if lastDraw > 0 && tick-lastDraw < 3 {
		return "", 0, 0, fmt.Errorf("%w: Fate Tarot may be drawn once every 3 Days (next draw Day %d)", ErrInvalidInput, lastDraw+3)
	}
	rng := worldRNG(citizenID, tick, "fate-tarot")
	roll := rng.IntN(100)
	card, delta, bonusCoin := "The Sun (+18 Luck for 3 Days)", 18, int64(0)
	switch {
	case roll >= 72:
		card, delta, bonusCoin = "The Star (+32 Luck for 3 Days!)", 32, 0
	case roll >= 42:
		card, delta, bonusCoin = "The Wheel of Fortune (+22 Luck + Ł15 Lucky Coin!)", 22, 15
	case roll >= 16:
		card, delta, bonusCoin = "The Sun (+18 Luck & Serenity for 3 Days!)", 18, 0
	default:
		card, delta, bonusCoin = "The Tower (-12 Luck for 2 Days — soak at the Bathhouse to clear!)", -12, 0
	}
	exp := tick + 3
	if delta < 0 {
		exp = tick + 2
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO citizen_luck_buffs (citizen_id, card_name, luck_delta, last_draw_tick, expires_tick, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(citizen_id) DO UPDATE SET
			card_name = excluded.card_name, luck_delta = excluded.luck_delta,
			last_draw_tick = excluded.last_draw_tick, expires_tick = excluded.expires_tick, updated_at = excluded.updated_at`,
		citizenID, card, delta, tick, exp, now)
	if err != nil {
		return "", 0, 0, err
	}
	s.recordLifeActivity(ctx, citizenID, "culture", "draw_fate_tarot", card, tick)
	return card, delta, bonusCoin, nil
}

// 7. Silent Vault Mystery Locker Auctions: auto-spawn 2 lockers every 4 ticks & settle closed ones!
func (s *Store) AdvanceMysteryLockers(ctx context.Context, tick int64) (settled []struct {
	LockerID  string
	ClueTag   string
	WinnerID  string
	WinningBid int64
	Drops     []CraftDrop
}, err error) {
	// Settle any open lockers whose closes_tick <= tick
	rows, qerr := s.reader.QueryContext(ctx, `SELECT id, clue_tag, high_bidder_id, high_bid FROM mystery_lockers WHERE status = 'open' AND closes_tick <= ?`, tick)
	if qerr == nil {
		type openL struct {
			id, clue, winner string
			bid              int64
		}
		var toClose []openL
		for rows.Next() {
			var l openL
			if rows.Scan(&l.id, &l.clue, &l.winner, &l.bid) == nil {
				toClose = append(toClose, l)
			}
		}
		_ = rows.Close()
		for _, l := range toClose {
			_, _ = s.writer.ExecContext(ctx, `UPDATE mystery_lockers SET status = 'settled' WHERE id = ?`, l.id)
			if l.winner == "" {
				continue
			}
			rng := worldRNG(l.winner, tick, "locker-"+l.id)
			roll := rng.IntN(100)
			var drops []CraftDrop
			switch {
			case roll >= 78: // Jackpot!
				drops = append(drops, CraftDrop{"veridian_astral_chest", "Veridian Astral Relic Chest", "luxury", 1, 240}, CraftDrop{"star_sapphire", "Celestial Star Sapphire", "luxury", 1, 36})
			case roll >= 35: // Solid antique haul
				drops = append(drops, CraftDrop{"antique_astrolabe", "Engraved Navigator's Astrolabe", "luxury", 1, 95}, CraftDrop{"buried_coin_pouch", "Ancient Buried Coin Pouch", "luxury", 1, 55})
			default: // Comedic dud locker!
				drops = append(drops, CraftDrop{"vintage_book", "Dusty Moth-Eaten Almanac", "luxury", 1, 12}, CraftDrop{"barnacle_salvage", "Rusted Brass Hinges", "resource", 2, 9})
			}
			for _, d := range drops {
				_ = s.AddPackItem(ctx, l.winner, d.ItemCode, d.ItemName, d.Kind, d.Qty, 0, d.BaseValue, tick)
			}
			settled = append(settled, struct {
				LockerID   string
				ClueTag    string
				WinnerID   string
				WinningBid int64
				Drops      []CraftDrop
			}{l.id, l.clue, l.winner, l.bid, drops})
		}
	}

	// Ensure 2 open mystery lockers exist at the Mall!
	var openCnt int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM mystery_lockers WHERE status = 'open'`).Scan(&openCnt)
	if openCnt < 2 {
		clues := []string{
			"Dusty Botanist's Cedar Trunk (smells of amber & truffles)",
			"Gilded Watchmaker's Velvet Safe (heavy, faint ticking)",
			"Barnacled Harbor Captain's Strongbox (salt-crusted brass)",
			"Sealed Archivist's Astral Crate (wax star-sigil intact)",
			"Forgotten Alchemist's Copper Footlocker (clinks of glass)",
		}
		now := time.Now().UTC().Format(time.RFC3339Nano)
		for i := openCnt; i < 2; i++ {
			rng := worldRNG("mall", tick, fmt.Sprintf("locker-spawn-%d", i))
			clue := clues[rng.IntN(len(clues))]
			minBid := int64(35 + rng.IntN(3)*15)
			_, _ = s.writer.ExecContext(ctx, `
				INSERT INTO mystery_lockers (id, clue_tag, min_bid, high_bidder_id, high_bid, closes_tick, status, created_at)
				VALUES (?, ?, ?, '', 0, ?, 'open', ?)`,
				"lock-"+uuid.NewString()[:8], clue, minBid, tick+4, now)
		}
	}
	return settled, nil
}

// PlaceMysteryLockerBid records a higher bid and returns the previous high bidder/bid for instant Escrow refund!
func (s *Store) PlaceMysteryLockerBid(ctx context.Context, lockerID, bidderID string, amount, tick int64) (prevBidder string, prevBid int64, locker MysteryLocker, err error) {
	err = s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if e := tx.QueryRowContext(ctx, `SELECT id, clue_tag, min_bid, high_bidder_id, high_bid, closes_tick, status FROM mystery_lockers WHERE id = ?`, lockerID).Scan(
			&locker.ID, &locker.ClueTag, &locker.MinBid, &locker.HighBidderID, &locker.HighBid, &locker.ClosesTick, &locker.Status); e != nil {
			if errors.Is(e, sql.ErrNoRows) {
				return ErrNotFound
			}
			return e
		}
		if locker.Status != "open" || locker.ClosesTick <= tick {
			return fmt.Errorf("%w: mystery locker %s is already closed", ErrInvalidInput, lockerID)
		}
		minReq := locker.MinBid
		if locker.HighBid > 0 {
			minReq = locker.HighBid + 10
		}
		if amount < minReq {
			return fmt.Errorf("%w: bid Ł%d too low — minimum bid is Ł%d", ErrInvalidInput, amount, minReq)
		}
		prevBidder = locker.HighBidderID
		prevBid = locker.HighBid
		if _, e := tx.ExecContext(ctx, `UPDATE mystery_lockers SET high_bidder_id = ?, high_bid = ? WHERE id = ?`, bidderID, amount, lockerID); e != nil {
			return e
		}
		locker.HighBidderID = bidderID
		locker.HighBid = amount
		return nil
	})
	if err == nil {
		s.recordLifeActivity(ctx, bidderID, "culture", "bid_mystery_locker", fmt.Sprintf("Bid Ł%d on %s", amount, locker.ClueTag), tick)
	}
	return prevBidder, prevBid, locker, err
}

// ListOpenMysteryLockers returns active Mall mystery locker auctions.
func (s *Store) ListOpenMysteryLockers(ctx context.Context) []MysteryLocker {
	rows, err := s.reader.QueryContext(ctx, `SELECT id, clue_tag, min_bid, high_bidder_id, high_bid, closes_tick, status FROM mystery_lockers WHERE status = 'open' ORDER BY closes_tick ASC LIMIT 6`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []MysteryLocker
	for rows.Next() {
		var l MysteryLocker
		if rows.Scan(&l.ID, &l.ClueTag, &l.MinBid, &l.HighBidderID, &l.HighBid, &l.ClosesTick, &l.Status) == nil {
			out = append(out, l)
		}
	}
	return out
}

// GetCitizenLootSummary returns active treasure maps, luck buff, collector progress & permanent upgrades for prompts!
func (s *Store) GetCitizenLootSummary(ctx context.Context, citizenID string, tick int64) map[string]any {
	upgrades := s.ListCitizenUpgrades(ctx, citizenID)
	luckDelta, luckCard := s.CitizenLuckBonus(ctx, citizenID, tick)

	var activeMap *TreasureMap
	var tm TreasureMap
	if s.reader.QueryRowContext(ctx, `SELECT id, owner_id, zone, stage, max_stage, status, created_tick, expires_tick FROM treasure_maps WHERE owner_id = ? AND status = 'active' AND expires_tick >= ? ORDER BY stage DESC LIMIT 1`, citizenID, tick).Scan(
		&tm.ID, &tm.OwnerID, &tm.Zone, &tm.Stage, &tm.MaxStage, &tm.Status, &tm.CreatedTick, &tm.ExpiresTick) == nil {
		activeMap = &tm
	}

	var sets []CollectorSeriesProgress
	for k, spec := range CollectorSeriesCatalog {
		rows, err := s.reader.QueryContext(ctx, `SELECT piece_code FROM collector_pieces WHERE citizen_id = ? AND series_code = ? AND qty > 0`, citizenID, k)
		var have []string
		if err == nil {
			for rows.Next() {
				var pc string
				if rows.Scan(&pc) == nil {
					have = append(have, pc)
				}
			}
			_ = rows.Close()
		}
		if len(have) > 0 {
			sets = append(sets, CollectorSeriesProgress{
				SeriesCode: k,
				SeriesName: spec.Name,
				HaveCount:  len(have),
				TotalCount: 6,
				Pieces:     have,
				Ready:      len(have) >= 6,
			})
		}
	}
	return map[string]any{
		"upgrades":       upgrades,
		"luck_delta":     luckDelta,
		"luck_card":      luckCard,
		"active_map":     activeMap,
		"collector_sets": sets,
	}
}
