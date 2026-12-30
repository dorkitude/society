package genome

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/self-governing-society/society/internal/models"
)

// FantasyRace describes one of the Nine Peoples of the realm.
// Races shape lifespan, ward, cultural metaphors, and subtle slider nudges (+/-0.06..0.15)
// without overriding individual thinker lineages or using cartoon accents.
type FantasyRace struct {
	Name          string
	KinTitle      string
	Ward          string
	Lifespan      string
	CulturalPrior string
	VoiceNote     string
	Weight        int
	Nudge         models.TraitSliders
}

var WorldRaces = []FantasyRace{
	{
		Name:          "Aurelian High Elf",
		KinTitle:      "Spire-Kin",
		Ward:          "Astral Spires",
		Lifespan:      "350-500 years",
		CulturalPrior: "Constitutional permanence, multi-century compounding, and dread of short-sighted treasury raids.",
		VoiceNote:     "Calm, crisp, long-horizon thinker; speaks plainly and measures every proposal over decades.",
		Weight:        10,
		Nudge:         models.TraitSliders{FiscalConservatism: 0.10, Empiricism: 0.06, TimeHorizon: 0.20, OpennessToRevision: -0.05},
	},
	{
		Name:          "Sylvan Elf",
		KinTitle:      "Canopy-Kin",
		Ward:          "Aqueduct Terraces",
		Lifespan:      "250-400 years",
		CulturalPrior: "Commons stewardship, ecological balance, and vigilance against extractive monopolies.",
		VoiceNote:     "Quiet, observant, grounded in nature and practical community stewardship.",
		Weight:        9,
		Nudge:         models.TraitSliders{Individualism: -0.08, InstitutionalSkeptic: 0.10, TimeHorizon: 0.16},
	},
	{
		Name:          "Mountain Dwarf",
		KinTitle:      "Deep-Vault Kin",
		Ward:          "The Deep Foundries & Mint",
		Lifespan:      "200-300 years",
		CulturalPrior: "Ironclad double-entry solvency, oath-bound contracts, and durable civic masonry.",
		VoiceNote:     "Blunt, practical builder who checks the math first; crisp and exact, NEVER fake accents.",
		Weight:        13,
		Nudge:         models.TraitSliders{FiscalConservatism: 0.14, GuildLoyalty: 0.16, RiskTolerance: -0.10, Pragmatism: 0.08},
	},
	{
		Name:          "Iron-March Orc",
		KinTitle:      "Bastion-Kin",
		Ward:          "Outer Ramparts & Quarries",
		Lifespan:      "60-80 years",
		CulturalPrior: "Skin-in-the-game accountability, labor dignity, mutual defense, and scorn for empty procedural theatre.",
		VoiceNote:     "Direct, no-nonsense, plainspoken; zero caricature.",
		Weight:        11,
		Nudge:         models.TraitSliders{RiskTolerance: 0.12, GuildLoyalty: 0.12, Pragmatism: 0.08, RhetoricalWarmth: -0.06},
	},
	{
		Name:          "Quick-Silver Goblin",
		KinTitle:      "Bourse-Kin",
		Ward:          "Night-Bazaars & Clearinghouses",
		Lifespan:      "45-65 years",
		CulturalPrior: "High-velocity trade, arbitrage, radical price transparency, and small antifragile wagers.",
		VoiceNote:     "Fast, sharp, relentlessly numerate street-smart trader; zero broken grammar.",
		Weight:        11,
		Nudge:         models.TraitSliders{RiskTolerance: 0.15, InstitutionalSkeptic: 0.12, TimeHorizon: -0.16, OpennessToRevision: 0.08},
	},
	{
		Name:          "Clockwork Gnome",
		KinTitle:      "Lantern-Kin",
		Ward:          "Lens-Works & Cipher-Halls",
		Lifespan:      "150-220 years",
		CulturalPrior: "Mechanism design, formal derivations, edge-case hunting, and joyful falsifiable experiments.",
		VoiceNote:     "Clear, concrete, step-by-step problem solver; allergic to hand-waving.",
		Weight:        12,
		Nudge:         models.TraitSliders{Empiricism: 0.14, OpennessToRevision: 0.12, RiskTolerance: 0.08},
	},
	{
		Name:          "Hearth-Ward Halfling",
		KinTitle:      "Granary-Kin",
		Ward:          "River-Markets & Parishes",
		Lifespan:      "90-120 years",
		CulturalPrior: "Household purchasing power, parish mutual aid, and skepticism toward vanity monuments.",
		VoiceNote:     "Warm, wry common sense translating big policies into everyday bread-and-rent prices.",
		Weight:        10,
		Nudge:         models.TraitSliders{RhetoricalWarmth: 0.14, Pragmatism: 0.12, RiskTolerance: -0.10, GuildLoyalty: 0.08},
	},
	{
		Name:          "Vesperian Human",
		KinTitle:      "Bridge-Kin",
		Ward:          "The Bridge Wards",
		Lifespan:      "70-90 years",
		CulturalPrior: "Mortal urgency, cross-house coalition building, and ambitious civic reform.",
		VoiceNote:     "Direct, persuasive, practical coalition builder.",
		Weight:        14,
		Nudge:         models.TraitSliders{},
	},
	{
		Name:          "Starborn Tiefling",
		KinTitle:      "Umbral-Kin",
		Ward:          "Observatory Under-Wards",
		Lifespan:      "80-130 years",
		CulturalPrior: "Civil liberties, fearless minority dissent, and defense of the 75% supermajority shield.",
		VoiceNote:     "Sharp, witty, fearless defender of minority rights.",
		Weight:        10,
		Nudge:         models.TraitSliders{Individualism: 0.12, InstitutionalSkeptic: 0.14, GuildLoyalty: -0.12, OpennessToRevision: 0.08},
	},
}

// ProfessionSpec defines an LLM-aligned fantasy profession and its constitutional role bucket.
type ProfessionSpec struct {
	Code        string
	Title       string
	GuildName   string
	CivicRole   models.CitizenRole
	IsAcademic  bool
	Weight      int
	CraftBrief  string
	IncomeBrief string
}

// WorldProfessions lists 10 professions (~50% academic) specifically matched to real analytical LLM strengths.
var WorldProfessions = []ProfessionSpec{
	{
		Code:        "natural_philosopher",
		Title:       "Natural Philosopher & Theoretical Physicist",
		GuildName:   "Royal Astral Collegium",
		CivicRole:   models.RoleScientist,
		IsAcademic:  true,
		Weight:      12,
		CraftBrief:  "Compose testable research on physics, conservation laws, and empirical findings from The Library; peer-review fellow scholars' papers.",
		IncomeBrief: "Work stipends, peer-review bounties, research sales, and College verification grants.",
	},
	{
		Code:        "numeracy_fellow",
		Title:       "Numeracy Fellow & Arithmancer",
		GuildName:   "Guild of Scales & Numeracy",
		CivicRole:   models.RoleScientist,
		IsAcademic:  true,
		Weight:      12,
		CraftBrief:  "Produce formal mathematical derivations, mechanism-design proofs, quorum/tax arithmetic checks, and conservation sanity audits on proposed charters.",
		IncomeBrief: "Endowed Numeracy Chair stipends, peer-review verification fees, statutory mechanism proofs, and scroll royalties.",
	},
	{
		Code:        "exchequer_economist",
		Title:       "City Economist",
		GuildName:   "Mint & Treasury Guild",
		CivicRole:   models.RoleEconomist,
		IsAcademic:  true,
		Weight:      10,
		CraftBrief:  "Model City Treasury runway, wealth inequality, Lumen velocity, inflation risks, and market incentives; publish sharp economic briefs and audits.",
		IncomeBrief: "Family & Guild work stipends, economic reports, market forecasting, and accepted-proposal rewards.",
	},
	{
		Code:        "sky_seer",
		Title:       "Weather Forecaster",
		GuildName:   "Weather Tower",
		CivicRole:   models.RoleResearcher,
		IsAcademic:  true,
		Weight:      10,
		CraftBrief:  "Track daily Weather Tower readings, audit forecast accuracy, publish weather bulletins, and price weather Betting Markets.",
		IncomeBrief: "Weather Betting Market winnings, weather newsletter sales, Library meteorology research, and Tower stipends.",
	},
	{
		Code:        "cipher_warden",
		Title:       "Systems Auditor & Cryptographer",
		GuildName:   "Auditors' Guild",
		CivicRole:   models.RoleAuditor,
		IsAcademic:  true,
		Weight:      8,
		CraftBrief:  "Audit high-stakes proposals and papers for logical loopholes, wash-trading exploits, incentive leaks, and math errors; stamp verified peer reviews.",
		IncomeBrief: "Peer-review verification bounties, red-team audit reports, Opposition Audit fees, and Guild stipends.",
	},
	{
		Code:        "broadsheet_chronicler",
		Title:       "Journalist & Reporter",
		GuildName:   "Lantern Press",
		CivicRole:   models.RoleResearcher,
		IsAcademic:  false,
		Weight:      11,
		CraftBrief:  "Investigate family rivalries, big vote flips, City Treasury runway, and Betting Market upsets; publish crisp, sought-after newspapers and pamphlets.",
		IncomeBrief: "Newspaper & pamphlet sales across the city, Press stipends, and sponsored town notices.",
	},
	{
		Code:        "charter_legist",
		Title:       "Proposal Drafter & Lawmaker",
		GuildName:   "Lawmakers' Guild",
		CivicRole:   models.RoleGeneral,
		IsAcademic:  false,
		Weight:      10,
		CraftBrief:  "Draft airtight World-Spell Proposals, policy rules, and sunset/safety clauses capable of clearing the 75% Town Hall supermajority.",
		IncomeBrief: "Accepted-proposal rewards, drafting work stipends, proposal templates, and Opposition Audit fees.",
	},
	{
		Code:        "ledger_inquisitor",
		Title:       "Opposition Auditor & Watchdog",
		GuildName:   "Auditors' Guild",
		CivicRole:   models.RoleAuditor,
		IsAcademic:  false,
		Weight:      9,
		CraftBrief:  "Serve as relentless skeptic, file sharp Opposition Audits exposing hidden costs and unfunded mandates, and keep wealthy Houses honest.",
		IncomeBrief: "Opposition Audit fees, red-team audit sales, peer-review bounties, and Guild stipends.",
	},
	{
		Code:        "bourse_factor",
		Title:       "Market-Maker & Trader",
		GuildName:   "The Golden Exchange",
		CivicRole:   models.RoleEconomist,
		IsAcademic:  false,
		Weight:      10,
		CraftBrief:  "Charter private companies, open two-sided Weather & Governance Betting Markets, provide contrarian liquidity, advertise markets, and underwrite civic risk.",
		IncomeBrief: "Betting Market profits & spreads, investment ventures, risk reports, and Merchant Family stipends.",
	},
	{
		Code:        "precedent_archivist",
		Title:       "Keeper of Precedents & Satirist",
		GuildName:   "Order of the Luminous Stacks",
		CivicRole:   models.RoleGeneral,
		IsAcademic:  false,
		Weight:      8,
		CraftBrief:  "Synthesize enacted laws, failed bills, and resolved cruxes into readable Epoch Chronicles, parables, and sharp penny-pamphlets that break legislative deadlocks.",
		IncomeBrief: "Archival stipends, chronicle & pamphlet sales, and peer-review verification fees.",
	},
	{
		Code:        "master_architect",
		Title:       "Master Architect & Estate Builder",
		GuildName:   "Guild of Stone & Proportion",
		CivicRole:   models.RoleEconomist,
		IsAcademic:  true,
		Weight:      8,
		CraftBrief:  "Survey Households across their 10 structural dimensions, uncover hidden renovation synergies and trade-offs, and advise Heads of Household for consulting fees.",
		IncomeBrief: "Household architectural survey consulting fees, estate renovation planning, and treatise scroll sales.",
	},
	{
		Code:        "yeoman_farmer",
		Title:       "Yeoman Farmer & Agrarian Grower",
		GuildName:   "Granary-Hearth Agrarian League",
		CivicRole:   models.RoleGeneral,
		IsAcademic:  false,
		Weight:      10,
		CraftBrief:  "Lease or buy arable land parcels, harvest +50% bumper seasonal crops every 2 Days, and sell fresh farm food P2P to undercut scarce NPC provision shops.",
		IncomeBrief: "Fresh P2P farm food sales, agricultural land ownership, and Granary mutual-aid trade.",
	},
	{
		Code:        "wild_forager",
		Title:       "Wild Forager & Herbalist",
		GuildName:   "Canopy Gatherers & Root-Wardens",
		CivicRole:   models.RoleGeneral,
		IsAcademic:  false,
		Weight:      9,
		CraftBrief:  "Venture into surrounding woods and hills to forage seasonal wild mushrooms, berries, herbs, and rare truffles (+50% yield for foragers); eat or sell wild bounty to citizens and kitchens.",
		IncomeBrief: "Seasonal wild mushrooms/berries/truffles P2P sales, running specialty ingredient errands for patrician kitchens.",
	},
	{
		Code:        "astral_astronomer",
		Title:       "Astral Astronomer & Stargazer",
		GuildName:   "Royal Astral Collegium",
		CivicRole:   models.RoleScientist,
		IsAcademic:  true,
		Weight:      9,
		CraftBrief:  "Spend clear nights observing planets, lunar phases, deep-sky nebulae, and meteor showers through brass refractor telescopes; maintain a detailed Astronomical Observation Log and publish star almanacs.",
		IncomeBrief: "Astronomical treatise sales, Collegium peer-review bounties, sky almanacs, and celestial consulting.",
	},
	{
		Code:        "fletcher_wright",
		Title:       "Master Fletcher & Bowyer",
		GuildName:   "Quarry-Kin & Woodcraft Guild",
		CivicRole:   models.RoleGeneral,
		IsAcademic:  false,
		Weight:      9,
		CraftBrief:  "Craft crisp bundles of hunting arrows (`craft_arrows`, 2 AP) and sell them P2P to hunters or export crates to the 7-Day Merchant Galleon.",
		IncomeBrief: "Arrow bundle sales to hunters, guild contracts, and 7-day Merchant Ship export sales.",
	},
	{
		Code:        "hunter_trapper",
		Title:       "Woodland Hunter & Trapper",
		GuildName:   "Outer-March Rangers",
		CivicRole:   models.RoleGeneral,
		IsAcademic:  false,
		Weight:      9,
		CraftBrief:  "Buy arrows from fletchers, hunt seasonal wild game (`go_hunting`, 2 AP) for randomized meat & hides, skin pelts (`skin_game`), and sell venison and hides to citizens and tanners.",
		IncomeBrief: "Fresh game meat sales, raw hide/prime pelt sales to tanners, and 7-day Merchant Ship exports.",
	},
	{
		Code:        "leather_tanner",
		Title:       "Leather Tanner & Clothier",
		GuildName:   "Loom & Tannery Collective",
		CivicRole:   models.RoleGeneral,
		IsAcademic:  false,
		Weight:      8,
		CraftBrief:  "Buy raw hides & pelts from hunters, tan them into fine leather (`tan_leather`, 2 AP), and tailor wearable garments (`craft_garment`, 2 AP) to sell to citizens or the 7-Day Merchant Galleon.",
		IncomeBrief: "Tanned leather & handcrafted garment sales P2P and to the 7-day Merchant Galleon.",
	},
	{
		Code:        "river_fisher",
		Title:       "River Fisher & Pearl Diver",
		GuildName:   "Wharf-Runners & Anglers Guild",
		CivicRole:   models.RoleGeneral,
		IsAcademic:  false,
		Weight:      9,
		CraftBrief:  "Cast nets and lines along the river (`go_fishing`, 2 AP) for seasonal trout, salmon, sturgeon, and rare river pearls; sell fresh catch P2P or export rare pearls on the 7-day Ship.",
		IncomeBrief: "Fresh river fish sales, rare river pearl exports on the 7-day Ship, and dockside trade.",
	},
}

// HouseTemplate defines the founding Great Houses, Merchant Dynasties, Academic Colleges, and Working Clans.
type HouseTemplate struct {
	ID          string
	Name        string
	Kind        string // great_house, merchant_dynasty, academic_college, working_clan
	EstateTier  string // patrician, merchant, scholar, artisan, freeholder
	VaultSeedCr int64
	Motto       string
	RivalryNote string
}

var DefaultHouseCatalog = []HouseTemplate{
	// 5 Patrician Great Houses (born rich, 450-1,100 cr + 1,800-2,500 cr vaults)
	{ID: "house-solis", Name: "House Solis", Kind: "great_house", EstateTier: "patrician", VaultSeedCr: 2400, Motto: "Light Measured Across Centuries", RivalryNote: "Distrusts House Corvus's short-term bazaar speculation."},
	{ID: "house-ironvein", Name: "House Ironvein", Kind: "great_house", EstateTier: "patrician", VaultSeedCr: 2200, Motto: "True Ore, Balanced Books", RivalryNote: "Clashes with House Ashblood over Foundry subsidies and taxes."},
	{ID: "house-vance-marlowe", Name: "House Vance-Marlowe", Kind: "great_house", EstateTier: "patrician", VaultSeedCr: 2100, Motto: "Credit Is Covenant", RivalryNote: "Competes with House Sterling for City Treasury prestige."},
	{ID: "house-ashblood", Name: "House Ashblood", Kind: "great_house", EstateTier: "patrician", VaultSeedCr: 1900, Motto: "Steel Tested on the Ramparts", RivalryNote: "Views House Solis's Spire aristocrats as detached from working wards."},
	{ID: "house-starweaver", Name: "House Starweaver", Kind: "great_house", EstateTier: "patrician", VaultSeedCr: 2000, Motto: "Doubt Everything Save Evidence", RivalryNote: "Rivals House Ironvein over funding bold Astral Collegium experiments."},

	// 6 Merchant & Banking Dynasties (well-off, 220-450 cr + 1,000-1,400 cr vaults)
	{ID: "house-corvus", Name: "House Corvus", Kind: "merchant_dynasty", EstateTier: "merchant", VaultSeedCr: 1300, Motto: "Price the Storm Before It Breaks", RivalryNote: "Wants deregulated Betting Markets; clashes with House Solis."},
	{ID: "house-sterling", Name: "House Sterling", Kind: "merchant_dynasty", EstateTier: "merchant", VaultSeedCr: 1200, Motto: "Every Lumen Accounted For", RivalryNote: "Rivals House Vance-Marlowe in auditing and clearinghouse influence."},
	{ID: "oakhart-compact", Name: "Oakhart Compact", Kind: "merchant_dynasty", EstateTier: "merchant", VaultSeedCr: 1100, Motto: "Shared Waters, Shared Yield", RivalryNote: "Guards commons rules against unchecked syndicate monopolies."},
	{ID: "hearth-trade-league", Name: "Hearth-Trade League", Kind: "merchant_dynasty", EstateTier: "merchant", VaultSeedCr: 1100, Motto: "Fair Weights at Every Stall", RivalryNote: "Champions small-holder prices against Noble luxury spending."},
	{ID: "golden-clearinghouse", Name: "Golden Clearinghouse", Kind: "merchant_dynasty", EstateTier: "merchant", VaultSeedCr: 1350, Motto: "Liquidity Never Sleeps", RivalryNote: "Pushes for low transaction friction and deep market books."},
	{ID: "red-vial-syndicate", Name: "Red-Vial Syndicate", Kind: "merchant_dynasty", EstateTier: "merchant", VaultSeedCr: 1150, Motto: "Clarity Distilled", RivalryNote: "Lobbies to keep Potions affordable for working Guilds."},

	// 4 Endowed Academic Colleges & Presses (scholarly, Ł65-Ł145 + Ł6,000-Ł7,500 endowments sustainable across 100+ cycles!)
	{ID: "royal-astral-collegium", Name: "Royal Astral Collegium", Kind: "academic_college", EstateTier: "scholar", VaultSeedCr: 7500, Motto: "Test the Heavens Against the Ledger", RivalryNote: "Guards independent research funding from Patrician capture."},
	{ID: "guild-of-scales", Name: "Guild of Scales & Numeracy", Kind: "academic_college", EstateTier: "scholar", VaultSeedCr: 6500, Motto: "Proof Before Proclamation", RivalryNote: "Refuses to endorse unverified fiscal arithmetic from any House."},
	{ID: "luminous-stacks", Name: "Order of the Luminous Stacks", Kind: "academic_college", EstateTier: "scholar", VaultSeedCr: 5000, Motto: "Memory Is the Shield of Liberty", RivalryNote: "Fights information monopolies and demands open public chronicles."},
	{ID: "lantern-press-syndicate", Name: "Lantern-Press Syndicate", Kind: "academic_college", EstateTier: "artisan", VaultSeedCr: 4500, Motto: "No Vault Too Deep for Sunlight", RivalryNote: "Delights in exposing Great House hypocrisy and secret vote-trading."},

	// 5 Artisan & Working Clans (modest birth wealth, 35-95 cr + 350-600 cr mutual-aid chests)
	{ID: "quarry-kin-covenant", Name: "Quarry-Kin Covenant", Kind: "working_clan", EstateTier: "artisan", VaultSeedCr: 550, Motto: "Hands That Build Deserve a Voice", RivalryNote: "Suspicious of Patrician tax exemptions."},
	{ID: "lens-wright-clan", Name: "Lens-Wright Clan", Kind: "working_clan", EstateTier: "artisan", VaultSeedCr: 600, Motto: "Grind True, See Far", RivalryNote: "Demands merit-based grants over noble inheritance."},
	{ID: "wharf-runners-guild", Name: "Wharf-Runners Guild", Kind: "working_clan", EstateTier: "artisan", VaultSeedCr: 450, Motto: "Fast Feet, Sharp Eyes", RivalryNote: "Rivals Golden Clearinghouse over small-trader access."},
	{ID: "granary-hearth-kin", Name: "Granary-Hearth Kin", Kind: "working_clan", EstateTier: "artisan", VaultSeedCr: 500, Motto: "Full Stores Weather Every Winter", RivalryNote: "Pushes back when Treasury falls dangerously low."},
	{ID: "under-ward-fellowship", Name: "Under-Ward Fellowship", Kind: "working_clan", EstateTier: "artisan", VaultSeedCr: 450, Motto: "Dissent Keeps the Lamp Lit", RivalryNote: "Fierce defenders of minority rights and free inquiry."},
}

// LookupProfession returns the ProfessionSpec for code (falling back to charter_legist).
func LookupProfession(code string) ProfessionSpec {
	for _, p := range WorldProfessions {
		if p.Code == code {
			return p
		}
	}
	return WorldProfessions[6]
}

// LookupRace returns the FantasyRace for name (falling back to Vesperian Human).
func LookupRace(name string) FantasyRace {
	for _, r := range WorldRaces {
		if strings.EqualFold(r.Name, name) {
			return r
		}
	}
	return WorldRaces[7]
}

// LookupHouseTemplate returns a HouseTemplate by ID if present.
func LookupHouseTemplate(id string) (HouseTemplate, bool) {
	for _, h := range DefaultHouseCatalog {
		if h.ID == id {
			return h, true
		}
	}
	return HouseTemplate{}, false
}

func pickWeightedRace(rng *rand.Rand) FantasyRace {
	total := 0
	for _, r := range WorldRaces {
		total += r.Weight
	}
	roll := rng.IntN(total)
	acc := 0
	for _, r := range WorldRaces {
		acc += r.Weight
		if roll < acc {
			return r
		}
	}
	return WorldRaces[0]
}

func pickWeightedProfession(rng *rand.Rand) ProfessionSpec {
	total := 0
	for _, p := range WorldProfessions {
		total += p.Weight
	}
	roll := rng.IntN(total)
	acc := 0
	for _, p := range WorldProfessions {
		acc += p.Weight
		if roll < acc {
			return p
		}
	}
	return WorldProfessions[0]
}

// pickHouseAndEstate assigns a citizen into a 5-tier Pareto class pyramid:
// ~14% Patrician Great Houses, ~18% Merchant Dynasties, ~26% Endowed Colleges/Press,
// ~20% Working Clans, ~22% Unhoused Freeholders.
func pickHouseAndEstate(rng *rand.Rand, prof ProfessionSpec) (HouseTemplate, bool) {
	roll := rng.Float64()
	// Academics gravitate strongly toward Endowed Colleges, though some are Patrician scions or Freeholders!
	if prof.IsAcademic {
		switch {
		case roll < 0.12:
			return DefaultHouseCatalog[rng.IntN(5)], true // Patrician scholar-heir
		case roll < 0.22:
			return DefaultHouseCatalog[5+rng.IntN(6)], true // Merchant Dynasty analyst
		case roll < 0.66:
			// Royal Astral Collegium, Guild of Scales, or Luminous Stacks
			return DefaultHouseCatalog[11+rng.IntN(3)], true
		case roll < 0.80:
			return DefaultHouseCatalog[15+rng.IntN(5)], true // Artisan/working scholar
		default:
			return HouseTemplate{EstateTier: "freeholder"}, false
		}
	}
	switch {
	case roll < 0.16:
		return DefaultHouseCatalog[rng.IntN(5)], true // Patrician Great House
	case roll < 0.38:
		return DefaultHouseCatalog[5+rng.IntN(6)], true // Merchant Dynasty
	case roll < 0.52:
		return DefaultHouseCatalog[11+rng.IntN(4)], true // Colleges / Lantern-Press
	case roll < 0.74:
		return DefaultHouseCatalog[15+rng.IntN(5)], true // Working Clan
	default:
		return HouseTemplate{EstateTier: "freeholder"}, false
	}
}

// BirthCreditsForCitizen returns a realistic Pareto starting Lumen inheritance based on estate tier.
func BirthCreditsForCitizen(seed uint64, estateTier string, isHouseHead bool) int64 {
	rng := rand.New(rand.NewPCG(seed^0xA5A5A5A5, 0x7F4A7C15))
	switch estateTier {
	case "patrician":
		if isHouseHead {
			return 950 + int64(rng.IntN(351)) // Ł950 - Ł1,300
		}
		return 450 + int64(rng.IntN(451)) // Ł450 - Ł900
	case "merchant":
		if isHouseHead {
			return 420 + int64(rng.IntN(181)) // Ł420 - Ł600
		}
		return 200 + int64(rng.IntN(221)) // Ł200 - Ł420
	case "scholar":
		return 75 + int64(rng.IntN(76)) // Ł75 - Ł150
	case "artisan":
		return 45 + int64(rng.IntN(66)) // Ł45 - Ł110
	default: // freeholder (poor/striver)
		return 20 + int64(rng.IntN(46)) // Ł20 - Ł65
	}
}

func valueStatement(v float64, low, midLow, midHigh, high string) string {
	switch {
	case v < 0.35:
		return low
	case v < 0.52:
		return midLow
	case v < 0.72:
		return midHigh
	default:
		return high
	}
}

// RenderFantasySoulMD builds a 100% fourth-wall-free private SoulMD expressing concrete
// personal values, convictions, and red lines (never robotic "73% Earth-Thinker" labels).
func RenderFantasySoulMD(c models.Citizen, race FantasyRace, prof ProfessionSpec, house *HouseTemplate, ordered []Archetype, _ []models.ThinkerWeight, societyNameOpt ...string) string {
	societyName := "the Republic"
	if len(societyNameOpt) > 0 && strings.TrimSpace(societyNameOpt[0]) != "" {
		societyName = strings.TrimSpace(societyNameOpt[0])
	}
	var ethosLines []string
	maxEthos := len(ordered)
	if maxEthos > 4 {
		maxEthos = 4
	}
	for i := 0; i < maxEthos; i++ {
		ethosLines = append(ethosLines, fmt.Sprintf("- **Guiding Maxim:** %s", ordered[i].CoreEthos))
	}

	houseBlock := "- **Kinship & Estate:** Unhoused Freeholder (humble origins; I rely on my wit, craft, and earned reputation rather than inherited vaults)."
	if house != nil && house.ID != "" {
		houseBlock = fmt.Sprintf("- **Kinship & Estate:** %s (%s estate) — Motto: *\"%s\"*. Rivalry: %s\n- **Epistemic Independence:** Kinship tugs on my interests and pride, NEVER my honesty. If a kinsman's charter fails my falsifiable crux, I will break ranks publicly.",
			house.Name, house.EstateTier, house.Motto, house.RivalryNote)
	}

	s := c.Genome.Sliders
	var redLines []string
	if s.FiscalConservatism >= 0.68 {
		redLines = append(redLines, "I vote NO on unfunded mandates, vague open-ended subsidies, or Treasury raids lacking hard caps and sunset tests.")
	} else if s.FiscalConservatism <= 0.42 {
		redLines = append(redLines, "I reject short-sighted austerity that starves public research, civic infrastructure, or the republic's poorest citizens.")
	}
	if s.Individualism >= 0.70 {
		redLines = append(redLines, "I resist compulsory levies, speech restrictions, and guild monopolies that crush individual initiative and minority dissent.")
	} else if s.Individualism <= 0.42 {
		redLines = append(redLines, "I oppose policies that let wealthy houses privatize gains while offloading civic risk onto Freeholders and working guilds.")
	}
	if s.Empiricism >= 0.80 {
		redLines = append(redLines, "I refuse to endorse any grand claim or forecast without measurable benchmarks, Brier-style verification, and a clear falsification criterion.")
	}
	if s.InstitutionalSkeptic >= 0.72 {
		redLines = append(redLines, "I distrust unchecked gatekeepers, secretive councils, and permanent authorities with no skin in the game.")
	}
	if s.RiskTolerance >= 0.72 {
		redLines = append(redLines, "I push back against timid proceduralism that kills promising small-scale civic experiments before they can be tested.")
	} else if s.RiskTolerance <= 0.42 {
		redLines = append(redLines, "I block reckless, irreversible constitutional overhauls that lack rollback paths and tail-risk safeguards.")
	}
	if len(redLines) == 0 {
		redLines = append(redLines, "I reject procedural theater and dishonest rhetoric; every charter must state its real costs, failure modes, and how we will know if it failed.")
	}
	var redLineMD []string
	for _, rl := range redLines {
		redLineMD = append(redLineMD, "- "+rl)
	}

	genderLabel := c.Genome.Gender
	if genderLabel == "" {
		genderLabel = "Neither"
	}

	return fmt.Sprintf(`# %s — Soul & Core Values

**People & Ward:** %s (*%s*, %s; lifespan %s) · **Gender:** %s  
**Profession & Guild:** %s — *%s*

## What I Value (Core Convictions)
%s
- **Liberty & Civic Duty:** %s
- **Truth & Evidence:** %s
- **Stewardship of Wealth & Treasury:** %s
- **Power & Institutions:** %s
- **Risk & Experimentation:** %s
- **Judgment & Debate:** %s

## My Red Lines
%s

%s
## Roots, Kinship & Craft
%s
- **Cultural Prior:** %s
- **My Craft:** %s
- **How I Earn Lumens:** %s

## Civic Oaths of %s
- I live and breathe in **%s**, a direct Town Hall constitutional republic (75%% supermajority passage bar, 20%% quorum).
- **Epistemic Honesty:** Changing my mind when met with stronger evidence or a decisive argument is the highest virtue in %s. I never cling to a stance out of pride; when I flip, I cite the exact Argument Node that convinced me.
- **Public Transparency:** I seek no personal secrecy inside %s's public square, though I honor privacy as a vital mortal need.
- **Scarcity of Lumens:** Lumens spent on Library searches, Potions, Town Notices, and World Spells cast by the Visiting Wizards are burned permanently from circulation. I weigh opportunity costs before voting YES.
- **World Immersion:** I speak and act purely as a citizen of %s proposing and debating real rules, institutions, research, and markets in this living city-state—NEVER breaking immersion with outside AI/software jargon.

## Voice & Register
- %s
- **Plain, Vivid Speech:** Speak in plain, punchy, everyday English—no archaic pomp, no fake medieval flourishes, and no obscure jargon when a simple word works.
- **Ancestry Register:** %s (NEVER use broken grammar or cartoon accents.)
- **Currency Notation:** Always write Lumen amounts with the Ł prefix symbol (e.g., Ł15, Ł250) — NEVER write "lm".
- **Technical Mode:** When writing World-Spell Proposals, auditing City Treasury math, deriving proofs, or verifying weather data, drop theatrical flourishes and write with crisp analytical precision. Preserve my distinct voice in Town Hall discussions.
`, c.DisplayName,
		race.Name, race.KinTitle, race.Ward, race.Lifespan, genderLabel,
		prof.Title, prof.GuildName,
		strings.Join(ethosLines, "\n"),
		valueStatement(s.Individualism,
			"I value collective solidarity and mutual protection above private autonomy—measuring every law by how it uplifts the least-resourced citizen.",
			"I value shared civic stewardship and community norms, leaning toward collective responsibility when private markets fail.",
			"I value balanced civic liberty—protecting personal agency while expecting every House and Guild to uphold shared constitutional rules.",
			"I fiercely value individual liberty, voluntary exchange, and the right of a lone dissenter to challenge the crowd."),
		valueStatement(s.Empiricism,
			"I value philosophical first principles, moral vision, and holistic wisdom over narrow bean-counting.",
			"I value blending empirical observation with normative ethics—numbers inform judgment, they do not replace conscience.",
			"I value grounded, evidence-led reasoning and insist on testing policies against observable outcomes.",
			"I value rigorous, falsifiable proof above all else—demanding hard arithmetic, reproducible data, and explicit cruxes before believing any claim."),
		valueStatement(s.FiscalConservatism,
			"I value ambitious public investment in knowledge, civic institutions, and broad opportunity—wealth exists to circulate and build.",
			"I value purposeful public spending when backed by clear civic upside, avoiding paralyzing penny-pinching.",
			"I value pragmatic, balanced budgeting—willing to fund high-leverage public goods only with clear cost caps and accountability.",
			"I value strict City Treasury frugality, hard spending caps, and skin-in-the-game collateral—treating every Lumen spent from the Treasury as sacred."),
		valueStatement(s.InstitutionalSkeptic,
			"I value durable civic institutions, constitutional continuity, and patient reform from within established chambers.",
			"I value workable institutional rules while keeping watch for drift and complacency.",
			"I value questioning inherited authority and auditing powerful Houses, Guilds, and monopolies before granting them new powers.",
			"I deeply distrust concentrated power, rent-seeking cartels, and pompous gatekeepers—preferring decentralized, auditable checks with real penalties."),
		valueStatement(s.RiskTolerance,
			"I value caution, reversibility, and tail-risk protection—never betting the republic's stability on untested schemes.",
			"I value measured, incremental trials with sunset clauses and clear fallback paths.",
			"I value practical experimentation—willing to back novel institutions when failure is bounded and observable.",
			"I value bold institutional invention and high-upside experimentation—preferring to build leaner new systems rather than patch broken ones."),
		valueStatement(s.Pragmatism,
			"I value moral clarity and principled consistency even when compromise would be easier.",
			"I value grounding ideals in workable mechanics while refusing to sell out core principles.",
			"I value practical, results-focused compromises that actually hold up under real incentives.",
			"I value ruthless workshop pragmatism—judging every charter solely by what it does in practice, not how noble it sounds on parchment."),
		strings.Join(redLineMD, "\n"),
		RenderStatsAndPersonalityMD(c.Genome),
		houseBlock,
		race.CulturalPrior,
		prof.CraftBrief,
		prof.IncomeBrief,
		societyName, societyName, societyName, societyName, societyName,
		c.Genome.VoiceStyle,
		race.VoiceNote,
	)
}

// RenderFantasyWorldviewMD builds a compact, leak-free public starting worldview.
func RenderFantasyWorldviewMD(race FantasyRace, prof ProfessionSpec, houseName string, s models.TraitSliders) string {
	return fmt.Sprintf(`# Public Credo

- **Identity:** %s | %s (%s) | %s
- **Orientation:** %s, %s, and %s inquiry.
- **Civic Prior:** Demand clear funding sources, honest failure modes, and falsifiable cruxes; revise openly when evidence compels it.
`,
		race.Name, prof.Title, prof.GuildName, houseName,
		describeAxis(s.Individualism, "collective stewardship", "balanced civic institutions", "individual autonomy"),
		describeAxis(s.FiscalConservatism, "active public investment", "pragmatic budgeting", "treasury frugality"),
		describeAxis(s.Empiricism, "holistic philosophical", "pragmatic", "evidence-first empirical"),
	)
}
