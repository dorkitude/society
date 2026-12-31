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

// --- Expansion Pack #5: Gen-2 Coming-of-Age Rites, Elder Memoirs, Naturalist Field-Guide Compendiums,
// Weather/Solstice Rituals, Neighborhood Block Parties & Grand Guild Masterwork Tournaments ---

type ElderMemoir struct {
	ID           string `json:"id"`
	AuthorID     string `json:"author_id"`
	AuthorHandle string `json:"author_handle,omitempty"`
	Title        string `json:"title"`
	Excerpt      string `json:"excerpt"`
	Listeners    int    `json:"listeners"`
	Tick         int64  `json:"tick"`
}

type GuildTournamentEntry struct {
	ID           string `json:"id"`
	TourneyID    string `json:"tourney_id"`
	CitizenID    string `json:"citizen_id"`
	Handle       string `json:"handle,omitempty"`
	Profession   string `json:"profession"`
	WorkTitle    string `json:"work_title"`
	CraftScore   int    `json:"craft_score"`
	Votes        int    `json:"votes"`
}

type GuildTournament struct {
	ID            string                 `json:"id"`
	Theme         string                 `json:"theme"`
	Status        string                 `json:"status"` // open | judged
	OpenedTick    int64                  `json:"opened_tick"`
	ClosesTick    int64                  `json:"closes_tick"`
	WinnerEntryID string                 `json:"winner_entry_id"`
	Entries       []GuildTournamentEntry `json:"entries,omitempty"`
}

type FestivalPayout struct {
	CitizenID string `json:"citizen_id"`
	Amount    int64  `json:"amount"`
	Reason    string `json:"reason"`
	IdemKey   string `json:"idem_key"`
}

type fieldSpecimenSpec struct {
	Book   string
	Code   string
	Name   string
	Rarity string
	Grant  int64
}

var fieldGuideCatalog = []fieldSpecimenSpec{
	// Butterflies (6)
	{"butterfly", "bf_solis_swallowtail", "Solis Gold-Edge Swallowtail", "common", 12},
	{"butterfly", "bf_river_azure", "Riverbank Azure Blue", "common", 12},
	{"butterfly", "bf_clover_copper", "Sunlit Clover Copper", "uncommon", 18},
	{"butterfly", "bf_velvet_monarch", "Velvet Monarch", "uncommon", 20},
	{"butterfly", "bf_glasswing_moth", "Moonlight Glasswing Moth", "rare", 30},
	{"butterfly", "bf_starlight_emperor", "Iridescent Starlight Emperor", "mythic", 45},
	// Songbirds (6)
	{"bird", "bd_hearth_robin", "Hearth-Eave Copper Robin", "common", 12},
	{"bird", "bd_willow_wren", "Willow-Bend Silver Wren", "common", 12},
	{"bird", "bd_cedar_waxwing", "Cedar-Ridge Crowned Waxwing", "uncommon", 18},
	{"bird", "bd_indigo_kingfisher", "Solis Indigo Kingfisher", "uncommon", 22},
	{"bird", "bd_lantern_nightingale", "Lantern-Square Nightingale", "rare", 32},
	{"bird", "bd_astral_owl", "Snowy Astral Barn-Owl", "mythic", 45},
	// Minerals (6)
	{"mineral", "mn_river_agate", "Banded River Agate", "common", 12},
	{"mineral", "mn_honey_calcite", "Honeycomb Golden Calcite", "common", 14},
	{"mineral", "mn_rain_amethyst", "Rain-Washed Amethyst Point", "uncommon", 20},
	{"mineral", "mn_peacock_pyrite", "Peacock Iridescent Pyrite", "uncommon", 22},
	{"mineral", "mn_star_opal", "Star-Fire Opal", "rare", 34},
	{"mineral", "mn_celestial_tourmaline", "Celestial Watermelon Tourmaline", "mythic", 48},
	// Regional Recipes (6)
	{"recipe", "rc_hearth_sourdough", "Grandmother's Hearth Sourdough", "common", 12},
	{"recipe", "rc_honey_ginger_cake", "Apiary Honey-Ginger Cake", "common", 14},
	{"recipe", "rc_trout_herb_pie", "River-Trout & Thyme Galette", "uncommon", 18},
	{"recipe", "rc_truffle_brioche", "Autumn Black-Truffle Brioche", "uncommon", 22},
	{"recipe", "rc_moon_tulip_sorbet", "Luminous Moon-Tulip Sorbet", "rare", 32},
	{"recipe", "rc_starlight_banquet_tart", "Sovereign Starlight Banquet Tart", "mythic", 45},
}

func (s *Store) initFestivalExpansionSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS coming_of_age_rites (
	youth_id    TEXT PRIMARY KEY REFERENCES citizens(id) ON DELETE RESTRICT,
	sponsor_id  TEXT NOT NULL DEFAULT '',
	oath_trait  TEXT NOT NULL,
	tick        INTEGER NOT NULL,
	created_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS elder_memoirs (
	id         TEXT PRIMARY KEY,
	author_id  TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	title      TEXT NOT NULL,
	excerpt    TEXT NOT NULL,
	listeners  INTEGER NOT NULL DEFAULT 0,
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_memoirs_tick ON elder_memoirs(tick DESC);

CREATE TABLE IF NOT EXISTS citizen_compendiums (
	citizen_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	book            TEXT NOT NULL,
	specimen_code   TEXT NOT NULL,
	specimen_name   TEXT NOT NULL,
	rarity          TEXT NOT NULL,
	first_discovery INTEGER NOT NULL DEFAULT 0,
	tick            INTEGER NOT NULL,
	created_at      TEXT NOT NULL,
	PRIMARY KEY (citizen_id, specimen_code)
);
CREATE INDEX IF NOT EXISTS idx_compendium_spec ON citizen_compendiums(specimen_code);

CREATE TABLE IF NOT EXISTS weather_ritual_logs (
	id         TEXT PRIMARY KEY,
	citizen_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	ritual     TEXT NOT NULL,
	is_gilded  INTEGER NOT NULL DEFAULT 0,
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ritual_tick ON weather_ritual_logs(tick DESC);

CREATE TABLE IF NOT EXISTS community_garden_state (
	id              INTEGER PRIMARY KEY CHECK (id = 1),
	growth_pts      INTEGER NOT NULL DEFAULT 0,
	party_until     INTEGER NOT NULL DEFAULT 0,
	party_host_id   TEXT NOT NULL DEFAULT '',
	total_parties   INTEGER NOT NULL DEFAULT 0
);
INSERT OR IGNORE INTO community_garden_state (id, growth_pts, party_until, party_host_id, total_parties) VALUES (1, 0, 0, '', 0);

CREATE TABLE IF NOT EXISTS community_garden_logs (
	id         TEXT PRIMARY KEY,
	citizen_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS guild_tournaments (
	id              TEXT PRIMARY KEY,
	theme           TEXT NOT NULL,
	status          TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'judged')),
	opened_tick     INTEGER NOT NULL,
	closes_tick     INTEGER NOT NULL,
	winner_entry_id TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS guild_tournament_entries (
	id          TEXT PRIMARY KEY,
	tourney_id  TEXT NOT NULL REFERENCES guild_tournaments(id) ON DELETE CASCADE,
	citizen_id  TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	profession  TEXT NOT NULL,
	work_title  TEXT NOT NULL,
	craft_score INTEGER NOT NULL DEFAULT 50,
	votes       INTEGER NOT NULL DEFAULT 0,
	tick        INTEGER NOT NULL,
	created_at  TEXT NOT NULL,
	UNIQUE(tourney_id, citizen_id)
);

CREATE TABLE IF NOT EXISTS guild_tournament_votes (
	tourney_id TEXT NOT NULL REFERENCES guild_tournaments(id) ON DELETE CASCADE,
	entry_id   TEXT NOT NULL REFERENCES guild_tournament_entries(id) ON DELETE CASCADE,
	voter_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick       INTEGER NOT NULL,
	PRIMARY KEY (tourney_id, voter_id)
);
`
	if _, err := s.writer.ExecContext(ctx, ddl); err != nil {
		return err
	}

	PermanentUpgradeCatalog["field_codex_kit"] = struct {
		Name   string
		Price  int64
		Effect string
	}{Name: "Naturalist's Brass Field Codex", Price: 45, Effect: "+25 rare Butterfly/Bird/Mineral/Recipe sighting luck in log_field_specimen!"}
	PermanentUpgradeCatalog["vintage_cider_cask"] = struct {
		Name   string
		Price  int64
		Effect string
	}{Name: "Oak Vintage Cider & Harvest Cask", Price: 95, Effect: "+Ł10 bonus craft value & cider bounty in tend_community_garden & contribute_potluck!"}

	extraThrift := map[string]struct {
		Name  string
		Price int64
	}{
		"coming_of_age_charm":  {Name: "Starlight Coming-of-Age Lantern Charm", Price: 35},
		"memoir_folio":         {Name: "Leatherbound Elder Memoir Folio", Price: 40},
		"gilded_sky_lantern":   {Name: "Gilded Solstice Sky Lantern", Price: 38},
		"guild_laureate_crown": {Name: "Grand Guild Masterwork Laureate Crown", Price: 65},
		"commons_herb_bundle":  {Name: "Civic Commons Fresh Herb & Flower Bundle", Price: 14},
	}
	for k, v := range extraThrift {
		ThriftStoreExtraPrices[k] = v
	}

	shopAdditions := []NPCShopItem{
		{Code: "field_codex_kit", ShopName: "Loom & Brass Boutique", Name: "Naturalist's Brass Field Codex (Permanent +25 Field-Guide Rarity Luck!)", Category: "upgrade", BasePrice: 45, CurrentPrice: 45, DailyRestock: 3, StockRemaining: 3},
		{Code: "gilded_sky_lantern", ShopName: "Loom & Brass Boutique", Name: "Gilded Solstice Sky Lantern (Guaranteed Starlight Keepsake on Ritual!)", Category: "supply", BasePrice: 65, CurrentPrice: 65, DailyRestock: 3, StockRemaining: 3},
		{Code: "vintage_cider_cask", ShopName: "Grand Hearth Provisions", Name: "Oak Vintage Cider & Harvest Cask (Permanent +Ł10 Commons & Potluck Bonus!)", Category: "upgrade", BasePrice: 95, CurrentPrice: 95, DailyRestock: 2, StockRemaining: 2},
	}
	for _, it := range shopAdditions {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO npc_shop_items (code, shop_name, name, category, base_price, current_price, daily_restock, stock_remaining, demand_this_tick, total_sold, mood_delta, updated_tick)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, 0, 0)`,
			it.Code, it.ShopName, it.Name, it.Category, it.BasePrice, it.CurrentPrice, it.DailyRestock, it.StockRemaining)
	}
	return nil
}

func (s *Store) EnsureFestivalExpansionActive(ctx context.Context, tick int64) {
	var openT int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM guild_tournaments WHERE status = 'open'`).Scan(&openT)
	if openT == 0 {
		themes := []string{"Artisan & Culinary Masterworks", "Botanical & Naturalist Showcase", "Chronicle, Law & Invention Exhibition", "Lantern-Craft & Starlight Guild Cup"}
		theme := themes[int(tick/5)%len(themes)]
		_, _ = s.writer.ExecContext(ctx, `
			INSERT INTO guild_tournaments (id, theme, status, opened_tick, closes_tick, winner_entry_id)
			VALUES (?, ?, 'open', ?, ?, '')`,
			"gtour-"+uuid.NewString()[:8], theme, tick, tick+5)
	}
	// Seed 1 Founding Elder Memoir if 0 exist so 0-AP attend_memoir_reading is immediately alive on Day 1!
	var memCnt int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM elder_memoirs`).Scan(&memCnt)
	if memCnt == 0 {
		var elderID, handle string
		if s.reader.QueryRowContext(ctx, `SELECT id, handle FROM citizens WHERE status = 'active' ORDER BY age_years DESC LIMIT 1`).Scan(&elderID, &handle) == nil && elderID != "" {
			now := time.Now().UTC().Format(time.RFC3339Nano)
			_, _ = s.writer.ExecContext(ctx, `
				INSERT INTO elder_memoirs (id, author_id, title, excerpt, listeners, tick, created_at)
				VALUES (?, ?, ?, ?, 0, ?, ?)`,
				"mem-founder-01", elderID, "Chronicles of the First Lanterns of the City", "Memories of the city's founding days, craft guilds, and the first blossoms along the Solis.", tick, now)
		}
	}
}

// 1. CelebrateComingOfAge (1 AP, 0 Ł for Gen-2 youth; or Ł20 sponsor blessing from an adult/elder to a Gen-2 youth!)
func (s *Store) CelebrateComingOfAge(ctx context.Context, actorID, oathTrait string, tick int64) (msg string, youthRecipient string, grantFromTreasury int64, sponsorGift int64, err error) {
	var gen int
	var parentA, parentB, handle string
	if err := s.reader.QueryRowContext(ctx, `SELECT COALESCE(generation, 1), COALESCE(parent_a_id, ''), COALESCE(parent_b_id, ''), handle FROM citizens WHERE id = ?`, actorID).Scan(&gen, &parentA, &parentB, &handle); err != nil {
		return "", "", 0, 0, err
	}
	oath := strings.TrimSpace(oathTrait)
	if oath == "" {
		oath = "Lantern of Craft & Kindness"
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if gen > 1 {
		var already int
		_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM coming_of_age_rites WHERE youth_id = ?`, actorID).Scan(&already)
		if already == 0 {
			_, err = s.writer.ExecContext(ctx, `INSERT INTO coming_of_age_rites (youth_id, sponsor_id, oath_trait, tick, created_at) VALUES (?, '', ?, ?, ?)`, actorID, oath, tick, now)
			if err != nil {
				return "", "", 0, 0, err
			}
			_ = s.AddPackItem(ctx, actorID, "coming_of_age_charm", "Starlight Coming-of-Age Lantern Charm", "keepsake", 1, 0, 35, tick)
			if parentA != "" {
				_ = s.BoostFriendship(ctx, actorID, parentA, "Celebrated Starlight Coming-of-Age Rite!", 12.0, tick)
			}
			if parentB != "" {
				_ = s.BoostFriendship(ctx, actorID, parentB, "Celebrated Starlight Coming-of-Age Rite!", 12.0, tick)
			}
			s.recordLifeActivity(ctx, actorID, "family", "celebrate_coming_of_age", "Graduated Rite of Lanterns: "+oath, tick)
			_, _ = s.SpeakInParlor(ctx, "hearth", actorID, fmt.Sprintf("STARLIGHT COMING-OF-AGE RITE! Gen-%d youth @%s took the oath '%s' and received the Ł50 Civic Launch Grant & Lantern Charm!", gen, handle, oath))
			return fmt.Sprintf("Celebrated your Gen-%d Coming-of-Age Rite ('%s')! Received Ł50 Civic Launch Grant & Lantern Charm!", gen, oath), actorID, 50, 0, nil
		}
	}
	// Adult/Elder (or already-graduated youth) sponsors a Gen-2 youth with a Ł20 blessing!
	var yID, yHandle string
	qerr := s.reader.QueryRowContext(ctx, `
		SELECT id, handle FROM citizens WHERE status = 'active' AND generation > 1 AND id != ?
		ORDER BY RANDOM() LIMIT 1`, actorID).Scan(&yID, &yHandle)
	if errors.Is(qerr, sql.ErrNoRows) {
		return "", "", 0, 0, fmt.Errorf("%w: no Gen-2 youths available to sponsor right now", ErrInvalidInput)
	}
	if qerr != nil {
		return "", "", 0, 0, qerr
	}
	_ = s.BoostFriendship(ctx, actorID, yID, "Sponsored Starlight Coming-of-Age Blessing", 10.0, tick)
	s.recordLifeActivity(ctx, actorID, "family", "celebrate_coming_of_age", "Sponsored Gen-2 youth @"+yHandle, tick)
	_, _ = s.PushInbox(ctx, models.InboxMessage{
		CitizenID: yID,
		Tick:      tick,
		Kind:      models.InboxSystem,
		SenderID:  actorID,
		Subject:   "Starlight Coming-of-Age Blessing!",
		Body:      fmt.Sprintf("@%s blessed your Coming-of-Age journey with a Ł20 gift and mentorship (+10 friendship)!", handle),
	})
	return fmt.Sprintf("Sponsored Gen-2 youth @%s with a Ł20 Starlight Coming-of-Age Blessing (+10 friendship)!", yHandle), yID, 0, 20, nil
}

// 2a. PenElderMemoir (1 AP, 0 Ł): Record a permanent Fireside Memoir in the city's living oral history!
func (s *Store) PenElderMemoir(ctx context.Context, authorID, title, excerpt string, tick int64) (ElderMemoir, error) {
	var recent int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM elder_memoirs WHERE author_id = ? AND tick >= ?`, authorID, tick-12).Scan(&recent)
	if recent > 0 {
		return ElderMemoir{}, fmt.Errorf("%w: you recently published a Memoir — enjoy listening to peers' stories with attend_memoir_reading!", ErrInvalidInput)
	}
	if strings.TrimSpace(title) == "" {
		title = "Lanterns Along the Solis: A Citizen's Memoir"
	}
	if strings.TrimSpace(excerpt) == "" {
		excerpt = "Reflections on craft, friendships, and the seasons of the City."
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	m := ElderMemoir{
		ID:       "mem-" + uuid.NewString()[:8],
		AuthorID: authorID,
		Title:    strings.TrimSpace(title),
		Excerpt:  strings.TrimSpace(excerpt),
		Tick:     tick,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO elder_memoirs (id, author_id, title, excerpt, listeners, tick, created_at)
		VALUES (?, ?, ?, ?, 0, ?, ?)`, m.ID, m.AuthorID, m.Title, m.Excerpt, m.Tick, now)
	if err != nil {
		return m, err
	}
	_ = s.AddPackItem(ctx, authorID, "memoir_folio", "Memoir Folio: "+m.Title, "keepsake", 1, 0, 40, tick)
	s.recordLifeActivity(ctx, authorID, "culture", "pen_elder_memoir", "Published memoir: "+m.Title, tick)
	return m, nil
}

// 2b. AttendMemoirReading (0 AP once/Day, 0 Ł!): Listen to a fireside memoir -> +6 friendship & Ł4 royalty to author!
func (s *Store) AttendMemoirReading(ctx context.Context, listenerID string, tick int64) (ElderMemoir, error) {
	var m ElderMemoir
	err := s.reader.QueryRowContext(ctx, `
		SELECT e.id, e.author_id, COALESCE(c.handle, e.author_id), e.title, e.excerpt, e.listeners, e.tick
		FROM elder_memoirs e LEFT JOIN citizens c ON c.id = e.author_id
		WHERE e.author_id != ? ORDER BY RANDOM() LIMIT 1`, listenerID).Scan(
		&m.ID, &m.AuthorID, &m.AuthorHandle, &m.Title, &m.Excerpt, &m.Listeners, &m.Tick)
	if errors.Is(err, sql.ErrNoRows) {
		return m, fmt.Errorf("%w: no citizen memoirs have been penned yet — publish the first via pen_elder_memoir!", ErrInvalidInput)
	}
	if err != nil {
		return m, err
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE elder_memoirs SET listeners = listeners + 1 WHERE id = ?`, m.ID)
	_ = s.BoostFriendship(ctx, listenerID, m.AuthorID, "Attended fireside reading of '"+m.Title+"'", 6.0, tick)
	s.recordLifeActivity(ctx, listenerID, "culture", "attend_memoir_reading", "Listened to '"+m.Title+"' by @"+m.AuthorHandle, tick)
	m.Listeners++
	return m, nil
}

// 3. LogFieldSpecimen (1 AP, 0 Ł): Naturalist Field-Guide Compendium (24 Butterflies/Birds/Minerals/Recipes!)
func (s *Store) LogFieldSpecimen(ctx context.Context, citizenID, preferredBook string, isRainy bool, tick int64) (msg string, grant int64, totalUnique int, err error) {
	luck, _ := s.CitizenLuckBonus(ctx, citizenID, tick)
	if s.HasCitizenUpgrade(ctx, citizenID, "field_codex_kit") {
		luck += 25
	}
	// Filter pool by optional book preference
	pb := strings.ToLower(strings.TrimSpace(preferredBook))
	var pool []fieldSpecimenSpec
	for _, sp := range fieldGuideCatalog {
		if pb == "" || sp.Book == pb {
			pool = append(pool, sp)
		}
	}
	if len(pool) == 0 {
		pool = fieldGuideCatalog
	}
	// Prioritize undiscovered specimens for this citizen!
	owned := map[string]bool{}
	rows, _ := s.reader.QueryContext(ctx, `SELECT specimen_code FROM citizen_compendiums WHERE citizen_id = ?`, citizenID)
	if rows != nil {
		for rows.Next() {
			var sc string
			if rows.Scan(&sc) == nil {
				owned[sc] = true
			}
		}
		_ = rows.Close()
	}
	rng := worldRNG(citizenID, tick, fmt.Sprintf("field-guide-%d", len(owned)))
	roll := rng.IntN(100) + luck
	if isRainy {
		roll += 8
	}
	wantRarity := "common"
	switch {
	case roll >= 96:
		wantRarity = "mythic"
	case roll >= 78:
		wantRarity = "rare"
	case roll >= 45:
		wantRarity = "uncommon"
	}
	var cands []fieldSpecimenSpec
	for _, sp := range pool {
		if !owned[sp.Code] && sp.Rarity == wantRarity {
			cands = append(cands, sp)
		}
	}
	if len(cands) == 0 {
		for _, sp := range pool {
			if !owned[sp.Code] {
				cands = append(cands, sp)
			}
		}
	}
	if len(cands) == 0 {
		// Already completed entire catalog!
		s.recordLifeActivity(ctx, citizenID, "culture", "log_field_specimen", "Completed Master Naturalist observation", tick)
		return "Your Naturalist Field-Guide is already 24/24 COMPLETE! Earned Ł12 Master Naturalist observation grant.", 12, len(owned), nil
	}
	pick := cands[rng.IntN(len(cands))]
	var townPrev int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizen_compendiums WHERE specimen_code = ?`, pick.Code).Scan(&townPrev)
	firstDisc := 0
	grant = pick.Grant
	if townPrev == 0 {
		firstDisc = 1
		grant += 25
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.writer.ExecContext(ctx, `
		INSERT OR IGNORE INTO citizen_compendiums (citizen_id, book, specimen_code, specimen_name, rarity, first_discovery, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		citizenID, pick.Book, pick.Code, pick.Name, pick.Rarity, firstDisc, tick, now)
	if err != nil {
		return "", 0, len(owned), err
	}
	totalUnique = len(owned) + 1
	milestoneMsg := ""
	switch totalUnique {
	case 5:
		grant += 40
		milestoneMsg = " + 5-ENTRY COMPENDIUM MILESTONE (+Ł40)!"
	case 10:
		grant += 100
		milestoneMsg = " + 10-ENTRY NATURALIST MILESTONE (+Ł100)!"
	case 20:
		grant += 200
		milestoneMsg = " + 20-ENTRY GRAND CURATOR MILESTONE (+Ł200)!"
	}
	s.recordLifeActivity(ctx, citizenID, "culture", "log_field_specimen", fmt.Sprintf("Logged %s (%s, %d/24)", pick.Name, pick.Rarity, totalUnique), tick)
	if firstDisc == 1 {
		return fmt.Sprintf("TOWN-FIRST SIGHTING! Logged %s [%s/%s] (%d/24) -> +Ł%d Museum Grant%s", pick.Name, pick.Book, pick.Rarity, totalUnique, grant, milestoneMsg), grant, totalUnique, nil
	}
	return fmt.Sprintf("Logged %s [%s/%s] (%d/24) -> +Ł%d Museum Grant%s", pick.Name, pick.Book, pick.Rarity, totalUnique, grant, milestoneMsg), grant, totalUnique, nil
}

// 4. SeasonalWeatherRitual (0 AP once/Day, Ł10): Rainy-Day Tea-House Salon OR Clear Solstice Wish Lantern Float!
func (s *Store) SeasonalWeatherRitual(ctx context.Context, citizenID string, isRainy bool, tick int64) (string, error) {
	isGilded := 0
	if _, err := s.ConsumePackItem(ctx, citizenID, "gilded_sky_lantern", 1, tick); err == nil {
		isGilded = 1
		_ = s.AddPackItem(ctx, citizenID, "starlight_keepsake", "Festival Spirit Starlight Keepsake", "keepsake", 1, 0, 36, tick)
	}
	ritual := "solstice_wish_lantern"
	label := "Solstice Wish Lantern Float"
	if isRainy {
		ritual = "rainy_teahouse_salon"
		label = "Rainy-Day Cozy Tea-House Salon"
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO weather_ritual_logs (id, citizen_id, ritual, is_gilded, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		"rit-"+uuid.NewString()[:10], citizenID, ritual, isGilded, tick, now)
	if err != nil {
		return "", err
	}
	// Pair with a recent ritual neighbor for warm +5 friendship!
	var peer string
	_ = s.reader.QueryRowContext(ctx, `SELECT citizen_id FROM weather_ritual_logs WHERE citizen_id != ? ORDER BY tick DESC, RANDOM() LIMIT 1`, citizenID).Scan(&peer)
	if peer != "" {
		_ = s.BoostFriendship(ctx, citizenID, peer, "Shared "+label, 5.0, tick)
	}
	if isRainy {
		_, _ = s.RecordMeal(ctx, citizenID, "monsoon_tea", "Spiced Rainy-Day Tea & Scone", 10, peer, 18, "Cozy indoor tea-house salon", tick)
		// Clear negative Tower luck!
		_, _ = s.writer.ExecContext(ctx, `DELETE FROM citizen_luck_buffs WHERE citizen_id = ? AND luck_delta < 0`, citizenID)
	} else {
		// Grant +10 Wish Tide Luck for 2 days if not holding stronger luck
		var curLuck int
		var curExp int64
		_ = s.reader.QueryRowContext(ctx, `SELECT COALESCE(luck_delta, 0), COALESCE(expires_tick, 0) FROM citizen_luck_buffs WHERE citizen_id = ?`, citizenID).Scan(&curLuck, &curExp)
		if curExp < tick || curLuck < 10 {
			_, _ = s.writer.ExecContext(ctx, `
				INSERT INTO citizen_luck_buffs (citizen_id, card_name, luck_delta, last_draw_tick, expires_tick, updated_at)
				VALUES (?, 'Solstice Wish Tide (+10 Luck)', 10, 0, ?, ?)
				ON CONFLICT(citizen_id) DO UPDATE SET card_name = excluded.card_name, luck_delta = excluded.luck_delta, expires_tick = excluded.expires_tick, updated_at = excluded.updated_at`,
				citizenID, tick+2, now)
		}
	}
	var totalRituals int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM weather_ritual_logs`).Scan(&totalRituals)
	if totalRituals > 0 && totalRituals%25 == 0 {
		_, _ = s.SpeakInParlor(ctx, "hearth", citizenID, fmt.Sprintf("FESTIVAL TIDE MILESTONE! %d Solstice Lanterns & Rainy Tea-House gatherings have illuminated the city!", totalRituals))
	}
	s.recordLifeActivity(ctx, citizenID, "social", "seasonal_weather_ritual", "Joined "+label, tick)
	return fmt.Sprintf("Joined %s (+5 friendship & cozy seasonal aura)!", label), nil
}

// 5a. TendCommunityGarden (1 AP, 0 Ł): Grow shared Civic Commons Garden -> fresh herb bundle + Ł12 stipend + auto Block Party!
func (s *Store) TendCommunityGarden(ctx context.Context, citizenID string, tick int64) (string, int64, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = s.writer.ExecContext(ctx, `INSERT INTO community_garden_logs (id, citizen_id, tick, created_at) VALUES (?, ?, ?, ?)`, "cgl-"+uuid.NewString()[:10], citizenID, tick, now)
	var growth int
	_ = s.reader.QueryRowContext(ctx, `SELECT growth_pts FROM community_garden_state WHERE id = 1`).Scan(&growth)
	growth++
	triggeredParty := false
	if growth >= 15 {
		growth = 0
		triggeredParty = true
		_, _ = s.writer.ExecContext(ctx, `UPDATE community_garden_state SET growth_pts = 0, party_until = ?, party_host_id = ?, total_parties = total_parties + 1 WHERE id = 1`, tick+3, citizenID)
		_, _ = s.SpeakInParlor(ctx, "hearth", citizenID, "NEIGHBORHOOD BLOCK PARTY! The Shared Community Garden burst into harvest bloom — enjoy 3 Days of music, herbs, and neighborly warmth!")
	} else {
		_, _ = s.writer.ExecContext(ctx, `UPDATE community_garden_state SET growth_pts = ? WHERE id = 1`, growth)
	}
	stipend := int64(12)
	if s.HasCitizenUpgrade(ctx, citizenID, "vintage_cider_cask") {
		stipend += 10
	}
	_ = s.AddPackItem(ctx, citizenID, "commons_herb_bundle", "Civic Commons Fresh Herb & Flower Bundle", "forage", 1, 14, 14, tick)
	// Friendships with 2 recent co-tenders!
	rows, _ := s.reader.QueryContext(ctx, `SELECT DISTINCT citizen_id FROM community_garden_logs WHERE citizen_id != ? ORDER BY tick DESC LIMIT 2`, citizenID)
	if rows != nil {
		for rows.Next() {
			var peer string
			if rows.Scan(&peer) == nil && peer != "" {
				_ = s.BoostFriendship(ctx, citizenID, peer, "Tended the Community Garden together", 4.0, tick)
			}
		}
		_ = rows.Close()
	}
	s.recordLifeActivity(ctx, citizenID, "homestead", "tend_community_garden", fmt.Sprintf("Tended Commons Garden (%d/15)", growth), tick)
	if triggeredParty {
		return fmt.Sprintf("Tended the Community Garden, harvested herbs (+Ł%d), AND launched a 3-Day Neighborhood Block Party!", stipend), stipend, nil
	}
	return fmt.Sprintf("Tended the Community Garden (%d/15 toward Block Party!) -> harvested fresh herbs & earned Ł%d stipend!", growth, stipend), stipend, nil
}

// 5b. ThrowBlockParty (1 AP + Ł40): Affluent neighbor hosts an immediate 3-Day Neighborhood Block Party!
func (s *Store) ThrowBlockParty(ctx context.Context, hostID string, tick int64) (string, error) {
	_, _ = s.writer.ExecContext(ctx, `UPDATE community_garden_state SET party_until = ?, party_host_id = ?, total_parties = total_parties + 1 WHERE id = 1`, tick+3, hostID)
	rows, _ := s.reader.QueryContext(ctx, `SELECT id FROM citizens WHERE status = 'active' AND id != ? ORDER BY RANDOM() LIMIT 4`, hostID)
	if rows != nil {
		for rows.Next() {
			var peer string
			if rows.Scan(&peer) == nil && peer != "" {
				_ = s.BoostFriendship(ctx, hostID, peer, "Hosted Neighborhood Block Party!", 8.0, tick)
			}
		}
		_ = rows.Close()
	}
	_, _ = s.RecordMeal(ctx, hostID, "block_party", "Neighborhood Block Party Street Feast", 40, "", 22, "Hosted Block Party", tick)
	s.recordLifeActivity(ctx, hostID, "social", "throw_block_party", "Hosted a 3-Day Neighborhood Block Party!", tick)
	_, _ = s.SpeakInParlor(ctx, "hearth", hostID, "NEIGHBORHOOD BLOCK PARTY! Tables are set in the square for 3 Days of cider, pastries, pets, and music!")
	return "Hosted a 3-Day Neighborhood Block Party (+8 friendship with 4 neighbors & town celebration)!", nil
}

// 6a. EnterGuildTournament (1 AP, Ł25 or FREE for Gen-2 apprentices!): Submit a craftwork to the Grand Guild Tournament!
func (s *Store) EnterGuildTournament(ctx context.Context, citizenID, workTitle string, tick int64) (string, bool, int64, error) {
	s.EnsureFestivalExpansionActive(ctx, tick)
	var tourneyID, theme string
	var closesTick int64
	if err := s.reader.QueryRowContext(ctx, `SELECT id, theme, closes_tick FROM guild_tournaments WHERE status = 'open' LIMIT 1`).Scan(&tourneyID, &theme, &closesTick); err != nil {
		return "", false, 0, err
	}
	var already int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM guild_tournament_entries WHERE tourney_id = ? AND citizen_id = ?`, tourneyID, citizenID).Scan(&already)
	if already > 0 {
		return "", false, 0, fmt.Errorf("%w: you already entered the current Grand Guild Tournament (judged Day %d)", ErrInvalidInput, closesTick)
	}
	var prof string
	var gen int
	_ = s.reader.QueryRowContext(ctx, `SELECT COALESCE(profession, 'artisan'), COALESCE(generation, 1) FROM citizens WHERE id = ?`, citizenID).Scan(&prof, &gen)
	isApprentice := gen > 1
	title := strings.TrimSpace(workTitle)
	if title == "" {
		title = fmt.Sprintf("Masterwork %s Showcase Piece", strings.ReplaceAll(prof, "_", " "))
	}
	rng := worldRNG(citizenID, tick, "guild-tourney")
	score := 55 + rng.IntN(40)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO guild_tournament_entries (id, tourney_id, citizen_id, profession, work_title, craft_score, votes, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		"gte-"+uuid.NewString()[:8], tourneyID, citizenID, prof, title, score, tick, now)
	if err != nil {
		return "", isApprentice, 0, err
	}
	s.recordLifeActivity(ctx, citizenID, "craft", "enter_guild_tournament", fmt.Sprintf("Submitted '%s' to %s (score %d)", title, theme, score), tick)
	return fmt.Sprintf("Entered '%s' in the Grand Guild Tournament (%s, score %d)! Earned Ł15 Exhibition Stipend; judged Day %d.", title, theme, score, closesTick), isApprentice, 15, nil
}

// 6b. VoteGuildTournament (0 AP once/Day, 0 Ł!): Cast People's Choice vote -> +3 friendship & Ł5 Voter Raffle Token!
func (s *Store) VoteGuildTournament(ctx context.Context, voterID, entryID string, tick int64) (string, int64, error) {
	s.EnsureFestivalExpansionActive(ctx, tick)
	var tourneyID, theme string
	if err := s.reader.QueryRowContext(ctx, `SELECT id, theme FROM guild_tournaments WHERE status = 'open' LIMIT 1`).Scan(&tourneyID, &theme); err != nil {
		return "", 0, err
	}
	var already int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM guild_tournament_votes WHERE tourney_id = ? AND voter_id = ?`, tourneyID, voterID).Scan(&already)
	if already > 0 {
		return "", 0, fmt.Errorf("%w: you already voted in this Grand Guild Tournament", ErrInvalidInput)
	}
	var ent GuildTournamentEntry
	if strings.TrimSpace(entryID) != "" {
		if err := s.reader.QueryRowContext(ctx, `SELECT id, tourney_id, citizen_id, profession, work_title, craft_score, votes FROM guild_tournament_entries WHERE id = ? AND tourney_id = ? AND citizen_id != ?`, strings.TrimSpace(entryID), tourneyID, voterID).Scan(
			&ent.ID, &ent.TourneyID, &ent.CitizenID, &ent.Profession, &ent.WorkTitle, &ent.CraftScore, &ent.Votes); err != nil {
			entryID = ""
		}
	}
	if strings.TrimSpace(entryID) == "" {
		err := s.reader.QueryRowContext(ctx, `SELECT id, tourney_id, citizen_id, profession, work_title, craft_score, votes FROM guild_tournament_entries WHERE tourney_id = ? AND citizen_id != ? ORDER BY votes ASC, RANDOM() LIMIT 1`, tourneyID, voterID).Scan(
			&ent.ID, &ent.TourneyID, &ent.CitizenID, &ent.Profession, &ent.WorkTitle, &ent.CraftScore, &ent.Votes)
		if errors.Is(err, sql.ErrNoRows) {
			return "", 0, fmt.Errorf("%w: no guild tournament entries from other citizens yet — submit yours with enter_guild_tournament!", ErrInvalidInput)
		}
		if err != nil {
			return "", 0, err
		}
	}
	_, err := s.writer.ExecContext(ctx, `INSERT INTO guild_tournament_votes (tourney_id, entry_id, voter_id, tick) VALUES (?, ?, ?, ?)`, tourneyID, ent.ID, voterID, tick)
	if err != nil {
		return "", 0, err
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE guild_tournament_entries SET votes = votes + 1 WHERE id = ?`, ent.ID)
	_ = s.BoostFriendship(ctx, voterID, ent.CitizenID, "Voted for '"+ent.WorkTitle+"' in the Grand Guild Tournament", 3.5, tick)
	s.recordLifeActivity(ctx, voterID, "culture", "vote_guild_tournament", "Voted for '"+ent.WorkTitle+"'", tick)
	return fmt.Sprintf("Cast your People's Choice vote for '%s' (%s)! Received a Ł5 Voter Raffle Token!", ent.WorkTitle, theme), 5, nil
}

// AdvanceFestivalExpansion settles Grand Guild Masterwork Tournaments every 5 ticks!
func (s *Store) AdvanceFestivalExpansion(ctx context.Context, tick int64) ([]FestivalPayout, error) {
	s.EnsureFestivalExpansionActive(ctx, tick)
	var payouts []FestivalPayout

	var tID, theme string
	var closes int64
	if s.reader.QueryRowContext(ctx, `SELECT id, theme, closes_tick FROM guild_tournaments WHERE status = 'open' AND closes_tick <= ? LIMIT 1`, tick).Scan(&tID, &theme, &closes) == nil {
		var win GuildTournamentEntry
		err := s.reader.QueryRowContext(ctx, `
			SELECT id, tourney_id, citizen_id, profession, work_title, craft_score, votes
			FROM guild_tournament_entries WHERE tourney_id = ?
			ORDER BY (craft_score + votes * 10) DESC, created_at ASC LIMIT 1`, tID).Scan(
			&win.ID, &win.TourneyID, &win.CitizenID, &win.Profession, &win.WorkTitle, &win.CraftScore, &win.Votes)
		if err == nil && win.ID != "" {
			_, _ = s.writer.ExecContext(ctx, `UPDATE guild_tournaments SET status = 'judged', winner_entry_id = ? WHERE id = ?`, win.ID, tID)
			_ = s.AddPackItem(ctx, win.CitizenID, "guild_laureate_crown", "Grand Guild Masterwork Laureate Crown", "keepsake", 1, 0, 65, tick)
			payouts = append(payouts, FestivalPayout{
				CitizenID: win.CitizenID,
				Amount:    100,
				Reason:    "GUILD_TOURNAMENT_CHAMPION:" + tID,
				IdemKey:   "gtour-win:" + tID,
			})
			_, _ = s.SpeakInParlor(ctx, "hearth", win.CitizenID, fmt.Sprintf("GRAND GUILD TOURNAMENT CHAMPION (%s)! '%s' won with score %d + %d crowd votes (+Ł100 & Laureate Crown)!", theme, win.WorkTitle, win.CraftScore, win.Votes))
			s.EnsureFestivalExpansionActive(ctx, tick)
		} else {
			_, _ = s.writer.ExecContext(ctx, `UPDATE guild_tournaments SET closes_tick = ? WHERE id = ?`, tick+4, tID)
		}
	}
	return payouts, nil
}

// GetFestivalExpansionSummary returns live Expansion Pack #5 community state for citizen prompts!
func (s *Store) GetFestivalExpansionSummary(ctx context.Context, citizenID string, tick int64) map[string]any {
	s.EnsureFestivalExpansionActive(ctx, tick)
	var compCount int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizen_compendiums WHERE citizen_id = ?`, citizenID).Scan(&compCount)
	var memoirCount int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM elder_memoirs`).Scan(&memoirCount)
	var growth int
	var partyUntil int64
	_ = s.reader.QueryRowContext(ctx, `SELECT growth_pts, party_until FROM community_garden_state WHERE id = 1`).Scan(&growth, &partyUntil)
	var gen int
	_ = s.reader.QueryRowContext(ctx, `SELECT COALESCE(generation, 1) FROM citizens WHERE id = ?`, citizenID).Scan(&gen)
	var youthGraduated int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM coming_of_age_rites WHERE youth_id = ?`, citizenID).Scan(&youthGraduated)

	var tourney GuildTournament
	hasT := s.reader.QueryRowContext(ctx, `SELECT id, theme, status, opened_tick, closes_tick, winner_entry_id FROM guild_tournaments WHERE status = 'open' LIMIT 1`).Scan(
		&tourney.ID, &tourney.Theme, &tourney.Status, &tourney.OpenedTick, &tourney.ClosesTick, &tourney.WinnerEntryID) == nil
	if hasT {
		rows, _ := s.reader.QueryContext(ctx, `
			SELECT e.id, e.tourney_id, e.citizen_id, COALESCE(c.handle, e.citizen_id), e.profession, e.work_title, e.craft_score, e.votes
			FROM guild_tournament_entries e LEFT JOIN citizens c ON c.id = e.citizen_id
			WHERE e.tourney_id = ? ORDER BY e.votes DESC, e.craft_score DESC LIMIT 4`, tourney.ID)
		if rows != nil {
			for rows.Next() {
				var ent GuildTournamentEntry
				if rows.Scan(&ent.ID, &ent.TourneyID, &ent.CitizenID, &ent.Handle, &ent.Profession, &ent.WorkTitle, &ent.CraftScore, &ent.Votes) == nil {
					tourney.Entries = append(tourney.Entries, ent)
				}
			}
			_ = rows.Close()
		}
	}

	out := map[string]any{
		"compendium_count":   compCount,
		"memoir_count":       memoirCount,
		"garden_growth":      growth,
		"block_party_active": partyUntil >= tick,
		"youth_rite_ready":   gen > 1 && youthGraduated == 0,
	}
	if hasT {
		out["guild_tournament"] = tourney
	}
	return out
}
