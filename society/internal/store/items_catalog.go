package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/self-governing-society/society/internal/calendar"
)

// CatalogItemDef describes one of the 84 expanded world items across all 8 distribution channels.
type CatalogItemDef struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	Kind         string `json:"kind"` // food | resource | crafted | luxury | tool | relic | import
	BaseValue    int64  `json:"base_value"`
	MoodDelta    int    `json:"mood_delta"`
	Distribution string `json:"distribution"` // farm_crop | hunt | fish | forage | quarry | crafted | ship_import | vendor | weather_drop | rare_relic
	Season       string `json:"season,omitempty"`
}

// CraftingRecipe defines a multi-step supply-chain recipe craftable via `craft_item` (1 AP).
type CraftingRecipe struct {
	OutputCode string
	OutputName string
	Kind       string
	BaseValue  int64
	MoodDelta  int
	Inputs     []string // accepted primary input codes (consumes 1 from pack)
	AltInputs  []string // optional secondary input codes (if present in pack, yields 2x!)
	Qty        int
}

// ExpandedItemCatalog contains 84 distinct items across 8 distribution channels.
// Registered into MerchantShipBuyPrices and ThriftItemValue at package init so every item
// works seamlessly with Thrift Store, 7-Day Merchant Ship, P2P Goods, Barter, Auctions & Bulk Bounties.
var ExpandedItemCatalog = []CatalogItemDef{
	// 1. Seasonal Crops & Orchards (14 items — farmable, season-gated)
	{Code: "heirloom_wheat", Name: "Sheaf of Heirloom Wheat", Kind: "resource", BaseValue: 6, MoodDelta: 0, Distribution: "farm_crop", Season: "Spring"},
	{Code: "saffron_crocus", Name: "Dried Saffron Crocus Threads", Kind: "luxury", BaseValue: 24, MoodDelta: 8, Distribution: "farm_crop", Season: "Spring"},
	{Code: "flax_fiber", Name: "Retted Flax Fiber Bundle", Kind: "resource", BaseValue: 7, MoodDelta: 0, Distribution: "farm_crop", Season: "Spring"},
	{Code: "red_clover", Name: "Baled Red Clover Hay", Kind: "resource", BaseValue: 5, MoodDelta: 0, Distribution: "farm_crop", Season: "Spring"},
	{Code: "indigo_leaf", Name: "Pressed Indigo Dye Leaves", Kind: "resource", BaseValue: 11, MoodDelta: 0, Distribution: "farm_crop", Season: "Summer"},
	{Code: "hops_cones", Name: "Aromatic Dried Hops Cones", Kind: "resource", BaseValue: 9, MoodDelta: 0, Distribution: "farm_crop", Season: "Summer"},
	{Code: "heirloom_garlic", Name: "Braided Heirloom Garlic", Kind: "food", BaseValue: 7, MoodDelta: 10, Distribution: "farm_crop", Season: "Summer"},
	{Code: "mulberry_leaf", Name: "Fresh Mulberry Leaf Basket", Kind: "resource", BaseValue: 8, MoodDelta: 0, Distribution: "farm_crop", Season: "Summer"},
	{Code: "golden_pumpkin", Name: "Heavy Golden Pumpkin", Kind: "food", BaseValue: 9, MoodDelta: 14, Distribution: "farm_crop", Season: "Autumn"},
	{Code: "sweet_chestnut", Name: "Orchard Sweet Chestnuts", Kind: "food", BaseValue: 8, MoodDelta: 12, Distribution: "farm_crop", Season: "Autumn"},
	{Code: "buckwheat_grain", Name: "Sack of Milled Buckwheat", Kind: "food", BaseValue: 7, MoodDelta: 11, Distribution: "farm_crop", Season: "Autumn"},
	{Code: "bitter_almond", Name: "Pressed Bitter Almonds", Kind: "food", BaseValue: 10, MoodDelta: 9, Distribution: "farm_crop", Season: "Autumn"},
	{Code: "winter_turnip", Name: "Cellar Winter Turnips", Kind: "food", BaseValue: 6, MoodDelta: 11, Distribution: "farm_crop", Season: "Winter"},
	{Code: "frost_pear", Name: "Late-Frost Orchard Pear", Kind: "food", BaseValue: 11, MoodDelta: 15, Distribution: "farm_crop", Season: "Winter"},

	// 2. Hunting, Trapping & Fishing (14 items — weather & season drops)
	{Code: "smoked_venison", Name: "Alder-Smoked Venison Jerky", Kind: "food", BaseValue: 11, MoodDelta: 18, Distribution: "hunt"},
	{Code: "boar_tusk", Name: "Curved Wild Boar Tusk", Kind: "resource", BaseValue: 14, MoodDelta: 0, Distribution: "hunt"},
	{Code: "antler_rack", Name: "Six-Point Stag Antler Rack", Kind: "luxury", BaseValue: 22, MoodDelta: 0, Distribution: "hunt"},
	{Code: "rabbit_pelt", Name: "Soft Winter Rabbit Pelt", Kind: "resource", BaseValue: 9, MoodDelta: 0, Distribution: "hunt"},
	{Code: "pheasant_feathers", Name: "Iridescent Pheasant Plumes", Kind: "resource", BaseValue: 10, MoodDelta: 0, Distribution: "hunt"},
	{Code: "tallow_cake", Name: "Rendered Hearth Tallow Cake", Kind: "resource", BaseValue: 7, MoodDelta: 0, Distribution: "hunt"},
	{Code: "river_eel", Name: "Fresh Silver River Eel", Kind: "food", BaseValue: 8, MoodDelta: 14, Distribution: "fish"},
	{Code: "mirror_carp", Name: "Broad-Scaled Mirror Carp", Kind: "food", BaseValue: 9, MoodDelta: 15, Distribution: "fish"},
	{Code: "frost_pike", Name: "Deep-Channel Frost Pike", Kind: "food", BaseValue: 13, MoodDelta: 17, Distribution: "fish"},
	{Code: "giant_catfish", Name: "Whiskered Giant Catfish", Kind: "food", BaseValue: 15, MoodDelta: 19, Distribution: "fish"},
	{Code: "freshwater_mussel", Name: "Riverbed Freshwater Mussels", Kind: "food", BaseValue: 7, MoodDelta: 13, Distribution: "fish"},
	{Code: "crayfish_roe", Name: "Salted Crayfish Roe Jar", Kind: "luxury", BaseValue: 19, MoodDelta: 20, Distribution: "fish"},
	{Code: "river_lamprey", Name: "Pickled River Lamprey", Kind: "food", BaseValue: 10, MoodDelta: 13, Distribution: "fish"},
	{Code: "storm_ambergris", Name: "Storm-Washed Sea Ambergris", Kind: "luxury", BaseValue: 68, MoodDelta: 0, Distribution: "fish"},

	// 3. Foraging, Quarrying & Mining (14 items — clear-day / quarry drops)
	{Code: "bog_iron_ore", Name: "Heavy Bog Iron Ore", Kind: "resource", BaseValue: 10, MoodDelta: 0, Distribution: "quarry"},
	{Code: "coal_seam", Name: "Black Seam Coal Chunk", Kind: "resource", BaseValue: 8, MoodDelta: 0, Distribution: "quarry"},
	{Code: "limestone_block", Name: "Dressed Quarry Limestone", Kind: "resource", BaseValue: 9, MoodDelta: 0, Distribution: "quarry"},
	{Code: "roof_slate", Name: "Split Blue Roofing Slate", Kind: "resource", BaseValue: 9, MoodDelta: 0, Distribution: "quarry"},
	{Code: "river_clay", Name: "Fine Slip River Clay", Kind: "resource", BaseValue: 6, MoodDelta: 0, Distribution: "quarry"},
	{Code: "raw_sulfur", Name: "Yellow Brimstone Sulfur", Kind: "resource", BaseValue: 12, MoodDelta: 0, Distribution: "quarry"},
	{Code: "saltpeter", Name: "Crystalline Wall Saltpeter", Kind: "resource", BaseValue: 13, MoodDelta: 0, Distribution: "quarry"},
	{Code: "oak_gall", Name: "Tannin-Rich Oak Gall Nuts", Kind: "resource", BaseValue: 8, MoodDelta: 0, Distribution: "forage"},
	{Code: "wild_ginger", Name: "Pungent Wild Ginger Root", Kind: "food", BaseValue: 9, MoodDelta: 12, Distribution: "forage"},
	{Code: "juniper_berries", Name: "Crushed Wild Juniper Berries", Kind: "food", BaseValue: 8, MoodDelta: 11, Distribution: "forage"},
	{Code: "pine_pitch", Name: "Sticky Amber Pine Pitch", Kind: "resource", BaseValue: 7, MoodDelta: 0, Distribution: "forage"},
	{Code: "cedar_resin", Name: "Fragrant Red Cedar Resin", Kind: "resource", BaseValue: 10, MoodDelta: 0, Distribution: "forage"},
	{Code: "lichen_dye", Name: "Stone-Scraped Lichen Dye", Kind: "resource", BaseValue: 11, MoodDelta: 0, Distribution: "forage"},
	{Code: "white_truffle", Name: "Rare Pale White Truffle", Kind: "luxury", BaseValue: 42, MoodDelta: 26, Distribution: "forage"},

	// 4. Multi-Step Crafted Goods (14 items — real supply chains via `craft_item`)
	{Code: "wrought_iron_nails", Name: "Keg of Wrought-Iron Nails", Kind: "crafted", BaseValue: 22, MoodDelta: 0, Distribution: "crafted"},
	{Code: "hardwood_charcoal", Name: "Kiln-Burned Hardwood Charcoal", Kind: "crafted", BaseValue: 14, MoodDelta: 0, Distribution: "crafted"},
	{Code: "beeswax_candle", Name: "Dipped Golden Beeswax Candles", Kind: "crafted", BaseValue: 16, MoodDelta: 6, Distribution: "crafted"},
	{Code: "indigo_cloth", Name: "Bolt of Indigo-Dyed Linen", Kind: "crafted", BaseValue: 32, MoodDelta: 0, Distribution: "crafted"},
	{Code: "linen_rope", Name: "Braided Heavy Linen Rope", Kind: "crafted", BaseValue: 18, MoodDelta: 0, Distribution: "crafted"},
	{Code: "cured_bacon", Name: "Hickory-Cured Slab Bacon", Kind: "food", BaseValue: 18, MoodDelta: 21, Distribution: "crafted"},
	{Code: "hopped_ale", Name: "Cask of Dry-Hopped Pale Ale", Kind: "food", BaseValue: 24, MoodDelta: 22, Distribution: "crafted"},
	{Code: "spiced_cider", Name: "Mulled Orchard Spiced Cider", Kind: "food", BaseValue: 22, MoodDelta: 20, Distribution: "crafted"},
	{Code: "blown_glass_bottle", Name: "Hand-Blown Amber Glass Bottle", Kind: "crafted", BaseValue: 26, MoodDelta: 0, Distribution: "crafted"},
	{Code: "parchment_folio", Name: "Bound Calfskin Parchment Folio", Kind: "crafted", BaseValue: 24, MoodDelta: 0, Distribution: "crafted"},
	{Code: "red_sealing_wax", Name: "Sticks of Vermilion Sealing Wax", Kind: "crafted", BaseValue: 19, MoodDelta: 0, Distribution: "crafted"},
	{Code: "brass_compass", Name: "Pocket Gimbaled Brass Compass", Kind: "crafted", BaseValue: 36, MoodDelta: 0, Distribution: "crafted"},
	{Code: "leather_saddlebag", Name: "Reinforced Leather Saddlebag", Kind: "crafted", BaseValue: 42, MoodDelta: 0, Distribution: "crafted"},
	{Code: "herbal_salve", Name: "Apothecary Juniper & Herb Salve", Kind: "crafted", BaseValue: 20, MoodDelta: 16, Distribution: "crafted"},

	// 5. 7-Day Merchant Ship Rotating Foreign Imports (10 items — scarce foreign stock!)
	{Code: "black_peppercorn", Name: "Imported Tellicherry Peppercorns", Kind: "import", BaseValue: 26, MoodDelta: 14, Distribution: "ship_import"},
	{Code: "cinnamon_bark", Name: "Quills of Highland Cinnamon", Kind: "import", BaseValue: 28, MoodDelta: 15, Distribution: "ship_import"},
	{Code: "raw_silk_bolt", Name: "Imported Unbleached Silk Bolt", Kind: "import", BaseValue: 48, MoodDelta: 0, Distribution: "ship_import"},
	{Code: "cobalt_pigment", Name: "Jar of Deep Cobalt Pigment", Kind: "import", BaseValue: 44, MoodDelta: 0, Distribution: "ship_import"},
	{Code: "carbon_steel_billet", Name: "Foreign High-Carbon Steel Billet", Kind: "import", BaseValue: 52, MoodDelta: 0, Distribution: "ship_import"},
	{Code: "ground_glass_lens", Name: "Precision Ground Optical Lens", Kind: "import", BaseValue: 56, MoodDelta: 0, Distribution: "ship_import"},
	{Code: "sandalwood_incense", Name: "Carved Sandalwood Incense Box", Kind: "import", BaseValue: 34, MoodDelta: 16, Distribution: "ship_import"},
	{Code: "cocoa_beans", Name: "Roasted Southern Cocoa Beans", Kind: "import", BaseValue: 30, MoodDelta: 18, Distribution: "ship_import"},
	{Code: "porcelain_tea_service", Name: "Glazed Foreign Porcelain Tea Set", Kind: "import", BaseValue: 64, MoodDelta: 0, Distribution: "ship_import"},
	{Code: "brass_clockwork_gear", Name: "Machined Brass Clockwork Escapement", Kind: "import", BaseValue: 58, MoodDelta: 0, Distribution: "ship_import"},

	// 6. Town Vendors & Guild Shop Stock (8 items — rotating daily vendor showcase!)
	{Code: "surveyors_chain", Name: "Brass Land-Surveyor's Chain", Kind: "tool", BaseValue: 38, MoodDelta: 0, Distribution: "vendor"},
	{Code: "beekeeping_smoker", Name: "Copper Bellows Hive Smoker", Kind: "tool", BaseValue: 26, MoodDelta: 0, Distribution: "vendor"},
	{Code: "brass_printing_type", Name: "Case of Movable Brass Type", Kind: "tool", BaseValue: 45, MoodDelta: 0, Distribution: "vendor"},
	{Code: "apothecary_mortar", Name: "Heavy Granite Apothecary Mortar", Kind: "tool", BaseValue: 28, MoodDelta: 0, Distribution: "vendor"},
	{Code: "grafting_knife", Name: "Curved Orchard Grafting Knife", Kind: "tool", BaseValue: 22, MoodDelta: 0, Distribution: "vendor"},
	{Code: "iron_padlock", Name: "Wrought-Iron Strongbox Padlock", Kind: "tool", BaseValue: 24, MoodDelta: 0, Distribution: "vendor"},
	{Code: "wool_carding_combs", Name: "Pair of Steel Wool-Carding Combs", Kind: "tool", BaseValue: 20, MoodDelta: 0, Distribution: "vendor"},
	{Code: "ledger_inkwell", Name: "Weighted Brass Ledger Inkwell", Kind: "tool", BaseValue: 18, MoodDelta: 0, Distribution: "vendor"},

	// 7. Weather & Rare Event Drops (6 items — triggered on storms, floods, windfalls, frost!)
	{Code: "lightning_fulgurite", Name: "Glassed Lightning Fulgurite Tube", Kind: "relic", BaseValue: 46, MoodDelta: 0, Distribution: "weather_drop"},
	{Code: "flood_silt_gold", Name: "Panned Flood-Silt Gold Flake", Kind: "luxury", BaseValue: 54, MoodDelta: 0, Distribution: "weather_drop"},
	{Code: "windfall_oak_timber", Name: "Seasoned Windfall Oak Timber", Kind: "resource", BaseValue: 20, MoodDelta: 0, Distribution: "weather_drop"},
	{Code: "frost_crystal_salt", Name: "Rime-Harvested Frost Crystal Salt", Kind: "food", BaseValue: 26, MoodDelta: 16, Distribution: "weather_drop"},
	{Code: "storm_wrack_mahogany", Name: "Storm-Wrack Drift Mahogany Plank", Kind: "resource", BaseValue: 38, MoodDelta: 0, Distribution: "weather_drop"},
	{Code: "meteoric_iron_shard", Name: "Cold-Forged Meteoric Iron Shard", Kind: "relic", BaseValue: 62, MoodDelta: 0, Distribution: "weather_drop"},

	// 8. Auction & Collector Magnets (4 items — ultra-low drop rate across dredging/prospecting/caravans!)
	{Code: "bronze_coin_hoard", Name: "Clay Jar of Ancient Bronze Coins", Kind: "relic", BaseValue: 95, MoodDelta: 0, Distribution: "rare_relic"},
	{Code: "gilded_astrolabe_plate", Name: "Engraved Gilded Astrolabe Plate", Kind: "relic", BaseValue: 110, MoodDelta: 0, Distribution: "rare_relic"},
	{Code: "fossilized_ammonite", Name: "Spiral-Chambered Fossil Ammonite", Kind: "relic", BaseValue: 75, MoodDelta: 0, Distribution: "rare_relic"},
	{Code: "carved_ivory_chess_piece", Name: "Antique Carved King Chess Piece", Kind: "relic", BaseValue: 85, MoodDelta: 0, Distribution: "rare_relic"},
}

// ExpandedItemMap allows O(1) lookup of any expanded item by code.
var ExpandedItemMap = map[string]CatalogItemDef{}

// ExpandedCraftingRecipes defines all 14 supply-chain recipes for `craft_item` (1 AP).
var ExpandedCraftingRecipes = map[string]CraftingRecipe{
	"wrought_iron_nails": {OutputCode: "wrought_iron_nails", OutputName: "Keg of Wrought-Iron Nails", Kind: "crafted", BaseValue: 22, Inputs: []string{"bog_iron_ore", "copper_ore", "meteoric_iron_shard"}, AltInputs: []string{"coal_seam", "hardwood_charcoal"}, Qty: 2},
	"hardwood_charcoal":  {OutputCode: "hardwood_charcoal", OutputName: "Kiln-Burned Hardwood Charcoal", Kind: "crafted", BaseValue: 14, Inputs: []string{"driftwood", "timber_crate", "windfall_oak_timber", "pine_pitch"}, Qty: 2},
	"beeswax_candle":     {OutputCode: "beeswax_candle", OutputName: "Dipped Golden Beeswax Candles", Kind: "crafted", BaseValue: 16, MoodDelta: 6, Inputs: []string{"beeswax", "tallow_cake"}, Qty: 2},
	"indigo_cloth":       {OutputCode: "indigo_cloth", OutputName: "Bolt of Indigo-Dyed Linen", Kind: "crafted", BaseValue: 32, Inputs: []string{"flax_fiber", "fine_wool", "raw_silk"}, AltInputs: []string{"indigo_leaf", "lichen_dye"}, Qty: 1},
	"linen_rope":         {OutputCode: "linen_rope", OutputName: "Braided Heavy Linen Rope", Kind: "crafted", BaseValue: 18, Inputs: []string{"flax_fiber", "kelp_bundle", "fine_wool"}, Qty: 2},
	"cured_bacon":        {OutputCode: "cured_bacon", OutputName: "Hickory-Cured Slab Bacon", Kind: "food", BaseValue: 18, MoodDelta: 21, Inputs: []string{"forest_boar_meat", "raw_carcass", "wild_venison"}, AltInputs: []string{"frost_crystal_salt"}, Qty: 2},
	"hopped_ale":         {OutputCode: "hopped_ale", OutputName: "Cask of Dry-Hopped Pale Ale", Kind: "food", BaseValue: 24, MoodDelta: 22, Inputs: []string{"hops_cones", "heirloom_wheat", "buckwheat_grain"}, Qty: 2},
	"spiced_cider":       {OutputCode: "spiced_cider", OutputName: "Mulled Orchard Spiced Cider", Kind: "food", BaseValue: 22, MoodDelta: 20, Inputs: []string{"orchard_apples", "frost_pear", "heirloom_pears"}, AltInputs: []string{"wild_ginger", "cinnamon_bark"}, Qty: 2},
	"blown_glass_bottle": {OutputCode: "blown_glass_bottle", OutputName: "Hand-Blown Amber Glass Bottle", Kind: "crafted", BaseValue: 26, Inputs: []string{"sea_glass", "river_quartz", "lightning_fulgurite"}, AltInputs: []string{"coal_seam"}, Qty: 2},
	"parchment_folio":    {OutputCode: "parchment_folio", OutputName: "Bound Calfskin Parchment Folio", Kind: "crafted", BaseValue: 24, Inputs: []string{"raw_hide", "rabbit_pelt", "tanned_leather"}, AltInputs: []string{"oak_gall"}, Qty: 2},
	"red_sealing_wax":    {OutputCode: "red_sealing_wax", OutputName: "Sticks of Vermilion Sealing Wax", Kind: "crafted", BaseValue: 19, Inputs: []string{"pine_pitch", "cedar_resin", "beeswax"}, Qty: 2},
	"brass_compass":      {OutputCode: "brass_compass", OutputName: "Pocket Gimbaled Brass Compass", Kind: "crafted", BaseValue: 36, Inputs: []string{"copper_ore", "brass_clockwork_gear"}, AltInputs: []string{"river_quartz", "ground_glass_lens"}, Qty: 1},
	"leather_saddlebag":  {OutputCode: "leather_saddlebag", OutputName: "Reinforced Leather Saddlebag", Kind: "crafted", BaseValue: 42, Inputs: []string{"tanned_leather", "prime_pelt"}, AltInputs: []string{"linen_rope", "wrought_iron_nails"}, Qty: 1},
	"herbal_salve":       {OutputCode: "herbal_salve", OutputName: "Apothecary Juniper & Herb Salve", Kind: "crafted", BaseValue: 20, MoodDelta: 16, Inputs: []string{"culinary_herbs", "juniper_berries", "wild_ginger", "red_clover"}, AltInputs: []string{"tallow_cake", "wildflower_honey"}, Qty: 2},
}

func init() {
	for _, it := range ExpandedItemCatalog {
		ExpandedItemMap[it.Code] = it
		MerchantShipBuyPrices[it.Code] = struct {
			Name  string
			Price int64
		}{Name: it.Name, Price: it.BaseValue}
		// Seed vendor items into defaultNPCShopCatalog if they belong to the vendor channel.
		if it.Distribution == "vendor" {
			defaultNPCShopCatalog = append(defaultNPCShopCatalog, NPCShopItem{
				Code:           it.Code,
				ShopName:       "Guild Supply & Hardware Exchange",
				Name:           it.Name,
				Category:       "supply",
				BasePrice:      it.BaseValue,
				CurrentPrice:   it.BaseValue,
				DailyRestock:   3,
				StockRemaining: 3,
				MoodDelta:      it.MoodDelta,
			})
		}
	}
}

// RotatingShipImportsForTick returns the 4 scarce foreign import items available from the
// Merchant Ship / Harbour Trader on a given Day (rotating every 7-Day cycle so prompts stay compact!).
func RotatingShipImportsForTick(tick int64) []CatalogItemDef {
	var all []CatalogItemDef
	for _, it := range ExpandedItemCatalog {
		if it.Distribution == "ship_import" {
			all = append(all, it)
		}
	}
	if len(all) == 0 {
		return nil
	}
	cycle := int((tick / 7))
	out := make([]CatalogItemDef, 0, 4)
	for i := 0; i < 4 && i < len(all); i++ {
		out = append(out, all[(cycle*3+i)%len(all)])
	}
	return out
}

// RollExpandedDrop picks an authentic secondary item from the expanded 84-item catalog for the given
// distribution channel, season, and weather conditions, and adds it directly to the citizen's pack.
func (s *Store) RollExpandedDrop(ctx context.Context, citizenID, channel string, tick int64, isRainy, isStormy bool) (*CraftDrop, error) {
	wd := calendar.DateForDay(tick)
	rng := worldRNG(citizenID, tick, "exp_"+channel)

	// Rare collector relic drop (4% chance on quarry/fish/forage)
	if (channel == "quarry" || channel == "fish" || channel == "forage") && rng.IntN(100) < 4 {
		var relics []CatalogItemDef
		for _, it := range ExpandedItemCatalog {
			if it.Distribution == "rare_relic" {
				relics = append(relics, it)
			}
		}
		if len(relics) > 0 {
			pick := relics[rng.IntN(len(relics))]
			d := CraftDrop{ItemCode: pick.Code, ItemName: pick.Name, Kind: pick.Kind, Qty: 1, BaseValue: pick.BaseValue}
			_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, pick.MoodDelta, d.BaseValue, tick)
			return &d, nil
		}
	}

	// Weather-event rare drop (12% chance when raining/stormy or cold winter)
	if (isRainy || isStormy || wd.Season == "Winter") && rng.IntN(100) < 12 {
		var wdrops []CatalogItemDef
		for _, it := range ExpandedItemCatalog {
			if it.Distribution == "weather_drop" {
				wdrops = append(wdrops, it)
			}
		}
		if len(wdrops) > 0 {
			pick := wdrops[rng.IntN(len(wdrops))]
			d := CraftDrop{ItemCode: pick.Code, ItemName: pick.Name, Kind: pick.Kind, Qty: 1, BaseValue: pick.BaseValue}
			_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, pick.MoodDelta, d.BaseValue, tick)
			return &d, nil
		}
	}

	var pool []CatalogItemDef
	for _, it := range ExpandedItemCatalog {
		if it.Distribution != channel {
			continue
		}
		if it.Season != "" && !strings.EqualFold(it.Season, wd.Season) {
			continue
		}
		// Keep ultra-rare ambergris & white_truffle genuinely rare
		if (it.Code == "storm_ambergris" && !isStormy) || (it.Code == "white_truffle" && rng.IntN(100) < 85) {
			continue
		}
		pool = append(pool, it)
	}
	if len(pool) == 0 {
		return nil, nil
	}
	pick := pool[rng.IntN(len(pool))]
	qty := 1
	if pick.BaseValue <= 10 && rng.IntN(100) < 55 {
		qty = 2
	}
	d := CraftDrop{ItemCode: pick.Code, ItemName: pick.Name, Kind: pick.Kind, Qty: qty, BaseValue: pick.BaseValue}
	if err := s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, pick.MoodDelta, d.BaseValue, tick); err != nil {
		return nil, err
	}
	return &d, nil
}

// CraftSupplyItem (1 AP) executes one of the 14 multi-step supply-chain crafting recipes.
// If the citizen has a matching secondary catalyst input, they craft +1 bonus unit!
func (s *Store) CraftSupplyItem(ctx context.Context, citizenID, targetCode string, tick int64) (CraftDrop, string, error) {
	code := strings.ToLower(strings.TrimSpace(targetCode))
	rec, ok := ExpandedCraftingRecipes[code]
	if !ok {
		return CraftDrop{}, "", fmt.Errorf("%w: unknown craft_item recipe %q (examples: wrought_iron_nails, hardwood_charcoal, beeswax_candle, indigo_cloth, linen_rope, cured_bacon, hopped_ale, spiced_cider, blown_glass_bottle, parchment_folio, red_sealing_wax, brass_compass, leather_saddlebag, herbal_salve)", ErrInvalidInput, targetCode)
	}
	pack, err := s.ListPackItems(ctx, citizenID)
	if err != nil {
		return CraftDrop{}, "", err
	}
	have := map[string]int{}
	for _, p := range pack {
		have[p.ItemCode] = p.Qty
	}
	usedPrimary := ""
	for _, in := range rec.Inputs {
		if have[in] >= 1 {
			usedPrimary = in
			break
		}
	}
	if usedPrimary == "" {
		return CraftDrop{}, "", fmt.Errorf("%w: crafting %s requires 1 of [%s] in your backpack", ErrInvalidInput, rec.OutputCode, strings.Join(rec.Inputs, ", "))
	}
	if _, err := s.ConsumePackItem(ctx, citizenID, usedPrimary, 1, tick); err != nil {
		return CraftDrop{}, "", err
	}
	qty := rec.Qty
	usedBonus := ""
	for _, alt := range rec.AltInputs {
		if alt != usedPrimary && have[alt] >= 1 {
			if _, err := s.ConsumePackItem(ctx, citizenID, alt, 1, tick); err == nil {
				qty++
				usedBonus = alt
				break
			}
		}
	}
	drop := CraftDrop{
		ItemCode:  rec.OutputCode,
		ItemName:  rec.OutputName,
		Kind:      rec.Kind,
		Qty:       qty,
		BaseValue: rec.BaseValue,
	}
	if err := s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, drop.Qty, rec.MoodDelta, drop.BaseValue, tick); err != nil {
		return CraftDrop{}, "", err
	}
	note := fmt.Sprintf("Crafted %dx %s from %s", qty, rec.OutputName, usedPrimary)
	if usedBonus != "" {
		note += fmt.Sprintf(" + %s (catalyst bonus!)", usedBonus)
	}
	return drop, note, nil
}
