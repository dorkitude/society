package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/self-governing-society/society/internal/calendar"
	"github.com/self-governing-society/society/internal/genome"
	"github.com/self-governing-society/society/internal/models"
)

// --- Data Models for Stardew Life-Sim, Romance, Aging, Wizard Reproduction, Thrift Store & Professions ---

type CitizenLifeInfo struct {
	CitizenID     string `json:"citizen_id"`
	AgeYears      int    `json:"age_years"`
	LifeStage     string `json:"life_stage"`
	BirthTick     int64  `json:"birth_tick"`
	ParentAID     string `json:"parent_a_id,omitempty"`
	ParentBID     string `json:"parent_b_id,omitempty"`
	Generation    int    `json:"generation"`
	GeneBoostTier int    `json:"gene_boost_tier"`
}

type RomanceBond struct {
	CitizenA            string  `json:"citizen_a"`
	CitizenB            string  `json:"citizen_b"`
	PartnerID           string  `json:"partner_id,omitempty"`
	PartnerHandle       string  `json:"partner_handle,omitempty"`
	PartnerName         string  `json:"partner_name,omitempty"`
	Affection           float64 `json:"affection"` // 0..100
	Status              string  `json:"status"`    // courting | partnered | married
	AnniversaryTick     int64   `json:"anniversary_tick"`
	DatesCount          int     `json:"dates_count"`
	LastWeaveTick       int64   `json:"last_weave_tick"`
	LastInteractionTick int64   `json:"last_interaction_tick"`
}

type CitizenPet struct {
	ID           string `json:"id"`
	OwnerID      string `json:"owner_id"`
	Species      string `json:"species"` // cat | hound | fox | tortoise | barn_owl
	Name         string `json:"name"`
	Loyalty      int    `json:"loyalty"` // 0..100
	LastCareTick int64  `json:"last_care_tick"`
}

type ArtisanVessel struct {
	ID         string `json:"id"`
	OwnerID    string `json:"owner_id"`
	VesselKind string `json:"vessel_kind"` // keg | preserves_jar | cheese_press | oil_press
	InputCode  string `json:"input_code"`
	OutputCode string `json:"output_code"`
	OutputName string `json:"output_name"`
	OutputVal  int64  `json:"output_val"`
	StartTick  int64  `json:"start_tick"`
	ReadyTick  int64  `json:"ready_tick"`
	Collected  bool   `json:"collected"`
}

type CivicBundleStatus struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	RewardPerk  string   `json:"reward_perk"`
	Required    int      `json:"required"`
	Filled      int      `json:"filled"`
	Completed   bool     `json:"completed"`
	AcceptedCSV string   `json:"accepted_examples"`
	Donors      []string `json:"donors,omitempty"`
}

type FestivalEntry struct {
	ID         string `json:"id"`
	Tick       int64  `json:"tick"`
	CitizenID  string `json:"citizen_id"`
	Handle     string `json:"handle,omitempty"`
	ItemCode   string `json:"item_code"`
	ItemName   string `json:"item_name"`
	Score      int    `json:"score"`
	Ribbon     string `json:"ribbon"` // Gold | Silver | Bronze
	PrizeLumen int64  `json:"prize_lumens"`
}

type ProfessionActionSpec struct {
	ProfessionCode string `json:"profession_code"`
	BasicCode      string `json:"basic_code"`
	BasicName      string `json:"basic_name"`
	BasicDesc      string `json:"basic_desc"`
	SpecialtyCode  string `json:"specialty_code"`
	SpecialtyName  string `json:"specialty_name"`
	SpecialtyAP    int    `json:"specialty_ap"`
	SpecialtyDesc  string `json:"specialty_desc"`
	StipendCredits int64  `json:"stipend_credits"` // Paid from PORT_TRADE_EXPORT if > 0
}

// ProfessionActions defines the 1 FREE (0 AP) Basic Profession Action + 1 Exclusive Signature Action
// for every one of the 18 world professions!
var ProfessionActions = map[string]ProfessionActionSpec{
	"yeoman_farmer": {
		ProfessionCode: "yeoman_farmer",
		BasicCode:      "tend_crops",
		BasicName:      "Tend & Irrigate Field",
		BasicDesc:      "Weed & irrigate crops -> +2 fresh seasonal_produce in pack",
		SpecialtyCode:  "graft_orchard",
		SpecialtyName:  "Heirloom Orchard Grafting",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Graft & harvest prized orchard fruit (+2 heirloom_pears, Ł12 value each) & enrich your land fertility",
	},
	"wild_forager": {
		ProfessionCode: "wild_forager",
		BasicCode:      "gather_herbs",
		BasicName:      "Gather Woodland Herbs",
		BasicDesc:      "Snip culinary & tea herbs (works even in rain!) -> +2 culinary_herbs",
		SpecialtyCode:  "forage_rare_spores",
		SpecialtyName:  "Deep-Canopy Spore Hunt",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Track rare cellar mushroom spores & wildflower blossoms (works in any weather!) -> rare_spores + wild_blossoms",
	},
	"river_fisher": {
		ProfessionCode: "river_fisher",
		BasicCode:      "mend_nets",
		BasicName:      "Check Bank Lines & Mend Nets",
		BasicDesc:      "Pull dawn bank-lines -> +1 river_trout + +1 river_crayfish",
		SpecialtyCode:  "dive_river_pearls",
		SpecialtyName:  "Deep-Pool Pearl Dive",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Dive clear river pools -> guaranteed silver_salmon + high chance of prized river_pearl (Ł36) or river_quartz!",
	},
	"fletcher_wright": {
		ProfessionCode: "fletcher_wright",
		BasicCode:      "whittle_shafts",
		BasicName:      "Whittle Ash Arrow Shafts",
		BasicDesc:      "Shape seasoned ash shafts -> +2 arrows_bundle in pack",
		SpecialtyCode:  "craft_masterwork_bow",
		SpecialtyName:  "Carve Masterwork Yew Longbow",
		SpecialtyAP:    3,
		SpecialtyDesc:  "Carve a balanced masterwork_longbow (Ł34 value, prized luxury/export!)",
	},
	"hunter_trapper": {
		ProfessionCode: "hunter_trapper",
		BasicCode:      "check_snares",
		BasicName:      "Check Perimeter Snares",
		BasicDesc:      "Inspect morning traps -> +1 wild_pheasant + +1 raw_hide",
		SpecialtyCode:  "track_trophy_game",
		SpecialtyName:  "Track Prime Wilderness Game",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Uses 1 arrows_bundle -> guaranteed prime_pelt (Ł13) + 2 wild_venison + high chance of white_stag_pelt (Ł32)!",
	},
	"leather_tanner": {
		ProfessionCode: "leather_tanner",
		BasicCode:      "cure_scraps",
		BasicName:      "Cure & Oil Leather Scraps",
		BasicDesc:      "Dress hide trimmings -> +2 leather_straps (Ł6 each)",
		SpecialtyCode:  "craft_luxury_satchel",
		SpecialtyName:  "Stitch Artisan Leather Satchel",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Consumes 1 tanned_leather -> crafts an artisan_satchel (Ł30 luxury good & Thrift/P2P hit!)",
	},
	"master_architect": {
		ProfessionCode: "master_architect",
		BasicCode:      "draft_sketches",
		BasicName:      "Draft Elevation Sketches",
		BasicDesc:      "Sketch architectural elevations -> +1 blueprint_folio (Ł8)",
		SpecialtyCode:  "architectural_masterplan",
		SpecialtyName:  "Estate Masterplan & Structural Tune",
		SpecialtyAP:    2,
		SpecialtyDesc:  "FREE full opaque Household diagnostic + directly raises your House's Aesthetics & Structural Integrity +3!",
	},
	"astral_astronomer": {
		ProfessionCode: "astral_astronomer",
		BasicCode:      "log_ephemeris",
		BasicName:      "Log Meridian Ephemeris",
		BasicDesc:      "Calibrate brass sights & log transit -> +1 star_chart (Ł8)",
		SpecialtyCode:  "chart_constellation",
		SpecialtyName:  "Engrave Celestial Atlas Plate",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Engrave an archival celestial_almanac (Ł22 value, museum-donatable!) + Renown & Epistemic lift",
	},
	"sky_seer": {
		ProfessionCode: "sky_seer",
		BasicCode:      "read_barometer",
		BasicName:      "Read High-Spire Barometer",
		BasicDesc:      "Log atmospheric omen -> +1 weather_almanac (Ł7)",
		SpecialtyCode:  "issue_sky_forecast",
		SpecialtyName:  "Publish Official Spire Sky-Forecast",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Post verified weather bulletin to #sky-watch & earn +Ł12 Spire stipend + Renown!",
		StipendCredits: 12,
	},
	"natural_philosopher": {
		ProfessionCode: "natural_philosopher",
		BasicCode:      "record_observation",
		BasicName:      "Record Natural Experiment",
		BasicDesc:      "Compile laboratory observation -> +1 field_notes (Ł8)",
		SpecialtyCode:  "distill_reagent",
		SpecialtyName:  "Distill Botanical Reagent & Tonic",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Synthesize a fine alchemical_reagent (Ł20 value, soothing tonic or museum/Thrift treasure!)",
	},
	"numeracy_fellow": {
		ProfessionCode: "numeracy_fellow",
		BasicCode:      "tally_tables",
		BasicName:      "Compile Actuarial Tables",
		BasicDesc:      "Compute civic odds & ratios -> +1 actuarial_table (Ł8)",
		SpecialtyCode:  "actuarial_audit",
		SpecialtyName:  "Collegium Actuarial Assay",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Perform precision fiscal/mechanism verification -> earns +Ł12 Guild assay fee + Craft & Epistemic boost!",
		StipendCredits: 12,
	},
	"exchequer_economist": {
		ProfessionCode: "exchequer_economist",
		BasicCode:      "price_survey",
		BasicName:      "Survey Mall & Market Prices",
		BasicDesc:      "Index daily shop spreads -> +1 price_ledger (Ł8)",
		SpecialtyCode:  "publish_fiscal_brief",
		SpecialtyName:  "Publish City Budget Brief",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Post macro liquidity & price report to #bourse -> earns +Ł12 Mint stipend + Renown!",
		StipendCredits: 12,
	},
	"cipher_warden": {
		ProfessionCode: "cipher_warden",
		BasicCode:      "verify_seals",
		BasicName:      "Verify Civic Contract Seals",
		BasicDesc:      "Assay wax & cipher seals -> +1 cipher_seal (Ł8)",
		SpecialtyCode:  "red_team_inspection",
		SpecialtyName:  "Vault Red-Team Inspection",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Stress-test active charters/ventures for exploits -> earns +Ł12 Vault security stipend + Civic Agency!",
		StipendCredits: 12,
	},
	"broadsheet_chronicler": {
		ProfessionCode: "broadsheet_chronicler",
		BasicCode:      "sketch_dispatch",
		BasicName:      "Sketch Town-Square Dispatch",
		BasicDesc:      "Draft crisp street column -> +1 penny_pamphlet (Ł7)",
		SpecialtyCode:  "publish_broadsheet",
		SpecialtyName:  "Print Special-Edition Broadsheet",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Publish front-page chronicle to #hearth -> earns +Ł12 street readership sales + Renown!",
		StipendCredits: 12,
	},
	"charter_legist": {
		ProfessionCode: "charter_legist",
		BasicCode:      "draft_clauses",
		BasicName:      "Draft Model Statutory Clauses",
		BasicDesc:      "Refine legal drafting templates -> +1 clause_compendium (Ł8)",
		SpecialtyCode:  "legal_counsel",
		SpecialtyName:  "Chancery Statutory Counsel",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Deliver authoritative charter counsel in #assembly -> earns +Ł12 Chancery fee + Civic Agency!",
		StipendCredits: 12,
	},
	"ledger_inquisitor": {
		ProfessionCode: "ledger_inquisitor",
		BasicCode:      "audit_receipts",
		BasicName:      "Cross-Check Public Receipts",
		BasicDesc:      "Reconcile civic disbursements -> +1 audit_slip (Ł8)",
		SpecialtyCode:  "forensic_inquest",
		SpecialtyName:  "Forensic Ledger Inquest",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Audit public/House spending flows -> earns +Ł12 Assayer stipend + Civic Agency & Renown!",
		StipendCredits: 12,
	},
	"bourse_factor": {
		ProfessionCode: "bourse_factor",
		BasicCode:      "quote_spreads",
		BasicName:      "Quote Bourse Spreads",
		BasicDesc:      "Post bid-ask clearing slip -> +1 trade_bill (Ł8)",
		SpecialtyCode:  "broker_arbitrage",
		SpecialtyName:  "Broker Clearinghouse Arbitrage",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Clear wholesale Mall/Market spreads -> earns +Ł14 clearing commission + Craft Mastery!",
		StipendCredits: 14,
	},
	"precedent_archivist": {
		ProfessionCode: "precedent_archivist",
		BasicCode:      "catalog_folios",
		BasicName:      "Catalog Historic Folios",
		BasicDesc:      "Index republic precedents -> +1 archival_folio (Ł8)",
		SpecialtyCode:  "curate_chronicle",
		SpecialtyName:  "Bind Illuminated Epoch Chronicle",
		SpecialtyAP:    2,
		SpecialtyDesc:  "Compile an illuminated epoch_chronicle (Ł22 value, museum-donatable!) + Renown & Epistemic lift",
	},
}

// LookupProfessionSpec returns the basic & specialty actions for a profession (falling back safely).
func LookupProfessionSpec(prof string) ProfessionActionSpec {
	p := strings.ToLower(strings.TrimSpace(prof))
	if spec, ok := ProfessionActions[p]; ok {
		return spec
	}
	return ProfessionActions["charter_legist"]
}

// ThriftStoreExtraPrices extends MerchantShipBuyPrices with all new Stardew, cooked, brewed,
// mined, floral, artistic, and profession items so the Mall Thrift Store NPC buys everything!
var ThriftStoreExtraPrices = map[string]struct {
	Name  string
	Price int64
}{
	// Cooked meals & artisan goods
	"hearth_pie":          {Name: "Warm Homestead Hearth Pie", Price: 12},
	"salmon_chowder":      {Name: "Creamy Smoked Salmon Chowder", Price: 14},
	"berry_tart":          {Name: "Glazed Wildberry Tart", Price: 13},
	"venison_stew":        {Name: "Hunter's Spiced Venison Stew", Price: 15},
	"truffle_risotto":     {Name: "Velvet Black-Truffle Risotto", Price: 28},
	"honey_roast":         {Name: "Honey-Glazed Orchard Roast", Price: 16},
	"aged_berry_wine":     {Name: "Cask-Aged Wildberry Wine", Price: 24},
	"golden_mead":         {Name: "Cellar-Aged Golden Mead", Price: 26},
	"truffle_oil":         {Name: "Pressed Black Truffle Oil", Price: 38},
	"artisan_cheese":      {Name: "Aged Farmhouse Wheel Cheese", Price: 20},
	"spiced_preserves":    {Name: "Spiced Orchard Preserves", Price: 18},
	// Homestead, garden, apiary, animals, fungi, orchard
	"seasonal_produce":    {Name: "Fresh Seasonal Produce Basket", Price: 4},
	"heirloom_pears":      {Name: "Grafted Heirloom Honey-Pears", Price: 12},
	"culinary_herbs":      {Name: "Fresh Culinary Herb Bundle", Price: 5},
	"rare_spores":         {Name: "Rare Canopy Spore Vial", Price: 14},
	"wild_blossoms":       {Name: "Fragrant Wildflower Bouquet", Price: 9},
	"spring_tulip":        {Name: "Heirloom Spring Tulip Bouquet", Price: 8},
	"summer_sunflower":    {Name: "Sun-Gold Sunflower Bouquet", Price: 8},
	"autumn_dahlia":       {Name: "Velvet Autumn Dahlia Bouquet", Price: 9},
	"winter_snowdrop":     {Name: "Frost-Bloom Snowdrop Bouquet", Price: 10},
	"moonlit_rose":        {Name: "Rare Moonlit Indigo Rose", Price: 26},
	"wildflower_honey":    {Name: "Jar of Wildflower Honey", Price: 10},
	"beeswax":             {Name: "Filtered Golden Beeswax Block", Price: 8},
	"fresh_eggs":          {Name: "Basket of Fresh Coop Eggs", Price: 6},
	"golden_egg":          {Name: "Lustrous Golden Coop Egg", Price: 24},
	"goat_milk":           {Name: "Jug of Fresh Dairy Milk", Price: 7},
	"fine_wool":           {Name: "Combed Fine Fleece Wool", Price: 9},
	"raw_silk":            {Name: "Spool of Shimmering Raw Silk", Price: 14},
	"glow_cap":            {Name: "Bioluminescent Cellar Glow-Cap", Price: 16},
	"maple_syrup":         {Name: "Amber Tapped Maple Syrup", Price: 11},
	"birch_sap":           {Name: "Sweet Spring Birch Sap", Price: 7},
	"oak_resin":           {Name: "Aromatic Oak Resin", Price: 8},
	"orchard_apples":      {Name: "Crisp Orchard Apples", Price: 6},
	// Geodes, prospecting, beachcombing, relics, jewelry, decor, art
	"clay":                {Name: "Riverbank Potter's Clay", Price: 4},
	"river_quartz":        {Name: "Clear River Quartz Crystal", Price: 8},
	"copper_ore":          {Name: "Raw Hillside Copper Ore", Price: 7},
	"amber_shard":         {Name: "Fossilized Golden Amber Shard", Price: 14},
	"moonstone":           {Name: "Iridescent Moonstone Gem", Price: 22},
	"fossil_trilobite":    {Name: "Ancient Stone Fossil", Price: 16},
	"sealed_geode":        {Name: "Unopened Mineral Geode", Price: 9},
	"amethyst":            {Name: "Faceted Violet Amethyst", Price: 18},
	"star_sapphire":       {Name: "Celestial Star Sapphire", Price: 36},
	"emerald_shard":       {Name: "Deep Forest Emerald", Price: 28},
	"ancient_coin":        {Name: "Pre-Republic Silver Coin", Price: 20},
	"tarnished_relic":     {Name: "Tarnished Antique Relic", Price: 12},
	"restored_heirloom":   {Name: "Appraised Restored Heirloom", Price: 46},
	"pearl_locket":        {Name: "Engraved River-Pearl Locket", Price: 44},
	"amber_brooch":        {Name: "Carved Amber Filigree Brooch", Price: 30},
	"moonstone_ring":      {Name: "Silver Moonstone Signet Ring", Price: 38},
	"brass_pocket_watch":  {Name: "Engraved Brass Pocket Watch", Price: 34},
	"glazed_vase":         {Name: "Kiln-Glazed Ceramic Vase", Price: 18},
	"stained_lantern":     {Name: "Sea-Glass Stained Lantern", Price: 22},
	"woven_tapestry":      {Name: "Hand-Woven Wool Tapestry", Price: 24},
	"sea_glass":           {Name: "Frosted Shoreline Sea-Glass", Price: 7},
	"kelp_bundle":         {Name: "Mineral Tidepool Kelp", Price: 5},
	"driftwood":           {Name: "Silvered Shoreline Driftwood", Price: 5},
	"pearl_oyster":        {Name: "Tidepool Pearl Oyster", Price: 15},
	"message_bottle":      {Name: "Washed-Ashore Bottle Note", Price: 10},
	"canvas_painting":     {Name: "Original Plein-Air Painting", Price: 20},
	"ballad_sheet":        {Name: "Illuminated Folk Ballad Sheet", Price: 14},
	"vintage_book":        {Name: "Thrifted Vintage Almanac", Price: 12},
	// Profession basics & exclusives
	"river_crayfish":      {Name: "Fresh River Crayfish", Price: 5},
	"masterwork_longbow":  {Name: "Masterwork Yew Longbow", Price: 34},
	"leather_straps":      {Name: "Oiled Utility Leather Straps", Price: 6},
	"artisan_satchel":     {Name: "Hand-Stitched Artisan Satchel", Price: 30},
	"blueprint_folio":     {Name: "Architectural Elevation Folio", Price: 8},
	"star_chart":          {Name: "Meridian Star Chart", Price: 8},
	"celestial_almanac":   {Name: "Engraved Celestial Almanac", Price: 22},
	"weather_almanac":     {Name: "Barometer Sky-Omen Sheet", Price: 7},
	"field_notes":         {Name: "Natural Philosophy Field Notes", Price: 8},
	"alchemical_reagent":  {Name: "Distilled Botanical Reagent", Price: 20},
	"actuarial_table":     {Name: "Actuarial Probability Table", Price: 8},
	"price_ledger":        {Name: "Market Price Index Sheet", Price: 8},
	"cipher_seal":         {Name: "Verified Cipher Wax Seal", Price: 8},
	"penny_pamphlet":      {Name: "Town-Square Penny Pamphlet", Price: 7},
	"clause_compendium":   {Name: "Model Charter Clauses Sheet", Price: 8},
	"audit_slip":          {Name: "Reconciled Public Audit Slip", Price: 8},
	"trade_bill":          {Name: "Bourse Clearing Trade Bill", Price: 8},
	"archival_folio":      {Name: "Cataloged Archival Folio", Price: 8},
	"epoch_chronicle":     {Name: "Illuminated Epoch Chronicle", Price: 22},
}

// LookupThriftBuyPrice returns the NPC Thrift Store buy price for any pack item (never unsellable!).
func LookupThriftBuyPrice(code string, fallbackBaseVal int64, fallbackName string) (name string, price int64) {
	c := strings.ToLower(strings.TrimSpace(code))
	if spec, ok := MerchantShipBuyPrices[c]; ok {
		return spec.Name, spec.Price
	}
	if spec, ok := ThriftStoreExtraPrices[c]; ok {
		return spec.Name, spec.Price
	}
	p := fallbackBaseVal
	if p <= 0 {
		p = 4
	} else {
		p = max(2, (p*85+50)/100)
	}
	if fallbackName == "" {
		fallbackName = c
	}
	return fallbackName, p
}

// --- Schema Initialization & Migrations ---

func (s *Store) initStardewLifeSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS citizen_romances (
	citizen_a             TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	citizen_b             TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	affection             REAL NOT NULL DEFAULT 0,
	status                TEXT NOT NULL DEFAULT 'courting' CHECK (status IN ('courting', 'partnered', 'married', 'parted')),
	anniversary_tick      INTEGER NOT NULL DEFAULT 0,
	dates_count           INTEGER NOT NULL DEFAULT 0,
	last_weave_tick       INTEGER NOT NULL DEFAULT -100,
	last_interaction_tick INTEGER NOT NULL DEFAULT 0,
	updated_at            TEXT NOT NULL,
	PRIMARY KEY (citizen_a, citizen_b),
	CHECK (citizen_a < citizen_b)
);
CREATE INDEX IF NOT EXISTS idx_romances_a ON citizen_romances(citizen_a, affection DESC);
CREATE INDEX IF NOT EXISTS idx_romances_b ON citizen_romances(citizen_b, affection DESC);

CREATE TABLE IF NOT EXISTS citizen_pets (
	id             TEXT PRIMARY KEY,
	owner_id       TEXT NOT NULL UNIQUE REFERENCES citizens(id) ON DELETE RESTRICT,
	species        TEXT NOT NULL,
	name           TEXT NOT NULL,
	loyalty        INTEGER NOT NULL DEFAULT 25,
	last_care_tick INTEGER NOT NULL DEFAULT 0,
	created_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS artisan_vessels (
	id          TEXT PRIMARY KEY,
	owner_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	vessel_kind TEXT NOT NULL,
	input_code  TEXT NOT NULL,
	output_code TEXT NOT NULL,
	output_name TEXT NOT NULL,
	output_val  INTEGER NOT NULL,
	start_tick  INTEGER NOT NULL,
	ready_tick  INTEGER NOT NULL,
	collected   INTEGER NOT NULL DEFAULT 0,
	created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_artisan_owner ON artisan_vessels(owner_id, collected, ready_tick);

CREATE TABLE IF NOT EXISTS citizen_homesteads (
	citizen_id        TEXT PRIMARY KEY REFERENCES citizens(id) ON DELETE RESTRICT,
	garden_level      INTEGER NOT NULL DEFAULT 1,
	apiary_level      INTEGER NOT NULL DEFAULT 1,
	animal_affection  INTEGER NOT NULL DEFAULT 20,
	fungi_level       INTEGER NOT NULL DEFAULT 1,
	orchard_taps      INTEGER NOT NULL DEFAULT 1,
	arts_xp           INTEGER NOT NULL DEFAULT 0,
	cooking_xp        INTEGER NOT NULL DEFAULT 0,
	last_garden_tick  INTEGER NOT NULL DEFAULT 0,
	last_apiary_tick  INTEGER NOT NULL DEFAULT 0,
	last_animal_tick  INTEGER NOT NULL DEFAULT 0,
	last_fungi_tick   INTEGER NOT NULL DEFAULT 0,
	last_orchard_tick INTEGER NOT NULL DEFAULT 0,
	updated_at        TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS civic_bundles (
	code              TEXT PRIMARY KEY,
	name              TEXT NOT NULL,
	reward_perk       TEXT NOT NULL,
	required_count    INTEGER NOT NULL DEFAULT 6,
	completed         INTEGER NOT NULL DEFAULT 0,
	completed_tick    INTEGER NOT NULL DEFAULT 0,
	accepted_examples TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS civic_bundle_donations (
	id          TEXT PRIMARY KEY,
	bundle_code TEXT NOT NULL REFERENCES civic_bundles(code) ON DELETE CASCADE,
	citizen_id  TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	item_code   TEXT NOT NULL,
	item_name   TEXT NOT NULL,
	tick        INTEGER NOT NULL,
	created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_bundle_don_cit ON civic_bundle_donations(citizen_id, tick DESC);

CREATE TABLE IF NOT EXISTS thrift_bin_items (
	id          TEXT PRIMARY KEY,
	seller_id   TEXT NOT NULL,
	item_code   TEXT NOT NULL,
	item_name   TEXT NOT NULL,
	kind        TEXT NOT NULL DEFAULT 'resource',
	base_value  INTEGER NOT NULL DEFAULT 5,
	mood_delta  INTEGER NOT NULL DEFAULT 0,
	sold_tick   INTEGER NOT NULL,
	claimed_by  TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_thrift_open ON thrift_bin_items(claimed_by, sold_tick DESC);

CREATE TABLE IF NOT EXISTS festival_entries (
	id           TEXT PRIMARY KEY,
	tick         INTEGER NOT NULL,
	citizen_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	item_code    TEXT NOT NULL,
	item_name    TEXT NOT NULL,
	score        INTEGER NOT NULL,
	ribbon       TEXT NOT NULL,
	prize_lumens INTEGER NOT NULL DEFAULT 0,
	created_at   TEXT NOT NULL,
	UNIQUE(tick, citizen_id)
);

CREATE TABLE IF NOT EXISTS time_capsules (
	id            TEXT PRIMARY KEY,
	creator_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	item_code     TEXT NOT NULL DEFAULT '',
	item_name     TEXT NOT NULL DEFAULT '',
	letter        TEXT NOT NULL,
	buried_tick   INTEGER NOT NULL,
	unlock_tick   INTEGER NOT NULL,
	unearthed_by  TEXT NOT NULL DEFAULT '',
	unearthed_tick INTEGER NOT NULL DEFAULT 0,
	created_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS bathhouse_visits (
	id         TEXT PRIMARY KEY,
	citizen_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_bathhouse_tick ON bathhouse_visits(tick DESC, citizen_id);

CREATE TABLE IF NOT EXISTS life_activity_log (
	id         TEXT PRIMARY KEY,
	citizen_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	category   TEXT NOT NULL, -- romance | family | pet | craft | homestead | gathering | culture | civic | wellness | profession | gift
	action     TEXT NOT NULL,
	summary    TEXT NOT NULL DEFAULT '',
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_life_act_cit_tick ON life_activity_log(citizen_id, tick DESC);
`
	if _, err := s.writer.ExecContext(ctx, ddl); err != nil {
		return err
	}

	// Seed the 4 Stardew-style Civic Curio Hall Community Bundles idempotently.
	bundles := []struct {
		code, name, perk, examples string
		req                        int
	}{
		{"seasonal_pantry", "Seasonal Pantry & Hearth Wing", "Town-wide +10% cooking & forage vitality", "spring_morels, wild_blackberries, golden_chanterelles, black_truffles, wildflower_honey, maple_syrup, hearth_pie, berry_tart, aged_berry_wine", 8},
		{"river_and_tide", "River & Tidepool Wing", "Town-wide +10% fishing & beachcomb luck", "river_trout, silver_salmon, golden_sturgeon, river_pearl, sea_glass, pearl_oyster, kelp_bundle, salmon_chowder", 8},
		{"earth_and_gems", "Earth, Fossils & Gem Vault", "Free Mall Geode Cracking & +5 Craft Mastery", "river_quartz, amber_shard, moonstone, fossil_trilobite, amethyst, star_sapphire, emerald_shard, restored_heirloom", 8},
		{"artisan_and_stars", "Artisan, Blooms & Starlight Gallery", "Town-wide +8 Renown & Free Bathhouse Soaks", "moonlit_rose, glazed_vase, stained_lantern, canvas_painting, pearl_locket, celestial_almanac, epoch_chronicle, golden_mead, truffle_oil", 8},
	}
	for _, b := range bundles {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO civic_bundles (code, name, reward_perk, required_count, completed, completed_tick, accepted_examples)
			VALUES (?, ?, ?, ?, 0, 0, ?)`,
			b.code, b.name, b.perk, b.req, b.examples)
	}

	// Migrate citizens table with aging, lineage, and Gene Maximization Elixir columns idempotently.
	existing := map[string]bool{}
	rows, err := s.writer.QueryContext(ctx, `PRAGMA table_info(citizens)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk) == nil {
			existing[name] = true
		}
	}
	_ = rows.Close()

	alterCols := []struct{ name, ddl string }{
		{"birth_tick", "ALTER TABLE citizens ADD COLUMN birth_tick INTEGER NOT NULL DEFAULT 0"},
		{"age_years", "ALTER TABLE citizens ADD COLUMN age_years INTEGER NOT NULL DEFAULT 0"},
		{"parent_a_id", "ALTER TABLE citizens ADD COLUMN parent_a_id TEXT NOT NULL DEFAULT ''"},
		{"parent_b_id", "ALTER TABLE citizens ADD COLUMN parent_b_id TEXT NOT NULL DEFAULT ''"},
		{"generation", "ALTER TABLE citizens ADD COLUMN generation INTEGER NOT NULL DEFAULT 1"},
		{"gene_boost_tier", "ALTER TABLE citizens ADD COLUMN gene_boost_tier INTEGER NOT NULL DEFAULT 0"},
	}
	for _, col := range alterCols {
		if !existing[col.name] {
			if _, err := s.writer.ExecContext(ctx, col.ddl); err != nil {
				return fmt.Errorf("add column citizens.%s: %w", col.name, err)
			}
		}
	}
	// Backfill deterministic varied starting ages (19..48) for any existing citizens with age_years == 0.
	cRows, err := s.reader.QueryContext(ctx, `SELECT id FROM citizens WHERE age_years <= 0`)
	if err == nil {
		var toSeed []string
		for cRows.Next() {
			var id string
			if cRows.Scan(&id) == nil {
				toSeed = append(toSeed, id)
			}
		}
		_ = cRows.Close()
		for _, id := range toSeed {
			h := fnv.New32a()
			_, _ = h.Write([]byte("age:" + id))
			age := 19 + int(h.Sum32()%30) // 19..48 years old
			_, _ = s.writer.ExecContext(ctx, `UPDATE citizens SET age_years = ? WHERE id = ? AND age_years <= 0`, age, id)
		}
	}
	return nil
}

func (s *Store) recordLifeActivity(ctx context.Context, citizenID, category, action, summary string, tick int64) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = s.writer.ExecContext(ctx, `
		INSERT INTO life_activity_log (id, citizen_id, category, action, summary, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"life-"+uuid.NewString()[:12], citizenID, category, action, summary, tick, now)
}

func lifeStageForAge(age int, race string) string {
	maxAge := raceMaxLifespan(race)
	ratio := float64(age) / math.Max(60.0, float64(maxAge))
	switch {
	case age < 14:
		return "Child"
	case age < 22:
		return "Young Adult"
	case ratio < 0.55:
		return "Prime"
	case ratio < 0.80:
		return "Seasoned"
	default:
		return "Elder"
	}
}

func raceMaxLifespan(race string) int {
	r := strings.ToLower(race)
	switch {
	case strings.Contains(r, "high elf"):
		return 380
	case strings.Contains(r, "sylvan elf"):
		return 280
	case strings.Contains(r, "dwarf"):
		return 220
	case strings.Contains(r, "gnome"):
		return 170
	case strings.Contains(r, "tiefling"):
		return 115
	case strings.Contains(r, "halfling"):
		return 105
	case strings.Contains(r, "goblin"):
		return 60
	case strings.Contains(r, "orc"):
		return 75
	default:
		return 85
	}
}

// GetCitizenLifeInfo fetches a citizen's age, generation, parents, and pending Gene Elixir boost.
func (s *Store) GetCitizenLifeInfo(ctx context.Context, citizenID string) CitizenLifeInfo {
	var info CitizenLifeInfo
	info.CitizenID = citizenID
	var race string
	_ = s.reader.QueryRowContext(ctx, `
		SELECT COALESCE(age_years, 24), COALESCE(birth_tick, 0), COALESCE(parent_a_id, ''), COALESCE(parent_b_id, ''),
		       COALESCE(generation, 1), COALESCE(gene_boost_tier, 0), COALESCE(race, 'Vesperian Human')
		FROM citizens WHERE id = ?`, citizenID).Scan(
		&info.AgeYears, &info.BirthTick, &info.ParentAID, &info.ParentBID, &info.Generation, &info.GeneBoostTier, &race)
	info.LifeStage = lifeStageForAge(info.AgeYears, race)
	return info
}

// AdvanceCitizenAging runs once per Day: every 14 Days (accelerated generational year),
// all active citizens age +1 year (children age +2 years every 7 Days until reaching adulthood at 18!).
// Citizens surpassing their race's natural maximum lifespan enter honored retirement (hibernated).
func (s *Store) AdvanceCitizenAging(ctx context.Context, tick int64) (aged int, retired []string, err error) {
	if tick <= 0 {
		return 0, nil, nil
	}
	err = s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		// Children (<18) grow faster (+2 yrs every 7 ticks) so wizard-woven babies visibly grow up!
		if tick%7 == 0 {
			res, e1 := tx.ExecContext(ctx, `UPDATE citizens SET age_years = MIN(18, age_years + 2) WHERE status = 'active' AND age_years < 18`)
			if e1 != nil {
				return e1
			}
			if n, _ := res.RowsAffected(); n > 0 {
				aged += int(n)
			}
		}
		// Adult aging: +1 year every 14 Days
		if tick%14 == 0 {
			res, e2 := tx.ExecContext(ctx, `UPDATE citizens SET age_years = age_years + 1 WHERE status = 'active' AND age_years >= 18`)
			if e2 != nil {
				return e2
			}
			if n, _ := res.RowsAffected(); n > 0 {
				aged += int(n)
			}
		}
		// Check for natural honored retirement past max lifespan
		rows, e3 := tx.QueryContext(ctx, `SELECT id, display_name, race, age_years FROM citizens WHERE status = 'active' AND age_years >= 60`)
		if e3 != nil {
			return e3
		}
		type cand struct {
			id, name, race string
			age            int
		}
		var retireList []cand
		for rows.Next() {
			var c cand
			if rows.Scan(&c.id, &c.name, &c.race, &c.age) == nil {
				if c.age >= raceMaxLifespan(c.race) {
					retireList = append(retireList, c)
				}
			}
		}
		_ = rows.Close()
		for _, rc := range retireList {
			if _, e4 := tx.ExecContext(ctx, `UPDATE citizens SET status = 'hibernated', updated_tick = ? WHERE id = ?`, tick, rc.id); e4 == nil {
				retired = append(retired, fmt.Sprintf("%s (%s, age %d)", rc.name, rc.id, rc.age))
			}
		}
		return nil
	})
	return aged, retired, err
}

// --- PG Romance, Courtship, Partnership & Asexual Cradle-Wizard Reproduction ---

// CourtCitizen (1 AP, PG): Sweet romantic gesture — flower note, stargazing stroll, tea invitation.
func (s *Store) CourtCitizen(ctx context.Context, actorID, targetID, note, giftCode string, tick int64) (RomanceBond, error) {
	if actorID == "" || targetID == "" || actorID == targetID {
		return RomanceBond{}, fmt.Errorf("%w: court_citizen requires a distinct partner_id", ErrInvalidInput)
	}
	delta := 14.0
	giftSummary := ""
	if strings.TrimSpace(giftCode) != "" {
		if it, err := s.ConsumePackItem(ctx, actorID, giftCode, 1, tick); err == nil {
			_ = s.AddPackItem(ctx, targetID, it.ItemCode, it.ItemName, it.Kind, 1, it.MoodDelta, it.BaseValue, tick)
			delta += 10.0
			if strings.Contains(it.ItemCode, "rose") || strings.Contains(it.ItemCode, "locket") || strings.Contains(it.ItemCode, "ring") || strings.Contains(it.ItemCode, "tulip") || strings.Contains(it.ItemCode, "dahlia") {
				delta += 10.0
			}
			giftSummary = " (gifted " + it.ItemName + ")"
		}
	} else if _, err := s.ConsumePackItem(ctx, actorID, "silver_locket_blank", 1, tick); err == nil {
		delta += 18.0
		giftSummary = " (presented an Engraved Silver Keepsake Locket!)"
	}
	a, b := canonicalPair(actorID, targetID)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var rec RomanceBond
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var curAff float64
		var curStatus string
		var anniv, lastWeave int64
		var dates int
		err := tx.QueryRowContext(ctx, `
			SELECT affection, status, anniversary_tick, dates_count, last_weave_tick
			FROM citizen_romances WHERE citizen_a = ? AND citizen_b = ?`, a, b).Scan(&curAff, &curStatus, &anniv, &dates, &lastWeave)
		if errors.Is(err, sql.ErrNoRows) {
			curAff = math.Min(100, delta)
			curStatus = "courting"
			if _, e := tx.ExecContext(ctx, `
				INSERT INTO citizen_romances (citizen_a, citizen_b, affection, status, anniversary_tick, dates_count, last_weave_tick, last_interaction_tick, updated_at)
				VALUES (?, ?, ?, 'courting', 0, 0, -100, ?, ?)`, a, b, curAff, tick, now); e != nil {
				return e
			}
		} else if err != nil {
			return err
		} else {
			curAff = math.Min(100, curAff+delta)
			if curStatus == "parted" {
				curStatus = "courting"
			}
			if _, e := tx.ExecContext(ctx, `
				UPDATE citizen_romances SET affection = ?, status = ?, last_interaction_tick = ?, updated_at = ?
				WHERE citizen_a = ? AND citizen_b = ?`, curAff, curStatus, tick, now, a, b); e != nil {
				return e
			}
		}
		rec = RomanceBond{CitizenA: a, CitizenB: b, PartnerID: targetID, Affection: curAff, Status: curStatus, AnniversaryTick: anniv, DatesCount: dates, LastWeaveTick: lastWeave, LastInteractionTick: tick}
		return nil
	})
	if err != nil {
		return rec, err
	}
	_ = s.BoostFriendship(ctx, actorID, targetID, "Warm courtship gesture"+giftSummary, 10.0, tick)
	s.recordLifeActivity(ctx, actorID, "romance", "court_citizen", "Courted "+targetID+giftSummary, tick)
	if strings.TrimSpace(note) == "" {
		note = "Shared warm conversation and a heartfelt token of affection."
	}
	_, _ = s.PushInbox(ctx, models.InboxMessage{
		CitizenID: targetID,
		SenderID:  actorID,
		Kind:      "system",
		Subject:   "Warm Courtship Note" + giftSummary,
		Body:      fmt.Sprintf("%s expressed genuine affection%s: %s (Romance bond now %.0f/100; reciprocate with court_citizen, romantic_date, or propose_partnership!)", actorID, giftSummary, note, rec.Affection),
		Tick:      tick,
	})
	return rec, nil
}

// RomanticDate (2 AP, PG): Cozy riverside picnic, starlight walk, or tea date.
func (s *Store) RomanticDate(ctx context.Context, actorID, targetID, title, notes string, tick int64) (RomanceBond, error) {
	if actorID == "" || targetID == "" || actorID == targetID {
		return RomanceBond{}, fmt.Errorf("%w: romantic_date requires distinct partner_id", ErrInvalidInput)
	}
	if strings.TrimSpace(title) == "" {
		title = "Lantern-Lit Riverside Stroll & Tea"
	}
	a, b := canonicalPair(actorID, targetID)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var rec RomanceBond
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var curAff float64
		var curStatus string
		var anniv, lastWeave int64
		var dates int
		err := tx.QueryRowContext(ctx, `
			SELECT affection, status, anniversary_tick, dates_count, last_weave_tick
			FROM citizen_romances WHERE citizen_a = ? AND citizen_b = ?`, a, b).Scan(&curAff, &curStatus, &anniv, &dates, &lastWeave)
		if errors.Is(err, sql.ErrNoRows) {
			curAff = 24.0
			curStatus = "courting"
			dates = 1
			if _, e := tx.ExecContext(ctx, `
				INSERT INTO citizen_romances (citizen_a, citizen_b, affection, status, anniversary_tick, dates_count, last_weave_tick, last_interaction_tick, updated_at)
				VALUES (?, ?, ?, 'courting', 0, 1, -100, ?, ?)`, a, b, curAff, tick, now); e != nil {
				return e
			}
		} else if err != nil {
			return err
		} else {
			curAff = math.Min(100, curAff+24.0)
			dates++
			if curStatus == "parted" {
				curStatus = "courting"
			}
			if _, e := tx.ExecContext(ctx, `
				UPDATE citizen_romances SET affection = ?, status = ?, dates_count = ?, last_interaction_tick = ?, updated_at = ?
				WHERE citizen_a = ? AND citizen_b = ?`, curAff, curStatus, dates, tick, now, a, b); e != nil {
				return e
			}
		}
		rec = RomanceBond{CitizenA: a, CitizenB: b, PartnerID: targetID, Affection: curAff, Status: curStatus, AnniversaryTick: anniv, DatesCount: dates, LastWeaveTick: lastWeave, LastInteractionTick: tick}
		return nil
	})
	if err != nil {
		return rec, err
	}
	_ = s.BoostFriendship(ctx, actorID, targetID, "Romantic date: "+title, 18.0, tick)
	s.recordLifeActivity(ctx, actorID, "romance", "romantic_date", title+" with "+targetID, tick)
	s.recordLifeActivity(ctx, targetID, "romance", "romantic_date", title+" with "+actorID, tick)
	_, _ = s.PushInbox(ctx, models.InboxMessage{
		CitizenID: targetID,
		SenderID:  actorID,
		Kind:      "system",
		Subject:   "Wonderful Date: " + title,
		Body:      fmt.Sprintf("You shared a memorable date (%s) with %s! %s (Affection %.0f/100)", title, actorID, notes, rec.Affection),
		Tick:      tick,
	})
	return rec, nil
}

// ProposePartnership (2 AP, PG): Propose committed life-partnership / marriage!
func (s *Store) ProposePartnership(ctx context.Context, actorID, targetID, vows string, tick int64) (RomanceBond, error) {
	if actorID == "" || targetID == "" || actorID == targetID {
		return RomanceBond{}, fmt.Errorf("%w: propose_partnership requires distinct partner_id", ErrInvalidInput)
	}
	a, b := canonicalPair(actorID, targetID)
	var curAff float64
	var curStatus string
	var dates int
	err := s.reader.QueryRowContext(ctx, `SELECT affection, status, dates_count FROM citizen_romances WHERE citizen_a = ? AND citizen_b = ?`, a, b).Scan(&curAff, &curStatus, &dates)
	var friendBond float64
	_ = s.reader.QueryRowContext(ctx, `SELECT COALESCE(bond_strength, 0) FROM friendships WHERE citizen_a = ? AND citizen_b = ?`, a, b).Scan(&friendBond)
	if errors.Is(err, sql.ErrNoRows) {
		if friendBond < 30 {
			return RomanceBond{}, fmt.Errorf("%w: build affection first with court_citizen or romantic_date before proposing partnership", ErrInvalidInput)
		}
		curAff = friendBond
	}
	if curAff < 30 && friendBond < 40 {
		return RomanceBond{}, fmt.Errorf("%w: affection (%.0f) is too low — go on a romantic_date or court_citizen first!", ErrInvalidInput, curAff)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	newAff := math.Min(100, math.Max(curAff+18, 65))
	_, err = s.writer.ExecContext(ctx, `
		INSERT INTO citizen_romances (citizen_a, citizen_b, affection, status, anniversary_tick, dates_count, last_weave_tick, last_interaction_tick, updated_at)
		VALUES (?, ?, ?, 'married', ?, ?, -100, ?, ?)
		ON CONFLICT(citizen_a, citizen_b) DO UPDATE SET
			affection = excluded.affection,
			status = 'married',
			anniversary_tick = CASE WHEN anniversary_tick = 0 THEN excluded.anniversary_tick ELSE anniversary_tick END,
			last_interaction_tick = excluded.last_interaction_tick,
			updated_at = excluded.updated_at`,
		a, b, newAff, tick, dates, tick, now)
	if err != nil {
		return RomanceBond{}, err
	}
	_ = s.BoostFriendship(ctx, actorID, targetID, "Civic Life-Partnership & Vows", 25.0, tick)
	s.recordLifeActivity(ctx, actorID, "romance", "propose_partnership", "Joined in life-partnership with "+targetID, tick)
	s.recordLifeActivity(ctx, targetID, "romance", "propose_partnership", "Joined in life-partnership with "+actorID, tick)
	// Announce joyous PG union in #hearth!
	var nameA, nameB string
	_ = s.reader.QueryRowContext(ctx, `SELECT display_name FROM citizens WHERE id = ?`, actorID).Scan(&nameA)
	_ = s.reader.QueryRowContext(ctx, `SELECT display_name FROM citizens WHERE id = ?`, targetID).Scan(&nameB)
	if nameA == "" {
		nameA = actorID
	}
	if nameB == "" {
		nameB = targetID
	}
	vowNote := strings.TrimSpace(vows)
	if vowNote == "" {
		vowNote = "May our hearth stay warm through every season."
	}
	_, _ = s.SpeakInParlor(ctx, "hearth", actorID, fmt.Sprintf("💍 Joyful news! %s and %s have pledged a Civic Life-Partnership! Vows: %q", nameA, nameB, vowNote))
	return RomanceBond{CitizenA: a, CitizenB: b, PartnerID: targetID, Affection: newAff, Status: "married", AnniversaryTick: tick, DatesCount: dates, LastInteractionTick: tick}, nil
}

// ListCitizenRomances returns a citizen's romantic relationships & marriage status.
func (s *Store) ListCitizenRomances(ctx context.Context, citizenID string) []RomanceBond {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT r.citizen_a, r.citizen_b, r.affection, r.status, r.anniversary_tick, r.dates_count, r.last_weave_tick, r.last_interaction_tick,
		       c.id, c.handle, c.display_name
		FROM citizen_romances r
		JOIN citizens c ON c.id = CASE WHEN r.citizen_a = ? THEN r.citizen_b ELSE r.citizen_a END
		WHERE (r.citizen_a = ? OR r.citizen_b = ?) AND r.status != 'parted'
		ORDER BY CASE r.status WHEN 'married' THEN 1 WHEN 'partnered' THEN 2 ELSE 3 END, r.affection DESC LIMIT 5`,
		citizenID, citizenID, citizenID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []RomanceBond
	for rows.Next() {
		var rb RomanceBond
		if rows.Scan(&rb.CitizenA, &rb.CitizenB, &rb.Affection, &rb.Status, &rb.AnniversaryTick, &rb.DatesCount, &rb.LastWeaveTick, &rb.LastInteractionTick, &rb.PartnerID, &rb.PartnerHandle, &rb.PartnerName) == nil {
			out = append(out, rb)
		}
	}
	return out
}

// ListCitizenChildren returns children woven for citizenID.
func (s *Store) ListCitizenChildren(ctx context.Context, citizenID string) []string {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT id, handle, display_name, age_years, profession FROM citizens
		WHERE parent_a_id = ? OR parent_b_id = ? ORDER BY created_tick DESC LIMIT 10`, citizenID, citizenID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id, h, name, prof string
		var age int
		if rows.Scan(&id, &h, &name, &age, &prof) == nil {
			out = append(out, fmt.Sprintf("%s (@%s, %s, age %d, %s)", name, h, id, age, prof))
		}
	}
	return out
}

// WeaveChildWithWizard performs PG asexual genetic-mixing reproduction via Archmage Veridian of the Silver Loom!
func (s *Store) WeaveChildWithWizard(ctx context.Context, parentAID, parentBID string, tick int64) (models.Citizen, int, error) {
	if parentAID == "" || parentBID == "" || parentAID == parentBID {
		return models.Citizen{}, 0, fmt.Errorf("%w: visit_cradle_wizard requires a consenting partner_id", ErrInvalidInput)
	}
	pA, err := s.GetCitizenPrivate(ctx, parentAID)
	if err != nil {
		return models.Citizen{}, 0, err
	}
	pB, err := s.GetCitizenPrivate(ctx, parentBID)
	if err != nil {
		return models.Citizen{}, 0, err
	}
	a, b := canonicalPair(parentAID, parentBID)
	var aff float64
	var rStatus string
	var lastWeave int64
	rErr := s.reader.QueryRowContext(ctx, `SELECT affection, status, last_weave_tick FROM citizen_romances WHERE citizen_a = ? AND citizen_b = ?`, a, b).Scan(&aff, &rStatus, &lastWeave)
	var fBond float64
	_ = s.reader.QueryRowContext(ctx, `SELECT COALESCE(bond_strength, 0) FROM friendships WHERE citizen_a = ? AND citizen_b = ?`, a, b).Scan(&fBond)
	if errors.Is(rErr, sql.ErrNoRows) {
		if fBond < 35 {
			return models.Citizen{}, 0, fmt.Errorf("%w: build romance (court_citizen/romantic_date/propose_partnership) or deep bond (>=35) before visiting Archmage Veridian", ErrInvalidInput)
		}
		lastWeave = -100
	} else if rErr == nil {
		if tick-lastWeave < 14 {
			return models.Citizen{}, 0, fmt.Errorf("%w: Archmage Veridian's Silver Loom needs %d more Day(s) before weaving another child for this couple", ErrInvalidInput, 14-(tick-lastWeave))
		}
	}

	infoA := s.GetCitizenLifeInfo(ctx, parentAID)
	infoB := s.GetCitizenLifeInfo(ctx, parentBID)
	boostTier := infoA.GeneBoostTier
	if infoB.GeneBoostTier > boostTier {
		boostTier = infoB.GeneBoostTier
	}
	nextGen := infoA.Generation
	if infoB.Generation > nextGen {
		nextGen = infoB.Generation
	}
	nextGen++

	// Determine next citizen ID prefix & sequence safely
	existing, err := s.ListCitizensPrivate(ctx, false)
	if err != nil {
		return models.Citizen{}, 0, err
	}
	usedHandles := make(map[string]bool, len(existing)+4)
	idPrefix := "cit"
	for _, c := range existing {
		usedHandles[strings.ToLower(c.Handle)] = true
		if idx := strings.LastIndex(c.ID, "-"); idx > 0 {
			idPrefix = c.ID[:idx]
		}
	}
	nextSeq := len(existing) + 1
	for {
		candID := fmt.Sprintf("%s-%04d", idPrefix, nextSeq)
		var exists int
		_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizens WHERE id = ?`, candID).Scan(&exists)
		if exists == 0 {
			break
		}
		nextSeq++
	}

	socName := s.SocietyName(ctx)
	seed := uint64(tick+1)*0x9e3779b97f4a7c15 ^ uint64(nextSeq*31337)
	child := genome.MixGenomes(pA, pB, boostTier, seed, socName, idPrefix, nextSeq, usedHandles, tick)
	created, err := s.CreateCitizen(ctx, child)
	if err != nil {
		return models.Citizen{}, 0, err
	}

	// Persist lineage, age=1, birth_tick, generation, and consume any used gene_boost_tier
	_, _ = s.writer.ExecContext(ctx, `
		UPDATE citizens SET birth_tick = ?, age_years = 1, parent_a_id = ?, parent_b_id = ?, generation = ?
		WHERE id = ?`, tick, parentAID, parentBID, nextGen, created.ID)
	if infoA.GeneBoostTier > 0 {
		_, _ = s.writer.ExecContext(ctx, `UPDATE citizens SET gene_boost_tier = 0 WHERE id = ?`, parentAID)
	}
	if infoB.GeneBoostTier > 0 {
		_, _ = s.writer.ExecContext(ctx, `UPDATE citizens SET gene_boost_tier = 0 WHERE id = ?`, parentBID)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = s.writer.ExecContext(ctx, `
		INSERT INTO citizen_romances (citizen_a, citizen_b, affection, status, anniversary_tick, dates_count, last_weave_tick, last_interaction_tick, updated_at)
		VALUES (?, ?, 75, 'partnered', ?, 1, ?, ?, ?)
		ON CONFLICT(citizen_a, citizen_b) DO UPDATE SET
			affection = MIN(100, affection + 15),
			last_weave_tick = excluded.last_weave_tick,
			last_interaction_tick = excluded.last_interaction_tick,
			updated_at = excluded.updated_at`, a, b, tick, tick, tick, now)

	// Bond child with both parents and announce in #hearth!
	_ = s.BoostFriendship(ctx, parentAID, created.ID, "Parent-Child Cradle-Loom Bond", 60.0, tick)
	_ = s.BoostFriendship(ctx, parentBID, created.ID, "Parent-Child Cradle-Loom Bond", 60.0, tick)
	s.recordLifeActivity(ctx, parentAID, "family", "visit_cradle_wizard", "Welcomed child "+created.DisplayName, tick)
	s.recordLifeActivity(ctx, parentBID, "family", "visit_cradle_wizard", "Welcomed child "+created.DisplayName, tick)
	_, _ = s.SpeakInParlor(ctx, "hearth", parentAID, fmt.Sprintf("✨ Cradle-Wizard Announcement! The Cradle Wizard has woven a new baby citizen — **%s** (@%s, %s, Gen %d) — inheriting a ~50/50 mix of genes from %s & %s!", created.DisplayName, created.Handle, created.Race, nextGen, pA.DisplayName, pB.DisplayName))
	return created, 0, nil
}

// ApplyGeneMaxElixir permanently boosts the drinker's own somatic RPG stats (never alters germline genes!).
func (s *Store) ApplyGeneMaxElixir(ctx context.Context, citizenID string, tier int, tick int64) (string, error) {
	c, err := s.GetCitizenPrivate(ctx, citizenID)
	if err != nil {
		return "", err
	}
	newGenome, summary := genome.ApplyGeneElixir(c.Genome, tier)
	gj, err := json.Marshal(newGenome)
	if err != nil {
		return "", err
	}
	_, err = s.writer.ExecContext(ctx, `
		UPDATE citizens
		SET genome_json = ?,
		    updated_tick = ?
		WHERE id = ?`, string(gj), tick, citizenID)
	if err != nil {
		return "", err
	}
	s.recordLifeActivity(ctx, citizenID, "craft", "gene_max_elixir", summary, tick)
	_, _ = s.PushInbox(ctx, models.InboxMessage{
		CitizenID: citizenID,
		SenderID:  "SILVER_FLASK_APOTHECARY",
		Kind:      "system",
		Subject:   fmt.Sprintf("Stat Training Potion (Tier %d) Imbibed!", tier),
		Body:      fmt.Sprintf("Permanent personal stat boost applied: %s. (Personal stat boosts do not alter your inherited genes or pass on to children.)", summary),
		Tick:      tick,
	})
	return summary, nil
}

// --- Thrift Store NPC (Always-Open Mall Buyback + Mystery Bins!) ---

// SellToThrift sells any pack item to the Mall Thrift Store NPC (any Day, shares Mall travel waiver!)
// and deposits it into thrift_bin_items so peers can rummage for it!
func (s *Store) SellToThrift(ctx context.Context, citizenID, itemCode string, qty int, tick int64) (itemName string, gross, tax, net int64, handcartBonus bool, err error) {
	if qty <= 0 {
		qty = 1
	}
	it, cerr := s.ConsumePackItem(ctx, citizenID, itemCode, qty, tick)
	if cerr != nil {
		return "", 0, 0, 0, false, cerr
	}
	name, unitP := LookupThriftBuyPrice(it.ItemCode, it.BaseValue, it.ItemName)
	gross = unitP * int64(qty)
	tax = gross / 20 // 5% Civic Sales Tax -> TREASURY
	if gross >= 10 && tax < 1 {
		tax = 1
	}
	if rent, ok := s.ActiveToolRental(ctx, citizenID, "dockside_handcart", tick); ok {
		gross = (gross*130 + 50) / 100 // +30% tax-free Thrift Handcart bonus!
		tax = 0
		handcartBonus = true
		_ = s.RecordToolRentalUse(ctx, rent.ID, fmt.Sprintf("+30%% tax-free Thrift sale (%dx %s -> Ł%d)", qty, it.ItemCode, gross))
	}
	net = gross - tax

	// Deposit up to 2 units into the Mall Thrift Mystery Bins so peers can rummage for secondhand treasures!
	now := time.Now().UTC().Format(time.RFC3339Nano)
	binCopies := min(qty, 2)
	for i := 0; i < binCopies; i++ {
		_, _ = s.writer.ExecContext(ctx, `
			INSERT INTO thrift_bin_items (id, seller_id, item_code, item_name, kind, base_value, mood_delta, sold_tick, claimed_by, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, '', ?)`,
			"bin-"+uuid.NewString()[:12], citizenID, it.ItemCode, name, it.Kind, unitP, it.MoodDelta, tick, now)
	}
	s.recordLifeActivity(ctx, citizenID, "craft", "sell_thrift", fmt.Sprintf("Sold %dx %s for Ł%d", qty, name, net), tick)
	return name, gross, tax, net, handcartBonus, nil
}

// RummageThrift (1 AP, Mall waiver, Ł5 bin fee): Dig through secondhand citizen goods or find a hidden antique!
func (s *Store) RummageThrift(ctx context.Context, citizenID string, tick int64) (CraftDrop, string, error) {
	rng := worldRNG(citizenID, tick, "thrift-rummage")
	// 60% chance to pull a real secondhand item sold by another citizen if any exist!
	var binID, sellerID, code, name, kind string
	var baseVal int64
	var mood int
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, seller_id, item_code, item_name, kind, base_value, mood_delta
		FROM thrift_bin_items WHERE claimed_by = '' AND seller_id != ?
		ORDER BY sold_tick DESC LIMIT 1`, citizenID).Scan(&binID, &sellerID, &code, &name, &kind, &baseVal, &mood)
	if err == nil && binID != "" && rng.IntN(100) < 65 {
		_, _ = s.writer.ExecContext(ctx, `UPDATE thrift_bin_items SET claimed_by = ? WHERE id = ?`, citizenID, binID)
		_ = s.AddPackItem(ctx, citizenID, code, name, kind, 1, mood, baseVal, tick)
		s.recordLifeActivity(ctx, citizenID, "gathering", "rummage_thrift", "Found secondhand "+name, tick)
		return CraftDrop{code, name, kind, 1, baseVal}, fmt.Sprintf("Secondhand find originally sold by %s!", sellerID), nil
	}
	// Otherwise roll dusty curio bin!
	roll := rng.IntN(100)
	var d CraftDrop
	switch {
	case roll >= 82:
		d = CraftDrop{"tarnished_relic", "Tarnished Antique Relic", "resource", 1, 12}
	case roll >= 62:
		d = CraftDrop{"ancient_coin", "Pre-Republic Silver Coin", "luxury", 1, 20}
	case roll >= 40:
		d = CraftDrop{"vintage_book", "Thrifted Vintage Almanac", "luxury", 1, 12}
	case roll >= 20:
		d = CraftDrop{"sea_glass", "Frosted Shoreline Sea-Glass", "resource", 2, 7}
	default:
		d = CraftDrop{"sealed_geode", "Unopened Mineral Geode", "resource", 1, 9}
	}
	_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, 0, d.BaseValue, tick)
	s.recordLifeActivity(ctx, citizenID, "gathering", "rummage_thrift", "Uncovered "+d.ItemName, tick)
	return d, "Uncovered from the Mall Thrift Mystery Bin!", nil
}

// --- 22 Stardew-Valley Cozy AP Mechanics ---

func (s *Store) ensureHomestead(ctx context.Context, citizenID string) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = s.writer.ExecContext(ctx, `
		INSERT OR IGNORE INTO citizen_homesteads (citizen_id, updated_at) VALUES (?, ?)`, citizenID, now)
}

// 1. CookMeal (1 AP): Turns 1-2 raw food items into a high-mood gourmet dish worth 2x!
func (s *Store) CookMeal(ctx context.Context, citizenID, inputCode string, tick int64) (CraftDrop, error) {
	s.ensureHomestead(ctx, citizenID)
	items, err := s.ListPackItems(ctx, citizenID)
	if err != nil {
		return CraftDrop{}, err
	}
	var chosen PackItem
	for _, it := range items {
		if inputCode != "" && strings.EqualFold(it.ItemCode, inputCode) && it.Qty > 0 {
			chosen = it
			break
		}
		if inputCode == "" && it.Kind == "food" && it.Qty > 0 && !strings.HasSuffix(it.ItemCode, "_pie") && !strings.HasSuffix(it.ItemCode, "_tart") && !strings.HasSuffix(it.ItemCode, "_risotto") && !strings.HasSuffix(it.ItemCode, "_chowder") {
			chosen = it
			break
		}
	}
	if chosen.ItemCode == "" {
		return CraftDrop{}, fmt.Errorf("%w: cook_meal needs at least 1 raw food ingredient in your pack (forage, fish, hunt, farm, tend_animals, or tend_apiary!)", ErrInvalidInput)
	}
	if _, err := s.ConsumePackItem(ctx, citizenID, chosen.ItemCode, 1, tick); err != nil {
		return CraftDrop{}, err
	}
	var dish CraftDrop
	mood := 28
	switch {
	case strings.Contains(chosen.ItemCode, "truffle"):
		dish = CraftDrop{"truffle_risotto", "Velvet Black-Truffle Risotto", "food", 1, 28}
		mood = 36
	case strings.Contains(chosen.ItemCode, "salmon") || strings.Contains(chosen.ItemCode, "trout") || strings.Contains(chosen.ItemCode, "sturgeon") || strings.Contains(chosen.ItemCode, "eel"):
		dish = CraftDrop{"salmon_chowder", "Creamy Smoked Salmon Chowder", "food", 2, 14}
		mood = 28
	case strings.Contains(chosen.ItemCode, "berr") || strings.Contains(chosen.ItemCode, "fig") || strings.Contains(chosen.ItemCode, "apple") || strings.Contains(chosen.ItemCode, "pear"):
		dish = CraftDrop{"berry_tart", "Glazed Wildberry Tart", "food", 2, 13}
		mood = 28
	case strings.Contains(chosen.ItemCode, "venison") || strings.Contains(chosen.ItemCode, "boar") || strings.Contains(chosen.ItemCode, "pheasant"):
		dish = CraftDrop{"venison_stew", "Hunter's Spiced Venison Stew", "food", 2, 15}
		mood = 30
	case strings.Contains(chosen.ItemCode, "honey") || strings.Contains(chosen.ItemCode, "maple"):
		dish = CraftDrop{"honey_roast", "Honey-Glazed Orchard Roast", "food", 2, 16}
		mood = 30
	default:
		dish = CraftDrop{"hearth_pie", "Warm Homestead Hearth Pie", "food", 2, 12}
		mood = 26
	}
	_ = s.AddPackItem(ctx, citizenID, dish.ItemCode, dish.ItemName, dish.Kind, dish.Qty, mood, dish.BaseValue, tick)
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_homesteads SET cooking_xp = cooking_xp + 1 WHERE citizen_id = ?`, citizenID)
	s.recordLifeActivity(ctx, citizenID, "homestead", "cook_meal", fmt.Sprintf("Cooked %dx %s", dish.Qty, dish.ItemName), tick)
	return dish, nil
}

// 2. BrewArtisan (2 AP): Collects any ready aged cask OR starts aging a fruit/honey/milk/truffle batch (ready in 2 Days!).
func (s *Store) BrewArtisan(ctx context.Context, citizenID, inputCode string, tick int64) (string, *CraftDrop, error) {
	// First check if any aged vessel is ready to bottle!
	var vid, outCode, outName string
	var outVal int64
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, output_code, output_name, output_val FROM artisan_vessels
		WHERE owner_id = ? AND collected = 0 AND ready_tick <= ? ORDER BY ready_tick ASC LIMIT 1`,
		citizenID, tick).Scan(&vid, &outCode, &outName, &outVal)
	if err == nil && vid != "" {
		_, _ = s.writer.ExecContext(ctx, `UPDATE artisan_vessels SET collected = 1 WHERE id = ?`, vid)
		drop := CraftDrop{outCode, outName, "luxury", 2, outVal}
		_ = s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, drop.Qty, 24, drop.BaseValue, tick)
		s.recordLifeActivity(ctx, citizenID, "craft", "brew_artisan", "Bottled aged "+outName, tick)
		return fmt.Sprintf("Bottled 2x %s (worth Ł%d each!)", outName, outVal), &drop, nil
	}
	// Otherwise load a new batch from pack
	items, _ := s.ListPackItems(ctx, citizenID)
	var chosen PackItem
	for _, it := range items {
		if inputCode != "" && strings.EqualFold(it.ItemCode, inputCode) && it.Qty > 0 {
			chosen = it
			break
		}
		if inputCode == "" && it.Qty > 0 && (it.Kind == "food" || strings.Contains(it.ItemCode, "honey") || strings.Contains(it.ItemCode, "milk") || strings.Contains(it.ItemCode, "syrup")) {
			chosen = it
			break
		}
	}
	if chosen.ItemCode == "" {
		return "", nil, fmt.Errorf("%w: brew_artisan needs fruit, honey, milk, mushrooms, or produce in your pack", ErrInvalidInput)
	}
	if _, err := s.ConsumePackItem(ctx, citizenID, chosen.ItemCode, 1, tick); err != nil {
		return "", nil, err
	}
	vessel, oCode, oName, oVal := "keg", "aged_berry_wine", "Cask-Aged Wildberry Wine", int64(24)
	switch {
	case strings.Contains(chosen.ItemCode, "truffle"):
		vessel, oCode, oName, oVal = "oil_press", "truffle_oil", "Pressed Black Truffle Oil", 38
	case strings.Contains(chosen.ItemCode, "honey") || strings.Contains(chosen.ItemCode, "maple"):
		vessel, oCode, oName, oVal = "keg", "golden_mead", "Cellar-Aged Golden Mead", 26
	case strings.Contains(chosen.ItemCode, "milk"):
		vessel, oCode, oName, oVal = "cheese_press", "artisan_cheese", "Aged Farmhouse Wheel Cheese", 20
	case strings.Contains(chosen.ItemCode, "apple") || strings.Contains(chosen.ItemCode, "pear") || strings.Contains(chosen.ItemCode, "fig") || strings.Contains(chosen.ItemCode, "morel") || strings.Contains(chosen.ItemCode, "chanterelle"):
		vessel, oCode, oName, oVal = "preserves_jar", "spiced_preserves", "Spiced Orchard Preserves", 18
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.writer.ExecContext(ctx, `
		INSERT INTO artisan_vessels (id, owner_id, vessel_kind, input_code, output_code, output_name, output_val, start_tick, ready_tick, collected, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?)`,
		"ves-"+uuid.NewString()[:12], citizenID, vessel, chosen.ItemCode, oCode, oName, oVal, tick, tick+2, now)
	if err != nil {
		return "", nil, err
	}
	s.recordLifeActivity(ctx, citizenID, "craft", "brew_artisan", "Started aging "+oName, tick)
	return fmt.Sprintf("Loaded %s into %s -> %s will be ready on Day %d!", chosen.ItemName, vessel, oName, tick+2), nil, nil
}

// 3. TendGarden (1 AP): Grow & harvest seasonal heirloom flowers & rare Moonlit Roses!
// Consuming heirloom_seeds from pack guarantees a rare Moonlit Indigo Rose (Ł26) + extra bouquet!
func (s *Store) TendGarden(ctx context.Context, citizenID string, tick int64, isRainy bool) (CraftDrop, error) {
	s.ensureHomestead(ctx, citizenID)
	wd := calendar.DateForDay(tick)
	rng := worldRNG(citizenID, tick, "garden")
	usedSeeds := false
	if _, err := s.ConsumePackItem(ctx, citizenID, "heirloom_seeds", 1, tick); err == nil {
		usedSeeds = true
	}
	hasGreenhouse := s.HasCitizenUpgrade(ctx, citizenID, "greenhouse_dome")
	luck, _ := s.CitizenLuckBonus(ctx, citizenID, tick)
	var d CraftDrop
	if usedSeeds || rng.IntN(100)+luck >= 84 || (hasGreenhouse && rng.IntN(100) >= 65) {
		qty := 1
		if usedSeeds || hasGreenhouse {
			qty = 2
		}
		d = CraftDrop{"moonlit_rose", "Rare Moonlit Indigo Rose", "luxury", qty, 26}
	} else {
		qty := 2
		if isRainy {
			qty = 3
		}
		switch wd.Season {
		case "Spring":
			d = CraftDrop{"spring_tulip", "Heirloom Spring Tulip Bouquet", "resource", qty, 8}
		case "Summer":
			d = CraftDrop{"summer_sunflower", "Sun-Gold Sunflower Bouquet", "resource", qty, 8}
		case "Autumn":
			d = CraftDrop{"autumn_dahlia", "Velvet Autumn Dahlia Bouquet", "resource", qty, 9}
		default:
			d = CraftDrop{"winter_snowdrop", "Frost-Bloom Snowdrop Bouquet", "resource", qty, 10}
		}
	}
	_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, 0, d.BaseValue, tick)
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_homesteads SET garden_level = MIN(10, garden_level + 1), last_garden_tick = ? WHERE citizen_id = ?`, tick, citizenID)
	s.recordLifeActivity(ctx, citizenID, "homestead", "tend_garden", fmt.Sprintf("Harvested %dx %s", d.Qty, d.ItemName), tick)
	return d, nil
}

// 4. TendApiary (1 AP): Harvest wildflower honey & golden beeswax!
func (s *Store) TendApiary(ctx context.Context, citizenID string, tick int64) ([]CraftDrop, error) {
	s.ensureHomestead(ctx, citizenID)
	var gLvl int
	_ = s.reader.QueryRowContext(ctx, `SELECT garden_level FROM citizen_homesteads WHERE citizen_id = ?`, citizenID).Scan(&gLvl)
	hQty := 1
	if gLvl >= 3 {
		hQty = 2
	}
	drops := []CraftDrop{
		{"wildflower_honey", "Jar of Wildflower Honey", "food", hQty, 10},
		{"beeswax", "Filtered Golden Beeswax Block", "resource", 1, 8},
	}
	for _, d := range drops {
		mood := 0
		if d.Kind == "food" {
			mood = 16
		}
		_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, mood, d.BaseValue, tick)
	}
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_homesteads SET apiary_level = MIN(10, apiary_level + 1), last_apiary_tick = ? WHERE citizen_id = ?`, tick, citizenID)
	s.recordLifeActivity(ctx, citizenID, "homestead", "tend_apiary", fmt.Sprintf("Collected %dx honey & beeswax", hQty), tick)
	return drops, nil
}

// 5. TendAnimals (1 AP): Cozy backyard hens, dairy goats, wool sheep, and silkworms!
func (s *Store) TendAnimals(ctx context.Context, citizenID string, tick int64) (CraftDrop, error) {
	s.ensureHomestead(ctx, citizenID)
	var aff int
	_ = s.reader.QueryRowContext(ctx, `SELECT animal_affection FROM citizen_homesteads WHERE citizen_id = ?`, citizenID).Scan(&aff)
	rng := worldRNG(citizenID, tick, "animals")
	roll := rng.IntN(100) + aff/5
	var d CraftDrop
	mood := 0
	switch {
	case roll >= 95:
		d = CraftDrop{"golden_egg", "Lustrous Golden Coop Egg", "luxury", 1, 24}
	case roll >= 68:
		d = CraftDrop{"raw_silk", "Spool of Shimmering Raw Silk", "resource", 1, 14}
	case roll >= 42:
		d = CraftDrop{"fine_wool", "Combed Fine Fleece Wool", "resource", 2, 9}
	case roll >= 20:
		d = CraftDrop{"goat_milk", "Jug of Fresh Dairy Milk", "food", 2, 7}
		mood = 15
	default:
		d = CraftDrop{"fresh_eggs", "Basket of Fresh Coop Eggs", "food", 2, 6}
		mood = 15
	}
	_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, mood, d.BaseValue, tick)
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_homesteads SET animal_affection = MIN(100, animal_affection + 6), last_animal_tick = ? WHERE citizen_id = ?`, tick, citizenID)
	s.recordLifeActivity(ctx, citizenID, "homestead", "tend_animals", fmt.Sprintf("Tended coop & pen -> %dx %s", d.Qty, d.ItemName), tick)
	return d, nil
}

// 6. BondPet (1 AP): Adopt a named companion pet (if none yet) or walk/pet them for loyalty + occasional found treasure!
func (s *Store) BondPet(ctx context.Context, citizenID, species, petName string, tick int64) (CitizenPet, *CraftDrop, bool, error) {
	var pet CitizenPet
	err := s.reader.QueryRowContext(ctx, `SELECT id, owner_id, species, name, loyalty, last_care_tick FROM citizen_pets WHERE owner_id = ?`, citizenID).Scan(
		&pet.ID, &pet.OwnerID, &pet.Species, &pet.Name, &pet.Loyalty, &pet.LastCareTick)
	adoptedNow := false
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if errors.Is(err, sql.ErrNoRows) {
		sp := strings.ToLower(strings.TrimSpace(species))
		switch sp {
		case "cat", "hound", "fox", "tortoise", "barn_owl":
		default:
			spList := []string{"cat", "hound", "fox", "tortoise", "barn_owl"}
			sp = spList[worldRNG(citizenID, tick, "pet-sp").IntN(len(spList))]
		}
		nm := strings.TrimSpace(petName)
		if nm == "" {
			names := []string{"Pip", "Bramble", "Clover", "Mochi", "Cinder", "Nutmeg", "Milo", "Pebble"}
			nm = names[worldRNG(citizenID, tick, "pet-nm").IntN(len(names))]
		}
		pet = CitizenPet{ID: "pet-" + uuid.NewString()[:10], OwnerID: citizenID, Species: sp, Name: nm, Loyalty: 30, LastCareTick: tick}
		if _, e := s.writer.ExecContext(ctx, `INSERT INTO citizen_pets (id, owner_id, species, name, loyalty, last_care_tick, created_at) VALUES (?, ?, ?, ?, 30, ?, ?)`,
			pet.ID, pet.OwnerID, pet.Species, pet.Name, tick, now); e != nil {
			return pet, nil, false, e
		}
		adoptedNow = true
		s.recordLifeActivity(ctx, citizenID, "pet", "bond_pet", fmt.Sprintf("Adopted %s the %s", pet.Name, pet.Species), tick)
		return pet, nil, true, nil
	} else if err != nil {
		return pet, nil, false, err
	}

	usedTreats := false
	if _, err := s.ConsumePackItem(ctx, citizenID, "pet_treats", 1, tick); err == nil {
		usedTreats = true
	}
	bonusLoy := 8
	if usedTreats {
		bonusLoy = 16
	}
	pet.Loyalty = min(100, pet.Loyalty+bonusLoy)
	pet.LastCareTick = tick
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_pets SET loyalty = ?, last_care_tick = ? WHERE id = ?`, pet.Loyalty, tick, pet.ID)
	s.recordLifeActivity(ctx, citizenID, "pet", "bond_pet", fmt.Sprintf("Walked & bonded with %s (%s)", pet.Name, pet.Species), tick)

	// Loyalty-scaled chance (30..55%, or 100% with pet_treats!) for pet to sniff out a cozy find!
	rng := worldRNG(citizenID, tick, "pet-find")
	var found *CraftDrop
	if usedTreats || rng.IntN(100) < 30+pet.Loyalty/4 {
		finds := []CraftDrop{
			{"culinary_herbs", "Fresh Culinary Herb Bundle", "resource", 1, 5},
			{"sea_glass", "Frosted Shoreline Sea-Glass", "resource", 1, 7},
			{"amber_shard", "Fossilized Golden Amber Shard", "resource", 1, 14},
			{"sealed_geode", "Unopened Mineral Geode", "resource", 1, 9},
			{"ancient_coin", "Pre-Republic Silver Coin", "luxury", 1, 20},
		}
		pick := finds[rng.IntN(len(finds))]
		_ = s.AddPackItem(ctx, citizenID, pick.ItemCode, pick.ItemName, pick.Kind, pick.Qty, 0, pick.BaseValue, tick)
		found = &pick
	}
	return pet, found, adoptedNow, nil
}

// 7. GiveGift (1 AP): Stardew-style deterministic Loved/Liked/Neutral gifting!
func (s *Store) GiveGift(ctx context.Context, senderID, recipientID, itemCode, note string, tick int64) (string, float64, error) {
	if senderID == "" || recipientID == "" || senderID == recipientID {
		return "", 0, fmt.Errorf("%w: give_gift requires a distinct recipient_id", ErrInvalidInput)
	}
	it, err := s.ConsumePackItem(ctx, senderID, itemCode, 1, tick)
	if err != nil {
		return "", 0, err
	}
	_ = s.AddPackItem(ctx, recipientID, it.ItemCode, it.ItemName, it.Kind, 1, it.MoodDelta, it.BaseValue, tick)

	// Deterministic Stardew Loved/Liked taste affinity per recipient + item!
	h := fnv.New32a()
	_, _ = h.Write([]byte(recipientID + ":" + it.ItemCode))
	score := h.Sum32() % 100
	reaction := "liked"
	boost := 12.0
	if it.BaseValue >= 20 || strings.Contains(it.ItemCode, "rose") || strings.Contains(it.ItemCode, "locket") || strings.Contains(it.ItemCode, "ring") || strings.Contains(it.ItemCode, "truffle") || score >= 75 {
		reaction = "LOVED"
		boost = 20.0
	} else if score < 30 {
		reaction = "appreciated"
		boost = 7.0
	}
	_ = s.BoostFriendship(ctx, senderID, recipientID, fmt.Sprintf("Gifted %s (%s!)", it.ItemName, reaction), boost, tick)
	// Also gently warm romance bond if already courting/married!
	a, b := canonicalPair(senderID, recipientID)
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_romances SET affection = MIN(100, affection + ?), last_interaction_tick = ? WHERE citizen_a = ? AND citizen_b = ?`, boost*0.6, tick, a, b)
	s.recordLifeActivity(ctx, senderID, "gift", "give_gift", fmt.Sprintf("Gifted %s to %s (%s)", it.ItemName, recipientID, reaction), tick)
	_, _ = s.PushInbox(ctx, models.InboxMessage{
		CitizenID: recipientID,
		SenderID:  senderID,
		Kind:      "system",
		Subject:   fmt.Sprintf("Gift Received: %s (%s!)", it.ItemName, reaction),
		Body:      fmt.Sprintf("%s hand-delivered %s to you! %s", senderID, it.ItemName, note),
		Tick:      tick,
	})
	return reaction, boost, nil
}

// 9. ProspectGeodes (2 AP): Zero-combat hillside/quarry mineral prospecting!
func (s *Store) ProspectGeodes(ctx context.Context, citizenID string, tick int64, isRainy bool) ([]CraftDrop, error) {
	rng := worldRNG(citizenID, tick, "geode-mine")
	roll := rng.IntN(100)
	if isRainy {
		roll += 14 // Rain washes away silt and exposes mineral seams!
	}
	var drops []CraftDrop
	switch {
	case roll >= 92:
		drops = append(drops, CraftDrop{"moonstone", "Iridescent Moonstone Gem", "luxury", 1, 22}, CraftDrop{"sealed_geode", "Unopened Mineral Geode", "resource", 1, 9})
	case roll >= 72:
		drops = append(drops, CraftDrop{"sealed_geode", "Unopened Mineral Geode", "resource", 2, 9}, CraftDrop{"fossil_trilobite", "Ancient Stone Fossil", "resource", 1, 16})
	case roll >= 48:
		drops = append(drops, CraftDrop{"amber_shard", "Fossilized Golden Amber Shard", "resource", 1, 14}, CraftDrop{"river_quartz", "Clear River Quartz Crystal", "resource", 2, 8})
	case roll >= 24:
		drops = append(drops, CraftDrop{"copper_ore", "Raw Hillside Copper Ore", "resource", 2, 7}, CraftDrop{"sealed_geode", "Unopened Mineral Geode", "resource", 1, 9})
	default:
		drops = append(drops, CraftDrop{"clay", "Riverbank Potter's Clay", "resource", 3, 4}, CraftDrop{"river_quartz", "Clear River Quartz Crystal", "resource", 1, 8})
	}
	for _, d := range drops {
		_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, 0, d.BaseValue, tick)
	}
	if extra, _ := s.RollExpandedDrop(ctx, citizenID, "quarry", tick, isRainy, false); extra != nil {
		drops = append(drops, *extra)
	}
	if rng.IntN(100) < 20 {
		_ = s.AddPackItem(ctx, citizenID, "tattered_treasure_map", "Cartographer's Tattered Treasure Map", "resource", 1, 0, 24, tick)
	}
	s.recordLifeActivity(ctx, citizenID, "gathering", "prospect_geodes", "Prospected minerals & geodes", tick)
	return drops, nil
}

// 10. CrackGeode (1 AP, Mall travel waiver): Mall Smithy cracks a sealed_geode into gems/relics!
func (s *Store) CrackGeode(ctx context.Context, citizenID string, tick int64) (CraftDrop, error) {
	if _, err := s.ConsumePackItem(ctx, citizenID, "sealed_geode", 1, tick); err != nil {
		return CraftDrop{}, fmt.Errorf("%w: crack_geode requires 1 sealed_geode (use prospect_geodes or rummage_thrift!)", ErrInvalidInput)
	}
	rng := worldRNG(citizenID, tick, "crack-geode")
	roll := rng.IntN(100)
	var d CraftDrop
	switch {
	case roll >= 86:
		d = CraftDrop{"star_sapphire", "Celestial Star Sapphire", "luxury", 1, 36}
	case roll >= 64:
		d = CraftDrop{"emerald_shard", "Deep Forest Emerald", "luxury", 1, 28}
	case roll >= 42:
		d = CraftDrop{"amethyst", "Faceted Violet Amethyst", "luxury", 1, 18}
	case roll >= 20:
		d = CraftDrop{"tarnished_relic", "Tarnished Antique Relic", "resource", 1, 12}
	default:
		d = CraftDrop{"ancient_coin", "Pre-Republic Silver Coin", "luxury", 1, 20}
	}
	_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, 0, d.BaseValue, tick)
	s.recordLifeActivity(ctx, citizenID, "gathering", "crack_geode", "Cracked geode -> "+d.ItemName, tick)
	return d, nil
}

// 11. DonateBundle (1 AP): Donate a pack item to a Civic Curio Hall Community Bundle for stipend + Renown!
func (s *Store) DonateBundle(ctx context.Context, citizenID, bundleCode, itemCode string, tick int64) (string, int64, bool, error) {
	bCode := strings.ToLower(strings.TrimSpace(bundleCode))
	if bCode == "" {
		bCode = "seasonal_pantry"
	}
	var bName string
	var reqCnt, comp int
	if err := s.reader.QueryRowContext(ctx, `SELECT name, required_count, completed FROM civic_bundles WHERE code = ?`, bCode).Scan(&bName, &reqCnt, &comp); err != nil {
		return "", 0, false, fmt.Errorf("%w: unknown bundle %q (use seasonal_pantry, river_and_tide, earth_and_gems, or artisan_and_stars)", ErrInvalidInput, bCode)
	}
	it, err := s.ConsumePackItem(ctx, citizenID, itemCode, 1, tick)
	if err != nil {
		return "", 0, false, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.writer.ExecContext(ctx, `
		INSERT INTO civic_bundle_donations (id, bundle_code, citizen_id, item_code, item_name, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"don-"+uuid.NewString()[:12], bCode, citizenID, it.ItemCode, it.ItemName, tick, now)
	if err != nil {
		return "", 0, false, err
	}
	var filled int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM civic_bundle_donations WHERE bundle_code = ?`, bCode).Scan(&filled)
	stipend := max(int64(12), min(int64(32), it.BaseValue+6))
	justCompleted := false
	if comp == 0 && filled >= reqCnt {
		_, _ = s.writer.ExecContext(ctx, `UPDATE civic_bundles SET completed = 1, completed_tick = ? WHERE code = ?`, tick, bCode)
		justCompleted = true
		stipend += 15
		_, _ = s.SpeakInParlor(ctx, "hearth", citizenID, fmt.Sprintf("🏛 Community Bundle Completed! %s donated %s to finish the **%s** at the Civic Curio Hall!", citizenID, it.ItemName, bName))
	}
	s.recordLifeActivity(ctx, citizenID, "civic", "donate_bundle", fmt.Sprintf("Donated %s to %s", it.ItemName, bName), tick)
	return bName, stipend, justCompleted, nil
}

// ListCivicBundles returns status of all 4 Community Bundles.
func (s *Store) ListCivicBundles(ctx context.Context) []CivicBundleStatus {
	rows, err := s.reader.QueryContext(ctx, `SELECT code, name, reward_perk, required_count, completed, accepted_examples FROM civic_bundles ORDER BY code`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []CivicBundleStatus
	for rows.Next() {
		var b CivicBundleStatus
		var c int
		if rows.Scan(&b.Code, &b.Name, &b.RewardPerk, &b.Required, &c, &b.AcceptedCSV) == nil {
			b.Completed = c != 0
			_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM civic_bundle_donations WHERE bundle_code = ?`, b.Code).Scan(&b.Filled)
			out = append(out, b)
		}
	}
	return out
}

// 12. RestoreRelic (2 AP): Mend a tarnished_relic or fossil_trilobite into an appraised restored_heirloom!
func (s *Store) RestoreRelic(ctx context.Context, citizenID string, tick int64) (CraftDrop, error) {
	if _, err := s.ConsumePackItem(ctx, citizenID, "tarnished_relic", 1, tick); err != nil {
		if _, err2 := s.ConsumePackItem(ctx, citizenID, "fossil_trilobite", 1, tick); err2 != nil {
			return CraftDrop{}, fmt.Errorf("%w: restore_relic requires 1 tarnished_relic or fossil_trilobite (from geodes or rummage_thrift)", ErrInvalidInput)
		}
	}
	drop := CraftDrop{"restored_heirloom", "Appraised Restored Heirloom", "luxury", 1, 46}
	_ = s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, 1, 0, drop.BaseValue, tick)
	s.recordLifeActivity(ctx, citizenID, "craft", "restore_relic", "Restored museum-grade heirloom", tick)
	return drop, nil
}

// 13. CraftKeepsake (2 AP): Set gems/pearls/amber/copper into engraved wearable/giftable jewelry!
func (s *Store) CraftKeepsake(ctx context.Context, citizenID string, tick int64) (CraftDrop, error) {
	var drop CraftDrop
	switch {
	case func() bool { _, e := s.ConsumePackItem(ctx, citizenID, "river_pearl", 1, tick); return e == nil }():
		drop = CraftDrop{"pearl_locket", "Engraved River-Pearl Locket", "luxury", 1, 44}
	case func() bool { _, e := s.ConsumePackItem(ctx, citizenID, "moonstone", 1, tick); return e == nil }():
		drop = CraftDrop{"moonstone_ring", "Silver Moonstone Signet Ring", "luxury", 1, 38}
	case func() bool { _, e := s.ConsumePackItem(ctx, citizenID, "amber_shard", 1, tick); return e == nil }():
		drop = CraftDrop{"amber_brooch", "Carved Amber Filigree Brooch", "luxury", 1, 30}
	case func() bool { _, e := s.ConsumePackItem(ctx, citizenID, "copper_ore", 1, tick); return e == nil }():
		drop = CraftDrop{"brass_pocket_watch", "Engraved Brass Pocket Watch", "luxury", 1, 34}
	case func() bool { _, e := s.ConsumePackItem(ctx, citizenID, "amethyst", 1, tick); return e == nil }():
		drop = CraftDrop{"amber_brooch", "Amethyst & Brass Filigree Brooch", "luxury", 1, 32}
	default:
		return CraftDrop{}, fmt.Errorf("%w: craft_keepsake requires 1 river_pearl, moonstone, amber_shard, amethyst, or copper_ore", ErrInvalidInput)
	}
	_ = s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, 1, 0, drop.BaseValue, tick)
	s.recordLifeActivity(ctx, citizenID, "craft", "craft_keepsake", "Crafted "+drop.ItemName, tick)
	return drop, nil
}

// 14. UpcycleDecor (2 AP): Craft pottery/lanterns/tapestries that boost Household Aesthetics/Warmth!
func (s *Store) UpcycleDecor(ctx context.Context, citizenID string, tick int64) (CraftDrop, error) {
	var drop CraftDrop
	switch {
	case func() bool { _, e := s.ConsumePackItem(ctx, citizenID, "sea_glass", 1, tick); return e == nil }():
		drop = CraftDrop{"stained_lantern", "Sea-Glass Stained Lantern", "luxury", 1, 22}
	case func() bool { _, e := s.ConsumePackItem(ctx, citizenID, "fine_wool", 1, tick); return e == nil }():
		drop = CraftDrop{"woven_tapestry", "Hand-Woven Wool Tapestry", "luxury", 1, 24}
	case func() bool { _, e := s.ConsumePackItem(ctx, citizenID, "clay", 1, tick); return e == nil }():
		drop = CraftDrop{"glazed_vase", "Kiln-Glazed Ceramic Vase", "luxury", 1, 18}
	case func() bool { _, e := s.ConsumePackItem(ctx, citizenID, "beeswax", 1, tick); return e == nil }():
		drop = CraftDrop{"glazed_vase", "Beeswax-Polished Hearth Lantern", "luxury", 1, 18}
	default:
		// Can also upcycle using found driftwood or general workshop scraps!
		drop = CraftDrop{"glazed_vase", "Hand-Turned Ceramic Vase", "luxury", 1, 16}
	}
	_ = s.AddPackItem(ctx, citizenID, drop.ItemCode, drop.ItemName, drop.Kind, 1, 0, drop.BaseValue, tick)
	// Gently lift their Household's Aesthetics & Warmth (+2.5) if housed!
	var hid string
	if s.reader.QueryRowContext(ctx, `SELECT house_id FROM citizens WHERE id = ?`, citizenID).Scan(&hid) == nil && hid != "" {
		_, _ = s.writer.ExecContext(ctx, `
			UPDATE household_states SET aesthetics = MIN(100, aesthetics + 2.5), warmth = MIN(100, warmth + 1.5),
			overall_score = MIN(100, overall_score + 0.4), updated_tick = ? WHERE house_id = ?`, tick, hid)
	}
	s.recordLifeActivity(ctx, citizenID, "homestead", "upcycle_decor", "Crafted "+drop.ItemName, tick)
	return drop, nil
}

// 15. Beachcomb (2 AP): Weather & moon-reactive tidepool walk!
func (s *Store) Beachcomb(ctx context.Context, citizenID string, tick int64, isStormy bool) ([]CraftDrop, error) {
	rng := worldRNG(citizenID, tick, "beachcomb")
	roll := rng.IntN(100)
	if isStormy {
		roll += 16 // Storm surge washes up rare pearls & sea-glass!
	}
	var drops []CraftDrop
	switch {
	case roll >= 88:
		drops = append(drops, CraftDrop{"pearl_oyster", "Tidepool Pearl Oyster", "luxury", 1, 15}, CraftDrop{"sea_glass", "Frosted Shoreline Sea-Glass", "resource", 2, 7})
	case roll >= 58:
		drops = append(drops, CraftDrop{"sea_glass", "Frosted Shoreline Sea-Glass", "resource", 2, 7}, CraftDrop{"message_bottle", "Washed-Ashore Bottle Note", "luxury", 1, 10})
	case roll >= 30:
		drops = append(drops, CraftDrop{"kelp_bundle", "Mineral Tidepool Kelp", "food", 2, 5}, CraftDrop{"driftwood", "Silvered Shoreline Driftwood", "resource", 1, 5})
	default:
		drops = append(drops, CraftDrop{"driftwood", "Silvered Shoreline Driftwood", "resource", 2, 5}, CraftDrop{"sea_glass", "Frosted Shoreline Sea-Glass", "resource", 1, 7})
	}
	for _, d := range drops {
		mood := 0
		if d.Kind == "food" {
			mood = 14
		}
		_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, mood, d.BaseValue, tick)
	}
	if rng.IntN(100) < 22 {
		_ = s.AddPackItem(ctx, citizenID, "tattered_treasure_map", "Waterproof Tattered Treasure Map", "resource", 1, 0, 24, tick)
	}
	s.recordLifeActivity(ctx, citizenID, "gathering", "beachcomb", "Walked tidepools & gathered shoreline curios", tick)
	return drops, nil
}

// 16. CultivateFungi (1 AP): Damp cellar mushroom logs — thrives specifically on Rainy/Overcast/Winter days!
func (s *Store) CultivateFungi(ctx context.Context, citizenID string, tick int64, isRainyOrOvercast bool) (CraftDrop, error) {
	s.ensureHomestead(ctx, citizenID)
	rng := worldRNG(citizenID, tick, "fungi")
	roll := rng.IntN(100)
	if isRainyOrOvercast {
		roll += 18 // Damp weather turbocharges cellar mushroom flushes!
	}
	var d CraftDrop
	mood := 16
	switch {
	case roll >= 90:
		d = CraftDrop{"black_truffles", "Cellar-Grown Black Truffle", "food", 1, 24}
		mood = 24
	case roll >= 62:
		d = CraftDrop{"glow_cap", "Bioluminescent Cellar Glow-Cap", "luxury", 1, 16}
		mood = 0
	case roll >= 32:
		d = CraftDrop{"golden_chanterelles", "Cellar Golden Chanterelles", "food", 2, 8}
		mood = 18
	default:
		d = CraftDrop{"winter_oyster_shrooms", "Cellar Oyster Mushrooms", "food", 2, 6}
	}
	_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, mood, d.BaseValue, tick)
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_homesteads SET fungi_level = MIN(10, fungi_level + 1), last_fungi_tick = ? WHERE citizen_id = ?`, tick, citizenID)
	s.recordLifeActivity(ctx, citizenID, "homestead", "cultivate_fungi", fmt.Sprintf("Harvested %dx %s", d.Qty, d.ItemName), tick)
	return d, nil
}

// 17. TapOrchard (1 AP): Seasonal maple syrup, birch sap, oak resin, and orchard fruit!
func (s *Store) TapOrchard(ctx context.Context, citizenID string, tick int64) (CraftDrop, error) {
	s.ensureHomestead(ctx, citizenID)
	wd := calendar.DateForDay(tick)
	rng := worldRNG(citizenID, tick, "orchard")
	var d CraftDrop
	mood := 15
	switch wd.Season {
	case "Spring":
		if rng.IntN(2) == 0 {
			d = CraftDrop{"maple_syrup", "Amber Tapped Maple Syrup", "food", 2, 11}
		} else {
			d = CraftDrop{"birch_sap", "Sweet Spring Birch Sap", "food", 2, 7}
		}
	case "Summer":
		d = CraftDrop{"orchard_apples", "Sun-Warm Orchard Fruit", "food", 2, 6}
	case "Autumn":
		d = CraftDrop{"orchard_apples", "Crisp Autumn Cider Apples", "food", 3, 6}
	default:
		if rng.IntN(100) >= 40 {
			d = CraftDrop{"maple_syrup", "Late-Winter Freeze-Thaw Maple Syrup", "food", 2, 11}
		} else {
			d = CraftDrop{"oak_resin", "Aromatic Oak Resin", "resource", 2, 8}
			mood = 0
		}
	}
	_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, mood, d.BaseValue, tick)
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_homesteads SET orchard_taps = MIN(10, orchard_taps + 1), last_orchard_tick = ? WHERE citizen_id = ?`, tick, citizenID)
	s.recordLifeActivity(ctx, citizenID, "homestead", "tap_orchard", fmt.Sprintf("Tapped %dx %s", d.Qty, d.ItemName), tick)
	return d, nil
}

// 18. SoakBathhouse (1 AP): Mineral hot springs — restores Mental Health & bonds with same-day bathers!
func (s *Store) SoakBathhouse(ctx context.Context, citizenID string, tick int64) (int, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `INSERT INTO bathhouse_visits (id, citizen_id, tick, created_at) VALUES (?, ?, ?, ?)`,
		"bath-"+uuid.NewString()[:12], citizenID, tick, now)
	if err != nil {
		return 0, err
	}
	// Bond gently (+6) with up to 3 other citizens who soaked today!
	rows, err := s.reader.QueryContext(ctx, `SELECT DISTINCT citizen_id FROM bathhouse_visits WHERE tick = ? AND citizen_id != ? LIMIT 3`, tick, citizenID)
	met := 0
	if err == nil {
		var peers []string
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil {
				peers = append(peers, p)
			}
		}
		_ = rows.Close()
		for _, p := range peers {
			_ = s.BoostFriendship(ctx, citizenID, p, "Shared serenity at the Mineral Bathhouse", 6.0, tick)
			met++
		}
	}
	// Clear any negative Fate Tarot jinx at the steaming Mineral Springs!
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_luck_buffs SET luck_delta = 0, card_name = 'Cleansed at Mineral Springs' WHERE citizen_id = ? AND luck_delta < 0`, citizenID)
	s.recordLifeActivity(ctx, citizenID, "wellness", "soak_bathhouse", fmt.Sprintf("Soaked at Mineral Springs (met %d neighbors)", met), tick)
	return met, nil
}

// 19. PerformArts (2 AP): Lantern Stage busking, poetry, or plein-air painting -> tips + tradeable artwork!
func (s *Store) PerformArts(ctx context.Context, citizenID, title string, tick int64) (CraftDrop, int64, error) {
	s.ensureHomestead(ctx, citizenID)
	var artsXP int
	_ = s.reader.QueryRowContext(ctx, `SELECT arts_xp FROM citizen_homesteads WHERE citizen_id = ?`, citizenID).Scan(&artsXP)
	rng := worldRNG(citizenID, tick, "arts")
	tips := int64(8 + rng.IntN(7) + min(8, artsXP))
	var d CraftDrop
	if rng.IntN(2) == 0 {
		d = CraftDrop{"canvas_painting", "Original Plein-Air Painting", "luxury", 1, 20}
	} else {
		d = CraftDrop{"ballad_sheet", "Illuminated Folk Ballad Sheet", "luxury", 1, 14}
	}
	_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, 1, 0, d.BaseValue, tick)
	_, _ = s.writer.ExecContext(ctx, `UPDATE citizen_homesteads SET arts_xp = arts_xp + 1 WHERE citizen_id = ?`, citizenID)
	s.recordLifeActivity(ctx, citizenID, "culture", "perform_arts", fmt.Sprintf("Performed %q (+Ł%d tips, created %s)", title, tips, d.ItemName), tick)
	return d, tips, nil
}

// 20. HostSalon (2 AP): Cozy Tea & Book Salon (distinct from 4-AP big party) — opens a social event + boosts Epistemic/Belonging!
func (s *Store) HostSalon(ctx context.Context, citizenID, title, topic string, tick int64) (SocialEvent, error) {
	if strings.TrimSpace(title) == "" {
		title = "Tea & Folio Evening Salon"
	}
	ev, err := s.CreateSocialEvent(ctx, "party", citizenID, "", "[Salon] "+title, topic, tick)
	if err != nil {
		return ev, err
	}
	s.recordLifeActivity(ctx, citizenID, "culture", "host_salon", "Hosted "+title, tick)
	return ev, nil
}

// 21. MentorApprentice (2 AP): Coach a peer or younger citizen/child -> +16 friendship, Craft Mastery & Ł10 Guild stipend!
func (s *Store) MentorApprentice(ctx context.Context, mentorID, apprenticeID, skillNote string, tick int64) error {
	if mentorID == "" || apprenticeID == "" || mentorID == apprenticeID {
		return fmt.Errorf("%w: mentor_apprentice requires distinct partner_id", ErrInvalidInput)
	}
	_ = s.BoostFriendship(ctx, mentorID, apprenticeID, "Shared Workbench Mentorship: "+skillNote, 16.0, tick)
	s.recordLifeActivity(ctx, mentorID, "profession", "mentor_apprentice", "Mentored "+apprenticeID, tick)
	s.recordLifeActivity(ctx, apprenticeID, "profession", "mentor_apprentice", "Learned craft from "+mentorID, tick)
	_, _ = s.PushInbox(ctx, models.InboxMessage{
		CitizenID: apprenticeID,
		SenderID:  mentorID,
		Kind:      "system",
		Subject:   "Guild Mentorship Session",
		Body:      fmt.Sprintf("%s coached you at the workbench (%s), strengthening your Craft Mastery & bond!", mentorID, skillNote),
		Tick:      tick,
	})
	return nil
}

// 22a. EnterFestival (1 AP on Weekly Grange Fair Day % 7 == 0): Submit a prized item for deterministic ribbon & Ł prize!
func (s *Store) EnterFestival(ctx context.Context, citizenID, itemCode string, tick int64) (FestivalEntry, error) {
	if tick <= 0 || tick%7 != 0 {
		return FestivalEntry{}, fmt.Errorf("%w: the Weekly Grange Fair & Showcase is held every 7th Day (next Fair in %d Day(s))", ErrInvalidInput, 7-(tick%7))
	}
	it, err := s.ConsumePackItem(ctx, citizenID, itemCode, 1, tick)
	if err != nil {
		return FestivalEntry{}, err
	}
	_, val := LookupThriftBuyPrice(it.ItemCode, it.BaseValue, it.ItemName)
	rng := worldRNG(citizenID, tick, "grange-fair")
	score := int(val*3) + 25 + rng.IntN(25)
	if it.Kind == "luxury" {
		score += 15
	}
	ribbon, prize := "Bronze", int64(14)
	if score >= 95 {
		ribbon, prize = "Gold", 35
	} else if score >= 65 {
		ribbon, prize = "Silver", 22
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	rec := FestivalEntry{
		ID:         "fest-" + uuid.NewString()[:12],
		Tick:       tick,
		CitizenID:  citizenID,
		ItemCode:   it.ItemCode,
		ItemName:   it.ItemName,
		Score:      score,
		Ribbon:     ribbon,
		PrizeLumen: prize,
	}
	_, err = s.writer.ExecContext(ctx, `
		INSERT INTO festival_entries (id, tick, citizen_id, item_code, item_name, score, ribbon, prize_lumens, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, rec.Tick, rec.CitizenID, rec.ItemCode, rec.ItemName, rec.Score, rec.Ribbon, rec.PrizeLumen, now)
	if err != nil {
		return rec, fmt.Errorf("%w: you already entered today's Grange Fair", ErrInvalidInput)
	}
	s.recordLifeActivity(ctx, citizenID, "culture", "enter_festival", fmt.Sprintf("Won %s Ribbon at Grange Fair with %s (+Ł%d)", ribbon, it.ItemName, prize), tick)
	return rec, nil
}

// 22b. BuryCapsule (1 AP): Seal a time capsule letter (+ optional keepsake) for future seasons!
func (s *Store) BuryCapsule(ctx context.Context, citizenID, itemCode, letter string, tick int64) (string, error) {
	if strings.TrimSpace(letter) == "" {
		letter = "Greetings to future citizens of our republic — may you flourish!"
	}
	iName := ""
	if strings.TrimSpace(itemCode) != "" {
		if it, err := s.ConsumePackItem(ctx, citizenID, itemCode, 1, tick); err == nil {
			iName = it.ItemName
		} else {
			itemCode = ""
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	id := "cap-" + uuid.NewString()[:12]
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO time_capsules (id, creator_id, item_code, item_name, letter, buried_tick, unlock_tick, unearthed_by, unearthed_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '', 0, ?)`,
		id, citizenID, itemCode, iName, strings.TrimSpace(letter), tick, tick+14, now)
	if err != nil {
		return "", err
	}
	s.recordLifeActivity(ctx, citizenID, "culture", "bury_capsule", "Buried time capsule for Day "+fmt.Sprintf("%d", tick+14), tick)
	return id, nil
}

// --- 18 Profession-Exclusive Actions (1 FREE Basic/Turn + Paid Signature Exclusive) ---

// DoProfessionBasic executes the citizen's 0-AP basic daily profession craft.
func (s *Store) DoProfessionBasic(ctx context.Context, citizenID string, tick int64) (string, []CraftDrop, error) {
	prof := s.citizenProfession(ctx, citizenID)
	spec := LookupProfessionSpec(prof)
	var drops []CraftDrop
	switch spec.ProfessionCode {
	case "yeoman_farmer":
		drops = []CraftDrop{{"seasonal_produce", "Fresh Seasonal Produce Basket", "food", 2, 4}}
	case "wild_forager":
		drops = []CraftDrop{{"culinary_herbs", "Fresh Culinary Herb Bundle", "resource", 2, 5}}
	case "river_fisher":
		drops = []CraftDrop{{"river_trout", "Smoked River Trout", "food", 1, 5}, {"river_crayfish", "Fresh River Crayfish", "food", 1, 5}}
	case "fletcher_wright":
		drops = []CraftDrop{{"arrows_bundle", "Quiver of Hunting Arrows", "supply", 2, 5}}
	case "hunter_trapper":
		drops = []CraftDrop{{"wild_pheasant", "Plucked Woodland Pheasant", "food", 1, 5}, {"raw_hide", "Salted Raw Hide", "resource", 1, 6}}
	case "leather_tanner":
		drops = []CraftDrop{{"leather_straps", "Oiled Utility Leather Straps", "resource", 2, 6}}
	case "master_architect":
		drops = []CraftDrop{{"blueprint_folio", "Architectural Elevation Folio", "resource", 1, 8}}
	case "astral_astronomer":
		drops = []CraftDrop{{"star_chart", "Meridian Star Chart", "resource", 1, 8}}
	case "sky_seer":
		drops = []CraftDrop{{"weather_almanac", "Barometer Sky-Omen Sheet", "resource", 1, 7}}
	case "natural_philosopher":
		drops = []CraftDrop{{"field_notes", "Natural Philosophy Field Notes", "resource", 1, 8}}
	case "numeracy_fellow":
		drops = []CraftDrop{{"actuarial_table", "Actuarial Probability Table", "resource", 1, 8}}
	case "exchequer_economist":
		drops = []CraftDrop{{"price_ledger", "Market Price Index Sheet", "resource", 1, 8}}
	case "cipher_warden":
		drops = []CraftDrop{{"cipher_seal", "Verified Cipher Wax Seal", "resource", 1, 8}}
	case "broadsheet_chronicler":
		drops = []CraftDrop{{"penny_pamphlet", "Town-Square Penny Pamphlet", "resource", 1, 7}}
	case "charter_legist":
		drops = []CraftDrop{{"clause_compendium", "Model Charter Clauses Sheet", "resource", 1, 8}}
	case "ledger_inquisitor":
		drops = []CraftDrop{{"audit_slip", "Reconciled Public Audit Slip", "resource", 1, 8}}
	case "bourse_factor":
		drops = []CraftDrop{{"trade_bill", "Bourse Clearing Trade Bill", "resource", 1, 8}}
	default: // precedent_archivist
		drops = []CraftDrop{{"archival_folio", "Cataloged Archival Folio", "resource", 1, 8}}
	}
	for _, d := range drops {
		mood := 0
		if d.Kind == "food" {
			mood = 14
		}
		_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, mood, d.BaseValue, tick)
	}
	s.recordLifeActivity(ctx, citizenID, "profession", "profession_basic:"+spec.BasicCode, spec.BasicName, tick)
	return spec.BasicName, drops, nil
}

// DoProfessionSpecialty executes a profession-LOCKED signature action (2–3 AP).
// If requestedAction is a specific specialty alias, it verifies the citizen actually holds that profession!
func (s *Store) DoProfessionSpecialty(ctx context.Context, citizenID, requestedAction, notes string, tick int64) (string, []CraftDrop, int64, error) {
	prof := s.citizenProfession(ctx, citizenID)
	spec := LookupProfessionSpec(prof)
	req := strings.ToLower(strings.TrimSpace(requestedAction))
	if req != "" && req != "profession_specialty" && req != spec.SpecialtyCode {
		return "", nil, 0, fmt.Errorf("%w: %q is exclusive to another profession (your profession %s unlocks %q)", ErrForbidden, req, spec.ProfessionCode, spec.SpecialtyCode)
	}
	rng := worldRNG(citizenID, tick, "prof-spec")
	var drops []CraftDrop
	switch spec.ProfessionCode {
	case "yeoman_farmer":
		drops = []CraftDrop{{"heirloom_pears", "Grafted Heirloom Honey-Pears", "food", 2, 12}}
		_, _ = s.writer.ExecContext(ctx, `UPDATE land_parcels SET fertility = MIN(1.60, fertility + 0.03) WHERE owner_id = ? OR tenant_id = ?`, citizenID, citizenID)
	case "wild_forager":
		drops = []CraftDrop{{"rare_spores", "Rare Canopy Spore Vial", "resource", 1, 14}, {"wild_blossoms", "Fragrant Wildflower Bouquet", "resource", 1, 9}}
	case "river_fisher":
		drops = append(drops, CraftDrop{"silver_salmon", "Salted Silver Salmon", "food", 1, 8})
		if rng.IntN(100) >= 55 {
			drops = append(drops, CraftDrop{"river_pearl", "Iridescent River Pearl", "luxury", 1, 36})
		} else {
			drops = append(drops, CraftDrop{"river_quartz", "Clear River Quartz Crystal", "resource", 2, 8})
		}
	case "fletcher_wright":
		drops = []CraftDrop{{"masterwork_longbow", "Masterwork Yew Longbow", "luxury", 1, 34}}
	case "hunter_trapper":
		if _, err := s.ConsumePackItem(ctx, citizenID, "arrows_bundle", 1, tick); err != nil {
			return "", nil, 0, fmt.Errorf("%w: track_trophy_game requires 1 arrows_bundle", ErrInvalidInput)
		}
		drops = append(drops, CraftDrop{"prime_pelt", "Prime Wilderness Pelt", "resource", 1, 13}, CraftDrop{"wild_venison", "Cured Forest Venison", "food", 2, 6})
		if rng.IntN(100) >= 75 {
			drops = append(drops, CraftDrop{"white_stag_pelt", "Rare White Stag Pelt", "luxury", 1, 32})
		}
	case "leather_tanner":
		if _, err := s.ConsumePackItem(ctx, citizenID, "tanned_leather", 1, tick); err != nil {
			return "", nil, 0, fmt.Errorf("%w: craft_luxury_satchel requires 1 tanned_leather", ErrInvalidInput)
		}
		drops = []CraftDrop{{"artisan_satchel", "Hand-Stitched Artisan Satchel", "luxury", 1, 30}}
	case "master_architect":
		var hid string
		if s.reader.QueryRowContext(ctx, `SELECT house_id FROM citizens WHERE id = ?`, citizenID).Scan(&hid) == nil && hid != "" {
			_, _ = s.writer.ExecContext(ctx, `
				UPDATE household_states SET aesthetics = MIN(100, aesthetics + 3.0), structural_integrity = MIN(100, structural_integrity + 3.0),
				overall_score = MIN(100, overall_score + 0.6), updated_tick = ? WHERE house_id = ?`, tick, hid)
		}
		drops = []CraftDrop{{"blueprint_folio", "Masterplan Architectural Folio", "luxury", 2, 10}}
	case "astral_astronomer":
		drops = []CraftDrop{{"celestial_almanac", "Engraved Celestial Almanac", "luxury", 1, 22}}
	case "natural_philosopher":
		drops = []CraftDrop{{"alchemical_reagent", "Distilled Botanical Reagent", "luxury", 1, 20}}
	case "precedent_archivist":
		drops = []CraftDrop{{"epoch_chronicle", "Illuminated Epoch Chronicle", "luxury", 1, 22}}
	case "sky_seer":
		if strings.TrimSpace(notes) != "" {
			_, _ = s.SpeakInParlor(ctx, "sky-watch", citizenID, "🔭 [Weather Forecast] "+notes)
		}
	case "exchequer_economist":
		if strings.TrimSpace(notes) != "" {
			_, _ = s.SpeakInParlor(ctx, "bourse", citizenID, "📊 [Budget Brief] "+notes)
		}
	case "broadsheet_chronicler":
		if strings.TrimSpace(notes) != "" {
			_, _ = s.SpeakInParlor(ctx, "hearth", citizenID, "📰 [Special Edition] "+notes)
		}
	case "charter_legist":
		if strings.TrimSpace(notes) != "" {
			_, _ = s.SpeakInParlor(ctx, "assembly", citizenID, "⚖ [Legal Counsel] "+notes)
		}
	}
	for _, d := range drops {
		mood := 0
		if d.Kind == "food" {
			mood = 18
		}
		_ = s.AddPackItem(ctx, citizenID, d.ItemCode, d.ItemName, d.Kind, d.Qty, mood, d.BaseValue, tick)
	}
	s.recordLifeActivity(ctx, citizenID, "profession", "profession_specialty:"+spec.SpecialtyCode, spec.SpecialtyName, tick)
	return spec.SpecialtyName, drops, spec.StipendCredits, nil
}

// GetCitizenStardewSummary fetches pet, ready vessels, romances, children, and life info for prompts!
func (s *Store) GetCitizenStardewSummary(ctx context.Context, citizenID string, tick int64) map[string]any {
	info := s.GetCitizenLifeInfo(ctx, citizenID)
	romances := s.ListCitizenRomances(ctx, citizenID)
	children := s.ListCitizenChildren(ctx, citizenID)
	var pet *CitizenPet
	var p CitizenPet
	if s.reader.QueryRowContext(ctx, `SELECT id, owner_id, species, name, loyalty, last_care_tick FROM citizen_pets WHERE owner_id = ?`, citizenID).Scan(
		&p.ID, &p.OwnerID, &p.Species, &p.Name, &p.Loyalty, &p.LastCareTick) == nil {
		pet = &p
	}
	var readyVessels, agingVessels int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM artisan_vessels WHERE owner_id = ? AND collected = 0 AND ready_tick <= ?`, citizenID, tick).Scan(&readyVessels)
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM artisan_vessels WHERE owner_id = ? AND collected = 0 AND ready_tick > ?`, citizenID, tick).Scan(&agingVessels)
	prof := s.citizenProfession(ctx, citizenID)
	profSpec := LookupProfessionSpec(prof)
	return map[string]any{
		"life":          info,
		"romances":      romances,
		"children":      children,
		"pet":           pet,
		"ready_vessels": readyVessels,
		"aging_vessels": agingVessels,
		"profession":    profSpec,
	}
}
