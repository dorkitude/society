package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/self-governing-society/society/internal/models"
)

// NPCShopItem is a scarce NPC shop good whose price floats daily via supply & demand.
type NPCShopItem struct {
	Code           string `json:"code"`
	ShopName       string `json:"shop_name"`
	Name           string `json:"name"`
	Category       string `json:"category"` // food | elixir | gear
	BasePrice      int64  `json:"base_price"`
	CurrentPrice   int64  `json:"current_price"`
	DailyRestock   int    `json:"daily_restock"`
	StockRemaining int    `json:"stock_remaining"`
	DemandThisTick int    `json:"demand_this_tick"`
	TotalSold      int    `json:"total_sold"`
	MoodDelta      int    `json:"mood_delta"`
	UpdatedTick    int64  `json:"updated_tick"`
}

// LandParcel is an ownable, leasable, and purchasable tract of arable land.
// Born-rich landowners start holding parcels, can charge daily rent, or list plots for sale to farmers!
type LandParcel struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	District        string  `json:"district"`
	Fertility       float64 `json:"fertility"` // 0.75 - 1.40 yield multiplier
	OwnerID         string  `json:"owner_id"`
	OwnerHandle     string  `json:"owner_handle,omitempty"`
	TenantID        string  `json:"tenant_id,omitempty"`
	TenantHandle    string  `json:"tenant_handle,omitempty"`
	RentPerDay      int64   `json:"rent_per_day"`
	ForSale         bool    `json:"for_sale"`
	SalePrice       int64   `json:"sale_price"`
	LastHarvestTick int64   `json:"last_harvest_tick"`
	LastRentTick    int64   `json:"last_rent_tick"`
	UpdatedAt       string  `json:"updated_at"`
}

// FarmFoodListing is fresh food grown by a citizen farmer and sold P2P to other citizens
// (competing directly against scarce/inflating NPC shop prices!).
type FarmFoodListing struct {
	ID           string `json:"id"`
	FarmerID     string `json:"farmer_id"`
	FarmerHandle string `json:"farmer_handle,omitempty"`
	ParcelID     string `json:"parcel_id"`
	ParcelName   string `json:"parcel_name,omitempty"`
	FoodName     string `json:"food_name"`
	UnitPrice    int64  `json:"unit_price"`
	UnitsLeft    int    `json:"units_left"`
	MoodDelta    int    `json:"mood_delta"`
	HarvestTick  int64  `json:"harvest_tick"`
	CreatedAt    string `json:"created_at"`
}

// DueLandRent represents a daily rent obligation from tenant -> landowner settled by genesisd.
type DueLandRent struct {
	ParcelID   string `json:"parcel_id"`
	ParcelName string `json:"parcel_name"`
	TenantID   string `json:"tenant_id"`
	OwnerID    string `json:"owner_id"`
	RentPerDay int64  `json:"rent_per_day"`
}

var defaultNPCShopCatalog = []NPCShopItem{
	// Grand Hearth Provisions (Food & Drink — limited daily stock so farmers matter!)
	{Code: "hearth_stew", ShopName: "Grand Hearth Provisions", Name: "Warm Hearth Stew & Bread", Category: "food", BasePrice: 3, CurrentPrice: 3, DailyRestock: 10, StockRemaining: 10, MoodDelta: 12},
	{Code: "artisan_tea", ShopName: "Grand Hearth Provisions", Name: "Artisan Herbal Tea & Cakes", Category: "food", BasePrice: 5, CurrentPrice: 5, DailyRestock: 8, StockRemaining: 8, MoodDelta: 15},
	{Code: "tavern_ale", ShopName: "Grand Hearth Provisions", Name: "Spiced Tavern Ale & Roast", Category: "food", BasePrice: 6, CurrentPrice: 6, DailyRestock: 7, StockRemaining: 7, MoodDelta: 17},
	{Code: "spiced_wine", ShopName: "Grand Hearth Provisions", Name: "Vintage Spiced Wine & Cheese", Category: "food", BasePrice: 9, CurrentPrice: 9, DailyRestock: 5, StockRemaining: 5, MoodDelta: 21},
	{Code: "fine_feast", ShopName: "Grand Hearth Provisions", Name: "Grand Banquet Platter", Category: "food", BasePrice: 15, CurrentPrice: 15, DailyRestock: 3, StockRemaining: 3, MoodDelta: 28},

	// Silver-Flask Apothecary (Mind-Altering & Gene Maximization Elixirs — scarce daily vials!)
	{Code: "liquid_courage", ShopName: "Silver-Flask Apothecary", Name: "Liquid Courage (Berserker Mead)", Category: "elixir", BasePrice: 12, CurrentPrice: 12, DailyRestock: 4, StockRemaining: 4},
	{Code: "silver_tongue", ShopName: "Silver-Flask Apothecary", Name: "Velvet Absinthe (Silver-Tongue)", Category: "elixir", BasePrice: 14, CurrentPrice: 14, DailyRestock: 4, StockRemaining: 4},
	{Code: "iron_nerve", ShopName: "Silver-Flask Apothecary", Name: "Iron-Nerve Tonic (Black Tea)", Category: "elixir", BasePrice: 12, CurrentPrice: 12, DailyRestock: 4, StockRemaining: 4},
	{Code: "psychedelic_elixir", ShopName: "Silver-Flask Apothecary", Name: "Astral Lotus (Psychedelic Elixir)", Category: "elixir", BasePrice: 22, CurrentPrice: 22, DailyRestock: 3, StockRemaining: 3},
	{Code: "elixir_of_insight", ShopName: "Silver-Flask Apothecary", Name: "Genius Potion", Category: "elixir", BasePrice: 40, CurrentPrice: 40, DailyRestock: 2, StockRemaining: 2},
	{Code: "hyper_elixir", ShopName: "Silver-Flask Apothecary", Name: "Hyper Elixir (+4 Action Points)", Category: "elixir", BasePrice: 65, CurrentPrice: 65, DailyRestock: 2, StockRemaining: 2},
	{Code: "gene_elixir_focus", ShopName: "Silver-Flask Apothecary", Name: "Stat Training Potion: Focus (+1 permanent personal stat)", Category: "gene_elixir", BasePrice: 220, CurrentPrice: 220, DailyRestock: 1, StockRemaining: 1},
	{Code: "gene_elixir_apex", ShopName: "Silver-Flask Apothecary", Name: "Stat Training Potion: Apex (+1 to 3 permanent personal stats)", Category: "gene_elixir", BasePrice: 450, CurrentPrice: 450, DailyRestock: 1, StockRemaining: 1},
	{Code: "gene_elixir_paragon", ShopName: "Silver-Flask Apothecary", Name: "Stat Training Potion: Paragon (+2 to 4 permanent personal stats)", Category: "gene_elixir", BasePrice: 850, CurrentPrice: 850, DailyRestock: 1, StockRemaining: 1},

	// Loom & Brass Boutique (Vanity, Rare Wearables, Cozy Homestead Supplies & Telescopes!)
	{Code: "heirloom_seeds", ShopName: "Loom & Brass Boutique", Name: "Heirloom Flower & Herb Seed Packet", Category: "supply", BasePrice: 6, CurrentPrice: 6, DailyRestock: 8, StockRemaining: 8},
	{Code: "pet_treats", ShopName: "Loom & Brass Boutique", Name: "Spiced Hearth Pet Treats", Category: "supply", BasePrice: 4, CurrentPrice: 4, DailyRestock: 8, StockRemaining: 8},
	{Code: "artisan_tea_set", ShopName: "Loom & Brass Boutique", Name: "Porcelain Salon Tea Service", Category: "supply", BasePrice: 20, CurrentPrice: 20, DailyRestock: 3, StockRemaining: 3},
	{Code: "silver_locket_blank", ShopName: "Loom & Brass Boutique", Name: "Engravable Silver Keepsake Locket", Category: "supply", BasePrice: 24, CurrentPrice: 24, DailyRestock: 3, StockRemaining: 3},
	{Code: "brass_refractor_telescope", ShopName: "Loom & Brass Boutique", Name: "Brass Refractor Telescope (Stargazing Tool)", Category: "gear", BasePrice: 48, CurrentPrice: 48, DailyRestock: 2, StockRemaining: 2},
	{Code: "arrows_bundle", ShopName: "Loom & Brass Boutique", Name: "Quiver of Hunting Arrows (NPC Backup Stock)", Category: "supply", BasePrice: 8, CurrentPrice: 8, DailyRestock: 4, StockRemaining: 4},
	{Code: "star_thread_cloak", ShopName: "Loom & Brass Boutique", Name: "Star-Thread Velvet Cloak", Category: "gear", BasePrice: 18, CurrentPrice: 18, DailyRestock: 3, StockRemaining: 3},
	{Code: "astrolabe_lapel_pin", ShopName: "Loom & Brass Boutique", Name: "Gilded Astrolabe Lapel Pin", Category: "gear", BasePrice: 15, CurrentPrice: 15, DailyRestock: 3, StockRemaining: 3},
	{Code: "spectacles_of_assay", ShopName: "Loom & Brass Boutique", Name: "Spectacles of True Assay (+1 PER)", Category: "gear", BasePrice: 55, CurrentPrice: 55, DailyRestock: 1, StockRemaining: 1},
	{Code: "cowl_of_deduction", ShopName: "Loom & Brass Boutique", Name: "Cowl of Quiet Deduction (+1 INT)", Category: "gear", BasePrice: 65, CurrentPrice: 65, DailyRestock: 1, StockRemaining: 1},
	{Code: "orators_clasp", ShopName: "Loom & Brass Boutique", Name: "Aurelian Orator's Clasp (+1 CHA)", Category: "gear", BasePrice: 55, CurrentPrice: 55, DailyRestock: 1, StockRemaining: 1},
	{Code: "architects_calipers", ShopName: "Loom & Brass Boutique", Name: "Master Architect's Calipers (+1 INT, +1 PER)", Category: "gear", BasePrice: 120, CurrentPrice: 120, DailyRestock: 1, StockRemaining: 1},
}

// DefaultTotalLandParcels is the standard arable land supply per society (1,000 parcels).
// Top 10 born-rich landowners inherit 90% (900 parcels) in a sharp aristocratic power law,
// while the remaining 10% (100 parcels) are spread across secondary gentry and merchants.
const DefaultTotalLandParcels = 1000

// topTenLandQuotas sums to exactly 900 parcels (90.0% of 1,000) across the Top 10 landowners.
var topTenLandQuotas = [10]int{180, 145, 120, 100, 85, 72, 62, 52, 44, 40}

var proceduralLandDistricts = []struct {
	name      string
	prefix    string
	baseFert  float64
	baseRent  int64
	basePrice int64
	suffixes  []string
}{
	{"River Valley", "River", 1.25, 6, 155, []string{"Meadow", "Bottomland", "Bend", "Millrace", "Alluvium", "Floodplain", "Creekside", "Orchard"}},
	{"Aqueduct Terraces", "Terrace", 1.18, 5, 138, []string{"Sun-Terrace", "Vineyard", "Sluice Plot", "Cistern Acre", "Grove", "Slope", "Arbor", "Bench"}},
	{"South Commons", "South", 1.08, 4, 115, []string{"Barley Field", "Grain Strip", "Pasture", "Rye Acre", "Clover Lot", "Paddock", "Croft", "Ley"}},
	{"West March", "West", 1.02, 4, 102, []string{"Holdings", "Mill Acre", "Allotment", "Linden Plot", "Ridge", "Copse", "Clearing", "Steading"}},
	{"North Rise", "North", 0.96, 3, 90, []string{"Root Field", "Orchard", "Market Garden", "Frost-Line", "Upland", "Bracken Lot", "High Acre", "Knoll"}},
	{"Sunridge Estates", "Sunridge", 1.22, 6, 148, []string{"Crest", "South Slope", "Olive Walk", "Golden Field", "Terrace", "Manor Acre", "Breeze Lot", "Overlook"}},
	{"Cedar Hollow", "Cedar", 1.10, 4, 118, []string{"Glade", "Timber Edge", "Dell", "Timberland", "Cove", "Spring Acre", "Fern Plot", "Hollow"}},
	{"Lantern Flats", "Lantern", 1.14, 5, 126, []string{"Roadside", "Plain", "Oatfield", "Crossroads", "Fairground", "Flat", "Waystation", "Pasture"}},
	{"Willow Basin", "Willow", 1.28, 6, 162, []string{"Fen", "Watermeadow", "Brook Acre", "Reedbank", "Basin", "Silt Lot", "Bridge Field", "Estuary"}},
	{"Stonebridge Heath", "Heath", 0.90, 3, 82, []string{"Moor", "Stony Acre", "Cairn Plot", "Sheepwalk", "Heather", "Quarried Lot", "Downs", "Scrub"}},
}

var defaultLandParcelTemplates = []struct {
	id, name, district string
	fertility          float64
	rent, salePrice    int64
	forSale            bool
}{
	{"parcel-river-01", "Solis River Meadow", "River Valley", 1.35, 6, 160, false},
	{"parcel-river-02", "Golden Silt Bottomland", "River Valley", 1.40, 7, 180, true},
	{"parcel-river-03", "Willow Bend Acre", "River Valley", 1.25, 5, 140, true},
	{"parcel-river-04", "Millrace Loam Plot", "River Valley", 1.30, 6, 155, false},
	{"parcel-terrace-01", "Vance Sun-Terrace", "Aqueduct Terraces", 1.20, 5, 130, false},
	{"parcel-terrace-02", "Starweaver Orchard", "Aqueduct Terraces", 1.30, 6, 150, true},
	{"parcel-terrace-03", "Upper Sluice Vineyard", "Aqueduct Terraces", 1.25, 6, 145, false},
	{"parcel-terrace-04", "Clover Cistern Plot", "Aqueduct Terraces", 1.15, 4, 115, true},
	{"parcel-south-01", "Ironvein South Acre", "South Commons", 1.05, 4, 100, false},
	{"parcel-south-02", "Ashblood Barley Field", "South Commons", 1.10, 4, 110, true},
	{"parcel-south-03", "Hearth-Ward Grain Strip", "South Commons", 1.15, 4, 120, true},
	{"parcel-south-04", "Oakhart Pasture & Rye", "South Commons", 1.20, 5, 135, false},
	{"parcel-west-01", "Corvus West Holdings", "West March", 1.00, 3, 95, true},
	{"parcel-west-02", "Sterling Mill Acre", "West March", 1.10, 4, 110, false},
	{"parcel-west-03", "Linden Grove Allotment", "West March", 1.05, 3, 90, true},
	{"parcel-west-04", "Cairn Stony Terrace", "West March", 0.90, 2, 75, true},
	{"parcel-north-01", "Frost-Line Root Field", "North Rise", 0.95, 3, 85, true},
	{"parcel-north-02", "Spire-Shadow Orchard", "North Rise", 1.05, 4, 105, false},
	{"parcel-north-03", "Quarry-Edge Garden", "North Rise", 0.85, 2, 70, true},
	{"parcel-north-04", "Lantern-Road Market Garden", "North Rise", 1.20, 5, 130, true},
}

func (s *Store) initCoreEconomySchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS npc_shop_items (
	code            TEXT PRIMARY KEY,
	shop_name       TEXT NOT NULL,
	name            TEXT NOT NULL,
	category        TEXT NOT NULL,
	base_price      INTEGER NOT NULL,
	current_price   INTEGER NOT NULL,
	daily_restock   INTEGER NOT NULL,
	stock_remaining INTEGER NOT NULL,
	demand_this_tick INTEGER NOT NULL DEFAULT 0,
	total_sold      INTEGER NOT NULL DEFAULT 0,
	mood_delta      INTEGER NOT NULL DEFAULT 0,
	updated_tick    INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS land_parcels (
	id                TEXT PRIMARY KEY,
	name              TEXT NOT NULL,
	district          TEXT NOT NULL,
	fertility         REAL NOT NULL DEFAULT 1.0,
	owner_id          TEXT NOT NULL DEFAULT '',
	tenant_id         TEXT NOT NULL DEFAULT '',
	rent_per_day      INTEGER NOT NULL DEFAULT 4,
	for_sale          INTEGER NOT NULL DEFAULT 0,
	sale_price        INTEGER NOT NULL DEFAULT 120,
	last_harvest_tick INTEGER NOT NULL DEFAULT -10,
	last_rent_tick    INTEGER NOT NULL DEFAULT 0,
	updated_at        TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_land_owner ON land_parcels(owner_id);
CREATE INDEX IF NOT EXISTS idx_land_tenant ON land_parcels(tenant_id);

CREATE TABLE IF NOT EXISTS farm_food_listings (
	id           TEXT PRIMARY KEY,
	farmer_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	parcel_id    TEXT NOT NULL REFERENCES land_parcels(id) ON DELETE RESTRICT,
	food_name    TEXT NOT NULL,
	unit_price   INTEGER NOT NULL CHECK (unit_price > 0),
	units_left   INTEGER NOT NULL CHECK (units_left >= 0),
	mood_delta   INTEGER NOT NULL DEFAULT 16,
	harvest_tick INTEGER NOT NULL,
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_farm_food_active ON farm_food_listings(units_left DESC, unit_price ASC);
`
	if _, err := s.writer.ExecContext(ctx, ddl); err != nil {
		return err
	}
	// Idempotently seed NPC shop items
	for _, it := range defaultNPCShopCatalog {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO npc_shop_items (code, shop_name, name, category, base_price, current_price, daily_restock, stock_remaining, demand_this_tick, total_sold, mood_delta, updated_tick)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, 0)`,
			it.Code, it.ShopName, it.Name, it.Category, it.BasePrice, it.CurrentPrice, it.DailyRestock, it.StockRemaining, it.MoodDelta)
	}
	return nil
}

// EnsureLandParcelsSeeded lazily seeds up to DefaultTotalLandParcels (1,000) arable land parcels
// with extreme inherited wealth concentration: the Top 10 born-rich landowners inherit 90% (900 parcels)
// and the remaining 10% (100 parcels) go to secondary gentry/merchants. Existing parcels and leases
// are preserved untouched, so legacy 20-parcel societies upgrade seamlessly to 1,000 parcels!
func (s *Store) EnsureLandParcelsSeeded(ctx context.Context) error {
	var cnt int
	if err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM land_parcels`).Scan(&cnt); err != nil || cnt >= DefaultTotalLandParcels {
		return err
	}
	rows, err := s.reader.QueryContext(ctx, `
		SELECT id FROM citizens WHERE status = 'active'
		ORDER BY CASE estate_tier
			WHEN 'patrician' THEN 1
			WHEN 'merchant' THEN 2
			WHEN 'scholar' THEN 3
			WHEN 'artisan' THEN 4
			ELSE 5 END ASC, id ASC LIMIT 80`)
	if err != nil {
		return err
	}
	var owners []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			owners = append(owners, id)
		}
	}
	_ = rows.Close()
	if len(owners) == 0 {
		return nil
	}

	// Count existing parcels per owner so upgrading a 20-parcel society hits the exact 90/10 target!
	existingByOwner := make(map[string]int)
	if cnt > 0 {
		erows, _ := s.reader.QueryContext(ctx, `SELECT owner_id, COUNT(*) FROM land_parcels WHERE owner_id != '' GROUP BY owner_id`)
		if erows != nil {
			for erows.Next() {
				var oid string
				var oc int
				if erows.Scan(&oid, &oc) == nil {
					existingByOwner[oid] = oc
				}
			}
			_ = erows.Close()
		}
	}

	// Build exact target owner schedule for the missing parcels:
	// Top 10 landowners receive 900 total parcels (90%); remaining 100 parcels (10%) spread across owners[10:].
	topN := len(owners)
	if topN > 10 {
		topN = 10
	}
	topOwners := owners[:topN]
	restOwners := owners[topN:]
	if len(restOwners) == 0 {
		restOwners = topOwners
	}

	// Compute target count per top landowner (exact topTenLandQuotas when >=10 citizens; scaled proportionally for tiny test societies)
	topTargets := make([]int, topN)
	if topN == 10 {
		for i := 0; i < 10; i++ {
			topTargets[i] = topTenLandQuotas[i]
		}
	} else {
		assigned := 0
		sumW := 0
		for i := 0; i < topN; i++ {
			sumW += topTenLandQuotas[i]
		}
		for i := 0; i < topN; i++ {
			if i == topN-1 {
				topTargets[i] = 900 - assigned
			} else {
				q := (900 * topTenLandQuotas[i]) / sumW
				topTargets[i] = q
				assigned += q
			}
		}
	}

	// Build deterministic queue of owner IDs to assign to newly inserted parcels.
	needed := DefaultTotalLandParcels - cnt
	ownerQueue := make([]string, 0, needed)
	for i, oid := range topOwners {
		rem := topTargets[i] - existingByOwner[oid]
		for k := 0; k < rem && len(ownerQueue) < needed; k++ {
			ownerQueue = append(ownerQueue, oid)
		}
	}
	// Fill remaining slots (the 10% = 100 parcels) round-robin across secondary owners (owners[10:]).
	for idx := 0; len(ownerQueue) < needed; idx++ {
		ownerQueue = append(ownerQueue, restOwners[idx%len(restOwners)])
	}

	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT OR IGNORE INTO land_parcels (id, name, district, fertility, owner_id, tenant_id, rent_per_day, for_sale, sale_price, last_harvest_tick, last_rent_tick, updated_at)
		VALUES (?, ?, ?, ?, ?, '', ?, ?, ?, -10, 0, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now().UTC().Format(time.RFC3339Nano)
	qIdx := 0
	nextOwner := func() string {
		if qIdx < len(ownerQueue) {
			o := ownerQueue[qIdx]
			qIdx++
			return o
		}
		return owners[0]
	}

	// 1. Seed the 20 named founding parcels first (INSERT OR IGNORE keeps existing leases intact).
	for _, tpl := range defaultLandParcelTemplates {
		var exists int
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM land_parcels WHERE id = ?`, tpl.id).Scan(&exists)
		if exists > 0 {
			continue
		}
		fs := 0
		if tpl.forSale {
			fs = 1
		}
		if _, err := stmt.ExecContext(ctx, tpl.id, tpl.name, tpl.district, tpl.fertility, nextOwner(), tpl.rent, fs, tpl.salePrice, now); err != nil {
			return err
		}
	}

	// 2. Seed procedural parcels parcel-0021 .. parcel-1000 across 10 varied districts.
	for n := len(defaultLandParcelTemplates) + 1; n <= DefaultTotalLandParcels; n++ {
		pid := fmt.Sprintf("parcel-%04d", n)
		var exists int
		_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM land_parcels WHERE id = ?`, pid).Scan(&exists)
		if exists > 0 {
			continue
		}
		// Interleave districts so every baron's estate spans multiple districts!
		dIdx := (n - 1) % len(proceduralLandDistricts)
		dist := proceduralLandDistricts[dIdx]
		lotNum := (n-1)/len(proceduralLandDistricts) + 1
		suf := dist.suffixes[(n*7+lotNum)%len(dist.suffixes)]
		name := fmt.Sprintf("%s %s #%d", dist.prefix, suf, lotNum)

		// Deterministic fertility variance (-0.12 .. +0.18)
		v := float64(((n*31 + dIdx*17) % 31) - 12) * 0.01
		fert := math.Round((dist.baseFert+v)*100) / 100
		if fert < 0.78 {
			fert = 0.78
		}
		if fert > 1.48 {
			fert = 1.48
		}
		rent := dist.baseRent + int64((n%3)-1)
		if rent < 2 {
			rent = 2
		}
		price := dist.basePrice + int64(((n*13)%9-4)*8)
		if price < 60 {
			price = 60
		}
		fs := 0
		if n%3 == 0 { // ~33% initially listed for sale so aspiring farmers can buy into land!
			fs = 1
		}
		if _, err := stmt.ExecContext(ctx, pid, name, dist.name, fert, nextOwner(), rent, fs, price, now); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// ListNPCShopItems returns all NPC shop goods with live stock & supply/demand prices.
func (s *Store) ListNPCShopItems(ctx context.Context) ([]NPCShopItem, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT code, shop_name, name, category, base_price, current_price, daily_restock, stock_remaining, demand_this_tick, total_sold, mood_delta, updated_tick
		FROM npc_shop_items ORDER BY category ASC, current_price ASC, code ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NPCShopItem
	for rows.Next() {
		var it NPCShopItem
		if err := rows.Scan(&it.Code, &it.ShopName, &it.Name, &it.Category, &it.BasePrice, &it.CurrentPrice, &it.DailyRestock, &it.StockRemaining, &it.DemandThisTick, &it.TotalSold, &it.MoodDelta, &it.UpdatedTick); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// LookupNPCShopItem returns a single NPC shop item's current stock & dynamic price.
func (s *Store) LookupNPCShopItem(ctx context.Context, code string) (NPCShopItem, error) {
	var it NPCShopItem
	err := s.reader.QueryRowContext(ctx, `
		SELECT code, shop_name, name, category, base_price, current_price, daily_restock, stock_remaining, demand_this_tick, total_sold, mood_delta, updated_tick
		FROM npc_shop_items WHERE code = ?`, strings.ToLower(strings.TrimSpace(code))).Scan(
		&it.Code, &it.ShopName, &it.Name, &it.Category, &it.BasePrice, &it.CurrentPrice, &it.DailyRestock, &it.StockRemaining, &it.DemandThisTick, &it.TotalSold, &it.MoodDelta, &it.UpdatedTick)
	if errors.Is(err, sql.ErrNoRows) {
		return it, ErrNotFound
	}
	return it, err
}

// ConsumeNPCShopStock atomically decrements stock_remaining by 1 and increments demand_this_tick.
// Even when out of stock, increments demand_this_tick so unmet demand pushes tomorrow's price upward!
func (s *Store) ConsumeNPCShopStock(ctx context.Context, code string, tick int64) (NPCShopItem, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	var it NPCShopItem
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `
			SELECT code, shop_name, name, category, base_price, current_price, daily_restock, stock_remaining, demand_this_tick, total_sold, mood_delta, updated_tick
			FROM npc_shop_items WHERE code = ?`, code).Scan(
			&it.Code, &it.ShopName, &it.Name, &it.Category, &it.BasePrice, &it.CurrentPrice, &it.DailyRestock, &it.StockRemaining, &it.DemandThisTick, &it.TotalSold, &it.MoodDelta, &it.UpdatedTick); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if it.StockRemaining <= 0 {
			_, _ = tx.ExecContext(ctx, `UPDATE npc_shop_items SET demand_this_tick = demand_this_tick + 1 WHERE code = ?`, code)
			return fmt.Errorf("%w: %s is sold out at %s today (try buying from a farmer or wait for tomorrow's restock!)", ErrInvalidInput, it.Name, it.ShopName)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE npc_shop_items SET stock_remaining = stock_remaining - 1, demand_this_tick = demand_this_tick + 1, total_sold = total_sold + 1, updated_tick = ?
			WHERE code = ?`, tick, code); err != nil {
			return err
		}
		it.StockRemaining--
		it.DemandThisTick++
		it.TotalSold++
		return nil
	})
	return it, err
}

// RestockAndRepriceNPCShops runs once per Day to adjust every NPC shop item's price by supply & demand
// and replenish daily limited stock.
func (s *Store) RestockAndRepriceNPCShops(ctx context.Context, tick int64) (int, error) {
	items, err := s.ListNPCShopItems(ctx)
	if err != nil {
		return 0, err
	}
	err = s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		for _, it := range items {
			ratio := float64(it.DemandThisTick) / math.Max(1.0, float64(it.DailyRestock))
			newPrice := float64(it.CurrentPrice)
			switch {
			case ratio >= 1.2:
				newPrice = math.Max(newPrice+1.0, math.Ceil(newPrice*1.25)) // Oversubscribed / sold out -> sharp surge (fixes Ł3 rounding stall!)
			case ratio >= 0.8:
				newPrice = math.Max(newPrice+1.0, math.Ceil(newPrice*1.15)) // High demand -> always rises by at least Ł1
			case ratio < 0.25 && it.CurrentPrice > it.BasePrice/2:
				newPrice = math.Floor(newPrice * 0.90) // Weak demand -> markdown toward floor
			}
			minMult := 0.5
			if it.Category == "gene_elixir" || it.Category == "upgrade" || it.Category == "curio_box" || it.Category == "treasure_map" {
				minMult = 0.85 // Prestige elixirs, permanent upgrades, curio boxes & maps keep firm price floors!
			}
			minP := math.Max(1.0, math.Round(float64(it.BasePrice)*minMult))
			maxP := math.Max(minP+1, math.Round(float64(it.BasePrice)*3.0))
			finalP := int64(math.Round(math.Max(minP, math.Min(maxP, newPrice))))
			if finalP < 1 {
				finalP = 1
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE npc_shop_items
				SET current_price = ?, stock_remaining = daily_restock, demand_this_tick = 0, updated_tick = ?
				WHERE code = ?`, finalP, tick, it.Code); err != nil {
				return err
			}
		}
		return nil
	})
	return len(items), err
}

// ListLandParcels returns all land parcels with owner and tenant handles.
func (s *Store) ListLandParcels(ctx context.Context) ([]LandParcel, error) {
	_ = s.EnsureLandParcelsSeeded(ctx)
	rows, err := s.reader.QueryContext(ctx, `
		SELECT lp.id, lp.name, lp.district, lp.fertility, lp.owner_id, COALESCE(co.handle, lp.owner_id),
		       lp.tenant_id, COALESCE(ct.handle, lp.tenant_id), lp.rent_per_day, lp.for_sale, lp.sale_price,
		       lp.last_harvest_tick, lp.last_rent_tick, lp.updated_at
		FROM land_parcels lp
		LEFT JOIN citizens co ON co.id = lp.owner_id
		LEFT JOIN citizens ct ON ct.id = lp.tenant_id
		ORDER BY lp.district ASC, lp.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LandParcel
	for rows.Next() {
		var lp LandParcel
		var fs int
		if err := rows.Scan(&lp.ID, &lp.Name, &lp.District, &lp.Fertility, &lp.OwnerID, &lp.OwnerHandle,
			&lp.TenantID, &lp.TenantHandle, &lp.RentPerDay, &fs, &lp.SalePrice, &lp.LastHarvestTick, &lp.LastRentTick, &lp.UpdatedAt); err != nil {
			return nil, err
		}
		lp.ForSale = fs != 0
		out = append(out, lp)
	}
	return out, rows.Err()
}

// SetLandTerms lets a landowner adjust rent_per_day, list land for_sale, and set sale_price
// on either a single parcel_id or "all" (bulk estate update across all parcels owned by ownerID).
func (s *Store) SetLandTerms(ctx context.Context, parcelID, ownerID string, rentPerDay int64, forSale bool, salePrice int64) (LandParcel, error) {
	_ = s.EnsureLandParcelsSeeded(ctx)
	if rentPerDay < 0 || rentPerDay > 50 {
		return LandParcel{}, fmt.Errorf("%w: rent_per_day must be 0..50", ErrInvalidInput)
	}
	if forSale && (salePrice < 20 || salePrice > 5000) {
		return LandParcel{}, fmt.Errorf("%w: sale_price must be 20..5000 when listed for_sale", ErrInvalidInput)
	}
	fs := 0
	if forSale {
		fs = 1
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if strings.EqualFold(strings.TrimSpace(parcelID), "all") {
		var sampleID string
		if err := s.reader.QueryRowContext(ctx, `SELECT id FROM land_parcels WHERE owner_id = ? ORDER BY id ASC LIMIT 1`, ownerID).Scan(&sampleID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return LandParcel{}, ErrNotFound
			}
			return LandParcel{}, err
		}
		if _, err := s.writer.ExecContext(ctx, `
			UPDATE land_parcels SET rent_per_day = ?, for_sale = ?, sale_price = CASE WHEN ? > 0 THEN ? ELSE sale_price END, updated_at = ?
			WHERE owner_id = ?`, rentPerDay, fs, salePrice, salePrice, now, ownerID); err != nil {
			return LandParcel{}, err
		}
		return s.GetLandParcel(ctx, sampleID)
	}
	var lp LandParcel
	var curOwner string
	if err := s.reader.QueryRowContext(ctx, `SELECT owner_id FROM land_parcels WHERE id = ?`, parcelID).Scan(&curOwner); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return lp, ErrNotFound
		}
		return lp, err
	}
	if curOwner != ownerID {
		return lp, fmt.Errorf("%w: only landowner %s may change terms on %s", ErrForbidden, curOwner, parcelID)
	}
	_, err := s.writer.ExecContext(ctx, `
		UPDATE land_parcels SET rent_per_day = ?, for_sale = ?, sale_price = CASE WHEN ? > 0 THEN ? ELSE sale_price END, updated_at = ?
		WHERE id = ?`, rentPerDay, fs, salePrice, salePrice, now, parcelID)
	if err != nil {
		return lp, err
	}
	return s.GetLandParcel(ctx, parcelID)
}

// EvictTenant lets a landowner remove the current tenant from one of their owned parcels.
func (s *Store) EvictTenant(ctx context.Context, parcelID, ownerID, reason string, tick int64) (LandParcel, string, error) {
	_ = s.EnsureLandParcelsSeeded(ctx)
	lp, err := s.GetLandParcel(ctx, parcelID)
	if err != nil {
		return lp, "", err
	}
	if lp.OwnerID != ownerID {
		return lp, "", fmt.Errorf("%w: only landowner %s may evict tenant from %s", ErrForbidden, lp.OwnerID, parcelID)
	}
	if strings.TrimSpace(lp.TenantID) == "" {
		return lp, "", fmt.Errorf("%w: parcel %s has no tenant to evict", ErrInvalidInput, parcelID)
	}
	oldTenant := lp.TenantID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := s.writer.ExecContext(ctx, `UPDATE land_parcels SET tenant_id = '', updated_at = ? WHERE id = ?`, now, parcelID); err != nil {
		return lp, "", err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "Lease terminated by landowner."
	}
	_, _ = s.PushInbox(ctx, models.InboxMessage{
		ID:        "msg-" + uuid.NewString(),
		CitizenID: oldTenant,
		Tick:      tick,
		Kind:      models.InboxSystem,
		SenderID:  ownerID,
		Subject:   fmt.Sprintf("Eviction Notice: %s (%s)", lp.Name, lp.ID),
		Body:      fmt.Sprintf("Landowner %s evicted you from %s (%s). Stated reason: %s", ownerID, lp.Name, lp.ID, reason),
		Metadata:  map[string]string{"parcel_id": lp.ID, "owner_id": ownerID},
	})
	lp.TenantID = ""
	lp.UpdatedAt = now
	return lp, oldTenant, nil
}

// GetLandParcel fetches a single land parcel by ID.
func (s *Store) GetLandParcel(ctx context.Context, parcelID string) (LandParcel, error) {
	_ = s.EnsureLandParcelsSeeded(ctx)
	var lp LandParcel
	var fs int
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, name, district, fertility, owner_id, tenant_id, rent_per_day, for_sale, sale_price, last_harvest_tick, last_rent_tick, updated_at
		FROM land_parcels WHERE id = ?`, parcelID).Scan(
		&lp.ID, &lp.Name, &lp.District, &lp.Fertility, &lp.OwnerID, &lp.TenantID, &lp.RentPerDay, &fs, &lp.SalePrice, &lp.LastHarvestTick, &lp.LastRentTick, &lp.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return lp, ErrNotFound
	}
	lp.ForSale = fs != 0
	return lp, err
}

// LeaseLand assigns a citizen/farmer as tenant of an unleased land parcel.
func (s *Store) LeaseLand(ctx context.Context, parcelID, tenantID string, tick int64) (LandParcel, error) {
	lp, err := s.GetLandParcel(ctx, parcelID)
	if err != nil {
		return lp, err
	}
	if lp.OwnerID == tenantID {
		return lp, fmt.Errorf("%w: you already own %s", ErrInvalidInput, parcelID)
	}
	if lp.TenantID != "" && lp.TenantID != tenantID {
		return lp, fmt.Errorf("%w: parcel %s is already leased to %s", ErrInvalidInput, parcelID, lp.TenantID)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.writer.ExecContext(ctx, `UPDATE land_parcels SET tenant_id = ?, last_rent_tick = ?, updated_at = ? WHERE id = ?`, tenantID, tick, now, parcelID)
	if err != nil {
		return lp, err
	}
	return s.GetLandParcel(ctx, parcelID)
}

// TransferLandOwnership completes a land sale (after genesisd transfers sale_price Lumens buyer -> seller!).
func (s *Store) TransferLandOwnership(ctx context.Context, parcelID, buyerID string, tick int64) (LandParcel, error) {
	lp, err := s.GetLandParcel(ctx, parcelID)
	if err != nil {
		return lp, err
	}
	if !lp.ForSale {
		return lp, fmt.Errorf("%w: parcel %s is not listed for sale", ErrInvalidInput, parcelID)
	}
	if lp.OwnerID == buyerID {
		return lp, fmt.Errorf("%w: you already own %s", ErrInvalidInput, parcelID)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.writer.ExecContext(ctx, `
		UPDATE land_parcels SET owner_id = ?, tenant_id = '', for_sale = 0, last_rent_tick = ?, updated_at = ?
		WHERE id = ?`, buyerID, tick, now, parcelID)
	if err != nil {
		return lp, err
	}
	return s.GetLandParcel(ctx, parcelID)
}

// ListDueLandRents returns all active leases whose daily rent is due on tick.
func (s *Store) ListDueLandRents(ctx context.Context, tick int64) ([]DueLandRent, error) {
	_ = s.EnsureLandParcelsSeeded(ctx)
	rows, err := s.reader.QueryContext(ctx, `
		SELECT id, name, tenant_id, owner_id, rent_per_day
		FROM land_parcels
		WHERE tenant_id != '' AND owner_id != '' AND tenant_id != owner_id AND rent_per_day > 0 AND last_rent_tick < ?`, tick)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DueLandRent
	for rows.Next() {
		var r DueLandRent
		if err := rows.Scan(&r.ParcelID, &r.ParcelName, &r.TenantID, &r.OwnerID, &r.RentPerDay); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// MarkLandRentSettled updates last_rent_tick (or evicts tenant if defaulted).
func (s *Store) MarkLandRentSettled(ctx context.Context, parcelID string, tick int64, evicted bool) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if evicted {
		_, err := s.writer.ExecContext(ctx, `UPDATE land_parcels SET tenant_id = '', last_rent_tick = ?, updated_at = ? WHERE id = ?`, tick, now, parcelID)
		return err
	}
	_, err := s.writer.ExecContext(ctx, `UPDATE land_parcels SET last_rent_tick = ?, updated_at = ? WHERE id = ?`, tick, now, parcelID)
	return err
}

// HarvestAndListFood lets a landowner or tenant grow fresh food on their parcel and list it P2P!
// Farmers (profession == yeoman_farmer) harvest +50% more units!
// Booking an Iron-Shod Seed Drill & Harrow 2 Days ahead gives 2.5x crop units (+20% extra if soil had recent rain)!
func (s *Store) HarvestAndListFood(ctx context.Context, farmerID, parcelID, foodName string, unitPrice int64, tick int64, recentRain ...bool) (FarmFoodListing, error) {
	lp, err := s.GetLandParcel(ctx, parcelID)
	if err != nil {
		return FarmFoodListing{}, err
	}
	// If parcel has a tenant, only tenant farms it; otherwise owner farms it.
	if lp.TenantID != "" && lp.TenantID != farmerID {
		return FarmFoodListing{}, fmt.Errorf("%w: parcel %s is leased to tenant %s", ErrForbidden, parcelID, lp.TenantID)
	}
	if lp.TenantID == "" && lp.OwnerID != farmerID {
		return FarmFoodListing{}, fmt.Errorf("%w: you must own or lease %s to farm it", ErrForbidden, parcelID)
	}
	if tick-lp.LastHarvestTick < 2 {
		return FarmFoodListing{}, fmt.Errorf("%w: %s was already harvested on Day %d (crops need 2 Days to regrow)", ErrInvalidInput, lp.Name, lp.LastHarvestTick)
	}
	if unitPrice <= 0 || unitPrice > 60 {
		unitPrice = 4
	}
	foodName = strings.TrimSpace(foodName)
	if foodName == "" {
		foodName = fmt.Sprintf("Fresh Harvest from %s", lp.Name)
	}
	var prof string
	_ = s.reader.QueryRowContext(ctx, `SELECT profession FROM citizens WHERE id = ?`, farmerID).Scan(&prof)
	baseUnits := 4.0 * lp.Fertility
	if prof == "yeoman_farmer" {
		baseUnits *= 1.5
	}
	if s.HasParcelUpgrade(ctx, lp.ID, "irrigation_ditch") {
		baseUnits *= 1.3
	}
	if s.HasParcelUpgrade(ctx, lp.ID, "root_cellar") {
		baseUnits += 1.0
	}
	if rent, ok := s.ActiveToolRental(ctx, farmerID, "seed_drill_plow", tick); ok {
		baseUnits *= 2.5
		rainBonus := len(recentRain) > 0 && recentRain[0]
		if rainBonus {
			baseUnits *= 1.2
		}
		note := fmt.Sprintf("2.5x Seed Drill harvest on %s (%d units)", lp.Name, int(math.Round(baseUnits)))
		if rainBonus {
			note = fmt.Sprintf("2.5x Seed Drill + rain-soaked soil harvest on %s (%d units!)", lp.Name, int(math.Round(baseUnits)))
		}
		_ = s.RecordToolRentalUse(ctx, rent.ID, note)
	}
	units := int(math.Max(2, math.Round(baseUnits)))
	now := time.Now().UTC().Format(time.RFC3339Nano)
	rec := FarmFoodListing{
		ID:          "farm-" + uuid.NewString()[:12],
		FarmerID:    farmerID,
		ParcelID:    lp.ID,
		ParcelName:  lp.Name,
		FoodName:    foodName,
		UnitPrice:   unitPrice,
		UnitsLeft:   units,
		MoodDelta:   18,
		HarvestTick: tick,
		CreatedAt:   now,
	}
	err = s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE land_parcels SET last_harvest_tick = ?, updated_at = ? WHERE id = ?`, tick, now, lp.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO farm_food_listings (id, farmer_id, parcel_id, food_name, unit_price, units_left, mood_delta, harvest_tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rec.ID, rec.FarmerID, rec.ParcelID, rec.FoodName, rec.UnitPrice, rec.UnitsLeft, rec.MoodDelta, rec.HarvestTick, rec.CreatedAt)
		return err
	})
	if err == nil {
		// Also harvest a seasonal crop item from the expanded 84-item catalog into the farmer's pack!
		isRain := len(recentRain) > 0 && recentRain[0]
		_, _ = s.RollExpandedDrop(ctx, farmerID, "farm_crop", tick, isRain, false)
	}
	return rec, err
}

// ListFarmFood returns active P2P farmer food stalls (units_left > 0) sorted cheapest first.
func (s *Store) ListFarmFood(ctx context.Context) ([]FarmFoodListing, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT f.id, f.farmer_id, COALESCE(c.handle, f.farmer_id), f.parcel_id, COALESCE(lp.name, f.parcel_id),
		       f.food_name, f.unit_price, f.units_left, f.mood_delta, f.harvest_tick, f.created_at
		FROM farm_food_listings f
		LEFT JOIN citizens c ON c.id = f.farmer_id
		LEFT JOIN land_parcels lp ON lp.id = f.parcel_id
		WHERE f.units_left > 0
		ORDER BY f.unit_price ASC, f.harvest_tick DESC LIMIT 40`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FarmFoodListing
	for rows.Next() {
		var f FarmFoodListing
		if err := rows.Scan(&f.ID, &f.FarmerID, &f.FarmerHandle, &f.ParcelID, &f.ParcelName, &f.FoodName, &f.UnitPrice, &f.UnitsLeft, &f.MoodDelta, &f.HarvestTick, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// BuyFarmFoodUnit atomically consumes 1 unit from a P2P farmer stall and logs the meal for the buyer!
func (s *Store) BuyFarmFoodUnit(ctx context.Context, listingID, buyerID, companionID string, tick int64) (FarmFoodListing, error) {
	var rec FarmFoodListing
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `
			SELECT id, farmer_id, parcel_id, food_name, unit_price, units_left, mood_delta, harvest_tick, created_at
			FROM farm_food_listings WHERE id = ?`, listingID).Scan(
			&rec.ID, &rec.FarmerID, &rec.ParcelID, &rec.FoodName, &rec.UnitPrice, &rec.UnitsLeft, &rec.MoodDelta, &rec.HarvestTick, &rec.CreatedAt); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if rec.UnitsLeft <= 0 {
			return fmt.Errorf("%w: farm stall %s is sold out", ErrInvalidInput, listingID)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE farm_food_listings SET units_left = units_left - 1 WHERE id = ?`, listingID); err != nil {
			return err
		}
		rec.UnitsLeft--
		return nil
	})
	if err != nil {
		return rec, err
	}
	_, _ = s.RecordMeal(ctx, buyerID, "farm_fresh", rec.FoodName, rec.UnitPrice, companionID, rec.MoodDelta, "Bought fresh from farmer "+rec.FarmerID, tick)
	if rec.FarmerID != buyerID {
		_ = s.BoostFriendship(ctx, buyerID, rec.FarmerID, "Bought fresh harvest: "+rec.FoodName, 3.0, tick)
	}
	return rec, nil
}
