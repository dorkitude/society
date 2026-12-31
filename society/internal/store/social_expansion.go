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

// --- Expansion Pack #3: Cooperative World Projects, Seasonal Potluck, Secret Star-Gift Exchange,
// Civic Ribbon Pet Show, Pet Playdates, Starlight Busking Troupe & Citizen-Run Cozy Cafes ---

type WorldProject struct {
	ID            string `json:"id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Perk          string `json:"perk"`
	ProgressPts   int    `json:"progress_pts"`
	TargetPts     int    `json:"target_pts"`
	Status        string `json:"status"` // active | completed | queued
	CompletedTick int64  `json:"completed_tick"`
}

type PotluckFeast struct {
	ID           string `json:"id"`
	Theme        string `json:"theme"`
	DishCount    int    `json:"dish_count"`
	FlavorScore  int    `json:"flavor_score"`
	TargetDishes int    `json:"target_dishes"`
	Status       string `json:"status"` // open | feasted
	CreatedTick  int64  `json:"created_tick"`
	ResolvedTick int64  `json:"resolved_tick"`
}

type SecretGiftRound struct {
	ID         string `json:"id"`
	Status     string `json:"status"` // open | revealed
	OpenedTick int64  `json:"opened_tick"`
	ClosesTick int64  `json:"closes_tick"`
	EntryCount int    `json:"entry_count"`
	Enrolled   bool   `json:"enrolled,omitempty"`
}

type PetShowEntry struct {
	ID         string `json:"id"`
	ShowID     string `json:"show_id"`
	PetID      string `json:"pet_id"`
	OwnerID    string `json:"owner_id"`
	OwnerName  string `json:"owner_handle,omitempty"`
	PetName    string `json:"pet_name"`
	Species    string `json:"species"`
	Loyalty    int    `json:"loyalty"`
	CheerCount int    `json:"cheer_count"`
}

type PetShow struct {
	ID            string         `json:"id"`
	Category      string         `json:"category"`
	Status        string         `json:"status"` // open | judged
	OpenedTick    int64          `json:"opened_tick"`
	ClosesTick    int64          `json:"closes_tick"`
	WinnerEntryID string         `json:"winner_entry_id"`
	Entries       []PetShowEntry `json:"entries,omitempty"`
}

type CitizenCafe struct {
	ID              string `json:"id"`
	OwnerID         string `json:"owner_id"`
	OwnerHandle     string `json:"owner_handle,omitempty"`
	CafeName        string `json:"cafe_name"`
	SpecialtyDish   string `json:"specialty_dish"`
	PriceLumens     int64  `json:"price_lumens"`
	ServingsLeft    int    `json:"servings_left"`
	TotalServed     int    `json:"total_served"`
	LastStockedTick int64  `json:"last_stocked_tick"`
}

type SocialPayout struct {
	CitizenID string `json:"citizen_id"`
	Amount    int64  `json:"amount"`
	Reason    string `json:"reason"`
	IdemKey   string `json:"idem_key"`
}

func (s *Store) initSocialExpansionSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS world_projects (
	id             TEXT PRIMARY KEY,
	code           TEXT UNIQUE NOT NULL,
	name           TEXT NOT NULL,
	perk           TEXT NOT NULL,
	progress_pts   INTEGER NOT NULL DEFAULT 0,
	target_pts     INTEGER NOT NULL DEFAULT 150,
	status         TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'active', 'completed')),
	completed_tick INTEGER NOT NULL DEFAULT 0,
	created_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS world_project_contributions (
	id           TEXT PRIMARY KEY,
	project_id   TEXT NOT NULL REFERENCES world_projects(id) ON DELETE CASCADE,
	citizen_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	points       INTEGER NOT NULL,
	lumens_given INTEGER NOT NULL DEFAULT 0,
	item_code    TEXT NOT NULL DEFAULT '',
	tick         INTEGER NOT NULL,
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_wpc_proj ON world_project_contributions(project_id, tick DESC);

CREATE TABLE IF NOT EXISTS potluck_feasts (
	id            TEXT PRIMARY KEY,
	theme         TEXT NOT NULL,
	dish_count    INTEGER NOT NULL DEFAULT 0,
	flavor_score  INTEGER NOT NULL DEFAULT 0,
	target_dishes INTEGER NOT NULL DEFAULT 12,
	status        TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'feasted')),
	created_tick  INTEGER NOT NULL,
	resolved_tick INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS potluck_entries (
	id         TEXT PRIMARY KEY,
	feast_id   TEXT NOT NULL REFERENCES potluck_feasts(id) ON DELETE CASCADE,
	citizen_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	item_code  TEXT NOT NULL,
	dish_name  TEXT NOT NULL,
	flavor_pts INTEGER NOT NULL,
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_potluck_feast ON potluck_entries(feast_id, flavor_pts DESC);

CREATE TABLE IF NOT EXISTS secret_gift_rounds (
	id          TEXT PRIMARY KEY,
	status      TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'revealed')),
	opened_tick INTEGER NOT NULL,
	closes_tick INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS secret_gift_entries (
	id          TEXT PRIMARY KEY,
	round_id    TEXT NOT NULL REFERENCES secret_gift_rounds(id) ON DELETE CASCADE,
	giver_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	receiver_id TEXT NOT NULL DEFAULT '',
	item_code   TEXT NOT NULL,
	item_name   TEXT NOT NULL,
	gift_value  INTEGER NOT NULL DEFAULT 15,
	tick        INTEGER NOT NULL,
	created_at  TEXT NOT NULL,
	UNIQUE(round_id, giver_id)
);

CREATE TABLE IF NOT EXISTS pet_shows (
	id              TEXT PRIMARY KEY,
	category        TEXT NOT NULL,
	status          TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'judged')),
	opened_tick     INTEGER NOT NULL,
	closes_tick     INTEGER NOT NULL,
	winner_entry_id TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS pet_show_entries (
	id          TEXT PRIMARY KEY,
	show_id     TEXT NOT NULL REFERENCES pet_shows(id) ON DELETE CASCADE,
	pet_id      TEXT NOT NULL,
	owner_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	pet_name    TEXT NOT NULL,
	species     TEXT NOT NULL,
	loyalty     INTEGER NOT NULL DEFAULT 30,
	cheer_count INTEGER NOT NULL DEFAULT 0,
	tick        INTEGER NOT NULL,
	created_at  TEXT NOT NULL,
	UNIQUE(show_id, owner_id)
);

CREATE TABLE IF NOT EXISTS pet_show_cheers (
	show_id    TEXT NOT NULL REFERENCES pet_shows(id) ON DELETE CASCADE,
	entry_id   TEXT NOT NULL REFERENCES pet_show_entries(id) ON DELETE CASCADE,
	voter_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL,
	PRIMARY KEY (show_id, voter_id)
);

CREATE TABLE IF NOT EXISTS pet_playdates (
	id         TEXT PRIMARY KEY,
	host_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	guest_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	pet_name   TEXT NOT NULL,
	found_item TEXT NOT NULL DEFAULT '',
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_playdates_tick ON pet_playdates(tick DESC);

CREATE TABLE IF NOT EXISTS art_troupe_sets (
	id            TEXT PRIMARY KEY,
	citizen_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	art_form      TEXT NOT NULL,
	title         TEXT NOT NULL,
	harmony_stack INTEGER NOT NULL DEFAULT 1,
	stipend       INTEGER NOT NULL DEFAULT 12,
	tick          INTEGER NOT NULL,
	created_at    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_troupe_tick ON art_troupe_sets(tick DESC);

CREATE TABLE IF NOT EXISTS citizen_cafes (
	id                TEXT PRIMARY KEY,
	owner_id          TEXT UNIQUE NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	cafe_name         TEXT NOT NULL,
	specialty_dish    TEXT NOT NULL,
	price_lumens      INTEGER NOT NULL DEFAULT 14,
	servings_left     INTEGER NOT NULL DEFAULT 0,
	total_served      INTEGER NOT NULL DEFAULT 0,
	last_stocked_tick INTEGER NOT NULL DEFAULT 0,
	created_at        TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS cafe_visits (
	id         TEXT PRIMARY KEY,
	cafe_id    TEXT NOT NULL REFERENCES citizen_cafes(id) ON DELETE CASCADE,
	owner_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	visitor_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	dish_name  TEXT NOT NULL,
	price_paid INTEGER NOT NULL,
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_cafe_visits_tick ON cafe_visits(tick DESC);
`
	if _, err := s.writer.ExecContext(ctx, ddl); err != nil {
		return err
	}

	// Register permanent upgrades & keepsakes from Expansion Pack #3
	PermanentUpgradeCatalog["luthier_instrument"] = struct {
		Name   string
		Price  int64
		Effect string
	}{Name: "Rosewood Star-Lute", Price: 85, Effect: "+Ł8 bonus stipend & golden harmony aura in perform_troupe_show!"}
	PermanentUpgradeCatalog["bakery_permit"] = struct {
		Name   string
		Price  int64
		Effect string
	}{Name: "Artisan Cafe & Bakery Permit", Price: 90, Effect: "Waives Ł12 stall fee & boosts open_cafe_stall to 6 artisan servings!"}

	extraThrift := map[string]struct {
		Name  string
		Price int64
	}{
		"founder_ribbon":       {Name: "Civic Wonder Founder's Silk Ribbon", Price: 35},
		"golden_recipe_scroll": {Name: "Golden Potluck Laureate Recipe Scroll", Price: 42},
		"star_gift_trinket":    {Name: "Lantern-Eve Wrapped Star Trinket", Price: 24},
		"starlight_keepsake":   {Name: "Festival Spirit Starlight Keepsake", Price: 36},
		"champion_pet_ribbon":  {Name: "Civic Blue Ribbon Pet Champion Collar", Price: 45},
		"potluck_spice_box":    {Name: "Saffron & Star-Anise Spice Box", Price: 12},
	}
	for k, v := range extraThrift {
		ThriftStoreExtraPrices[k] = v
	}

	shopAdditions := []NPCShopItem{
		{Code: "luthier_instrument", ShopName: "Loom & Brass Boutique", Name: "Rosewood Star-Lute (Permanent +Ł8 Troupe Busking Stipend!)", Category: "upgrade", BasePrice: 85, CurrentPrice: 85, DailyRestock: 2, StockRemaining: 2},
		{Code: "bakery_permit", ShopName: "Loom & Brass Boutique", Name: "Artisan Cafe & Bakery Permit (Permanent Fee Waiver + 6 Servings!)", Category: "upgrade", BasePrice: 90, CurrentPrice: 90, DailyRestock: 2, StockRemaining: 2},
		{Code: "potluck_spice_box", ShopName: "Grand Hearth Provisions", Name: "Saffron & Star-Anise Potluck Spice Box (+25 Feast Flavor!)", Category: "supply", BasePrice: 18, CurrentPrice: 18, DailyRestock: 5, StockRemaining: 5},
	}
	for _, it := range shopAdditions {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO npc_shop_items (code, shop_name, name, category, base_price, current_price, daily_restock, stock_remaining, demand_this_tick, total_sold, mood_delta, updated_tick)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, 0, 0)`,
			it.Code, it.ShopName, it.Name, it.Category, it.BasePrice, it.CurrentPrice, it.DailyRestock, it.StockRemaining)
	}

	// Seed the 4 rotating Cooperative World Projects + 4 Tier-2 Grand Monuments!
	now := time.Now().UTC().Format(time.RFC3339Nano)
	projects := []struct {
		id, code, name, perk, status string
		target                       int
	}{
		{"wproj-lighthouse", "starlight_lighthouse", "The Starlight Harbor Lighthouse", "Town-wide beacon of fortune & pride (+dredge & starfall glow!)", "active", 160},
		{"wproj-footbridge", "solis_footbridge", "Solis River Arch Footbridge", "Connects valley orchards & sparks daily community joy!", "queued", 180},
		{"wproj-conservatory", "clocktower_conservatory", "Clocktower Glass Conservatory", "Year-round botanical splendor & festival abundance!", "queued", 200},
		{"wproj-amphitheater", "lantern_amphitheater", "Grand Lantern Amphitheater", "Amplifies arts, music troupes & civic fellowship!", "queued", 220},
		{"wproj-observatory", "celestial_observatory", "Grand Celestial J2000 Observatory", "Monumental brass dome amplifying stargazing & meteorite discovery across the city!", "queued", 400},
		{"wproj-hanging-gardens", "solis_hanging_gardens", "Solis Terraced Hanging Gardens", "Cascading botanical terraces elevating town-wide beauty & tranquility!", "queued", 450},
		{"wproj-clock-bridge", "grand_bell_foundry", "Great Bell-Foundry & Chime-Bridge", "Resonant bronze bells uniting all districts in daily harmony!", "queued", 500},
		{"wproj-heritage-museum", "sovereign_heritage_museum", "Sovereign Maritime & Heritage Museum", "Grand marble gallery honoring the city's founders, relics & collector dynasties!", "queued", 600},
	}
	for _, p := range projects {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO world_projects (id, code, name, perk, progress_pts, target_pts, status, completed_tick, created_at)
			VALUES (?, ?, ?, ?, 0, ?, ?, 0, ?)`, p.id, p.code, p.name, p.perk, p.target, p.status, now)
	}
	return nil
}

// EnsureSocialExpansionActive ensures an open potluck feast, secret gift round, pet show, and active world project exist.
func (s *Store) EnsureSocialExpansionActive(ctx context.Context, tick int64) {
	// Ensure an active world project — activate next queued one, or mint an endless Grand Epoch Monument!
	var activeProj int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM world_projects WHERE status = 'active'`).Scan(&activeProj)
	if activeProj == 0 {
		var nextID string
		if s.reader.QueryRowContext(ctx, `SELECT id FROM world_projects WHERE status = 'queued' ORDER BY target_pts ASC LIMIT 1`).Scan(&nextID) == nil && nextID != "" {
			_, _ = s.writer.ExecContext(ctx, `UPDATE world_projects SET status = 'active' WHERE id = ?`, nextID)
		} else {
			var compCnt int
			_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM world_projects WHERE status = 'completed'`).Scan(&compCnt)
			epochNum := compCnt + 1
			names := []string{
				"Starlight Aqueduct Promenade",
				"Grand Botanical Mirror-Pavilion",
				"Solis Harbor Chime-Spire",
				"Millennium Mosaic Plaza",
				"Celestial Orrery Pavilion",
			}
			nm := fmt.Sprintf("%s (Epoch %d)", names[compCnt%len(names)], epochNum)
			target := 700 + (compCnt-8)*150
			if target < 700 {
				target = 700
			}
			now := time.Now().UTC().Format(time.RFC3339Nano)
			_, _ = s.writer.ExecContext(ctx, `
				INSERT INTO world_projects (id, code, name, perk, progress_pts, target_pts, status, completed_tick, created_at)
				VALUES (?, ?, ?, 'Enduring Grand Monument elevating town pride & Founder dividends!', 0, ?, 'active', 0, ?)`,
				fmt.Sprintf("wproj-epoch-%d", epochNum), fmt.Sprintf("epoch_monument_%d", epochNum), nm, target, now)
		}
	}
	// Ensure an open potluck feast
	var openPotluck int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM potluck_feasts WHERE status = 'open'`).Scan(&openPotluck)
	if openPotluck == 0 {
		themes := []string{"Hearth & Harvest Stew", "Starlight Sweet-Spice Feast", "Riverbank Chowder & Bread", "Orchard Honey & Cider Banquet"}
		theme := themes[int(tick/5)%len(themes)]
		_, _ = s.writer.ExecContext(ctx, `
			INSERT INTO potluck_feasts (id, theme, dish_count, flavor_score, target_dishes, status, created_tick, resolved_tick)
			VALUES (?, ?, 0, 0, 12, 'open', ?, 0)`,
			"potluck-"+uuid.NewString()[:8], theme, tick)
	}
	// Ensure an open secret gift round
	var openGift int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM secret_gift_rounds WHERE status = 'open'`).Scan(&openGift)
	if openGift == 0 {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT INTO secret_gift_rounds (id, status, opened_tick, closes_tick)
			VALUES (?, 'open', ?, ?)`,
			"sgift-"+uuid.NewString()[:8], tick, tick+5)
	}
	// Ensure an open pet show
	var openShow int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM pet_shows WHERE status = 'open'`).Scan(&openShow)
	if openShow == 0 {
		cats := []string{"Fluffiest Coat & Warmest Whiskers", "Cleverest Companion Trick", "Best Synchronized Hearth Nap", "Heart-of-Gold Best Friends"}
		cat := cats[int(tick/5)%len(cats)]
		_, _ = s.writer.ExecContext(ctx, `
			INSERT INTO pet_shows (id, category, status, opened_tick, closes_tick, winner_entry_id)
			VALUES (?, ?, 'open', ?, ?, '')`,
			"pshow-"+uuid.NewString()[:8], cat, tick, tick+5)
	}
}

// 1. ContributeWorldProject (1 AP, 3-Day cooldown): Donate Lumens (0..250) and/or 1 pack item (or pure civic labor!) toward the active Wonder.
func (s *Store) ContributeWorldProject(ctx context.Context, citizenID string, lumens int64, itemCode string, tick int64) (string, bool, []SocialPayout, error) {
	s.EnsureSocialExpansionActive(ctx, tick)
	var lastContrib int64
	_ = s.reader.QueryRowContext(ctx, `SELECT COALESCE(MAX(tick), 0) FROM world_project_contributions WHERE citizen_id = ?`, citizenID).Scan(&lastContrib)
	if lastContrib > 0 && tick-lastContrib < 3 {
		return "", false, nil, fmt.Errorf("%w: you already contributed to a Civic Wonder recently (next contribution Day %d — try crossbreed_botanicals, open_cafe_stall, or loan_museum_relic!)", ErrInvalidInput, lastContrib+3)
	}
	var proj WorldProject
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, code, name, perk, progress_pts, target_pts, status, completed_tick
		FROM world_projects WHERE status = 'active' LIMIT 1`).Scan(
		&proj.ID, &proj.Code, &proj.Name, &proj.Perk, &proj.ProgressPts, &proj.TargetPts, &proj.Status, &proj.CompletedTick)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil, fmt.Errorf("%w: all Civic Wonders are already completed!", ErrInvalidInput)
	}
	if err != nil {
		return "", false, nil, err
	}
	pts := 10 // base civic labor effort
	usedItem := ""
	if strings.TrimSpace(itemCode) != "" {
		if it, cerr := s.ConsumePackItem(ctx, citizenID, strings.TrimSpace(itemCode), 1, tick); cerr == nil {
			usedItem = it.ItemCode
			pts += 10 + int(it.BaseValue/6)
		}
	}
	if lumens > 0 {
		pts += int(lumens / 5)
		if pts > 75 {
			pts = 75
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.writer.ExecContext(ctx, `
		INSERT INTO world_project_contributions (id, project_id, citizen_id, points, lumens_given, item_code, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"wpc-"+uuid.NewString()[:10], proj.ID, citizenID, pts, lumens, usedItem, tick, now)
	if err != nil {
		return "", false, nil, err
	}
	newProg := proj.ProgressPts + pts
	completed := newProg >= proj.TargetPts
	if completed {
		_, _ = s.writer.ExecContext(ctx, `UPDATE world_projects SET progress_pts = ?, status = 'completed', completed_tick = ? WHERE id = ?`, newProg, tick, proj.ID)
	} else {
		_, _ = s.writer.ExecContext(ctx, `UPDATE world_projects SET progress_pts = ? WHERE id = ?`, newProg, proj.ID)
	}
	// Social kinship with up to 2 recent co-builders!
	rows, _ := s.reader.QueryContext(ctx, `SELECT DISTINCT citizen_id FROM world_project_contributions WHERE project_id = ? AND citizen_id != ? ORDER BY tick DESC LIMIT 2`, proj.ID, citizenID)
	if rows != nil {
		for rows.Next() {
			var peer string
			if rows.Scan(&peer) == nil && peer != "" {
				_ = s.BoostFriendship(ctx, citizenID, peer, "Built "+proj.Name+" side by side", 4.0, tick)
			}
		}
		_ = rows.Close()
	}
	s.recordLifeActivity(ctx, citizenID, "civic", "contribute_world_project", fmt.Sprintf("Contributed +%d pts to %s", pts, proj.Name), tick)

	var payouts []SocialPayout
	if completed {
		// Reward top 6 contributors with Founder's Ribbons + completion dividends!
		crows, _ := s.reader.QueryContext(ctx, `
			SELECT citizen_id, SUM(points) AS tot FROM world_project_contributions
			WHERE project_id = ? GROUP BY citizen_id ORDER BY tot DESC LIMIT 6`, proj.ID)
		if crows != nil {
			rank := 0
			for crows.Next() {
				var cid string
				var tot int
				if crows.Scan(&cid, &tot) == nil {
					rank++
					div := int64(45 - (rank-1)*5)
					if div < 15 {
						div = 15
					}
					_ = s.AddPackItem(ctx, cid, "founder_ribbon", "Civic Wonder Founder's Silk Ribbon", "keepsake", 1, 0, 35, tick)
					payouts = append(payouts, SocialPayout{
						CitizenID: cid,
						Amount:    div,
						Reason:    "WONDER_DIVIDEND:" + proj.Code,
						IdemKey:   fmt.Sprintf("wonder-div:%s:%s", proj.ID, cid),
					})
				}
			}
			_ = crows.Close()
		}
		_, _ = s.SpeakInParlor(ctx, "hearth", citizenID, fmt.Sprintf("CIVIC WONDER COMPLETED! %s is finished (%d/%d pts)! %s Top builders earned Founder's Ribbons and Treasury dividends!", proj.Name, newProg, proj.TargetPts, proj.Perk))
		s.EnsureSocialExpansionActive(ctx, tick)
		return fmt.Sprintf("Contributed +%d pts and COMPLETED %s (%d/%d pts)!", pts, proj.Name, newProg, proj.TargetPts), true, payouts, nil
	}
	return fmt.Sprintf("Contributed +%d pts to %s (%d/%d pts).", pts, proj.Name, newProg, proj.TargetPts), false, nil, nil
}

// 2. ContributePotluck (1 AP): Toss a food/forage/cooked pack item (or fallback Ł12 broth) into the Seasonal Grand Potluck!
func (s *Store) ContributePotluck(ctx context.Context, citizenID, itemCode string, paidBroth bool, tick int64) (string, bool, []SocialPayout, error) {
	s.EnsureSocialExpansionActive(ctx, tick)
	var feast PotluckFeast
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, theme, dish_count, flavor_score, target_dishes, status, created_tick, resolved_tick
		FROM potluck_feasts WHERE status = 'open' LIMIT 1`).Scan(
		&feast.ID, &feast.Theme, &feast.DishCount, &feast.FlavorScore, &feast.TargetDishes, &feast.Status, &feast.CreatedTick, &feast.ResolvedTick)
	if err != nil {
		return "", false, nil, err
	}
	var already int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM potluck_entries WHERE feast_id = ? AND citizen_id = ?`, feast.ID, citizenID).Scan(&already)
	if already > 0 {
		return "", false, nil, fmt.Errorf("%w: you already contributed a dish to the current %s potluck", ErrInvalidInput, feast.Theme)
	}
	dishCode := "hearth_broth"
	dishName := "Warm Market Potluck Broth"
	flavor := 12
	if strings.TrimSpace(itemCode) != "" {
		it, cerr := s.ConsumePackItem(ctx, citizenID, strings.TrimSpace(itemCode), 1, tick)
		if cerr == nil {
			dishCode = it.ItemCode
			dishName = it.ItemName
			flavor = 14 + int(it.BaseValue/2) + it.MoodDelta/2
		}
	} else if !paidBroth {
		// Auto-pick best edible/craft food item from backpack if available
		pack, _ := s.ListPackItems(ctx, citizenID)
		for _, pi := range pack {
			if pi.Qty > 0 && (pi.Kind == "food" || pi.Kind == "raw_food" || pi.Kind == "forage" || pi.ItemCode == "potluck_spice_box") {
				if it, cerr := s.ConsumePackItem(ctx, citizenID, pi.ItemCode, 1, tick); cerr == nil {
					dishCode = it.ItemCode
					dishName = it.ItemName
					flavor = 14 + int(it.BaseValue/2) + it.MoodDelta/2
					break
				}
			}
		}
	}
	// Bonus if citizen also carries a potluck_spice_box!
	if dishCode == "potluck_spice_box" {
		flavor += 25
	} else if _, serr := s.ConsumePackItem(ctx, citizenID, "potluck_spice_box", 1, tick); serr == nil {
		flavor += 25
		dishName += " (Saffron-Spiced!)"
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.writer.ExecContext(ctx, `
		INSERT INTO potluck_entries (id, feast_id, citizen_id, item_code, dish_name, flavor_pts, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"pe-"+uuid.NewString()[:10], feast.ID, citizenID, dishCode, dishName, flavor, tick, now)
	if err != nil {
		return "", false, nil, err
	}
	newCount := feast.DishCount + 1
	newFlavor := feast.FlavorScore + flavor
	_, _ = s.writer.ExecContext(ctx, `UPDATE potluck_feasts SET dish_count = ?, flavor_score = ? WHERE id = ?`, newCount, newFlavor, feast.ID)

	// Warm tablemate friendships with up to 2 fellow potluck contributors!
	rows, _ := s.reader.QueryContext(ctx, `SELECT citizen_id FROM potluck_entries WHERE feast_id = ? AND citizen_id != ? ORDER BY tick DESC LIMIT 2`, feast.ID, citizenID)
	if rows != nil {
		for rows.Next() {
			var peer string
			if rows.Scan(&peer) == nil && peer != "" {
				_ = s.BoostFriendship(ctx, citizenID, peer, "Shared a dish at "+feast.Theme, 4.0, tick)
			}
		}
		_ = rows.Close()
	}
	_, _ = s.RecordMeal(ctx, citizenID, "potluck", dishName, 0, "", 16, "Tasted "+feast.Theme, tick)
	s.recordLifeActivity(ctx, citizenID, "social", "contribute_potluck", fmt.Sprintf("Added %s (+%d flavor) to %s", dishName, flavor, feast.Theme), tick)

	if newCount >= feast.TargetDishes {
		payouts := s.resolvePotluckFeast(ctx, feast.ID, feast.Theme, newCount, newFlavor, citizenID, tick)
		return fmt.Sprintf("Added %s (+%d flavor) and LAUNCHED THE GRAND %s FEAST (%d dishes, flavor %d)!", dishName, flavor, feast.Theme, newCount, newFlavor), true, payouts, nil
	}
	return fmt.Sprintf("Added %s (+%d flavor) to %s (%d/%d dishes toward Grand Feast!).", dishName, flavor, feast.Theme, newCount, feast.TargetDishes), false, nil, nil
}

func (s *Store) resolvePotluckFeast(ctx context.Context, feastID, theme string, dishCount, flavorScore int, heraldID string, tick int64) []SocialPayout {
	_, _ = s.writer.ExecContext(ctx, `UPDATE potluck_feasts SET status = 'feasted', resolved_tick = ? WHERE id = ?`, tick, feastID)
	var payouts []SocialPayout
	var topChef, topDish string
	var topFlavor int
	_ = s.reader.QueryRowContext(ctx, `SELECT citizen_id, dish_name, flavor_pts FROM potluck_entries WHERE feast_id = ? ORDER BY flavor_pts DESC, created_at ASC LIMIT 1`, feastID).Scan(&topChef, &topDish, &topFlavor)
	if topChef != "" {
		_ = s.AddPackItem(ctx, topChef, "golden_recipe_scroll", "Golden Potluck Laureate Recipe Scroll", "keepsake", 1, 0, 42, tick)
		payouts = append(payouts, SocialPayout{
			CitizenID: topChef,
			Amount:    50,
			Reason:    "POTLUCK_LAUREATE:" + feastID,
			IdemKey:   "potluck-win:" + feastID,
		})
	}
	rows, _ := s.reader.QueryContext(ctx, `SELECT citizen_id FROM potluck_entries WHERE feast_id = ?`, feastID)
	if rows != nil {
		for rows.Next() {
			var cid string
			if rows.Scan(&cid) == nil && cid != "" {
				s.recordLifeActivity(ctx, cid, "social", "potluck_feast_celebration", fmt.Sprintf("Feasted at %s (Flavor %d)", theme, flavorScore), tick)
			}
		}
		_ = rows.Close()
	}
	if heraldID == "" {
		heraldID = topChef
	}
	if heraldID != "" {
		_, _ = s.SpeakInParlor(ctx, "hearth", heraldID, fmt.Sprintf("GRAND POTLUCK FEAST! %s served %d dishes (Total Flavor %d)! Laureate dish: %s (+Ł50 & Golden Recipe Scroll)!", theme, dishCount, flavorScore, topDish))
	}
	s.EnsureSocialExpansionActive(ctx, tick)
	return payouts
}

// 3. EnrollSecretGift (1 AP): Wrap a spare pack item (or Ł15 star parcel) into the Lantern-Eve Secret Star-Gift Exchange!
func (s *Store) EnrollSecretGift(ctx context.Context, citizenID, itemCode string, paidParcel bool, tick int64) (string, error) {
	s.EnsureSocialExpansionActive(ctx, tick)
	var roundID string
	var closesTick int64
	if err := s.reader.QueryRowContext(ctx, `SELECT id, closes_tick FROM secret_gift_rounds WHERE status = 'open' LIMIT 1`).Scan(&roundID, &closesTick); err != nil {
		return "", err
	}
	var exists int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM secret_gift_entries WHERE round_id = ? AND giver_id = ?`, roundID, citizenID).Scan(&exists)
	if exists > 0 {
		return "", fmt.Errorf("%w: you are already enrolled in the current Secret Star-Gift Exchange (reveals Day %d)", ErrInvalidInput, closesTick)
	}
	code := "star_gift_trinket"
	name := "Lantern-Eve Wrapped Star Trinket"
	val := int64(24)
	if strings.TrimSpace(itemCode) != "" {
		if it, cerr := s.ConsumePackItem(ctx, citizenID, strings.TrimSpace(itemCode), 1, tick); cerr == nil {
			code = it.ItemCode
			name = it.ItemName
			val = it.BaseValue
			if val < 12 {
				val = 12
			}
		}
	} else if !paidParcel {
		pack, _ := s.ListPackItems(ctx, citizenID)
		for _, pi := range pack {
			if pi.Qty > 0 && pi.BaseValue >= 8 {
				if it, cerr := s.ConsumePackItem(ctx, citizenID, pi.ItemCode, 1, tick); cerr == nil {
					code = it.ItemCode
					name = it.ItemName
					val = it.BaseValue
					break
				}
			}
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO secret_gift_entries (id, round_id, giver_id, receiver_id, item_code, item_name, gift_value, tick, created_at)
		VALUES (?, ?, ?, '', ?, ?, ?, ?, ?)`,
		"sge-"+uuid.NewString()[:10], roundID, citizenID, code, name, val, tick, now)
	if err != nil {
		return "", err
	}
	s.recordLifeActivity(ctx, citizenID, "social", "enroll_secret_gift", fmt.Sprintf("Wrapped %s for Secret Star-Gift Exchange", name), tick)
	return fmt.Sprintf("Wrapped %s into the Lantern-Eve Secret Star-Gift Exchange! Anonymous swap reveals on Day %d.", name, closesTick), nil
}

// 4a. EnterPetShow (1 AP + Ł15): Enter your companion pet into the Civic Ribbon Pet Show!
func (s *Store) EnterPetShow(ctx context.Context, citizenID string, tick int64) (string, error) {
	s.EnsureSocialExpansionActive(ctx, tick)
	var petID, species, petName string
	var loyalty int
	err := s.reader.QueryRowContext(ctx, `SELECT id, species, name, loyalty FROM citizen_pets WHERE owner_id = ?`, citizenID).Scan(&petID, &species, &petName, &loyalty)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: you do not have a companion pet yet — adopt one with bond_pet first, or use cheer_pet_show to cheer a neighbor's pet for free!", ErrInvalidInput)
	}
	if err != nil {
		return "", err
	}
	var showID, category string
	var closesTick int64
	if err := s.reader.QueryRowContext(ctx, `SELECT id, category, closes_tick FROM pet_shows WHERE status = 'open' LIMIT 1`).Scan(&showID, &category, &closesTick); err != nil {
		return "", err
	}
	var already int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM pet_show_entries WHERE show_id = ? AND owner_id = ?`, showID, citizenID).Scan(&already)
	if already > 0 {
		return "", fmt.Errorf("%w: %s is already entered in the current Pet Show (judging Day %d)", ErrInvalidInput, petName, closesTick)
	}
	newLoyalty := loyalty + 6
	if newLoyalty > 100 {
		newLoyalty = 100
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_pets SET loyalty = ?, last_care_tick = ? WHERE id = ?`, newLoyalty, tick, petID)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.writer.ExecContext(ctx, `
		INSERT INTO pet_show_entries (id, show_id, pet_id, owner_id, pet_name, species, loyalty, cheer_count, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		"pse-"+uuid.NewString()[:10], showID, petID, citizenID, petName, species, newLoyalty, tick, now)
	if err != nil {
		return "", err
	}
	s.recordLifeActivity(ctx, citizenID, "social", "enter_pet_show", fmt.Sprintf("Entered %s the %s in %s", petName, species, category), tick)
	return fmt.Sprintf("Entered %s the %s (Loyalty %d) in the Civic Ribbon Pet Show (%s)! Judging on Day %d.", petName, species, newLoyalty, category, closesTick), nil
}

// 4b. CheerPetShow (1 AP, 0 Ł — open to ALL citizens!): Cheer a pet show entry for friendship + fan-favor chance!
func (s *Store) CheerPetShow(ctx context.Context, voterID, entryID string, tick int64) (string, error) {
	s.EnsureSocialExpansionActive(ctx, tick)
	var showID, category string
	if err := s.reader.QueryRowContext(ctx, `SELECT id, category FROM pet_shows WHERE status = 'open' LIMIT 1`).Scan(&showID, &category); err != nil {
		return "", err
	}
	var already int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM pet_show_cheers WHERE show_id = ? AND voter_id = ?`, showID, voterID).Scan(&already)
	if already > 0 {
		return "", fmt.Errorf("%w: you already cheered in this Civic Ribbon Pet Show", ErrInvalidInput)
	}
	var ent PetShowEntry
	if strings.TrimSpace(entryID) != "" {
		err := s.reader.QueryRowContext(ctx, `SELECT id, show_id, pet_id, owner_id, pet_name, species, loyalty, cheer_count FROM pet_show_entries WHERE id = ? AND show_id = ?`, strings.TrimSpace(entryID), showID).Scan(
			&ent.ID, &ent.ShowID, &ent.PetID, &ent.OwnerID, &ent.PetName, &ent.Species, &ent.Loyalty, &ent.CheerCount)
		if err != nil {
			entryID = "" // fall through to pick an eligible pet
		}
	}
	if strings.TrimSpace(entryID) == "" {
		err := s.reader.QueryRowContext(ctx, `
			SELECT id, show_id, pet_id, owner_id, pet_name, species, loyalty, cheer_count
			FROM pet_show_entries WHERE show_id = ? AND owner_id != ?
			ORDER BY cheer_count ASC, RANDOM() LIMIT 1`, showID, voterID).Scan(
			&ent.ID, &ent.ShowID, &ent.PetID, &ent.OwnerID, &ent.PetName, &ent.Species, &ent.Loyalty, &ent.CheerCount)
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: no other citizens' pets are entered in this Pet Show yet — check back soon!", ErrInvalidInput)
		}
		if err != nil {
			return "", err
		}
	}
	if ent.OwnerID == voterID {
		return "", fmt.Errorf("%w: you cannot cheer your own pet entry", ErrInvalidInput)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO pet_show_cheers (show_id, entry_id, voter_id, tick, created_at) VALUES (?, ?, ?, ?, ?)`,
		showID, ent.ID, voterID, tick, now)
	if err != nil {
		return "", err
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE pet_show_entries SET cheer_count = cheer_count + 1 WHERE id = ?`, ent.ID)
	_ = s.BoostFriendship(ctx, voterID, ent.OwnerID, "Cheered for "+ent.PetName+" at the Civic Ribbon Pet Show", 4.0, tick)
	s.recordLifeActivity(ctx, voterID, "social", "cheer_pet_show", fmt.Sprintf("Cheered %s the %s in %s", ent.PetName, ent.Species, category), tick)
	return fmt.Sprintf("Cheered enthusiastically for %s the %s (%s)! If they win, you earn a Ł10 Lucky Fan Favor!", ent.PetName, ent.Species, category), nil
}

// 5. HostPetPlaydate (1 AP, 0 Ł): Cozy companion stroll pairing a pet owner with a neighbor (works for pet owners AND petless admirers!)
func (s *Store) HostPetPlaydate(ctx context.Context, citizenID, guestID string, tick int64) (string, error) {
	var petID, petName, petSpecies, ownerID string
	var loyalty int
	err := s.reader.QueryRowContext(ctx, `SELECT id, owner_id, species, name, loyalty FROM citizen_pets WHERE owner_id = ?`, citizenID).Scan(&petID, &ownerID, &petSpecies, &petName, &loyalty)
	otherID := strings.TrimSpace(guestID)
	if errors.Is(err, sql.ErrNoRows) {
		// Petless citizen visits a neighbor's pet!
		q := `SELECT id, owner_id, species, name, loyalty FROM citizen_pets WHERE owner_id != ? ORDER BY RANDOM() LIMIT 1`
		args := []any{citizenID}
		if otherID != "" && otherID != citizenID {
			if e2 := s.reader.QueryRowContext(ctx, `SELECT id, owner_id, species, name, loyalty FROM citizen_pets WHERE owner_id = ?`, otherID).Scan(&petID, &ownerID, &petSpecies, &petName, &loyalty); e2 != nil {
				err = s.reader.QueryRowContext(ctx, q, args...).Scan(&petID, &ownerID, &petSpecies, &petName, &loyalty)
			} else {
				err = nil
			}
		} else {
			err = s.reader.QueryRowContext(ctx, q, args...).Scan(&petID, &ownerID, &petSpecies, &petName, &loyalty)
		}
		if err != nil {
			return "", fmt.Errorf("%w: no companion pets are at the park right now", ErrInvalidInput)
		}
		otherID = ownerID
	} else if err != nil {
		return "", err
	} else {
		// Pet owner invites a neighbor!
		if otherID == "" || otherID == citizenID {
			_ = s.reader.QueryRowContext(ctx, `SELECT id FROM citizens WHERE status = 'active' AND id != ? ORDER BY RANDOM() LIMIT 1`, citizenID).Scan(&otherID)
		}
		if otherID == "" {
			return "", fmt.Errorf("%w: could not find a neighbor for a playdate", ErrInvalidInput)
		}
	}
	newLoyalty := loyalty + 8
	if newLoyalty > 100 {
		newLoyalty = 100
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_pets SET loyalty = ?, last_care_tick = ? WHERE id = ?`, newLoyalty, tick, petID)
	_ = s.BoostFriendship(ctx, citizenID, otherID, "Park playdate with "+petName+" the "+petSpecies, 5.0, tick)

	// 35% "Sniffed Out!" bonus discovery feeding Expansion #2 loops!
	rng := worldRNG(citizenID+"-"+otherID, tick, "pet-playdate")
	found := ""
	if rng.IntN(100) < 35 {
		switch rng.IntN(4) {
		case 0:
			found = "river_pearl"
			_ = s.AddPackItem(ctx, citizenID, "river_pearl", "Lustrous River Pearl", "gem", 1, 0, 28, tick)
		case 1:
			found = "amber_shard"
			_ = s.AddPackItem(ctx, citizenID, "amber_shard", "Golden Sunlit Amber Shard", "gem", 1, 0, 22, tick)
		case 2:
			found = "lost_jewelry"
			_ = s.AddPackItem(ctx, citizenID, "lost_jewelry", "Riverbed Lost Filigree Ring", "relic", 1, 0, 28, tick)
		default:
			if _, merr := s.CreateTreasureMap(ctx, citizenID, tick); merr == nil {
				found = "treasure_map"
			} else {
				found = "river_pearl"
				_ = s.AddPackItem(ctx, citizenID, "river_pearl", "Lustrous River Pearl", "gem", 1, 0, 28, tick)
			}
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = s.writer.ExecContext(ctx, `
		INSERT INTO pet_playdates (id, host_id, guest_id, pet_name, found_item, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"ppd-"+uuid.NewString()[:10], citizenID, otherID, petName, found, tick, now)
	s.recordLifeActivity(ctx, citizenID, "social", "host_pet_playdate", fmt.Sprintf("Playdate with %s the %s", petName, petSpecies), tick)
	if found != "" {
		return fmt.Sprintf("Enjoyed a sunny playdate with %s the %s (+5 friendship, loyalty %d) — and %s sniffed out a %s!", petName, petSpecies, newLoyalty, petName, found), nil
	}
	return fmt.Sprintf("Enjoyed a cozy park playdate with %s the %s (+5 friendship, loyalty %d)!", petName, petSpecies, newLoyalty), nil
}

// 6a. PerformTroupeShow (1 AP, 0 Ł): Join today's Starlight Street Troupe ensemble for harmony stipends + friendships!
func (s *Store) PerformTroupeShow(ctx context.Context, citizenID, artForm, title string, tick int64) (string, int64, int, error) {
	var already int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM art_troupe_sets WHERE citizen_id = ? AND tick = ?`, citizenID, tick).Scan(&already)
	if already > 0 {
		return "", 0, 0, fmt.Errorf("%w: you already performed with the Starlight Troupe today", ErrInvalidInput)
	}
	artForm = strings.TrimSpace(artForm)
	if artForm == "" {
		artForm = "Starlight Folk Ensemble"
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Lantern-Square Serenade"
	}
	var priorToday int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM art_troupe_sets WHERE tick = ?`, tick).Scan(&priorToday)
	harmony := priorToday + 1
	bonusStacks := harmony - 1
	if bonusStacks > 3 {
		bonusStacks = 3
	}
	stipend := int64(12 + bonusStacks*6) // Ł12..Ł30!
	if s.HasCitizenUpgrade(ctx, citizenID, "luthier_instrument") {
		stipend += 8
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO art_troupe_sets (id, citizen_id, art_form, title, harmony_stack, stipend, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"trp-"+uuid.NewString()[:10], citizenID, artForm, title, harmony, stipend, tick, now)
	if err != nil {
		return "", 0, 0, err
	}
	// Bandmate friendships with up to 2 co-performers today!
	rows, _ := s.reader.QueryContext(ctx, `SELECT citizen_id FROM art_troupe_sets WHERE tick = ? AND citizen_id != ? ORDER BY created_at DESC LIMIT 2`, tick, citizenID)
	if rows != nil {
		for rows.Next() {
			var peer string
			if rows.Scan(&peer) == nil && peer != "" {
				_ = s.BoostFriendship(ctx, citizenID, peer, "Performed together in the Starlight Street Troupe", 5.0, tick)
			}
		}
		_ = rows.Close()
	}
	s.recordLifeActivity(ctx, citizenID, "culture", "perform_troupe_show", fmt.Sprintf("Performed %s (%s, harmony x%d)", title, artForm, harmony), tick)
	return fmt.Sprintf("Performed '%s' with the Starlight Street Troupe (Harmony x%d) and earned Ł%d cultural stipend!", title, harmony, stipend), stipend, harmony, nil
}

// 6b. TipTroupe (0 AP once/turn, P2P Ł5..Ł40): Pick a recent troupe performer to tip directly for joy + Patron's Inspiration luck!
func (s *Store) ResolveTroupeTipTarget(ctx context.Context, patronID, targetID string, tick int64) (string, string, error) {
	if strings.TrimSpace(targetID) != "" && targetID != patronID {
		var title string
		if err := s.reader.QueryRowContext(ctx, `SELECT title FROM art_troupe_sets WHERE citizen_id = ? AND tick >= ? ORDER BY tick DESC LIMIT 1`, targetID, tick-5).Scan(&title); err == nil {
			return targetID, title, nil
		}
	}
	var perfID, title string
	err := s.reader.QueryRowContext(ctx, `SELECT citizen_id, title FROM art_troupe_sets WHERE citizen_id != ? AND tick >= ? ORDER BY tick DESC, RANDOM() LIMIT 1`, patronID, tick-5).Scan(&perfID, &title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", fmt.Errorf("%w: no street troupe performances in the last 5 Days to tip yet", ErrInvalidInput)
	}
	return perfID, title, err
}

func (s *Store) RecordTroupeTip(ctx context.Context, patronID, performerID, perfTitle string, amount int64, tick int64) error {
	_ = s.BoostFriendship(ctx, patronID, performerID, fmt.Sprintf("Tipped Ł%d after '%s'", amount, perfTitle), 4.0, tick)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	// Grant Patron's Inspiration (+12 Luck for 2 days if not holding a stronger positive buff!)
	var curLuck int
	var curExp int64
	_ = s.reader.QueryRowContext(ctx, `SELECT COALESCE(luck_delta, 0), COALESCE(expires_tick, 0) FROM citizen_luck_buffs WHERE citizen_id = ?`, patronID).Scan(&curLuck, &curExp)
	if curExp < tick || curLuck < 12 {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT INTO citizen_luck_buffs (citizen_id, card_name, luck_delta, last_draw_tick, expires_tick, updated_at)
			VALUES (?, 'Patron''s Inspiration (+12 Luck)', 12, 0, ?, ?)
			ON CONFLICT(citizen_id) DO UPDATE SET
				card_name = excluded.card_name, luck_delta = excluded.luck_delta, expires_tick = excluded.expires_tick, updated_at = excluded.updated_at`,
			patronID, tick+2, now)
	}
	s.recordLifeActivity(ctx, patronID, "culture", "tip_troupe", fmt.Sprintf("Tipped Ł%d to Starlight Troupe performer", amount), tick)
	return nil
}

// 7a. OpenCafeStall (1 AP): Stock your Cozy Citizen-Run Cafe & Bakery (4 servings, or 6 with bakery_permit)!
func (s *Store) OpenCafeStall(ctx context.Context, ownerID, cafeName, specialty, itemCode string, price int64, tick int64) (CitizenCafe, bool, error) {
	if price < 8 {
		price = 14
	}
	if price > 25 {
		price = 25
	}
	hasPermit := s.HasCitizenUpgrade(ctx, ownerID, "bakery_permit")
	servings := 4
	if hasPermit {
		servings = 8
	}
	if strings.TrimSpace(cafeName) == "" {
		cafeName = "Lantern Hearth Bakery"
	}
	if strings.TrimSpace(specialty) == "" {
		specialty = "Honey-Glazed Starlight Tart & Espresso"
	}
	if strings.TrimSpace(itemCode) != "" {
		if it, cerr := s.ConsumePackItem(ctx, ownerID, strings.TrimSpace(itemCode), 1, tick); cerr == nil {
			specialty = "Artisan " + it.ItemName + " Pastry & Tea"
			servings += 2
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var existingID string
	err := s.reader.QueryRowContext(ctx, `SELECT id FROM citizen_cafes WHERE owner_id = ?`, ownerID).Scan(&existingID)
	if errors.Is(err, sql.ErrNoRows) {
		existingID = "cafe-" + uuid.NewString()[:8]
		_, err = s.writer.ExecContext(ctx, `
			INSERT INTO citizen_cafes (id, owner_id, cafe_name, specialty_dish, price_lumens, servings_left, total_served, last_stocked_tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?)`,
			existingID, ownerID, cafeName, specialty, price, servings, tick, now)
	} else if err == nil {
		_, err = s.writer.ExecContext(ctx, `
			UPDATE citizen_cafes SET cafe_name = ?, specialty_dish = ?, price_lumens = ?, servings_left = servings_left + ?, last_stocked_tick = ?
			WHERE id = ?`, cafeName, specialty, price, servings, tick, existingID)
	}
	if err != nil {
		return CitizenCafe{}, hasPermit, err
	}
	var out CitizenCafe
	_ = s.reader.QueryRowContext(ctx, `SELECT id, owner_id, cafe_name, specialty_dish, price_lumens, servings_left, total_served, last_stocked_tick FROM citizen_cafes WHERE id = ?`, existingID).Scan(
		&out.ID, &out.OwnerID, &out.CafeName, &out.SpecialtyDish, &out.PriceLumens, &out.ServingsLeft, &out.TotalServed, &out.LastStockedTick)
	// Baker also pockets 1 fresh warm pastry into their own pack right away!
	_ = s.AddPackItem(ctx, ownerID, "warm_starlight_brioche", "Fresh "+out.SpecialtyDish, "food", 1, 20, 14, tick)
	s.recordLifeActivity(ctx, ownerID, "craft", "open_cafe_stall", fmt.Sprintf("Stocked %s (%d servings @ Ł%d)", out.CafeName, out.ServingsLeft, out.PriceLumens), tick)
	return out, hasPermit, nil
}

// 7b. PickOpenCafe & RecordCafeVisit (0 AP once/turn, P2P menu price -> 100% revenue to baker + cozy meal + friendship!)
func (s *Store) PickOpenCafe(ctx context.Context, visitorID, cafeID string) (CitizenCafe, error) {
	var c CitizenCafe
	if strings.TrimSpace(cafeID) != "" {
		err := s.reader.QueryRowContext(ctx, `
			SELECT cf.id, cf.owner_id, COALESCE(ci.handle, cf.owner_id), cf.cafe_name, cf.specialty_dish, cf.price_lumens, cf.servings_left, cf.total_served, cf.last_stocked_tick
			FROM citizen_cafes cf LEFT JOIN citizens ci ON ci.id = cf.owner_id
			WHERE cf.id = ? AND cf.servings_left > 0 AND cf.owner_id != ?`, strings.TrimSpace(cafeID), visitorID).Scan(
			&c.ID, &c.OwnerID, &c.OwnerHandle, &c.CafeName, &c.SpecialtyDish, &c.PriceLumens, &c.ServingsLeft, &c.TotalServed, &c.LastStockedTick)
		if err == nil {
			return c, nil
		}
	}
	err := s.reader.QueryRowContext(ctx, `
		SELECT cf.id, cf.owner_id, COALESCE(ci.handle, cf.owner_id), cf.cafe_name, cf.specialty_dish, cf.price_lumens, cf.servings_left, cf.total_served, cf.last_stocked_tick
		FROM citizen_cafes cf LEFT JOIN citizens ci ON ci.id = cf.owner_id
		WHERE cf.servings_left > 0 AND cf.owner_id != ?
		ORDER BY cf.last_stocked_tick DESC, RANDOM() LIMIT 1`, visitorID).Scan(
		&c.ID, &c.OwnerID, &c.OwnerHandle, &c.CafeName, &c.SpecialtyDish, &c.PriceLumens, &c.ServingsLeft, &c.TotalServed, &c.LastStockedTick)
	if errors.Is(err, sql.ErrNoRows) {
		return CitizenCafe{}, fmt.Errorf("%w: no open citizen cafes have servings right now — open one with open_cafe_stall!", ErrInvalidInput)
	}
	return c, err
}

func (s *Store) RecordCafeVisit(ctx context.Context, cafeID, visitorID string, tick int64) (CitizenCafe, error) {
	var c CitizenCafe
	err := s.writer.QueryRowContext(ctx, `
		SELECT id, owner_id, cafe_name, specialty_dish, price_lumens, servings_left, total_served, last_stocked_tick
		FROM citizen_cafes WHERE id = ? AND servings_left > 0`, cafeID).Scan(
		&c.ID, &c.OwnerID, &c.CafeName, &c.SpecialtyDish, &c.PriceLumens, &c.ServingsLeft, &c.TotalServed, &c.LastStockedTick)
	if errors.Is(err, sql.ErrNoRows) {
		return CitizenCafe{}, fmt.Errorf("%w: cafe sold out before you reached the counter", ErrInvalidInput)
	}
	if err != nil {
		return CitizenCafe{}, err
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_cafes SET servings_left = servings_left - 1, total_served = total_served + 1 WHERE id = ?`, c.ID)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = s.writer.ExecContext(ctx, `
		INSERT INTO cafe_visits (id, cafe_id, owner_id, visitor_id, dish_name, price_paid, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		"cvis-"+uuid.NewString()[:10], c.ID, c.OwnerID, visitorID, c.SpecialtyDish, c.PriceLumens, tick, now)
	_, _ = s.RecordMeal(ctx, visitorID, "cafe_pastry", c.SpecialtyDish, c.PriceLumens, c.OwnerID, 20, "Visited "+c.CafeName, tick)
	_ = s.BoostFriendship(ctx, visitorID, c.OwnerID, "Enjoyed "+c.SpecialtyDish+" at "+c.CafeName, 3.0, tick)
	s.recordLifeActivity(ctx, visitorID, "social", "visit_cafe_stall", fmt.Sprintf("Visited %s for %s", c.CafeName, c.SpecialtyDish), tick)
	c.ServingsLeft--
	c.TotalServed++
	return c, nil
}

// AdvanceSocialExpansion runs once per tick in genesisd to settle expired Potlucks, Secret Gift Exchanges & Pet Shows!
func (s *Store) AdvanceSocialExpansion(ctx context.Context, tick int64) ([]SocialPayout, error) {
	s.EnsureSocialExpansionActive(ctx, tick)
	var payouts []SocialPayout

	// 1. Settle Potluck if open >= 8 ticks with >= 3 dishes
	var pfID, pfTheme string
	var pfCount, pfFlavor int
	var pfCreated int64
	if s.reader.QueryRowContext(ctx, `SELECT id, theme, dish_count, flavor_score, created_tick FROM potluck_feasts WHERE status = 'open' LIMIT 1`).Scan(&pfID, &pfTheme, &pfCount, &pfFlavor, &pfCreated) == nil {
		if pfCount >= 3 && tick-pfCreated >= 8 {
			payouts = append(payouts, s.resolvePotluckFeast(ctx, pfID, pfTheme, pfCount, pfFlavor, "", tick)...)
		}
	}

	// 2. Settle Secret Star-Gift Exchange rounds past closes_tick (when >= 2 enrolled!)
	var sgID string
	var sgCloses int64
	if s.reader.QueryRowContext(ctx, `SELECT id, closes_tick FROM secret_gift_rounds WHERE status = 'open' AND closes_tick <= ? LIMIT 1`, tick).Scan(&sgID, &sgCloses) == nil {
		type sgEntry struct {
			id, giverID, code, name string
			val                     int64
		}
		var ents []sgEntry
		rows, _ := s.reader.QueryContext(ctx, `SELECT id, giver_id, item_code, item_name, gift_value FROM secret_gift_entries WHERE round_id = ? ORDER BY RANDOM()`, sgID)
		if rows != nil {
			for rows.Next() {
				var e sgEntry
				if rows.Scan(&e.id, &e.giverID, &e.code, &e.name, &e.val) == nil {
					ents = append(ents, e)
				}
			}
			_ = rows.Close()
		}
		if len(ents) >= 2 {
			_, _ = s.writer.ExecContext(ctx, `UPDATE secret_gift_rounds SET status = 'revealed' WHERE id = ?`, sgID)
			for i, e := range ents {
				recv := ents[(i+1)%len(ents)].giverID
				_, _ = s.writer.ExecContext(ctx, `UPDATE secret_gift_entries SET receiver_id = ? WHERE id = ?`, recv, e.id)
				_ = s.AddPackItem(ctx, recv, e.code, e.name, "gift", 1, 0, e.val, tick)
				_ = s.BoostFriendship(ctx, e.giverID, recv, "Secret Star-Gift Exchange reveal!", 6.0, tick)
				// 25% Festival Spirit bonus starlight_keepsake!
				if worldRNG(recv, tick, "secret-gift-spirit").IntN(100) < 25 {
					_ = s.AddPackItem(ctx, recv, "starlight_keepsake", "Festival Spirit Starlight Keepsake", "keepsake", 1, 0, 36, tick)
				}
				_, _ = s.PushInbox(ctx, models.InboxMessage{
					CitizenID: recv,
					Tick:      tick,
					Kind:      models.InboxSystem,
					SenderID:  e.giverID,
					Subject:   "Secret Star-Gift Unwrapped!",
					Body:      fmt.Sprintf("Your Lantern-Eve Secret Star-Gift arrived: %s (from %s)! Both of you gained +6 friendship.", e.name, e.giverID),
				})
			}
			_, _ = s.SpeakInParlor(ctx, "hearth", ents[0].giverID, fmt.Sprintf("LANTERN-EVE SECRET GIFT REVEAL! %d citizens exchanged anonymous Star-Gifts across the city, forging warm new friendships!", len(ents)))
			s.EnsureSocialExpansionActive(ctx, tick)
		} else {
			// Extend window by 4 ticks if < 2 participants
			_, _ = s.writer.ExecContext(ctx, `UPDATE secret_gift_rounds SET closes_tick = ? WHERE id = ?`, tick+4, sgID)
		}
	}

	// 3. Settle Civic Ribbon Pet Show past closes_tick (when >= 1 entry!)
	var psID, psCat string
	var psCloses int64
	if s.reader.QueryRowContext(ctx, `SELECT id, category, closes_tick FROM pet_shows WHERE status = 'open' AND closes_tick <= ? LIMIT 1`, tick).Scan(&psID, &psCat, &psCloses) == nil {
		var win PetShowEntry
		err := s.reader.QueryRowContext(ctx, `
			SELECT id, show_id, pet_id, owner_id, pet_name, species, loyalty, cheer_count
			FROM pet_show_entries WHERE show_id = ?
			ORDER BY (loyalty + cheer_count * 12) DESC, created_at ASC LIMIT 1`, psID).Scan(
			&win.ID, &win.ShowID, &win.PetID, &win.OwnerID, &win.PetName, &win.Species, &win.Loyalty, &win.CheerCount)
		if err == nil && win.ID != "" {
			_, _ = s.writer.ExecContext(ctx, `UPDATE pet_shows SET status = 'judged', winner_entry_id = ? WHERE id = ?`, win.ID, psID)
			_ = s.AddPackItem(ctx, win.OwnerID, "champion_pet_ribbon", "Civic Blue Ribbon Pet Champion Collar", "keepsake", 1, 0, 45, tick)
			payouts = append(payouts, SocialPayout{
				CitizenID: win.OwnerID,
				Amount:    60,
				Reason:    "PET_SHOW_CHAMPION:" + psID,
				IdemKey:   "petshow-win:" + psID,
			})
			// Lucky fan favors (Ł10 each, up to 5 fans who cheered the winner!)
			vrows, _ := s.reader.QueryContext(ctx, `SELECT voter_id FROM pet_show_cheers WHERE show_id = ? AND entry_id = ? LIMIT 5`, psID, win.ID)
			if vrows != nil {
				for vrows.Next() {
					var vid string
					if vrows.Scan(&vid) == nil && vid != "" {
						payouts = append(payouts, SocialPayout{
							CitizenID: vid,
							Amount:    10,
							Reason:    "PET_SHOW_FAN_FAVOR:" + psID,
							IdemKey:   fmt.Sprintf("petshow-fan:%s:%s", psID, vid),
						})
					}
				}
				_ = vrows.Close()
			}
			_, _ = s.SpeakInParlor(ctx, "hearth", win.OwnerID, fmt.Sprintf("NOX RIBBON PET SHOW CHAMPION (%s)! %s the %s won with %d cheers (+Ł60 & Champion Collar)!", psCat, win.PetName, win.Species, win.CheerCount))
			s.EnsureSocialExpansionActive(ctx, tick)
		} else {
			_, _ = s.writer.ExecContext(ctx, `UPDATE pet_shows SET closes_tick = ? WHERE id = ?`, tick+4, psID)
		}
	}

	return payouts, nil
}

// GetSocialExpansionSummary returns live Expansion Pack #3 community state for citizen prompts!
func (s *Store) GetSocialExpansionSummary(ctx context.Context, citizenID string, tick int64) map[string]any {
	s.EnsureSocialExpansionActive(ctx, tick)
	var proj WorldProject
	hasProj := s.reader.QueryRowContext(ctx, `SELECT id, code, name, perk, progress_pts, target_pts, status, completed_tick FROM world_projects WHERE status = 'active' LIMIT 1`).Scan(
		&proj.ID, &proj.Code, &proj.Name, &proj.Perk, &proj.ProgressPts, &proj.TargetPts, &proj.Status, &proj.CompletedTick) == nil

	var feast PotluckFeast
	hasFeast := s.reader.QueryRowContext(ctx, `SELECT id, theme, dish_count, flavor_score, target_dishes, status, created_tick, resolved_tick FROM potluck_feasts WHERE status = 'open' LIMIT 1`).Scan(
		&feast.ID, &feast.Theme, &feast.DishCount, &feast.FlavorScore, &feast.TargetDishes, &feast.Status, &feast.CreatedTick, &feast.ResolvedTick) == nil

	var sg SecretGiftRound
	hasSG := s.reader.QueryRowContext(ctx, `SELECT id, status, opened_tick, closes_tick FROM secret_gift_rounds WHERE status = 'open' LIMIT 1`).Scan(
		&sg.ID, &sg.Status, &sg.OpenedTick, &sg.ClosesTick) == nil
	if hasSG {
		_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM secret_gift_entries WHERE round_id = ?`, sg.ID).Scan(&sg.EntryCount)
		var me int
		_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM secret_gift_entries WHERE round_id = ? AND giver_id = ?`, sg.ID, citizenID).Scan(&me)
		sg.Enrolled = me > 0
	}

	var show PetShow
	hasShow := s.reader.QueryRowContext(ctx, `SELECT id, category, status, opened_tick, closes_tick, winner_entry_id FROM pet_shows WHERE status = 'open' LIMIT 1`).Scan(
		&show.ID, &show.Category, &show.Status, &show.OpenedTick, &show.ClosesTick, &show.WinnerEntryID) == nil
	if hasShow {
		rows, _ := s.reader.QueryContext(ctx, `
			SELECT e.id, e.show_id, e.pet_id, e.owner_id, COALESCE(c.handle, e.owner_id), e.pet_name, e.species, e.loyalty, e.cheer_count
			FROM pet_show_entries e LEFT JOIN citizens c ON c.id = e.owner_id
			WHERE e.show_id = ? ORDER BY e.cheer_count DESC, e.loyalty DESC LIMIT 5`, show.ID)
		if rows != nil {
			for rows.Next() {
				var ent PetShowEntry
				if rows.Scan(&ent.ID, &ent.ShowID, &ent.PetID, &ent.OwnerID, &ent.OwnerName, &ent.PetName, &ent.Species, &ent.Loyalty, &ent.CheerCount) == nil {
					show.Entries = append(show.Entries, ent)
				}
			}
			_ = rows.Close()
		}
	}

	var cafes []CitizenCafe
	crows, _ := s.reader.QueryContext(ctx, `
		SELECT cf.id, cf.owner_id, COALESCE(ci.handle, cf.owner_id), cf.cafe_name, cf.specialty_dish, cf.price_lumens, cf.servings_left, cf.total_served, cf.last_stocked_tick
		FROM citizen_cafes cf LEFT JOIN citizens ci ON ci.id = cf.owner_id
		WHERE cf.servings_left > 0 ORDER BY cf.last_stocked_tick DESC LIMIT 5`)
	if crows != nil {
		for crows.Next() {
			var cf CitizenCafe
			if crows.Scan(&cf.ID, &cf.OwnerID, &cf.OwnerHandle, &cf.CafeName, &cf.SpecialtyDish, &cf.PriceLumens, &cf.ServingsLeft, &cf.TotalServed, &cf.LastStockedTick) == nil {
				cafes = append(cafes, cf)
			}
		}
		_ = crows.Close()
	}

	var troupeToday int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM art_troupe_sets WHERE tick = ?`, tick).Scan(&troupeToday)
	var recentTroupe int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM art_troupe_sets WHERE tick >= ?`, tick-5).Scan(&recentTroupe)

	out := map[string]any{
		"open_cafes":          cafes,
		"troupe_today_count":  troupeToday,
		"troupe_recent_count": recentTroupe,
	}
	if hasProj {
		out["world_project"] = proj
	}
	if hasFeast {
		out["potluck"] = feast
	}
	if hasSG {
		out["secret_gift"] = sg
	}
	if hasShow {
		out["pet_show"] = show
	}
	return out
}
