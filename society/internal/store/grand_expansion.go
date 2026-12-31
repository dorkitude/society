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

// --- Expansion Pack #6: Hot-Air Balloon Voyages, Solis River Boat Regattas, Real J2000 Observatory Star Registry,
// Wildlife Sanctuary Nests, Citizen Illustrated Seasonal Almanac & Grand Estate Tea Pavilions ---

type J2000Star struct {
	HRID          string  `json:"hr_id"`
	CatalogName   string  `json:"catalog_name"`
	Constellation string  `json:"constellation"`
	Coords        string  `json:"coords"`
	VMag          float64 `json:"vmag"`
	OwnerID       string  `json:"owner_id,omitempty"`
	Dedication    string  `json:"dedication,omitempty"`
}

type RegattaEntry struct {
	ID         string `json:"id"`
	HeatID     string `json:"heat_id"`
	CitizenID  string `json:"citizen_id"`
	Handle     string `json:"handle,omitempty"`
	BoatName   string `json:"boat_name"`
	SpeedScore int    `json:"speed_score"`
	Cheers     int    `json:"cheers"`
}

type RegattaHeat struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Status        string         `json:"status"` // open | finished
	OpenedTick    int64          `json:"opened_tick"`
	ClosesTick    int64          `json:"closes_tick"`
	WinnerEntryID string         `json:"winner_entry_id"`
	Entries       []RegattaEntry `json:"entries,omitempty"`
}

type AlmanacEdition struct {
	ID           string `json:"id"`
	AuthorID     string `json:"author_id"`
	AuthorHandle string `json:"author_handle,omitempty"`
	Title        string `json:"title"`
	Topic        string `json:"topic"`
	CopiesSold   int    `json:"copies_sold"`
	Tick         int64  `json:"tick"`
}

type EstateFolly struct {
	ID         string `json:"id"`
	OwnerID    string `json:"owner_id"`
	Style      string `json:"style"`
	Name       string `json:"name"`
	TeasHosted int    `json:"teas_hosted"`
	BuiltTick  int64  `json:"built_tick"`
}

var j2000StarSeed = []struct {
	hr, name, con, coords string
	vmag                  float64
}{
	{"HR-7001", "Vega (Alpha Lyrae)", "Lyra", "18h36m56s +38°47'01\"", 0.03},
	{"HR-1708", "Capella (Alpha Aurigae)", "Auriga", "05h16m41s +45°59'53\"", 0.08},
	{"HR-1713", "Rigel (Beta Orionis)", "Orion", "05h14m32s -08°12'06\"", 0.13},
	{"HR-2943", "Procyon (Alpha CMi)", "Canis Minor", "07h39m18s +05°13'30\"", 0.34},
	{"HR-2061", "Betelgeuse (Alpha Orionis)", "Orion", "05h55m10s +07°24'25\"", 0.50},
	{"HR-7557", "Altair (Alpha Aquilae)", "Aquila", "19h50m47s +08°52'06\"", 0.77},
	{"HR-1457", "Aldebaran (Alpha Tauri)", "Taurus", "04h35m55s +16°30'33\"", 0.85},
	{"HR-5056", "Spica (Alpha Virginis)", "Virgo", "13h25m12s -11°09'41\"", 0.97},
	{"HR-6134", "Antares (Alpha Scorpii)", "Scorpius", "16h29m24s -26°25'55\"", 1.06},
	{"HR-2990", "Pollux (Beta Geminorum)", "Gemini", "07h45m19s +28°01'34\"", 1.14},
	{"HR-8728", "Fomalhaut (Alpha PsA)", "Piscis Austrinus", "22h57m39s -29°37'20\"", 1.16},
	{"HR-7924", "Deneb (Alpha Cygni)", "Cygnus", "20h41m26s +45°16'49\"", 1.25},
	{"HR-3982", "Regulus (Alpha Leonis)", "Leo", "10h08m22s +11°58'02\"", 1.35},
	{"HR-2891", "Castor (Alpha Geminorum)", "Gemini", "07h34m36s +31°53'18\"", 1.58},
	{"HR-1790", "Bellatrix (Gamma Orionis)", "Orion", "05h25m08s +06°20'59\"", 1.64},
	{"HR-1791", "Elnath (Beta Tauri)", "Taurus", "05h26m18s +28°36'27\"", 1.65},
	{"HR-1903", "Alnilam (Epsilon Orionis)", "Orion", "05h36m13s -01°12'07\"", 1.69},
	{"HR-1017", "Mirfak (Alpha Persei)", "Perseus", "03h24m19s +49°51'40\"", 1.79},
	{"HR-4905", "Alioth (Epsilon UMa)", "Ursa Major", "12h54m02s +55°57'35\"", 1.77},
	{"HR-4301", "Dubhe (Alpha UMa)", "Ursa Major", "11h03m44s +61°45'03\"", 1.79},
	{"HR-5191", "Alkaid (Eta UMa)", "Ursa Major", "13h47m32s +49°18'48\"", 1.86},
	{"HR-424", "Polaris (Alpha UMi)", "Ursa Minor", "02h31m49s +89°15'51\"", 1.98},
	{"HR-168", "Schedar (Alpha Cas)", "Cassiopeia", "00h40m30s +56°32'14\"", 2.23},
	{"HR-21", "Caph (Beta Cas)", "Cassiopeia", "00h09m11s +59°08'59\"", 2.27},
	{"HR-15", "Alpheratz (Alpha And)", "Andromeda", "00h08m23s +29°05'26\"", 2.06},
	{"HR-617", "Hamal (Alpha Arietis)", "Aries", "02h07m10s +23°27'45\"", 2.00},
	{"HR-936", "Algol (Beta Persei)", "Perseus", "03h08m10s +40°57'20\"", 2.12},
	{"HR-7796", "Sadr (Gamma Cygni)", "Cygnus", "20h22m14s +40°15'24\"", 2.20},
	{"HR-7417", "Albireo (Beta Cygni)", "Cygnus", "19h30m43s +27°57'35\"", 3.08},
	{"HR-5793", "Alphecca (Alpha CrB)", "Corona Borealis", "15h34m41s +26°42'53\"", 2.23},
	{"HR-6556", "Rasalhague (Alpha Oph)", "Ophiuchus", "17h34m56s +12°33'36\"", 2.08},
	{"HR-6705", "Eltanin (Gamma Draconis)", "Draco", "17h56m36s +51°29'20\"", 2.23},
	{"HR-8781", "Markab (Alpha Pegasi)", "Pegasus", "23h04m46s +15°12'19\"", 2.49},
	{"HR-8308", "Enif (Epsilon Pegasi)", "Pegasus", "21h44m11s +09°52'30\"", 2.39},
	{"HR-1165", "Alcyone (Eta Tauri)", "Taurus", "03h47m29s +24°06'18\"", 2.87},
	{"HR-5506", "Izar (Epsilon Bootis)", "Bootes", "14h44m59s +27°04'27\"", 2.37},
	{"HR-4534", "Denebola (Beta Leonis)", "Leo", "11h49m04s +14°34'19\"", 2.14},
	{"HR-3748", "Alphard (Alpha Hydrae)", "Hydra", "09h27m35s -08°39'31\"", 1.98},
	{"HR-8162", "Alderamin (Alpha Cephei)", "Cepheus", "21h18m35s +62°35'08\"", 2.44},
	{"HR-6410", "Sarin (Delta Herculis)", "Hercules", "17h15m02s +24°50'21\"", 3.14},
}

func (s *Store) initGrandExpansionSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS balloon_voyages (
	id           TEXT PRIMARY KEY,
	host_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	passenger_id TEXT NOT NULL DEFAULT '',
	route_name   TEXT NOT NULL,
	cost_lumens  INTEGER NOT NULL DEFAULT 80,
	tick         INTEGER NOT NULL,
	created_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS regatta_heats (
	id              TEXT PRIMARY KEY,
	title           TEXT NOT NULL,
	status          TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'finished')),
	opened_tick     INTEGER NOT NULL,
	closes_tick     INTEGER NOT NULL,
	winner_entry_id TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS regatta_entries (
	id          TEXT PRIMARY KEY,
	heat_id     TEXT NOT NULL REFERENCES regatta_heats(id) ON DELETE CASCADE,
	citizen_id  TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	boat_name   TEXT NOT NULL,
	speed_score INTEGER NOT NULL DEFAULT 50,
	cheers      INTEGER NOT NULL DEFAULT 0,
	tick        INTEGER NOT NULL,
	created_at  TEXT NOT NULL,
	UNIQUE(heat_id, citizen_id)
);

CREATE TABLE IF NOT EXISTS regatta_cheers (
	heat_id  TEXT NOT NULL REFERENCES regatta_heats(id) ON DELETE CASCADE,
	entry_id TEXT NOT NULL REFERENCES regatta_entries(id) ON DELETE CASCADE,
	voter_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick     INTEGER NOT NULL,
	PRIMARY KEY (heat_id, voter_id)
);

CREATE TABLE IF NOT EXISTS j2000_star_registry (
	hr_id          TEXT PRIMARY KEY,
	catalog_name   TEXT NOT NULL,
	constellation  TEXT NOT NULL,
	coords         TEXT NOT NULL,
	vmag           REAL NOT NULL,
	owner_id       TEXT NOT NULL DEFAULT '',
	honoree_id     TEXT NOT NULL DEFAULT '',
	dedication     TEXT NOT NULL DEFAULT '',
	registered_tick INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS wildlife_sanctuary_nests (
	id         TEXT PRIMARY KEY,
	sponsor_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	species    TEXT NOT NULL,
	nickname   TEXT NOT NULL,
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS almanac_editions (
	id          TEXT PRIMARY KEY,
	author_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	title       TEXT NOT NULL,
	topic       TEXT NOT NULL,
	copies_sold INTEGER NOT NULL DEFAULT 0,
	tick        INTEGER NOT NULL,
	created_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS estate_follies (
	id          TEXT PRIMARY KEY,
	owner_id    TEXT UNIQUE NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	style       TEXT NOT NULL,
	name        TEXT NOT NULL,
	teas_hosted INTEGER NOT NULL DEFAULT 0,
	built_tick  INTEGER NOT NULL,
	created_at  TEXT NOT NULL
);
`
	if _, err := s.writer.ExecContext(ctx, ddl); err != nil {
		return err
	}

	for _, st := range j2000StarSeed {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO j2000_star_registry (hr_id, catalog_name, constellation, coords, vmag, owner_id, honoree_id, dedication, registered_tick)
			VALUES (?, ?, ?, ?, ?, '', '', '', 0)`, st.hr, st.name, st.con, st.coords, st.vmag)
	}

	PermanentUpgradeCatalog["cedar_racing_skiff"] = struct {
		Name   string
		Price  int64
		Effect string
	}{Name: "Hand-Carved Cedar Racing Skiff", Price: 145, Effect: "+20 boat speed & pennant glory in Solis River Boat Regattas!"}
	PermanentUpgradeCatalog["brass_printing_press"] = struct {
		Name   string
		Price  int64
		Effect string
	}{Name: "Artisan Brass Printing Press", Price: 175, Effect: "Cuts Illustrated Seasonal Almanac print fee in half (Ł60 -> Ł30)!"}

	extraThrift := map[string]struct {
		Name  string
		Price int64
	}{
		"aerial_watercolor":   {Name: "Aerial Watercolor of Solis Valley", Price: 42},
		"regatta_ribbon":      {Name: "Solis River Regatta Silk Ribbon", Price: 22},
		"silk_regatta_pennant": {Name: "Solis Regatta Champion Silk Pennant", Price: 55},
		"brass_planisphere":   {Name: "Engraved J2000 Brass Planisphere", Price: 65},
		"feather_field_note":  {Name: "Pressed Feather Wildlife Field Note", Price: 26},
	}
	for k, v := range extraThrift {
		ThriftStoreExtraPrices[k] = v
	}

	shopAdditions := []NPCShopItem{
		{Code: "cedar_racing_skiff", ShopName: "Loom & Brass Boutique", Name: "Hand-Carved Cedar Racing Skiff (Permanent +20 River Regatta Speed!)", Category: "upgrade", BasePrice: 145, CurrentPrice: 145, DailyRestock: 2, StockRemaining: 2},
		{Code: "brass_printing_press", ShopName: "Loom & Brass Boutique", Name: "Artisan Brass Printing Press (Permanent 50% Almanac Print Discount!)", Category: "upgrade", BasePrice: 175, CurrentPrice: 175, DailyRestock: 2, StockRemaining: 2},
	}
	for _, it := range shopAdditions {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO npc_shop_items (code, shop_name, name, category, base_price, current_price, daily_restock, stock_remaining, demand_this_tick, total_sold, mood_delta, updated_tick)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, 0, 0)`,
			it.Code, it.ShopName, it.Name, it.Category, it.BasePrice, it.CurrentPrice, it.DailyRestock, it.StockRemaining)
	}
	return nil
}

func (s *Store) EnsureGrandExpansionActive(ctx context.Context, tick int64) {
	var openR int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM regatta_heats WHERE status = 'open'`).Scan(&openR)
	if openR == 0 {
		titles := []string{"Solis Dawn Lantern Regatta", "Willow-Bend Breeze Cup", "Aqueduct Archway Classic", "Starlight Harbor Row-Off"}
		hid := "reg-" + uuid.NewString()[:8]
		_, _ = s.writer.ExecContext(ctx, `
			INSERT INTO regatta_heats (id, title, status, opened_tick, closes_tick, winner_entry_id)
			VALUES (?, ?, 'open', ?, ?, '')`, hid, titles[int(tick/5)%len(titles)], tick, tick+5)
	}
	// Ensure open Regatta has at least 1 Harbor Guild starter skiff so 0-AP cheer_regatta never hits a cold start!
	var openHeatID string
	if s.reader.QueryRowContext(ctx, `SELECT id FROM regatta_heats WHERE status = 'open' LIMIT 1`).Scan(&openHeatID) == nil && openHeatID != "" {
		var entCnt int
		_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM regatta_entries WHERE heat_id = ?`, openHeatID).Scan(&entCnt)
		if entCnt == 0 {
			var skipperID string
			if s.reader.QueryRowContext(ctx, `SELECT id FROM citizens WHERE status = 'active' ORDER BY RANDOM() LIMIT 1`).Scan(&skipperID) == nil && skipperID != "" {
				now := time.Now().UTC().Format(time.RFC3339Nano)
				_, _ = s.writer.ExecContext(ctx, `
					INSERT OR IGNORE INTO regatta_entries (id, heat_id, citizen_id, boat_name, speed_score, cheers, tick, created_at)
					VALUES (?, ?, ?, 'The Solis Dawn', 65, 0, ?, ?)`, "rge-"+uuid.NewString()[:8], openHeatID, skipperID, tick, now)
			}
		}
	}
	var almCnt int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM almanac_editions`).Scan(&almCnt)
	if almCnt == 0 {
		var authorID string
		if s.reader.QueryRowContext(ctx, `SELECT id FROM citizens WHERE status = 'active' ORDER BY age_years DESC LIMIT 1`).Scan(&authorID) == nil && authorID != "" {
			now := time.Now().UTC().Format(time.RFC3339Nano)
			_, _ = s.writer.ExecContext(ctx, `
				INSERT INTO almanac_editions (id, author_id, title, topic, copies_sold, tick, created_at)
				VALUES ('alm-founder-01', ?, 'The Illustrated Seasonal Almanac (Vol. I)', 'Harvests, Tides & Starlight Recipes', 0, ?, ?)`, authorID, tick, now)
		}
	}
}

// 1. CharterBalloonRide (1 AP, Ł80): Sunrise hot-air balloon voyage over Solis Valley with spouse/child/friend!
func (s *Store) CharterBalloonRide(ctx context.Context, hostID, passengerID string, tick int64) (string, error) {
	pid := strings.TrimSpace(passengerID)
	if pid == "" || pid == hostID {
		// Prefer spouse/partner first, else random active citizen
		_ = s.reader.QueryRowContext(ctx, `
			SELECT CASE WHEN citizen_a = ? THEN citizen_b ELSE citizen_a END
			FROM citizen_romances WHERE citizen_a = ? OR citizen_b = ? ORDER BY affection DESC LIMIT 1`, hostID, hostID, hostID).Scan(&pid)
		if pid == "" {
			_ = s.reader.QueryRowContext(ctx, `SELECT id FROM citizens WHERE status = 'active' AND id != ? ORDER BY RANDOM() LIMIT 1`, hostID).Scan(&pid)
		}
	}
	routes := []string{"Solis Aqueduct Dawn Drift", "Cedar Ridge Cloud Panorama", "Lantern Harbor Golden Hour"}
	route := routes[int(tick)%len(routes)]
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO balloon_voyages (id, host_id, passenger_id, route_name, cost_lumens, tick, created_at)
		VALUES (?, ?, ?, ?, 80, ?, ?)`, "bal-"+uuid.NewString()[:8], hostID, pid, route, tick, now)
	if err != nil {
		return "", err
	}
	_ = s.AddPackItem(ctx, hostID, "aerial_watercolor", "Aerial Watercolor of Solis Valley", "keepsake", 1, 0, 42, tick)
	if pid != "" {
		_ = s.BoostFriendship(ctx, hostID, pid, "Shared a sunrise Hot-Air Balloon voyage over "+route, 10.0, tick)
		_, _ = s.PushInbox(ctx, models.InboxMessage{
			CitizenID: pid,
			Tick:      tick,
			Kind:      models.InboxSystem,
			SenderID:  hostID,
			Subject:   "Sunrise Hot-Air Balloon Invitation!",
			Body:      fmt.Sprintf("You soared above the valley on the %s Hot-Air Balloon voyage (+10 warm friendship)!", route),
		})
	}
	s.recordLifeActivity(ctx, hostID, "social", "charter_balloon_ride", "Flew "+route+" Hot-Air Balloon", tick)
	return fmt.Sprintf("Soared over %s in a Scenic Hot-Air Balloon (+10 friendship & Aerial Watercolor keepsake)!", route), nil
}

// 2a. EnterRiverRegatta (1 AP, Ł35): Zero-combat boat regatta where pets ride as First Mates!
func (s *Store) EnterRiverRegatta(ctx context.Context, citizenID, boatName string, tick int64) (string, error) {
	// Ensure an open heat exists without auto-enrolling this very citizen as a starter skiff!
	var openR int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM regatta_heats WHERE status = 'open'`).Scan(&openR)
	if openR == 0 {
		titles := []string{"Solis Dawn Lantern Regatta", "Willow-Bend Breeze Cup", "Aqueduct Archway Classic", "Starlight Harbor Row-Off"}
		hid := "reg-" + uuid.NewString()[:8]
		_, _ = s.writer.ExecContext(ctx, `
			INSERT INTO regatta_heats (id, title, status, opened_tick, closes_tick, winner_entry_id)
			VALUES (?, ?, 'open', ?, ?, '')`, hid, titles[int(tick/5)%len(titles)], tick, tick+5)
	}
	var heatID, title string
	var closes int64
	if err := s.reader.QueryRowContext(ctx, `SELECT id, title, closes_tick FROM regatta_heats WHERE status = 'open' LIMIT 1`).Scan(&heatID, &title, &closes); err != nil {
		return "", err
	}
	var already int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM regatta_entries WHERE heat_id = ? AND citizen_id = ?`, heatID, citizenID).Scan(&already)
	if already > 0 {
		return "", fmt.Errorf("%w: you are already entered in the %s (finishes Day %d)", ErrInvalidInput, title, closes)
	}
	bn := strings.TrimSpace(boatName)
	if bn == "" {
		bn = "The Starlight Skiff"
	}
	speed := 50 + worldRNG(citizenID, tick, "regatta").IntN(40)
	if s.HasCitizenUpgrade(ctx, citizenID, "cedar_racing_skiff") {
		speed += 20
	}
	var hasPet int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizen_pets WHERE owner_id = ?`, citizenID).Scan(&hasPet)
	if hasPet > 0 {
		speed += 8
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO regatta_entries (id, heat_id, citizen_id, boat_name, speed_score, cheers, tick, created_at)
		VALUES (?, ?, ?, ?, ?, 0, ?, ?)`, "rge-"+uuid.NewString()[:8], heatID, citizenID, bn, speed, tick, now)
	if err != nil {
		return "", err
	}
	_ = s.AddPackItem(ctx, citizenID, "regatta_ribbon", "Solis River Regatta Silk Ribbon", "keepsake", 1, 0, 22, tick)
	s.recordLifeActivity(ctx, citizenID, "social", "enter_river_regatta", fmt.Sprintf("Entered '%s' in %s", bn, title), tick)
	return fmt.Sprintf("Launched '%s' into the %s (speed %d)! Earned a Regatta Silk Ribbon; finishes Day %d.", bn, title, speed, closes), nil
}

// 2b. CheerRegatta (0 AP once/Day, 0 Ł!): Cheer a boat in the Solis River Regatta!
func (s *Store) CheerRegatta(ctx context.Context, voterID, entryID string, tick int64) (string, error) {
	s.EnsureGrandExpansionActive(ctx, tick)
	var heatID, title string
	if err := s.reader.QueryRowContext(ctx, `SELECT id, title FROM regatta_heats WHERE status = 'open' LIMIT 1`).Scan(&heatID, &title); err != nil {
		return "", err
	}
	var already int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM regatta_cheers WHERE heat_id = ? AND voter_id = ?`, heatID, voterID).Scan(&already)
	if already > 0 {
		return "", fmt.Errorf("%w: you already cheered in the %s", ErrInvalidInput, title)
	}
	var ent RegattaEntry
	err := s.reader.QueryRowContext(ctx, `SELECT id, heat_id, citizen_id, boat_name, speed_score, cheers FROM regatta_entries WHERE heat_id = ? AND citizen_id != ? ORDER BY cheers ASC, RANDOM() LIMIT 1`, heatID, voterID).Scan(
		&ent.ID, &ent.HeatID, &ent.CitizenID, &ent.BoatName, &ent.SpeedScore, &ent.Cheers)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: no boats from other citizens entered yet — launch yours with enter_river_regatta!", ErrInvalidInput)
	}
	if err != nil {
		return "", err
	}
	_, err = s.writer.ExecContext(ctx, `INSERT INTO regatta_cheers (heat_id, entry_id, voter_id, tick) VALUES (?, ?, ?, ?)`, heatID, ent.ID, voterID, tick)
	if err != nil {
		return "", err
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE regatta_entries SET cheers = cheers + 1 WHERE id = ?`, ent.ID)
	_ = s.BoostFriendship(ctx, voterID, ent.CitizenID, "Cheered '"+ent.BoatName+"' at the "+title, 4.0, tick)
	s.recordLifeActivity(ctx, voterID, "social", "cheer_regatta", "Cheered '"+ent.BoatName+"' in "+title, tick)
	return fmt.Sprintf("Cheered '%s' along the Solis riverbank (%s, +4 friendship)!", ent.BoatName, title), nil
}

// 3. RegisterJ2000Star (0 AP once/Day, Ł140 pure luxury sink!): Claim a unique real J2000 star deed!
func (s *Store) RegisterJ2000Star(ctx context.Context, ownerID, honoreeID, dedication string, tick int64) (J2000Star, error) {
	var st J2000Star
	err := s.reader.QueryRowContext(ctx, `SELECT hr_id, catalog_name, constellation, coords, vmag FROM j2000_star_registry WHERE owner_id = '' ORDER BY vmag ASC LIMIT 1`).Scan(
		&st.HRID, &st.CatalogName, &st.Constellation, &st.Coords, &st.VMag)
	if errors.Is(err, sql.ErrNoRows) {
		return st, fmt.Errorf("%w: all 40 bright J2000 observatory stars have been dedicated!", ErrInvalidInput)
	}
	if err != nil {
		return st, err
	}
	ded := strings.TrimSpace(dedication)
	if ded == "" {
		ded = "Star of the City Fellowship"
	}
	hon := strings.TrimSpace(honoreeID)
	if hon == "" || hon == ownerID {
		_ = s.reader.QueryRowContext(ctx, `
			SELECT CASE WHEN citizen_a = ? THEN citizen_b ELSE citizen_a END
			FROM citizen_romances WHERE citizen_a = ? OR citizen_b = ? ORDER BY affection DESC LIMIT 1`, ownerID, ownerID, ownerID).Scan(&hon)
	}
	res, err := s.writer.ExecContext(ctx, `
		UPDATE j2000_star_registry SET owner_id = ?, honoree_id = ?, dedication = ?, registered_tick = ?
		WHERE hr_id = ? AND owner_id = ''`, ownerID, hon, ded, tick, st.HRID)
	if err != nil {
		return st, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return st, fmt.Errorf("%w: star %s was just claimed by another citizen", ErrInvalidInput, st.HRID)
	}
	st.OwnerID = ownerID
	st.Dedication = ded
	_ = s.AddPackItem(ctx, ownerID, "brass_planisphere", "Planisphere Deed: "+st.CatalogName, "keepsake", 1, 0, 65, tick)
	if hon != "" && hon != ownerID {
		_ = s.BoostFriendship(ctx, ownerID, hon, "Dedicated J2000 star "+st.CatalogName+" ('"+ded+"')", 12.0, tick)
		_, _ = s.PushInbox(ctx, models.InboxMessage{
			CitizenID: hon,
			Tick:      tick,
			Kind:      models.InboxSystem,
			SenderID:  ownerID,
			Subject:   "A Real J2000 Star Was Named in Your Honor!",
			Body:      fmt.Sprintf("At the Grand Observatory, %s (%s, mag %.2f) was dedicated to you as '%s' (+12 warm bond)!", st.CatalogName, st.Coords, st.VMag, ded),
		})
	}
	s.recordLifeActivity(ctx, ownerID, "culture", "register_j2000_star", fmt.Sprintf("Dedicated %s (%s): %s", st.CatalogName, st.Coords, ded), tick)
	_, _ = s.SpeakInParlor(ctx, "hearth", ownerID, fmt.Sprintf("OBSERVATORY STAR DEED! %s (%s, mag %.2f in %s) has been permanently dedicated as '%s'!", st.CatalogName, st.Coords, st.VMag, st.Constellation, ded))
	return st, nil
}

// 4. SponsorSanctuary (1 AP, Ł45): Sponsor a native wildlife sanctuary nest/birdhouse!
func (s *Store) SponsorSanctuary(ctx context.Context, sponsorID, species, nickname string, tick int64) (string, error) {
	sp := strings.TrimSpace(species)
	if sp == "" {
		opts := []string{"Solis Indigo Kingfisher", "Meadow Barn Owl", "Riverbank Otter", "Cedar Crowned Crane", "Hedgerow Silver Wren"}
		sp = opts[worldRNG(sponsorID, tick, "sanctuary").IntN(len(opts))]
	}
	nn := strings.TrimSpace(nickname)
	if nn == "" {
		nn = "Pip"
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO wildlife_sanctuary_nests (id, sponsor_id, species, nickname, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, "sanc-"+uuid.NewString()[:8], sponsorID, sp, nn, tick, now)
	if err != nil {
		return "", err
	}
	_ = s.AddPackItem(ctx, sponsorID, "feather_field_note", "Pressed Feather Note: "+sp, "keepsake", 1, 0, 26, tick)
	s.recordLifeActivity(ctx, sponsorID, "homestead", "sponsor_sanctuary", fmt.Sprintf("Sponsored %s sanctuary nest ('%s')", sp, nn), tick)
	return fmt.Sprintf("Sponsored a %s sanctuary nest nicknamed '%s' (+Pressed Feather Field Note & boardwalk plaque)!", sp, nn), nil
}

// 5a. PublishAlmanac (1 AP, Ł60 or Ł30 with brass_printing_press): Print an Illustrated Seasonal Almanac!
func (s *Store) PublishAlmanac(ctx context.Context, authorID, title, topic string, tick int64) (AlmanacEdition, bool, error) {
	hasPress := s.HasCitizenUpgrade(ctx, authorID, "brass_printing_press")
	if strings.TrimSpace(title) == "" {
		title = fmt.Sprintf("Illustrated Almanac of the City — Day %d Edition", tick)
	}
	if strings.TrimSpace(topic) == "" {
		topic = "Botanical Hybrids, Sky Charts & Cozy Recipes"
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	ed := AlmanacEdition{
		ID:       "alm-" + uuid.NewString()[:8],
		AuthorID: authorID,
		Title:    strings.TrimSpace(title),
		Topic:    strings.TrimSpace(topic),
		Tick:     tick,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO almanac_editions (id, author_id, title, topic, copies_sold, tick, created_at)
		VALUES (?, ?, ?, ?, 0, ?, ?)`, ed.ID, ed.AuthorID, ed.Title, ed.Topic, ed.Tick, now)
	if err != nil {
		return ed, hasPress, err
	}
	s.recordLifeActivity(ctx, authorID, "culture", "publish_almanac", "Printed '"+ed.Title+"'", tick)
	return ed, hasPress, nil
}

// 5b. PickAlmanac & RecordAlmanacPurchase (0 AP once/Day, Ł18: Ł12 burns to Treasury press upkeep + Ł6 author royalty!)
func (s *Store) PickAlmanac(ctx context.Context, buyerID string) (AlmanacEdition, error) {
	var ed AlmanacEdition
	err := s.reader.QueryRowContext(ctx, `
		SELECT a.id, a.author_id, COALESCE(c.handle, a.author_id), a.title, a.topic, a.copies_sold, a.tick
		FROM almanac_editions a LEFT JOIN citizens c ON c.id = a.author_id
		WHERE a.author_id != ? ORDER BY a.tick DESC, RANDOM() LIMIT 1`, buyerID).Scan(
		&ed.ID, &ed.AuthorID, &ed.AuthorHandle, &ed.Title, &ed.Topic, &ed.CopiesSold, &ed.Tick)
	if errors.Is(err, sql.ErrNoRows) {
		return ed, fmt.Errorf("%w: no citizen almanac editions available yet — print one via publish_almanac!", ErrInvalidInput)
	}
	return ed, err
}

func (s *Store) RecordAlmanacPurchase(ctx context.Context, edID, buyerID string, tick int64) (AlmanacEdition, error) {
	var ed AlmanacEdition
	err := s.reader.QueryRowContext(ctx, `SELECT id, author_id, title, topic, copies_sold, tick FROM almanac_editions WHERE id = ?`, edID).Scan(
		&ed.ID, &ed.AuthorID, &ed.Title, &ed.Topic, &ed.CopiesSold, &ed.Tick)
	if err != nil {
		return ed, err
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE almanac_editions SET copies_sold = copies_sold + 1 WHERE id = ?`, edID)
	_ = s.BoostFriendship(ctx, buyerID, ed.AuthorID, "Read '"+ed.Title+"'", 4.0, tick)
	s.recordLifeActivity(ctx, buyerID, "culture", "buy_almanac", "Collected '"+ed.Title+"'", tick)
	ed.CopiesSold++
	return ed, nil
}

// 6a. BuildEstateFolly (1 AP, Ł220 luxury sink!): Commission a permanent Estate Tea Pavilion / Architectural Folly!
func (s *Store) BuildEstateFolly(ctx context.Context, ownerID, style, name string, tick int64) (EstateFolly, error) {
	var exists int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM estate_follies WHERE owner_id = ?`, ownerID).Scan(&exists)
	if exists > 0 {
		return EstateFolly{}, fmt.Errorf("%w: you already own a Grand Estate Tea Pavilion — host friends inside at 0 AP with host_pavilion_tea!", ErrInvalidInput)
	}
	st := strings.TrimSpace(style)
	if st == "" {
		st = "Wisteria Moon-Viewing Gazebo"
	}
	nm := strings.TrimSpace(name)
	if nm == "" {
		nm = "Solis Starlight Tea Pavilion"
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	ef := EstateFolly{
		ID:        "folly-" + uuid.NewString()[:8],
		OwnerID:   ownerID,
		Style:     st,
		Name:      nm,
		BuiltTick: tick,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO estate_follies (id, owner_id, style, name, teas_hosted, built_tick, created_at)
		VALUES (?, ?, ?, ?, 0, ?, ?)`, ef.ID, ef.OwnerID, ef.Style, ef.Name, ef.BuiltTick, now)
	if err != nil {
		return ef, err
	}
	s.recordLifeActivity(ctx, ownerID, "family", "build_estate_folly", fmt.Sprintf("Commissioned %s (%s)", ef.Name, ef.Style), tick)
	_, _ = s.SpeakInParlor(ctx, "hearth", ownerID, fmt.Sprintf("ESTATE PAVILION COMPLETED! '%s' (%s) now graces the city — neighbors are welcome for afternoon tea!", ef.Name, ef.Style))
	return ef, nil
}

// 6b. HostPavilionTea (0 AP once/Day, Ł30 luxury tea hamper): Invite 3 neighbors to your Estate Pavilion!
func (s *Store) HostPavilionTea(ctx context.Context, ownerID string, tick int64) (string, error) {
	var id, name string
	err := s.reader.QueryRowContext(ctx, `SELECT id, name FROM estate_follies WHERE owner_id = ?`, ownerID).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: build an Estate Tea Pavilion first via build_estate_folly (1 AP, Ł220)", ErrInvalidInput)
	}
	if err != nil {
		return "", err
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE estate_follies SET teas_hosted = teas_hosted + 1 WHERE id = ?`, id)
	rows, _ := s.reader.QueryContext(ctx, `SELECT id FROM citizens WHERE status = 'active' AND id != ? ORDER BY RANDOM() LIMIT 3`, ownerID)
	if rows != nil {
		for rows.Next() {
			var peer string
			if rows.Scan(&peer) == nil && peer != "" {
				_ = s.BoostFriendship(ctx, ownerID, peer, "Afternoon tea at "+name, 7.0, tick)
			}
		}
		_ = rows.Close()
	}
	_, _ = s.RecordMeal(ctx, ownerID, "pavilion_tea", "Rare Loose-Leaf Pavilion Tea & Pastries", 30, "", 22, "Hosted at "+name, tick)
	s.recordLifeActivity(ctx, ownerID, "social", "host_pavilion_tea", "Hosted afternoon tea at "+name, tick)
	return fmt.Sprintf("Hosted a serene afternoon tea at %s (+7 friendship with 3 neighbors & warm tea service)!", name), nil
}

// AdvanceGrandExpansion settles Solis River Regatta heats every 5 ticks!
func (s *Store) AdvanceGrandExpansion(ctx context.Context, tick int64) error {
	s.EnsureGrandExpansionActive(ctx, tick)
	var rID, title string
	var closes int64
	if s.reader.QueryRowContext(ctx, `SELECT id, title, closes_tick FROM regatta_heats WHERE status = 'open' AND closes_tick <= ? LIMIT 1`, tick).Scan(&rID, &title, &closes) == nil {
		var win RegattaEntry
		err := s.reader.QueryRowContext(ctx, `
			SELECT id, heat_id, citizen_id, boat_name, speed_score, cheers
			FROM regatta_entries WHERE heat_id = ?
			ORDER BY (speed_score + cheers * 8) DESC, created_at ASC LIMIT 1`, rID).Scan(
			&win.ID, &win.HeatID, &win.CitizenID, &win.BoatName, &win.SpeedScore, &win.Cheers)
		if err == nil && win.ID != "" {
			_, _ = s.writer.ExecContext(ctx, `UPDATE regatta_heats SET status = 'finished', winner_entry_id = ? WHERE id = ?`, win.ID, rID)
			_ = s.AddPackItem(ctx, win.CitizenID, "silk_regatta_pennant", "Solis Regatta Champion Silk Pennant", "keepsake", 1, 0, 55, tick)
			_, _ = s.SpeakInParlor(ctx, "hearth", win.CitizenID, fmt.Sprintf("SOLIS RIVER REGATTA CHAMPION (%s)! '%s' glided across the finish line with %d riverbank cheers (+Silk Regatta Pennant)!", title, win.BoatName, win.Cheers))
			s.EnsureGrandExpansionActive(ctx, tick)
		} else {
			_, _ = s.writer.ExecContext(ctx, `UPDATE regatta_heats SET closes_tick = ? WHERE id = ?`, tick+4, rID)
		}
	}
	return nil
}

// GetGrandExpansionSummary returns live Expansion Pack #6 state for citizen prompts!
func (s *Store) GetGrandExpansionSummary(ctx context.Context, citizenID string, tick int64) map[string]any {
	s.EnsureGrandExpansionActive(ctx, tick)
	var openStars int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM j2000_star_registry WHERE owner_id = ''`).Scan(&openStars)
	var nextStarName string
	_ = s.reader.QueryRowContext(ctx, `SELECT catalog_name FROM j2000_star_registry WHERE owner_id = '' ORDER BY vmag ASC LIMIT 1`).Scan(&nextStarName)
	var almanacCount int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM almanac_editions`).Scan(&almanacCount)
	var hasFolly int
	var follyName string
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(name), '') FROM estate_follies WHERE owner_id = ?`, citizenID).Scan(&hasFolly, &follyName)

	var heat RegattaHeat
	hasHeat := s.reader.QueryRowContext(ctx, `SELECT id, title, status, opened_tick, closes_tick, winner_entry_id FROM regatta_heats WHERE status = 'open' LIMIT 1`).Scan(
		&heat.ID, &heat.Title, &heat.Status, &heat.OpenedTick, &heat.ClosesTick, &heat.WinnerEntryID) == nil
	if hasHeat {
		rows, _ := s.reader.QueryContext(ctx, `
			SELECT e.id, e.heat_id, e.citizen_id, COALESCE(c.handle, e.citizen_id), e.boat_name, e.speed_score, e.cheers
			FROM regatta_entries e LEFT JOIN citizens c ON c.id = e.citizen_id
			WHERE e.heat_id = ? ORDER BY e.cheers DESC, e.speed_score DESC LIMIT 4`, heat.ID)
		if rows != nil {
			for rows.Next() {
				var ent RegattaEntry
				if rows.Scan(&ent.ID, &ent.HeatID, &ent.CitizenID, &ent.Handle, &ent.BoatName, &ent.SpeedScore, &ent.Cheers) == nil {
					heat.Entries = append(heat.Entries, ent)
				}
			}
			_ = rows.Close()
		}
	}

	out := map[string]any{
		"open_j2000_stars": openStars,
		"next_j2000_star":  nextStarName,
		"almanac_count":    almanacCount,
		"has_folly":        hasFolly > 0,
		"folly_name":       follyName,
	}
	if hasHeat {
		out["regatta"] = heat
	}
	return out
}
