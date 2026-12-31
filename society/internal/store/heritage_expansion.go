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

// --- Expansion Pack #4: Botanical Hybridization, Co-op Discovery Caravans, Grand Heritage Museum,
// Custom P2P Artisan Commissions, Generational Dynasty Heirlooms & Youth Endowments ---

type DiscoveryCaravan struct {
	ID          string `json:"id"`
	LeaderID    string `json:"leader_id"`
	LeaderName  string `json:"leader_handle,omitempty"`
	RouteCode   string `json:"route_code"`
	RouteName   string `json:"route_name"`
	DepartTick  int64  `json:"depart_tick"`
	ReturnTick  int64  `json:"return_tick"`
	Status      string `json:"status"` // recruiting | returned
	CrewCount   int    `json:"crew_count"`
	JoinedByMe  bool   `json:"joined_by_me,omitempty"`
}

type MuseumExhibit struct {
	ID           string `json:"id"`
	WingCode     string `json:"wing_code"`
	LenderID     string `json:"lender_id"`
	LenderHandle string `json:"lender_handle,omitempty"`
	ItemCode     string `json:"item_code"`
	ItemName     string `json:"item_name"`
	BaseValue    int64  `json:"base_value"`
	LoanedTick   int64  `json:"loaned_tick"`
	ExpiresTick  int64  `json:"expires_tick"`
	Visitors     int    `json:"visitors"`
	Status       string `json:"status"` // displayed | returned
}

type ArtisanCommission struct {
	ID           string `json:"id"`
	PatronID     string `json:"patron_id"`
	PatronHandle string `json:"patron_handle,omitempty"`
	Category     string `json:"category"`
	Title        string `json:"title"`
	Bounty       int64  `json:"bounty"`
	Status       string `json:"status"` // open | fulfilled
	CreatedTick  int64  `json:"created_tick"`
}

type DynastyHeirloom struct {
	ID            string `json:"id"`
	OwnerID       string `json:"owner_id"`
	FamilyCrest   string `json:"family_crest"`
	HeirloomName  string `json:"heirloom_name"`
	Tier          int    `json:"tier"`
	TotalInvested int64  `json:"total_invested"`
	UpdatedTick   int64  `json:"updated_tick"`
}

type HeritagePayout struct {
	FromAccount string `json:"from_account"` // TREASURY | ESCROW
	CitizenID   string `json:"citizen_id"`
	Amount      int64  `json:"amount"`
	Reason      string `json:"reason"`
	IdemKey     string `json:"idem_key"`
}

func (s *Store) initHeritageExpansionSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS botanical_hybrids (
	id             TEXT PRIMARY KEY,
	cultivar_code  TEXT NOT NULL,
	cultivar_name  TEXT NOT NULL,
	rarity_tier    TEXT NOT NULL,
	grower_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	parent_a       TEXT NOT NULL,
	parent_b       TEXT NOT NULL,
	value_lumens   INTEGER NOT NULL,
	first_discovery INTEGER NOT NULL DEFAULT 0,
	tick           INTEGER NOT NULL,
	created_at     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_hybrids_code ON botanical_hybrids(cultivar_code);

CREATE TABLE IF NOT EXISTS discovery_caravans (
	id          TEXT PRIMARY KEY,
	leader_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	route_code  TEXT NOT NULL,
	route_name  TEXT NOT NULL,
	depart_tick INTEGER NOT NULL,
	return_tick INTEGER NOT NULL,
	status      TEXT NOT NULL DEFAULT 'recruiting' CHECK (status IN ('recruiting', 'returned')),
	created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_caravans_status ON discovery_caravans(status, return_tick);

CREATE TABLE IF NOT EXISTS caravan_crew (
	caravan_id TEXT NOT NULL REFERENCES discovery_caravans(id) ON DELETE CASCADE,
	citizen_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	role       TEXT NOT NULL DEFAULT 'scout',
	has_pet    INTEGER NOT NULL DEFAULT 0,
	tick       INTEGER NOT NULL,
	PRIMARY KEY (caravan_id, citizen_id)
);

CREATE TABLE IF NOT EXISTS museum_exhibits (
	id           TEXT PRIMARY KEY,
	wing_code    TEXT NOT NULL,
	lender_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	item_code    TEXT NOT NULL,
	item_name    TEXT NOT NULL,
	item_kind    TEXT NOT NULL DEFAULT 'relic',
	base_value   INTEGER NOT NULL DEFAULT 25,
	loaned_tick  INTEGER NOT NULL,
	expires_tick INTEGER NOT NULL,
	visitors     INTEGER NOT NULL DEFAULT 0,
	status       TEXT NOT NULL DEFAULT 'displayed' CHECK (status IN ('displayed', 'returned')),
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_museum_status ON museum_exhibits(status, expires_tick);

CREATE TABLE IF NOT EXISTS artisan_commissions (
	id             TEXT PRIMARY KEY,
	patron_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	artisan_id     TEXT NOT NULL DEFAULT '',
	category       TEXT NOT NULL,
	title          TEXT NOT NULL,
	bounty         INTEGER NOT NULL CHECK (bounty >= 30),
	status         TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'fulfilled')),
	created_tick   INTEGER NOT NULL,
	fulfilled_tick INTEGER NOT NULL DEFAULT 0,
	created_at     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_commissions_status ON artisan_commissions(status, created_tick DESC);

CREATE TABLE IF NOT EXISTS dynasty_heirlooms (
	id             TEXT PRIMARY KEY,
	owner_id       TEXT UNIQUE NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	family_crest   TEXT NOT NULL,
	heirloom_name  TEXT NOT NULL,
	tier           INTEGER NOT NULL DEFAULT 1,
	total_invested INTEGER NOT NULL DEFAULT 0,
	updated_tick   INTEGER NOT NULL,
	created_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS dynasty_endowments (
	id              TEXT PRIMARY KEY,
	founder_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	endowment_name  TEXT NOT NULL,
	focus           TEXT NOT NULL,
	amount_total    INTEGER NOT NULL,
	beneficiaries   INTEGER NOT NULL DEFAULT 0,
	tick            INTEGER NOT NULL,
	created_at      TEXT NOT NULL
);
`
	if _, err := s.writer.ExecContext(ctx, ddl); err != nil {
		return err
	}

	PermanentUpgradeCatalog["caravan_compass"] = struct {
		Name   string
		Price  int64
		Effect string
	}{Name: "Frontier Wayfarer's Compass", Price: 115, Effect: "+20 rare frontier relic luck on all Co-op Discovery Caravans!"}
	PermanentUpgradeCatalog["dynasty_signet"] = struct {
		Name   string
		Price  int64
		Effect string
	}{Name: "Sovereign Family Crest Signet", Price: 240, Effect: "-Ł40 discount on Dynasty Heirloom tiers & permanent Lineage Prestige!"}

	extraThrift := map[string]struct {
		Name  string
		Price int64
	}{
		"pollinator_kit":       {Name: "Master Botanist's Pollinator Kit", Price: 18},
		"moon_tulip":           {Name: "Silver-Edged Luminous Moon-Tulip", Price: 28},
		"star_melon":           {Name: "Golden Honey Star-Melon", Price: 45},
		"astral_orchid":        {Name: "Gilded Prism Astral Orchid", Price: 88},
		"prism_lotus":          {Name: "Iridescent Astral Prism Lotus", Price: 155},
		"cedar_amber_relic":    {Name: "Whispering Cedar Sun-Amber Relic", Price: 62},
		"saltglass_prism":      {Name: "Saltglass Tideflats Crystal Prism", Price: 78},
		"canyon_fossil_tablet": {Name: "Amber Canyon Inscribed Fossil Tablet", Price: 95},
		"frost_moss_bulb":      {Name: "Frost-Moss Hollow Glowing Bulb", Price: 54},
		"commissioned_work":    {Name: "Bespoke Commissioned Masterwork", Price: 48},
	}
	for k, v := range extraThrift {
		ThriftStoreExtraPrices[k] = v
	}

	shopAdditions := []NPCShopItem{
		{Code: "pollinator_kit", ShopName: "Loom & Brass Boutique", Name: "Master Botanist's Pollinator Kit (Free Hybridizing + Rare Astral Bloom Boost!)", Category: "supply", BasePrice: 30, CurrentPrice: 30, DailyRestock: 4, StockRemaining: 4},
		{Code: "caravan_compass", ShopName: "Loom & Brass Boutique", Name: "Frontier Wayfarer's Compass (Permanent +20 Caravan Relic Luck!)", Category: "upgrade", BasePrice: 115, CurrentPrice: 115, DailyRestock: 2, StockRemaining: 2},
		{Code: "dynasty_signet", ShopName: "Loom & Brass Boutique", Name: "Sovereign Family Crest Signet (Permanent -Ł40 Heirloom Discount & Prestige!)", Category: "upgrade", BasePrice: 240, CurrentPrice: 240, DailyRestock: 1, StockRemaining: 1},
	}
	for _, it := range shopAdditions {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO npc_shop_items (code, shop_name, name, category, base_price, current_price, daily_restock, stock_remaining, demand_this_tick, total_sold, mood_delta, updated_tick)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, 0, 0)`,
			it.Code, it.ShopName, it.Name, it.Category, it.BasePrice, it.CurrentPrice, it.DailyRestock, it.StockRemaining)
	}
	return nil
}

// 1. CrossbreedBotanicals (1 AP, Ł12 soil fee waived if using pollinator_kit): Mendel-style cultivar breeding!
func (s *Store) CrossbreedBotanicals(ctx context.Context, citizenID, parentA, parentB string, tick int64) (string, bool, int64, error) {
	usedKit := false
	if _, err := s.ConsumePackItem(ctx, citizenID, "pollinator_kit", 1, tick); err == nil {
		usedKit = true
	}
	pa := strings.TrimSpace(parentA)
	pb := strings.TrimSpace(parentB)
	if pa == "" {
		pa = "heirloom_rose"
	}
	if pb == "" {
		pb = "sunlit_clover"
	}
	luck, _ := s.CitizenLuckBonus(ctx, citizenID, tick)
	if usedKit {
		luck += 32
	}
	if s.HasCitizenUpgrade(ctx, citizenID, "greenhouse_dome") {
		luck += 18
	}
	// Pet sniff bonus!
	var hasPet int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizen_pets WHERE owner_id = ?`, citizenID).Scan(&hasPet)
	if hasPet > 0 {
		luck += 8
	}
	rng := worldRNG(citizenID+"-"+pa+"-"+pb, tick, "botanical-hybrid")
	roll := rng.IntN(100) + luck
	type cultivar struct {
		code, name, tier string
		val              int64
	}
	var c cultivar
	switch {
	case roll >= 96:
		c = cultivar{"prism_lotus", "Iridescent Astral Prism Lotus", "Astral", 155}
	case roll >= 78:
		c = cultivar{"astral_orchid", "Gilded Prism Astral Orchid", "Prism", 88}
	case roll >= 46:
		c = cultivar{"star_melon", "Golden Honey Star-Melon", "Gilded", 45}
	default:
		c = cultivar{"moon_tulip", "Silver-Edged Luminous Moon-Tulip", "Silver", 28}
	}
	// Check if first-ever discovery of this cultivar across the city!
	var prev int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM botanical_hybrids WHERE cultivar_code = ?`, c.code).Scan(&prev)
	firstDisc := prev == 0
	bounty := int64(0)
	fdInt := 0
	if firstDisc {
		bounty = 45
		fdInt = 1
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO botanical_hybrids (id, cultivar_code, cultivar_name, rarity_tier, grower_id, parent_a, parent_b, value_lumens, first_discovery, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"hyb-"+uuid.NewString()[:10], c.code, c.name, c.tier, citizenID, pa, pb, c.val, fdInt, tick, now)
	if err != nil {
		return "", usedKit, 0, err
	}
	_ = s.AddPackItem(ctx, citizenID, c.code, c.name, "forage", 1, 16, c.val, tick)
	s.recordLifeActivity(ctx, citizenID, "craft", "crossbreed_botanicals", fmt.Sprintf("Bred %s (%s, Ł%d)", c.name, c.tier, c.val), tick)
	if firstDisc {
		_, _ = s.SpeakInParlor(ctx, "hearth", citizenID, fmt.Sprintf("FIRST BOTANICAL DISCOVERY! Cultivated the city's very first %s (%s tier, Ł%d) and claimed the Ł45 Conservatory Discovery Bounty!", c.name, c.tier, c.val))
		return fmt.Sprintf("FIRST DISCOVERY! Bred %s (%s, Ł%d) + claimed Ł45 Conservatory Bounty!", c.name, c.tier, c.val), usedKit, bounty, nil
	}
	return fmt.Sprintf("Bred %s (%s tier, Ł%d) into your pack!", c.name, c.tier, c.val), usedKit, 0, nil
}

// 2a. CharterCaravan (2 AP + Ł80): Launch a 3-Day Co-op Discovery Caravan!
func (s *Store) CharterCaravan(ctx context.Context, leaderID, routeCode string, tick int64) (DiscoveryCaravan, error) {
	routes := map[string]string{
		"whispering_cedar": "Whispering Cedar Ridge",
		"saltglass_flats":  "Saltglass Tideflats",
		"amber_canyon":     "Amber Canyon Overlook",
		"frost_moss":       "Frost-Moss Hollow",
	}
	rc := strings.ToLower(strings.TrimSpace(routeCode))
	rn, ok := routes[rc]
	if !ok {
		keys := []string{"whispering_cedar", "saltglass_flats", "amber_canyon", "frost_moss"}
		rc = keys[int(tick)%len(keys)]
		rn = routes[rc]
	}
	var openCnt int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM discovery_caravans WHERE status = 'recruiting'`).Scan(&openCnt)
	if openCnt >= 3 {
		return DiscoveryCaravan{}, fmt.Errorf("%w: 3 Discovery Caravans are already recruiting — join one with join_caravan instead!", ErrInvalidInput)
	}
	var hasPet int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizen_pets WHERE owner_id = ?`, leaderID).Scan(&hasPet)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	rec := DiscoveryCaravan{
		ID:         "carv-" + uuid.NewString()[:8],
		LeaderID:   leaderID,
		RouteCode:  rc,
		RouteName:  rn,
		DepartTick: tick,
		ReturnTick: tick + 3,
		Status:     "recruiting",
		CrewCount:  1,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO discovery_caravans (id, leader_id, route_code, route_name, depart_tick, return_tick, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, 'recruiting', ?)`,
		rec.ID, rec.LeaderID, rec.RouteCode, rec.RouteName, rec.DepartTick, rec.ReturnTick, now)
	if err != nil {
		return rec, err
	}
	_, _ = s.writer.ExecContext(ctx, `INSERT OR IGNORE INTO caravan_crew (caravan_id, citizen_id, role, has_pet, tick) VALUES (?, ?, 'leader', ?, ?)`, rec.ID, leaderID, hasPet, tick)
	s.recordLifeActivity(ctx, leaderID, "social", "charter_caravan", fmt.Sprintf("Chartered Discovery Caravan to %s (returns Day %d)", rn, rec.ReturnTick), tick)
	return rec, nil
}

// 2b. JoinCaravan (1 AP, 0 Ł!): Join an active Discovery Caravan as Scout/Botanist/Cook/Chronicler!
func (s *Store) JoinCaravan(ctx context.Context, citizenID, caravanID, role string, tick int64) (string, error) {
	var rec DiscoveryCaravan
	cid := strings.TrimSpace(caravanID)
	if cid != "" {
		if err := s.reader.QueryRowContext(ctx, `SELECT id, leader_id, route_code, route_name, depart_tick, return_tick, status FROM discovery_caravans WHERE id = ? AND status = 'recruiting'`, cid).Scan(
			&rec.ID, &rec.LeaderID, &rec.RouteCode, &rec.RouteName, &rec.DepartTick, &rec.ReturnTick, &rec.Status); err != nil {
			cid = ""
		}
	}
	if cid == "" {
		err := s.reader.QueryRowContext(ctx, `
			SELECT d.id, d.leader_id, d.route_code, d.route_name, d.depart_tick, d.return_tick, d.status
			FROM discovery_caravans d
			WHERE d.status = 'recruiting'
			  AND NOT EXISTS (SELECT 1 FROM caravan_crew c WHERE c.caravan_id = d.id AND c.citizen_id = ?)
			ORDER BY d.return_tick ASC LIMIT 1`, citizenID).Scan(
			&rec.ID, &rec.LeaderID, &rec.RouteCode, &rec.RouteName, &rec.DepartTick, &rec.ReturnTick, &rec.Status)
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("%w: no open Discovery Caravans to join — charter a new one with charter_caravan!", ErrInvalidInput)
		}
		if err != nil {
			return "", err
		}
	}
	var crewCnt int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM caravan_crew WHERE caravan_id = ?`, rec.ID).Scan(&crewCnt)
	if crewCnt >= 8 {
		return "", fmt.Errorf("%w: caravan %s crew is full (8/8)", ErrInvalidInput, rec.ID)
	}
	role = strings.ToLower(strings.TrimSpace(role))
	switch role {
	case "scout", "botanist", "cook", "chronicler":
	default:
		role = "scout"
	}
	var hasPet int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizen_pets WHERE owner_id = ?`, citizenID).Scan(&hasPet)
	res, err := s.writer.ExecContext(ctx, `INSERT OR IGNORE INTO caravan_crew (caravan_id, citizen_id, role, has_pet, tick) VALUES (?, ?, ?, ?, ?)`, rec.ID, citizenID, role, hasPet, tick)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", fmt.Errorf("%w: you already joined caravan %s", ErrInvalidInput, rec.ID)
	}
	_ = s.BoostFriendship(ctx, citizenID, rec.LeaderID, "Signed aboard the "+rec.RouteName+" Caravan", 4.0, tick)
	s.recordLifeActivity(ctx, citizenID, "social", "join_caravan", fmt.Sprintf("Joined %s Caravan as %s", rec.RouteName, role), tick)
	return fmt.Sprintf("Joined the %s Discovery Caravan as %s (returns Day %d with frontier relics & Ł25–Ł55 trade dividend)!", rec.RouteName, role, rec.ReturnTick), nil
}

// 3a. LoanMuseumRelic (1 AP, 0 Ł): Loan a pack item to the Grand Heritage Museum for 7 Days to earn visitor royalties!
func (s *Store) LoanMuseumRelic(ctx context.Context, lenderID, itemCode, wingCode string, tick int64) (MuseumExhibit, error) {
	var chosen PackItem
	if strings.TrimSpace(itemCode) != "" {
		it, err := s.ConsumePackItem(ctx, lenderID, strings.TrimSpace(itemCode), 1, tick)
		if err != nil {
			return MuseumExhibit{}, err
		}
		chosen = it
	} else {
		// Pick highest-value non-empty pack item
		pack, _ := s.ListPackItems(ctx, lenderID)
		bestIdx := -1
		for i, pi := range pack {
			if pi.Qty > 0 && (bestIdx == -1 || pi.BaseValue > pack[bestIdx].BaseValue) {
				bestIdx = i
			}
		}
		if bestIdx == -1 {
			return MuseumExhibit{}, fmt.Errorf("%w: your backpack has no item to loan to the Grand Heritage Museum", ErrInvalidInput)
		}
		it, err := s.ConsumePackItem(ctx, lenderID, pack[bestIdx].ItemCode, 1, tick)
		if err != nil {
			return MuseumExhibit{}, err
		}
		chosen = it
	}
	wc := strings.ToLower(strings.TrimSpace(wingCode))
	switch wc {
	case "natural_history", "starfall_depths", "botanical_conservatory", "founders_heirlooms":
	default:
		wc = "natural_history"
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	ex := MuseumExhibit{
		ID:          "exh-" + uuid.NewString()[:8],
		WingCode:    wc,
		LenderID:    lenderID,
		ItemCode:    chosen.ItemCode,
		ItemName:    chosen.ItemName,
		BaseValue:   chosen.BaseValue,
		LoanedTick:  tick,
		ExpiresTick: tick + 7,
		Status:      "displayed",
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO museum_exhibits (id, wing_code, lender_id, item_code, item_name, item_kind, base_value, loaned_tick, expires_tick, visitors, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 'displayed', ?)`,
		ex.ID, ex.WingCode, ex.LenderID, ex.ItemCode, ex.ItemName, chosen.Kind, ex.BaseValue, ex.LoanedTick, ex.ExpiresTick, now)
	if err != nil {
		return ex, err
	}
	s.recordLifeActivity(ctx, lenderID, "culture", "loan_museum_relic", fmt.Sprintf("Exhibited %s in Museum %s wing", ex.ItemName, ex.WingCode), tick)
	return ex, nil
}

// 3b. PickMuseumExhibit & RecordMuseumVisit (0 AP once/Day, Ł10 ticket: Ł6 Treasury + Ł4 Lender Royalty!)
func (s *Store) PickMuseumExhibit(ctx context.Context, visitorID string) (MuseumExhibit, error) {
	var ex MuseumExhibit
	err := s.reader.QueryRowContext(ctx, `
		SELECT m.id, m.wing_code, m.lender_id, COALESCE(c.handle, m.lender_id), m.item_code, m.item_name, m.base_value, m.loaned_tick, m.expires_tick, m.visitors, m.status
		FROM museum_exhibits m LEFT JOIN citizens c ON c.id = m.lender_id
		WHERE m.status = 'displayed' AND m.lender_id != ?
		ORDER BY RANDOM() LIMIT 1`, visitorID).Scan(
		&ex.ID, &ex.WingCode, &ex.LenderID, &ex.LenderHandle, &ex.ItemCode, &ex.ItemName, &ex.BaseValue, &ex.LoanedTick, &ex.ExpiresTick, &ex.Visitors, &ex.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return ex, fmt.Errorf("%w: no exhibits are currently on loan from other citizens — be the first curator via loan_museum_relic!", ErrInvalidInput)
	}
	return ex, err
}

func (s *Store) RecordMuseumVisit(ctx context.Context, exhibitID, visitorID string, tick int64) (MuseumExhibit, error) {
	var ex MuseumExhibit
	err := s.reader.QueryRowContext(ctx, `SELECT id, wing_code, lender_id, item_code, item_name, base_value, loaned_tick, expires_tick, visitors, status FROM museum_exhibits WHERE id = ?`, exhibitID).Scan(
		&ex.ID, &ex.WingCode, &ex.LenderID, &ex.ItemCode, &ex.ItemName, &ex.BaseValue, &ex.LoanedTick, &ex.ExpiresTick, &ex.Visitors, &ex.Status)
	if err != nil {
		return ex, err
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE museum_exhibits SET visitors = visitors + 1 WHERE id = ?`, exhibitID)
	_ = s.BoostFriendship(ctx, visitorID, ex.LenderID, "Admired "+ex.ItemName+" at the Grand Heritage Museum", 3.5, tick)
	s.recordLifeActivity(ctx, visitorID, "culture", "visit_museum", fmt.Sprintf("Visited Grand Heritage Museum (%s)", ex.ItemName), tick)
	ex.Visitors++
	return ex, nil
}

// 4a. PostCommission (1 AP + Ł30..Ł200 escrowed bounty): Post a bespoke P2P Artisan Commission!
func (s *Store) PostCommission(ctx context.Context, patronID, category, title string, bounty int64, tick int64) (ArtisanCommission, error) {
	if bounty < 30 || bounty > 200 {
		return ArtisanCommission{}, fmt.Errorf("%w: commission bounty must be Ł30..Ł200", ErrInvalidInput)
	}
	var openMine int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM artisan_commissions WHERE patron_id = ? AND status = 'open'`, patronID).Scan(&openMine)
	if openMine >= 2 {
		return ArtisanCommission{}, fmt.Errorf("%w: you already have 2 open commissions — wait for artisans to fulfill them", ErrInvalidInput)
	}
	cat := strings.TrimSpace(category)
	if cat == "" {
		cat = "bespoke_keepsake"
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Custom Bespoke Heirloom Craft"
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	rec := ArtisanCommission{
		ID:          "comm-" + uuid.NewString()[:8],
		PatronID:    patronID,
		Category:    cat,
		Title:       title,
		Bounty:      bounty,
		Status:      "open",
		CreatedTick: tick,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO artisan_commissions (id, patron_id, artisan_id, category, title, bounty, status, created_tick, fulfilled_tick, created_at)
		VALUES (?, ?, '', ?, ?, ?, 'open', ?, 0, ?)`,
		rec.ID, rec.PatronID, rec.Category, rec.Title, rec.Bounty, rec.CreatedTick, now)
	if err != nil {
		return rec, err
	}
	s.recordLifeActivity(ctx, patronID, "craft", "post_commission", fmt.Sprintf("Commissioned '%s' (Ł%d)", rec.Title, rec.Bounty), tick)
	return rec, nil
}

// 4b. FulfillCommission (2 AP, 0 Ł!): Craft & deliver an open commission to earn 90% of escrowed bounty!
func (s *Store) FulfillCommission(ctx context.Context, artisanID, commissionID string, tick int64) (ArtisanCommission, int64, int64, error) {
	var rec ArtisanCommission
	cid := strings.TrimSpace(commissionID)
	if cid != "" {
		if err := s.reader.QueryRowContext(ctx, `SELECT id, patron_id, category, title, bounty, status, created_tick FROM artisan_commissions WHERE id = ? AND status = 'open' AND patron_id != ?`, cid, artisanID).Scan(
			&rec.ID, &rec.PatronID, &rec.Category, &rec.Title, &rec.Bounty, &rec.Status, &rec.CreatedTick); err != nil {
			cid = ""
		}
	}
	if cid == "" {
		err := s.reader.QueryRowContext(ctx, `SELECT id, patron_id, category, title, bounty, status, created_tick FROM artisan_commissions WHERE status = 'open' AND patron_id != ? ORDER BY bounty DESC, created_tick ASC LIMIT 1`, artisanID).Scan(
			&rec.ID, &rec.PatronID, &rec.Category, &rec.Title, &rec.Bounty, &rec.Status, &rec.CreatedTick)
		if errors.Is(err, sql.ErrNoRows) {
			return rec, 0, 0, fmt.Errorf("%w: no open artisan commissions from other citizens right now", ErrInvalidInput)
		}
		if err != nil {
			return rec, 0, 0, err
		}
	}
	res, err := s.writer.ExecContext(ctx, `UPDATE artisan_commissions SET status = 'fulfilled', artisan_id = ?, fulfilled_tick = ? WHERE id = ? AND status = 'open'`, artisanID, tick, rec.ID)
	if err != nil {
		return rec, 0, 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return rec, 0, 0, fmt.Errorf("%w: commission was already fulfilled", ErrInvalidInput)
	}
	guildFee := rec.Bounty / 10
	if guildFee < 2 {
		guildFee = 2
	}
	artisanPay := rec.Bounty - guildFee
	val := rec.Bounty / 2
	if val < 35 {
		val = 35
	}
	_ = s.AddPackItem(ctx, rec.PatronID, "commissioned_work", "Bespoke: "+rec.Title, "keepsake", 1, 0, val, tick)
	_ = s.BoostFriendship(ctx, artisanID, rec.PatronID, "Crafted bespoke commission: "+rec.Title, 8.0, tick)
	s.recordLifeActivity(ctx, artisanID, "craft", "fulfill_commission", fmt.Sprintf("Fulfilled '%s' (+Ł%d)", rec.Title, artisanPay), tick)
	_, _ = s.PushInbox(ctx, models.InboxMessage{
		CitizenID: rec.PatronID,
		Tick:      tick,
		Kind:      models.InboxSystem,
		SenderID:  artisanID,
		Subject:   "Artisan Commission Delivered: " + rec.Title,
		Body:      fmt.Sprintf("Your bespoke commission '%s' has been crafted and delivered to your pack (+8 friendship)!", rec.Title),
	})
	rec.Status = "fulfilled"
	return rec, artisanPay, guildFee, nil
}

// 5. DynastyHeirloomQuote & ForgeDynastyHeirloom (2 AP, progressive Tier I-V sink Ł180..Ł700!)
func (s *Store) DynastyHeirloomQuote(ctx context.Context, citizenID string) (nextTier int, cost int64, curName string, err error) {
	var tier int
	var name string
	qerr := s.reader.QueryRowContext(ctx, `SELECT tier, heirloom_name FROM dynasty_heirlooms WHERE owner_id = ?`, citizenID).Scan(&tier, &name)
	if errors.Is(qerr, sql.ErrNoRows) {
		nextTier = 1
	} else if qerr != nil {
		return 0, 0, "", qerr
	} else {
		nextTier = tier + 1
		curName = name
	}
	if nextTier > 5 {
		return 5, 0, curName, fmt.Errorf("%w: your Family Dynasty Heirloom is already Sovereign Tier V!", ErrInvalidInput)
	}
	costs := []int64{0, 180, 260, 360, 500, 700}
	cost = costs[nextTier]
	if s.HasCitizenUpgrade(ctx, citizenID, "dynasty_signet") {
		cost -= 40
	}
	return nextTier, cost, curName, nil
}

func (s *Store) ForgeDynastyHeirloom(ctx context.Context, citizenID, crest, heirloomName string, cost int64, tick int64) (DynastyHeirloom, error) {
	nextTier, _, existingName, err := s.DynastyHeirloomQuote(ctx, citizenID)
	if err != nil {
		return DynastyHeirloom{}, err
	}
	if strings.TrimSpace(heirloomName) == "" {
		if existingName != "" {
			heirloomName = existingName
		} else {
			heirloomName = "Starlight Family Locket & Crest"
		}
	}
	if strings.TrimSpace(crest) == "" {
		crest = "Golden Lantern & Laurel"
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if nextTier == 1 {
		id := "heir-" + uuid.NewString()[:8]
		_, err = s.writer.ExecContext(ctx, `
			INSERT INTO dynasty_heirlooms (id, owner_id, family_crest, heirloom_name, tier, total_invested, updated_tick, created_at)
			VALUES (?, ?, ?, ?, 1, ?, ?, ?)`, id, citizenID, crest, heirloomName, cost, tick, now)
	} else {
		_, err = s.writer.ExecContext(ctx, `
			UPDATE dynasty_heirlooms SET tier = ?, heirloom_name = ?, family_crest = ?, total_invested = total_invested + ?, updated_tick = ?
			WHERE owner_id = ?`, nextTier, heirloomName, crest, cost, tick, citizenID)
	}
	if err != nil {
		return DynastyHeirloom{}, err
	}
	var out DynastyHeirloom
	_ = s.reader.QueryRowContext(ctx, `SELECT id, owner_id, family_crest, heirloom_name, tier, total_invested, updated_tick FROM dynasty_heirlooms WHERE owner_id = ?`, citizenID).Scan(
		&out.ID, &out.OwnerID, &out.FamilyCrest, &out.HeirloomName, &out.Tier, &out.TotalInvested, &out.UpdatedTick)
	s.recordLifeActivity(ctx, citizenID, "family", "forge_dynasty_heirloom", fmt.Sprintf("Consecrated Tier %d Dynasty Heirloom: %s", out.Tier, out.HeirloomName), tick)
	_, _ = s.SpeakInParlor(ctx, "hearth", citizenID, fmt.Sprintf("DYNASTY HEIRLOOM CONSECRATED! %s (Tier %d, Crest: %s) now shines as a permanent generational legacy!", out.HeirloomName, out.Tier, out.FamilyCrest))
	return out, nil
}

// 6. FoundDynastyEndowment (2 AP, Ł150..Ł500): 40% civic monument upkeep + 60% direct scholarships to Gen-2 kids / newer citizens!
func (s *Store) FoundDynastyEndowment(ctx context.Context, founderID, name, focus string, amount int64, tick int64) (string, []HeritagePayout, int64, error) {
	if amount < 150 || amount > 500 {
		return "", nil, 0, fmt.Errorf("%w: endowment amount must be Ł150..Ł500", ErrInvalidInput)
	}
	if strings.TrimSpace(name) == "" {
		name = "Civic Youth & Botanical Scholarship Trust"
	}
	if strings.TrimSpace(focus) == "" {
		focus = "youth_scholarship"
	}
	// Pick up to 5 beneficiaries prioritizing Gen-2+ youth & newer citizens (excluding founder)
	var beneficiaries []string
	rows, _ := s.reader.QueryContext(ctx, `
		SELECT id FROM citizens
		WHERE status = 'active' AND id != ?
		ORDER BY CASE WHEN generation > 1 THEN 0 ELSE 1 END ASC, RANDOM() LIMIT 5`, founderID)
	if rows != nil {
		for rows.Next() {
			var cid string
			if rows.Scan(&cid) == nil && cid != "" {
				beneficiaries = append(beneficiaries, cid)
			}
		}
		_ = rows.Close()
	}
	civicSink := (amount * 40) / 100
	distPool := amount - civicSink
	var payouts []HeritagePayout
	endowID := "endow-" + uuid.NewString()[:8]
	if len(beneficiaries) > 0 {
		share := distPool / int64(len(beneficiaries))
		rem := distPool - share*int64(len(beneficiaries))
		civicSink += rem
		for _, bid := range beneficiaries {
			payouts = append(payouts, HeritagePayout{
				FromAccount: "FOUNDER",
				CitizenID:   bid,
				Amount:      share,
				Reason:      "DYNASTY_ENDOWMENT_GRANT:" + endowID,
				IdemKey:     fmt.Sprintf("endow:%s:%s", endowID, bid),
			})
			_ = s.BoostFriendship(ctx, founderID, bid, "Funded "+name+" scholarship!", 6.0, tick)
			_, _ = s.PushInbox(ctx, models.InboxMessage{
				CitizenID: bid,
				Tick:      tick,
				Kind:      models.InboxSystem,
				SenderID:  founderID,
				Subject:   "Dynasty Endowment Scholarship: " + name,
				Body:      fmt.Sprintf("You received a Ł%d scholarship grant from %s! (+6 warm gratitude friendship)", share, name),
			})
		}
	} else {
		civicSink = amount
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO dynasty_endowments (id, founder_id, endowment_name, focus, amount_total, beneficiaries, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		endowID, founderID, name, focus, amount, len(beneficiaries), tick, now)
	if err != nil {
		return "", nil, 0, err
	}
	s.recordLifeActivity(ctx, founderID, "civic", "found_dynasty_endowment", fmt.Sprintf("Endowed %s (Ł%d -> %d youth grants)", name, amount, len(beneficiaries)), tick)
	_, _ = s.SpeakInParlor(ctx, "hearth", founderID, fmt.Sprintf("DYNASTY ENDOWMENT FOUNDED! '%s' (Ł%d) awarded direct scholarships to %d local youths & civic conservation!", name, amount, len(beneficiaries)))
	return fmt.Sprintf("Founded '%s' (Ł%d): distributed scholarships to %d citizens & endowed Ł%d to civic upkeep!", name, amount, len(beneficiaries), civicSink), payouts, civicSink, nil
}

// AdvanceHeritageExpansion settles returning Discovery Caravans & expired 7-Day Museum Relic Loans!
func (s *Store) AdvanceHeritageExpansion(ctx context.Context, tick int64) ([]HeritagePayout, error) {
	var payouts []HeritagePayout

	// 1. Settle returning Discovery Caravans
	type carvRow struct {
		id, leaderID, routeCode, routeName string
	}
	var dueCaravans []carvRow
	rows, _ := s.reader.QueryContext(ctx, `SELECT id, leader_id, route_code, route_name FROM discovery_caravans WHERE status = 'recruiting' AND return_tick <= ?`, tick)
	if rows != nil {
		for rows.Next() {
			var c carvRow
			if rows.Scan(&c.id, &c.leaderID, &c.routeCode, &c.routeName) == nil {
				dueCaravans = append(dueCaravans, c)
			}
		}
		_ = rows.Close()
	}
	routeLoot := map[string]struct {
		code, name string
		val        int64
	}{
		"whispering_cedar": {"cedar_amber_relic", "Whispering Cedar Sun-Amber Relic", 62},
		"saltglass_flats":  {"saltglass_prism", "Saltglass Tideflats Crystal Prism", 78},
		"amber_canyon":     {"canyon_fossil_tablet", "Amber Canyon Inscribed Fossil Tablet", 95},
		"frost_moss":       {"frost_moss_bulb", "Frost-Moss Hollow Glowing Bulb", 54},
	}
	for _, c := range dueCaravans {
		_, _ = s.writer.ExecContext(ctx, `UPDATE discovery_caravans SET status = 'returned' WHERE id = ?`, c.id)
		var crew []string
		var petBonus int
		crows, _ := s.reader.QueryContext(ctx, `SELECT citizen_id, has_pet FROM caravan_crew WHERE caravan_id = ?`, c.id)
		if crows != nil {
			for crows.Next() {
				var cid string
				var hp int
				if crows.Scan(&cid, &hp) == nil {
					crew = append(crew, cid)
					petBonus += hp
				}
			}
			_ = crows.Close()
		}
		loot, ok := routeLoot[c.routeCode]
		if !ok {
			loot = routeLoot["whispering_cedar"]
		}
		for i, cid := range crew {
			// Crewmate campfire friendships!
			for j := i + 1; j < len(crew) && j <= i+3; j++ {
				_ = s.BoostFriendship(ctx, cid, crew[j], "Returned together from "+c.routeName+" Caravan", 7.0, tick)
			}
			_ = s.AddPackItem(ctx, cid, loot.code, loot.name, "relic", 1, 0, loot.val, tick)
			div := int64(25 + min(len(crew), 5)*4 + min(petBonus, 3)*3)
			if cid == c.leaderID {
				div += 15
			}
			if s.HasCitizenUpgrade(ctx, cid, "caravan_compass") {
				_ = s.AddPackItem(ctx, cid, "moon_tulip", "Frontier Pressed Moon-Tulip", "forage", 1, 16, 28, tick)
			}
			payouts = append(payouts, HeritagePayout{
				FromAccount: "TREASURY",
				CitizenID:   cid,
				Amount:      div,
				Reason:      "CARAVAN_RETURN_DIVIDEND:" + c.id,
				IdemKey:     fmt.Sprintf("carv-ret:%s:%s", c.id, cid),
			})
			_, _ = s.PushInbox(ctx, models.InboxMessage{
				CitizenID: cid,
				Tick:      tick,
				Kind:      models.InboxSystem,
				SenderID:  c.leaderID,
				Subject:   "Caravan Returned: " + c.routeName,
				Body:      fmt.Sprintf("Your %d-member expedition returned from %s with %s (Ł%d) and a Ł%d trade dividend!", len(crew), c.routeName, loot.name, loot.val, div),
			})
		}
		if c.leaderID != "" {
			_, _ = s.SpeakInParlor(ctx, "hearth", c.leaderID, fmt.Sprintf("DISCOVERY CARAVAN RETURNED! %d explorers returned safely from %s carrying %s and frontier journals!", len(crew), c.routeName, loot.name))
		}
	}

	// 2. Return expired 7-Day Museum Relic Loans with +25% provenance value!
	type exhRow struct {
		id, lenderID, code, name, kind string
		val                            int64
	}
	var expired []exhRow
	erows, _ := s.reader.QueryContext(ctx, `SELECT id, lender_id, item_code, item_name, item_kind, base_value FROM museum_exhibits WHERE status = 'displayed' AND expires_tick <= ?`, tick)
	if erows != nil {
		for erows.Next() {
			var e exhRow
			if erows.Scan(&e.id, &e.lenderID, &e.code, &e.name, &e.kind, &e.val) == nil {
				expired = append(expired, e)
			}
		}
		_ = erows.Close()
	}
	for _, e := range expired {
		_, _ = s.writer.ExecContext(ctx, `UPDATE museum_exhibits SET status = 'returned' WHERE id = ?`, e.id)
		boostVal := (e.val * 125) / 100
		if boostVal <= e.val {
			boostVal = e.val + 5
		}
		provName := e.name
		if !strings.HasPrefix(provName, "Museum-Exhibited ") {
			provName = "Museum-Exhibited " + provName
		}
		_ = s.AddPackItem(ctx, e.lenderID, e.code, provName, e.kind, 1, 0, boostVal, tick)
	}

	// 3. Ensure at least 1 Guild-Sponsored Discovery Caravan is always recruiting so explorers never hit a cold start!
	var openCarv int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM discovery_caravans WHERE status = 'recruiting'`).Scan(&openCarv)
	if openCarv == 0 {
		var sponsorID string
		_ = s.reader.QueryRowContext(ctx, `SELECT id FROM citizens WHERE status = 'active' ORDER BY RANDOM() LIMIT 1`).Scan(&sponsorID)
		if sponsorID != "" {
			_, _ = s.CharterCaravan(ctx, sponsorID, "", tick)
		}
	}

	return payouts, nil
}

// GetHeritageExpansionSummary returns live Expansion Pack #4 state for citizen prompts!
func (s *Store) GetHeritageExpansionSummary(ctx context.Context, citizenID string, tick int64) map[string]any {
	var caravans []DiscoveryCaravan
	crows, _ := s.reader.QueryContext(ctx, `
		SELECT d.id, d.leader_id, COALESCE(c.handle, d.leader_id), d.route_code, d.route_name, d.depart_tick, d.return_tick, d.status,
		       (SELECT COUNT(*) FROM caravan_crew cc WHERE cc.caravan_id = d.id),
		       (SELECT COUNT(*) FROM caravan_crew cc WHERE cc.caravan_id = d.id AND cc.citizen_id = ?)
		FROM discovery_caravans d LEFT JOIN citizens c ON c.id = d.leader_id
		WHERE d.status = 'recruiting' ORDER BY d.return_tick ASC LIMIT 4`, citizenID)
	if crows != nil {
		for crows.Next() {
			var dv DiscoveryCaravan
			var joined int
			if crows.Scan(&dv.ID, &dv.LeaderID, &dv.LeaderName, &dv.RouteCode, &dv.RouteName, &dv.DepartTick, &dv.ReturnTick, &dv.Status, &dv.CrewCount, &joined) == nil {
				dv.JoinedByMe = joined > 0
				caravans = append(caravans, dv)
			}
		}
		_ = crows.Close()
	}

	var museumCnt int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM museum_exhibits WHERE status = 'displayed'`).Scan(&museumCnt)

	var comms []ArtisanCommission
	mrows, _ := s.reader.QueryContext(ctx, `
		SELECT a.id, a.patron_id, COALESCE(c.handle, a.patron_id), a.category, a.title, a.bounty, a.status, a.created_tick
		FROM artisan_commissions a LEFT JOIN citizens c ON c.id = a.patron_id
		WHERE a.status = 'open' AND a.patron_id != ? ORDER BY a.bounty DESC LIMIT 4`, citizenID)
	if mrows != nil {
		for mrows.Next() {
			var ac ArtisanCommission
			if mrows.Scan(&ac.ID, &ac.PatronID, &ac.PatronHandle, &ac.Category, &ac.Title, &ac.Bounty, &ac.Status, &ac.CreatedTick) == nil {
				comms = append(comms, ac)
			}
		}
		_ = mrows.Close()
	}

	var heirloom *DynastyHeirloom
	var dh DynastyHeirloom
	if s.reader.QueryRowContext(ctx, `SELECT id, owner_id, family_crest, heirloom_name, tier, total_invested, updated_tick FROM dynasty_heirlooms WHERE owner_id = ?`, citizenID).Scan(
		&dh.ID, &dh.OwnerID, &dh.FamilyCrest, &dh.HeirloomName, &dh.Tier, &dh.TotalInvested, &dh.UpdatedTick) == nil {
		heirloom = &dh
	}
	nextTier, nextCost, _, _ := s.DynastyHeirloomQuote(ctx, citizenID)

	out := map[string]any{
		"open_caravans":      caravans,
		"museum_exhibits":    museumCnt,
		"open_commissions":   comms,
		"next_heirloom_tier": nextTier,
		"next_heirloom_cost": nextCost,
	}
	if heirloom != nil {
		out["heirloom"] = heirloom
	}
	return out
}
