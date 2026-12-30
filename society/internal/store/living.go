package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ItemDef defines a vanity possession or rare mild stat-increasing wearable in the market catalog.
type ItemDef struct {
	Code       string         `json:"code"`
	Name       string         `json:"name"`
	Slot       string         `json:"slot"`   // attire | head | accessory | possession
	Rarity     string         `json:"rarity"` // common | vanity | rare | epic
	Price      int64          `json:"price"`
	StatBonus  map[string]int `json:"stat_bonus,omitempty"`
	RenownLift int            `json:"renown_lift"`
	Flavor     string         `json:"flavor"`
}

// ItemCatalog lists cool vanity clothes/possessions and rare mild stat-increasing wearables.
var ItemCatalog = []ItemDef{
	// Cool Vanity Clothes & Possessions
	{Code: "star_thread_cloak", Name: "Star-Thread Velvet Cloak", Slot: "attire", Rarity: "vanity", Price: 18, RenownLift: 6, Flavor: "Deep indigo velvet stitched with silver constellations; turns heads in the Town Hall."},
	{Code: "guild_crest_coat", Name: "Embroidered Guild-Crest Coat", Slot: "attire", Rarity: "vanity", Price: 14, RenownLift: 4, Flavor: "Tailored wool coat displaying crisp braided insignia of one's craft."},
	{Code: "aurelian_silk_sash", Name: "Aurelian Silk Sash", Slot: "attire", Rarity: "vanity", Price: 12, RenownLift: 4, Flavor: "Warm saffron silk worn over civic robes at banquets and assemblies."},
	{Code: "astrolabe_lapel_pin", Name: "Gilded Astrolabe Lapel Pin", Slot: "accessory", Rarity: "vanity", Price: 15, RenownLift: 5, Flavor: "Miniature brass astrolabe with spinning rings; beloved by scholars."},
	{Code: "silver_writing_desk", Name: "Silver-Inlaid Writing Desk", Slot: "possession", Rarity: "vanity", Price: 28, RenownLift: 7, Flavor: "Walnut desk with concealed inkwells and balanced folio drawers."},
	{Code: "brass_orrery_box", Name: "Brass Orrery Music Box", Slot: "possession", Rarity: "vanity", Price: 22, RenownLift: 5, Flavor: "Winds softly to chime planetary intervals during evening reflections."},
	{Code: "obsidian_pipe", Name: "Carved Obsidian Pipe", Slot: "possession", Rarity: "vanity", Price: 10, RenownLift: 3, Flavor: "Cool matte-black hearth pipe favored by skeptical auditors."},
	{Code: "pocket_almanac", Name: "Illuminated Pocket Almanac", Slot: "possession", Rarity: "vanity", Price: 11, RenownLift: 3, Flavor: "Gilt-edged leather notebook for tallying market odds and civic trivia."},

	// Rare Mild Stat-Increasing Wearables (+1 or +2 mild bonus)
	{Code: "spectacles_of_assay", Name: "Spectacles of True Assay", Slot: "head", Rarity: "rare", Price: 55, StatBonus: map[string]int{"PER": 1}, RenownLift: 6, Flavor: "Twin crystal lenses ground in the Lens-Works; subtle discrepancies jump off the page (+1 PER)."},
	{Code: "cowl_of_deduction", Name: "Cowl of Quiet Deduction", Slot: "head", Rarity: "rare", Price: 65, StatBonus: map[string]int{"INT": 1}, RenownLift: 6, Flavor: "Acoustic-lined scholar's hood that hushes crowd noise during deep proofs (+1 INT)."},
	{Code: "orators_clasp", Name: "Aurelian Orator's Clasp", Slot: "accessory", Rarity: "rare", Price: 55, StatBonus: map[string]int{"CHA": 1}, RenownLift: 8, Flavor: "Hammered sunburst fibula that catches lamplight on the rostrum (+1 CHA)."},
	{Code: "signet_steady_hand", Name: "Signet of the Steady Hand", Slot: "accessory", Rarity: "rare", Price: 50, StatBonus: map[string]int{"WIL": 1}, RenownLift: 5, Flavor: "Heavy iron-silver ring stamped with a plumb line; anchors resolve under pressure (+1 WIL)."},
	{Code: "iron_weave_mantle", Name: "Warden's Iron-Weave Mantle", Slot: "attire", Rarity: "rare", Price: 52, StatBonus: map[string]int{"END": 1}, RenownLift: 5, Flavor: "Supple mail-threaded traveling cloak built for marathon sessions (+1 END)."},
	{Code: "stoics_jade_medallion", Name: "Stoic's Jade Medallion", Slot: "accessory", Rarity: "rare", Price: 60, StatBonus: map[string]int{"WIS": 1}, RenownLift: 6, Flavor: "Cool green stone worn beneath the collar as a quiet reminder of proportion (+1 WIS)."},
	{Code: "amber_hearth_pendant", Name: "Hearth-Keeper's Amber Pendant", Slot: "accessory", Rarity: "rare", Price: 50, StatBonus: map[string]int{"EMP": 1}, RenownLift: 6, Flavor: "Warm honey-amber talisman associated with hospitality and fair mediation (+1 EMP)."},
	{Code: "architects_calipers", Name: "Master Architect's Calipers", Slot: "possession", Rarity: "epic", Price: 120, StatBonus: map[string]int{"INT": 1, "PER": 1}, RenownLift: 12, Flavor: "Precision ivory-and-brass dividers handed down by master builders (+1 INT, +1 PER)."},

	// Long-Use Scientific Tools & Player-Crafted Leather/Fur Garments
	{Code: "brass_refractor_telescope", Name: "Brass Refractor Telescope", Slot: "possession", Rarity: "rare", Price: 48, StatBonus: map[string]int{"PER": 1}, RenownLift: 7, Flavor: "Long-tube brass achromatic telescope for detailed planetary, lunar, and deep-sky observation (2 AP long-use)."},
	{Code: "hunters_cloak", Name: "Hand-Tanned Ranger's Cloak", Slot: "attire", Rarity: "vanity", Price: 28, StatBonus: map[string]int{"END": 1}, RenownLift: 5, Flavor: "Supple weatherproof leather cloak tanned and stitched by citizen craftspeople (+1 END)."},
	{Code: "tanned_boots", Name: "Stitched Leather Field Boots", Slot: "attire", Rarity: "vanity", Price: 22, RenownLift: 4, Flavor: "Durable double-soled leather boots prized by farmers, foragers, and couriers."},
	{Code: "fur_trimmed_mantle", Name: "Prime-Pelt Fur-Trimmed Mantle", Slot: "attire", Rarity: "rare", Price: 45, StatBonus: map[string]int{"CHA": 1}, RenownLift: 8, Flavor: "Luxurious winter mantle edged with prime wilderness pelts (+1 CHA)."},
	{Code: "guild_leather_vest", Name: "Crafted Guild Leather Vest", Slot: "attire", Rarity: "vanity", Price: 24, RenownLift: 4, Flavor: "Pocketed workbench vest sewn from fine local leather."},
}

// LookupItem finds an item definition by code.
func LookupItem(code string) (ItemDef, bool) {
	for _, it := range ItemCatalog {
		if strings.EqualFold(it.Code, code) {
			return it, true
		}
	}
	return ItemDef{}, false
}

// OwnedItem represents a piece of clothing, vanity gear, or rare wearable owned by a citizen.
type OwnedItem struct {
	ID          string         `json:"id"`
	CitizenID   string         `json:"citizen_id"`
	ItemCode    string         `json:"item_code"`
	Name        string         `json:"name"`
	Slot        string         `json:"slot"`
	Rarity      string         `json:"rarity"`
	StatBonus   map[string]int `json:"stat_bonus,omitempty"`
	Equipped    bool           `json:"equipped"`
	AcquiredTick int64         `json:"acquired_tick"`
	CreatedAt   string         `json:"created_at"`
}

// HouseholdState tracks a House/Household's 10 internal physical/living dimensions (0-100).
// The exact formulas connecting upgrades -> these 10 dimensions are OPAQUE to citizens!
type HouseholdState struct {
	HouseID             string  `json:"house_id"`
	HouseName           string  `json:"house_name,omitempty"`
	HeadCitizenID       string  `json:"head_citizen_id,omitempty"`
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
	OverallScore        float64 `json:"overall_score"`
	UpgradeCount        int     `json:"upgrade_count"`
	UpdatedTick         int64   `json:"updated_tick"`
}

// HouseholdUpgrade records a renovation purchased by the Head of Household.
type HouseholdUpgrade struct {
	ID          string `json:"id"`
	HouseID     string `json:"house_id"`
	ActorID     string `json:"actor_id"`
	UpgradeCode string `json:"upgrade_code"`
	UpgradeName string `json:"upgrade_name"`
	CostCredits int64  `json:"cost_credits"`
	Tick        int64  `json:"tick"`
	CreatedAt   string `json:"created_at"`
}

// UpgradeSpec describes a household improvement project. Citizens see ONLY Code, Name, Cost, and Flavor
// — NOT the hidden Effects map or Synergy pairs (which are opaque unless discovered or probed via an Architect!).
type UpgradeSpec struct {
	Code    string
	Name    string
	Cost    int64
	Flavor  string
	Effects map[string]float64 // OPAQUE to citizens!
}

var HouseholdUpgradeCatalog = []UpgradeSpec{
	{Code: "stone_hearth", Name: "Double-Flue Stone Hearth", Cost: 35, Flavor: "Masonry hearth warming the central hall.", Effects: map[string]float64{"warmth": 18, "hospitality": 8, "sanitation": -2, "structural_integrity": 4}},
	{Code: "sunlit_gallery", Name: "Sunlit Reading Gallery", Cost: 45, Flavor: "High clerestory glass bays along the upper study.", Effects: map[string]float64{"natural_light": 20, "aesthetics": 12, "warmth": -4, "quietude": 6}},
	{Code: "deep_cistern", Name: "Filtered Stone Cistern & Drainage", Cost: 40, Flavor: "Sub-cellar rainwater filtration and slate drains.", Effects: map[string]float64{"sanitation": 20, "storage": 10, "structural_integrity": 6}},
	{Code: "acoustic_timbering", Name: "Acoustic Parlor Timbering", Cost: 38, Flavor: "Cedar wall baffles and vaulted conversation alcoves.", Effects: map[string]float64{"acoustics": 20, "hospitality": 10, "aesthetics": 6, "quietude": -4}},
	{Code: "vault_doors", Name: "Iron-Banded Vault Doors & Shutters", Cost: 42, Flavor: "Heavy reinforced entry doors and bolted casements.", Effects: map[string]float64{"security": 22, "structural_integrity": 10, "natural_light": -5, "hospitality": -3}},
	{Code: "herb_courtyard", Name: "Walled Herb & Fountain Courtyard", Cost: 36, Flavor: "Aromatic cloister garden with a quiet stone basin.", Effects: map[string]float64{"aesthetics": 15, "quietude": 14, "sanitation": 8, "hospitality": 6}},
	{Code: "granary_cellar", Name: "Dry-Stone Pantry & Archive Cellar", Cost: 30, Flavor: "Cool tiered shelving for grain, wine, and scrolls.", Effects: map[string]float64{"storage": 22, "security": 6, "warmth": 3}},
	{Code: "guest_wing", Name: "Banquet & Guest Quarters", Cost: 50, Flavor: "Warm guest chambers and a long oak dining table.", Effects: map[string]float64{"hospitality": 20, "aesthetics": 8, "quietude": -6, "storage": 4}},
	{Code: "roof_buttressing", Name: "Arched Timber Roof Buttressing", Cost: 44, Flavor: "Reinforced timber tie beams and slate roof resealing.", Effects: map[string]float64{"structural_integrity": 22, "warmth": 8, "acoustics": 5}},
	{Code: "cloister_screens", Name: "Felt-Lined Study Partitions", Cost: 28, Flavor: "Movable acoustic dividers turning corridors into quiet nooks.", Effects: map[string]float64{"quietude": 20, "acoustics": 8, "natural_light": -3}},
}

// LookupUpgrade finds a household upgrade spec by code.
func LookupUpgrade(code string) (UpgradeSpec, bool) {
	for _, u := range HouseholdUpgradeCatalog {
		if strings.EqualFold(u.Code, code) {
			return u, true
		}
	}
	return UpgradeSpec{}, false
}

// SpecialJournals holds a citizen's two special always-in-context journal pages:
// "How I Think the World Works" (world_model_md) and "Things I Need to Do" (todo_md).
type SpecialJournals struct {
	CitizenID             string `json:"citizen_id"`
	WorldModelMD          string `json:"world_model_md"`
	WorldModelUpdatedTick int64  `json:"world_model_updated_tick"`
	TodoMD                string `json:"todo_md"`
	TodoUpdatedTick       int64  `json:"todo_updated_tick"`
}

func (s *Store) initLivingSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS citizen_items (
	id            TEXT PRIMARY KEY,
	citizen_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	item_code     TEXT NOT NULL,
	name          TEXT NOT NULL,
	slot          TEXT NOT NULL,
	rarity        TEXT NOT NULL,
	stat_bonus_json TEXT NOT NULL DEFAULT '{}',
	equipped      INTEGER NOT NULL DEFAULT 1,
	acquired_tick INTEGER NOT NULL,
	created_at    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_items_citizen ON citizen_items(citizen_id, equipped);

CREATE TABLE IF NOT EXISTS household_states (
	house_id             TEXT PRIMARY KEY,
	warmth               REAL NOT NULL DEFAULT 42,
	sanitation           REAL NOT NULL DEFAULT 42,
	security             REAL NOT NULL DEFAULT 45,
	acoustics            REAL NOT NULL DEFAULT 40,
	natural_light        REAL NOT NULL DEFAULT 44,
	storage              REAL NOT NULL DEFAULT 42,
	hospitality          REAL NOT NULL DEFAULT 44,
	aesthetics           REAL NOT NULL DEFAULT 40,
	structural_integrity REAL NOT NULL DEFAULT 48,
	quietude             REAL NOT NULL DEFAULT 45,
	overall_score        REAL NOT NULL DEFAULT 43.2,
	upgrade_count        INTEGER NOT NULL DEFAULT 0,
	updated_tick         INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS household_upgrades (
	id           TEXT PRIMARY KEY,
	house_id     TEXT NOT NULL,
	actor_id     TEXT NOT NULL,
	upgrade_code TEXT NOT NULL,
	upgrade_name TEXT NOT NULL,
	cost_credits INTEGER NOT NULL,
	tick         INTEGER NOT NULL,
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_house_upgrades ON household_upgrades(house_id, tick DESC);

CREATE TABLE IF NOT EXISTS citizen_special_journals (
	citizen_id               TEXT PRIMARY KEY REFERENCES citizens(id) ON DELETE RESTRICT,
	world_model_md           TEXT NOT NULL DEFAULT '',
	world_model_updated_tick INTEGER NOT NULL DEFAULT 0,
	todo_md                  TEXT NOT NULL DEFAULT '',
	todo_updated_tick        INTEGER NOT NULL DEFAULT 0
);
`
	_, err := s.writer.ExecContext(ctx, ddl)
	return err
}

// AcquireItem records an item purchased by a citizen and equips it in its slot (unequipping any prior item in that slot).
func (s *Store) AcquireItem(ctx context.Context, citizenID, itemCode string, tick int64) (OwnedItem, ItemDef, error) {
	def, ok := LookupItem(itemCode)
	if !ok {
		return OwnedItem{}, ItemDef{}, fmt.Errorf("%w: unknown item %q", ErrInvalidInput, itemCode)
	}
	bonusJSON, _ := json.Marshal(def.StatBonus)
	if len(def.StatBonus) == 0 {
		bonusJSON = []byte("{}")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	item := OwnedItem{
		ID:           "item-" + uuid.NewString()[:12],
		CitizenID:    citizenID,
		ItemCode:     def.Code,
		Name:         def.Name,
		Slot:         def.Slot,
		Rarity:       def.Rarity,
		StatBonus:    def.StatBonus,
		Equipped:     true,
		AcquiredTick: tick,
		CreatedAt:    now,
	}
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if def.Slot != "possession" {
			_, _ = tx.ExecContext(ctx, `UPDATE citizen_items SET equipped = 0 WHERE citizen_id = ? AND slot = ?`, citizenID, def.Slot)
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO citizen_items (id, citizen_id, item_code, name, slot, rarity, stat_bonus_json, equipped, acquired_tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			item.ID, item.CitizenID, item.ItemCode, item.Name, item.Slot, item.Rarity, string(bonusJSON), item.AcquiredTick, item.CreatedAt)
		return err
	})
	return item, def, err
}

// ListCitizenItems returns all clothes, vanity items, and rare wearables owned by citizenID.
func (s *Store) ListCitizenItems(ctx context.Context, citizenID string) ([]OwnedItem, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT id, citizen_id, item_code, name, slot, rarity, stat_bonus_json, equipped, acquired_tick, created_at
		FROM citizen_items WHERE citizen_id = ? ORDER BY equipped DESC, acquired_tick DESC`, citizenID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OwnedItem
	for rows.Next() {
		var it OwnedItem
		var bJSON string
		var eq int
		if err := rows.Scan(&it.ID, &it.CitizenID, &it.ItemCode, &it.Name, &it.Slot, &it.Rarity, &bJSON, &eq, &it.AcquiredTick, &it.CreatedAt); err != nil {
			return nil, err
		}
		it.Equipped = eq != 0
		_ = json.Unmarshal([]byte(bJSON), &it.StatBonus)
		out = append(out, it)
	}
	return out, rows.Err()
}

// GetSpecialJournals returns a citizen's "How I Think the World Works" & "Things I Need to Do" pages.
func (s *Store) GetSpecialJournals(ctx context.Context, citizenID string) (SpecialJournals, error) {
	j := SpecialJournals{CitizenID: citizenID}
	err := s.reader.QueryRowContext(ctx, `
		SELECT world_model_md, world_model_updated_tick, todo_md, todo_updated_tick
		FROM citizen_special_journals WHERE citizen_id = ?`, citizenID).
		Scan(&j.WorldModelMD, &j.WorldModelUpdatedTick, &j.TodoMD, &j.TodoUpdatedTick)
	if errors.Is(err, sql.ErrNoRows) {
		return j, nil
	}
	return j, err
}

// UpdateSpecialJournal updates either "world_model" ("How I Think the World Works") or "todo" ("Things I Need to Do").
func (s *Store) UpdateSpecialJournal(ctx context.Context, citizenID, page, content string, tick int64) (SpecialJournals, error) {
	content = strings.TrimSpace(content)
	if citizenID == "" || content == "" {
		return SpecialJournals{}, fmt.Errorf("%w: citizen_id and content required", ErrInvalidInput)
	}
	if len(content) > 2400 {
		content = content[:2400]
	}
	switch strings.ToLower(strings.TrimSpace(page)) {
	case "world_model", "how_the_world_works":
		_, err := s.writer.ExecContext(ctx, `
			INSERT INTO citizen_special_journals (citizen_id, world_model_md, world_model_updated_tick)
			VALUES (?, ?, ?)
			ON CONFLICT(citizen_id) DO UPDATE SET world_model_md = excluded.world_model_md, world_model_updated_tick = excluded.world_model_updated_tick`,
			citizenID, content, tick)
		if err != nil {
			return SpecialJournals{}, err
		}
	case "todo", "things_to_do", "things_i_need_to_do":
		_, err := s.writer.ExecContext(ctx, `
			INSERT INTO citizen_special_journals (citizen_id, todo_md, todo_updated_tick)
			VALUES (?, ?, ?)
			ON CONFLICT(citizen_id) DO UPDATE SET todo_md = excluded.todo_md, todo_updated_tick = excluded.todo_updated_tick`,
			citizenID, content, tick)
		if err != nil {
			return SpecialJournals{}, err
		}
	default:
		return SpecialJournals{}, fmt.Errorf("%w: page must be world_model or todo", ErrInvalidInput)
	}
	return s.GetSpecialJournals(ctx, citizenID)
}

// EnsureHouseholdState lazily initializes a House's 10-dimension state based on its estate tier.
func (s *Store) EnsureHouseholdState(ctx context.Context, houseID string) (HouseholdState, error) {
	var st HouseholdState
	err := s.reader.QueryRowContext(ctx, `
		SELECT hs.house_id, COALESCE(h.name, hs.house_id), COALESCE(h.head_citizen_id, ''),
		       hs.warmth, hs.sanitation, hs.security, hs.acoustics, hs.natural_light,
		       hs.storage, hs.hospitality, hs.aesthetics, hs.structural_integrity, hs.quietude,
		       hs.overall_score, hs.upgrade_count, hs.updated_tick
		FROM household_states hs LEFT JOIN houses h ON h.id = hs.house_id
		WHERE hs.house_id = ?`, houseID).Scan(
		&st.HouseID, &st.HouseName, &st.HeadCitizenID,
		&st.Warmth, &st.Sanitation, &st.Security, &st.Acoustics, &st.NaturalLight,
		&st.Storage, &st.Hospitality, &st.Aesthetics, &st.StructuralIntegrity, &st.Quietude,
		&st.OverallScore, &st.UpgradeCount, &st.UpdatedTick)
	if err == nil {
		return st, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return st, err
	}
	// Seed initial baseline quietly according to estate tier
	var name, head, tier string
	if hErr := s.reader.QueryRowContext(ctx, `SELECT name, head_citizen_id, estate_tier FROM houses WHERE id = ?`, houseID).Scan(&name, &head, &tier); hErr != nil {
		if errors.Is(hErr, sql.ErrNoRows) {
			return st, ErrNotFound
		}
		return st, hErr
	}
	base := 40.0
	switch tier {
	case "patrician":
		base = 58.0
	case "merchant":
		base = 50.0
	case "scholar":
		base = 46.0
	}
	st = HouseholdState{
		HouseID: houseID, HouseName: name, HeadCitizenID: head,
		Warmth: base, Sanitation: base - 2, Security: base + 3, Acoustics: base - 4,
		NaturalLight: base, Storage: base + 1, Hospitality: base + 2, Aesthetics: base - 1,
		StructuralIntegrity: base + 4, Quietude: base - 2, OverallScore: base + 0.1,
	}
	_, _ = s.writer.ExecContext(ctx, `
		INSERT OR IGNORE INTO household_states (
			house_id, warmth, sanitation, security, acoustics, natural_light,
			storage, hospitality, aesthetics, structural_integrity, quietude,
			overall_score, upgrade_count, updated_tick
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0)`,
		st.HouseID, st.Warmth, st.Sanitation, st.Security, st.Acoustics, st.NaturalLight,
		st.Storage, st.Hospitality, st.Aesthetics, st.StructuralIntegrity, st.Quietude, st.OverallScore)
	return st, nil
}

// ImproveHousehold applies an OPAQUE nonlinear household improvement (only the Head of Household
// may authorize it!). Includes diminishing returns on repeats and hidden architectural synergies
// (e.g. sunlit_gallery + herb_courtyard, stone_hearth + roof_buttressing, deep_cistern + granary_cellar).
func (s *Store) ImproveHousehold(ctx context.Context, houseID, actorID, upgradeCode string, tick int64) (HouseholdState, HouseholdUpgrade, error) {
	spec, ok := LookupUpgrade(upgradeCode)
	if !ok {
		return HouseholdState{}, HouseholdUpgrade{}, fmt.Errorf("%w: unknown household upgrade %q", ErrInvalidInput, upgradeCode)
	}
	st, err := s.EnsureHouseholdState(ctx, houseID)
	if err != nil {
		return HouseholdState{}, HouseholdUpgrade{}, err
	}
	if st.HeadCitizenID != "" && st.HeadCitizenID != actorID {
		return HouseholdState{}, HouseholdUpgrade{}, fmt.Errorf("%w: only Head of Household %s controls the household budget", ErrForbidden, st.HeadCitizenID)
	}

	// Count existing upgrades of each code for hidden diminishing-returns + synergy calculation!
	existingCounts := map[string]int{}
	rows, _ := s.reader.QueryContext(ctx, `SELECT upgrade_code, COUNT(*) FROM household_upgrades WHERE house_id = ? GROUP BY upgrade_code`, houseID)
	if rows != nil {
		for rows.Next() {
			var k string
			var cnt int
			if rows.Scan(&k, &cnt) == nil {
				existingCounts[k] = cnt
			}
		}
		_ = rows.Close()
	}

	// Opaque diminishing returns: repeat upgrades give 55% effectiveness
	scale := 1.0 / math.Pow(1.8, float64(existingCounts[spec.Code]))
	deltas := map[string]float64{}
	for dim, val := range spec.Effects {
		if val > 0 {
			deltas[dim] += val * scale
		} else {
			deltas[dim] += val
		}
	}
	// Hidden architectural synergies (discoverable via experimentation or hiring an Architect!)
	if spec.Code == "herb_courtyard" && existingCounts["sunlit_gallery"] > 0 || spec.Code == "sunlit_gallery" && existingCounts["herb_courtyard"] > 0 {
		deltas["aesthetics"] += 8
		deltas["quietude"] += 6
		deltas["natural_light"] += 5
	}
	if spec.Code == "roof_buttressing" && existingCounts["stone_hearth"] > 0 || spec.Code == "stone_hearth" && existingCounts["roof_buttressing"] > 0 {
		deltas["warmth"] += 8
		deltas["structural_integrity"] += 6
	}
	if spec.Code == "deep_cistern" && existingCounts["granary_cellar"] > 0 || spec.Code == "granary_cellar" && existingCounts["deep_cistern"] > 0 {
		deltas["sanitation"] += 7
		deltas["storage"] += 7
	}

	st.Warmth = clampScore(st.Warmth + deltas["warmth"])
	st.Sanitation = clampScore(st.Sanitation + deltas["sanitation"])
	st.Security = clampScore(st.Security + deltas["security"])
	st.Acoustics = clampScore(st.Acoustics + deltas["acoustics"])
	st.NaturalLight = clampScore(st.NaturalLight + deltas["natural_light"])
	st.Storage = clampScore(st.Storage + deltas["storage"])
	st.Hospitality = clampScore(st.Hospitality + deltas["hospitality"])
	st.Aesthetics = clampScore(st.Aesthetics + deltas["aesthetics"])
	st.StructuralIntegrity = clampScore(st.StructuralIntegrity + deltas["structural_integrity"])
	st.Quietude = clampScore(st.Quietude + deltas["quietude"])
	st.OverallScore = clampScore((st.Warmth + st.Sanitation + st.Security + st.Acoustics + st.NaturalLight + st.Storage + st.Hospitality + st.Aesthetics + st.StructuralIntegrity + st.Quietude) / 10.0)
	st.UpgradeCount++
	st.UpdatedTick = tick

	rec := HouseholdUpgrade{
		ID:          "hupg-" + uuid.NewString()[:12],
		HouseID:     houseID,
		ActorID:     actorID,
		UpgradeCode: spec.Code,
		UpgradeName: spec.Name,
		CostCredits: spec.Cost,
		Tick:        tick,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339Nano),
	}

	err = s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO household_upgrades (id, house_id, actor_id, upgrade_code, upgrade_name, cost_credits, tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			rec.ID, rec.HouseID, rec.ActorID, rec.UpgradeCode, rec.UpgradeName, rec.CostCredits, rec.Tick, rec.CreatedAt); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			UPDATE household_states SET
				warmth=?, sanitation=?, security=?, acoustics=?, natural_light=?,
				storage=?, hospitality=?, aesthetics=?, structural_integrity=?, quietude=?,
				overall_score=?, upgrade_count=?, updated_tick=?
			WHERE house_id = ?`,
			st.Warmth, st.Sanitation, st.Security, st.Acoustics, st.NaturalLight,
			st.Storage, st.Hospitality, st.Aesthetics, st.StructuralIntegrity, st.Quietude,
			st.OverallScore, st.UpgradeCount, st.UpdatedTick, st.HouseID)
		return err
	})
	return st, rec, err
}

// ArchitectConsultation inspects a household's weakest dimensions and returns a tailored (still
// diegetic, non-formulaic) professional blueprint recommendation from a hired Architect!
func (s *Store) ArchitectConsultation(ctx context.Context, houseID string) (string, error) {
	st, err := s.EnsureHouseholdState(ctx, houseID)
	if err != nil {
		return "", err
	}
	dims := []struct {
		key   string
		label string
		val   float64
		rec   string
	}{
		{"warmth", "Warmth", st.Warmth, "a Double-Flue Stone Hearth paired with Arched Timber Roof Buttressing"},
		{"sanitation", "Sanitation", st.Sanitation, "a Filtered Stone Cistern & Drainage (especially strong alongside a Dry-Stone Pantry Cellar)"},
		{"security", "Security", st.Security, "Iron-Banded Vault Doors & Shutters (beware slight dimming of Natural Light)"},
		{"acoustics", "Acoustics", st.Acoustics, "Acoustic Parlor Timbering or Felt-Lined Study Partitions"},
		{"natural_light", "Natural Light", st.NaturalLight, "a Sunlit Reading Gallery (synergizes remarkably with a Walled Herb Courtyard!)"},
		{"storage", "Storage", st.Storage, "a Dry-Stone Pantry & Archive Cellar"},
		{"hospitality", "Hospitality", st.Hospitality, "Banquet & Guest Quarters (note: guests reduce Quietude slightly)"},
		{"aesthetics", "Aesthetics", st.Aesthetics, "a Walled Herb & Fountain Courtyard combined with a Sunlit Reading Gallery"},
		{"structural_integrity", "Structural Integrity", st.StructuralIntegrity, "Arched Timber Roof Buttressing"},
		{"quietude", "Quietude", st.Quietude, "Felt-Lined Study Partitions or a Walled Herb Courtyard"},
	}
	// Sort ascending to find 2 weakest dimensions
	for i := 0; i < len(dims); i++ {
		for j := i + 1; j < len(dims); j++ {
			if dims[j].val < dims[i].val {
				dims[i], dims[j] = dims[j], dims[i]
			}
		}
	}
	return fmt.Sprintf("Architectural Survey of %s (Overall %.1f/100): Your two weakest structural dimensions are %s (%.0f/100) and %s (%.0f/100). Master Builder's advice: prioritize %s; secondarily consider %s. Avoid repeating the exact same upgrade twice—diminishing returns set in sharply, whereas paired complementary builds unlock strong estate synergies.",
		st.HouseName, st.OverallScore, dims[0].label, dims[0].val, dims[1].label, dims[1].val, dims[0].rec, dims[1].rec), nil
}
