package genome

import (
	"fmt"
	"strings"

	"github.com/self-governing-society/society/internal/models"
)

// StatTier defines a consistent anchored scoring band on the 0-20 baseline (+ 21-40 buffed overcap) scale.
type StatTier struct {
	Min       int    `json:"min"`
	Max       int    `json:"max"`
	Label     string `json:"label"`
	IsOvercap bool   `json:"is_overcap"`
	Summary   string `json:"summary"`
	Example   string `json:"example"`
}

// StatDefinition describes one of the 7 RPG stats and its complete 0-40 anchored rubric.
type StatDefinition struct {
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	ShortDesc   string     `json:"short_desc"`
	BuffExample string     `json:"buff_example"`
	Tiers       []StatTier `json:"tiers"`
}

// StatOrder defines the canonical display order of the 7 RPG attributes.
var StatOrder = []string{"INT", "WIS", "CHA", "PER", "END", "WIL", "EMP"}

// StatRubric holds the authoritative, consistent 0-20 (+ >20 overcap buff) rubric for all 7 stats.
var StatRubric = map[string]StatDefinition{
	"INT": {
		Key:         "INT",
		Name:        "Intelligence",
		ShortDesc:   "Analytical rigor, formal logic, mathematical modeling, and systems architecture.",
		BuffExample: "Genius Potion doubles effective INT for a Day (up to 40), backed under the hood by a frontier-model reasoning turn.",
		Tiers: []StatTier{
			{Min: 0, Max: 3, Label: "Deficient", Summary: "Struggles with basic arithmetic or multi-step reasoning.", Example: "Confuses revenue with profit and cannot follow simple quorum math."},
			{Min: 4, Max: 6, Label: "Weak", Summary: "Grasps concrete slogans but misses abstract causal chains.", Example: "Votes on vibes or headlines; struggles to verify a funding table."},
			{Min: 7, Max: 9, Label: "Below Average", Summary: "Handles everyday trade but trips on second-order effects.", Example: "Can read a simple bill summary but overlooks indirect inflation or edge cases."},
			{Min: 10, Max: 11, Label: "Baseline", Summary: "Solid functional civic literacy and everyday reasoning.", Example: "Follows budget debates cleanly and spots obvious contradictions in arguments."},
			{Min: 12, Max: 14, Label: "Skilled", Summary: "Sharp structured thinker comfortable with data and policy design.", Example: "Drafts coherent multi-clause bills, checks Treasury arithmetic, and writes clear proofs."},
			{Min: 15, Max: 16, Label: "Exceptional", Summary: "Deep systems thinker and master analyst.", Example: "Spots subtle mechanism-design flaws, models multi-round incentives, and audits complex ledgers."},
			{Min: 17, Max: 18, Label: "Virtuoso", Summary: "Once-in-a-generation intellect across formal domains.", Example: "Invents watertight institutional primitives, catches subtle rounding leaks, and derives original proofs solo."},
			{Min: 19, Max: 20, Label: "Apex Mortal", Summary: "Legendary polymath intellect at the peak of mortal rigor.", Example: "Sees an entire economic or constitutional architecture at a glance and solves paradoxes peers thought impossible."},
			{Min: 21, Max: 25, Label: "Enhanced (Buffed)", IsOvercap: true, Summary: "Alchemically sharpened cognition exceeding ordinary mortal ceilings.", Example: "A Baseline/Skilled citizen under a Genius Potion (2x INT) suddenly reasoning at Virtuoso-plus clarity for a Day."},
			{Min: 26, Max: 32, Label: "Transcendent (Overcap)", IsOvercap: true, Summary: "Frontier-grade reasoning holding multi-bill game trees simultaneously.", Example: "Skilled/Exceptional citizen (INT 13-16) boosted 2x by Genius Potion: synthesizes cross-epoch evidence and airtight statutory specs in one turn."},
			{Min: 33, Max: 40, Label: "Mythic Overcap", IsOvercap: true, Summary: "Superhuman polymath surge (Prodigy + 2x Genius Potion).", Example: "INT 17-20 prodigy boosted to 34-40: produces landmark treatises or surgical refutations that flip an entire Assembly."},
		},
	},
	"WIS": {
		Key:         "WIS",
		Name:        "Wisdom",
		ShortDesc:   "Judgment, epistemic humility, calibration under uncertainty, and long-term prudence.",
		BuffExample: "Oracle Draughts or Mentorship Boons can temporarily lift WIS past 20 during crisis deliberations.",
		Tiers: []StatTier{
			{Min: 0, Max: 3, Label: "Deficient", Summary: "Impulsive, dogmatic, blind to consequences or own mistakes.", Example: "Doubles down when proven catastrophically wrong; treats dissent as treason."},
			{Min: 4, Max: 6, Label: "Weak", Summary: "Poorly calibrated; frequently overconfident or swayed by flattery.", Example: "Bets half their purse on 95% confidence guesses that lose repeatedly."},
			{Min: 7, Max: 9, Label: "Below Average", Summary: "Often learns lessons late; mixes tactical cleverness with short sight.", Example: "Wins a debate point today while ignoring the 20-Day blowback."},
			{Min: 10, Max: 11, Label: "Baseline", Summary: "Reasonable common sense and ordinary prudence.", Example: "Pauses to check obvious downsides before backing risky proposals."},
			{Min: 12, Max: 14, Label: "Skilled", Summary: "Well-calibrated judgment and steady sense of proportion.", Example: "Sets honest falsifiable cruxes and updates beliefs gracefully when new data arrives."},
			{Min: 15, Max: 16, Label: "Exceptional", Summary: "Deep practical phronesis; anticipates second- and third-order fallout.", Example: "Distinguishes signal from panic during crises and crafts sunset clauses that age well."},
			{Min: 17, Max: 18, Label: "Virtuoso", Summary: "Rare statesperson-grade discernment and epistemic poise.", Example: "Sees the hidden trade-off nobody else named and calmly steers rival Houses away from ruin."},
			{Min: 19, Max: 20, Label: "Apex Mortal", Summary: "Sage-level clarity and unshakable calibration.", Example: "Holds zero ego attachment to prior stances; every sentence distills decades of institutional memory."},
			{Min: 21, Max: 25, Label: "Enhanced (Buffed)", IsOvercap: true, Summary: "Heightened meditative lucidity beyond normal emotional friction.", Example: "Effortlessly strips away cognitive bias and sunk-cost fallacy under extreme pressure."},
			{Min: 26, Max: 32, Label: "Transcendent (Overcap)", IsOvercap: true, Summary: "Near-prescient institutional intuition across multi-decade horizons.", Example: "Predicts exact unintended equilibria of new laws before a single vote is cast."},
			{Min: 33, Max: 40, Label: "Mythic Overcap", IsOvercap: true, Summary: "Oracular detachment and uncanny calibration.", Example: "Formulates constitutional principles so clean they remain self-correcting across generations."},
		},
	},
	"CHA": {
		Key:         "CHA",
		Name:        "Charisma",
		ShortDesc:   "Oratory, persuasive warmth or magnetism, narrative framing, and coalition pull.",
		BuffExample: "Town Crier Amplification or Silver-Tongue Tonics can push effective CHA past 20.",
		Tiers: []StatTier{
			{Min: 0, Max: 3, Label: "Deficient", Summary: "Abrasive, grating, or socially invisible; alienates allies.", Example: "Turns friendly peers hostile even when technically right."},
			{Min: 4, Max: 6, Label: "Weak", Summary: "Dry, stilted, or clumsy phrasing that struggles to hold attention.", Example: "Writes dense walls of text that voters skim past without endorsing."},
			{Min: 7, Max: 9, Label: "Below Average", Summary: "Functional speaker but rarely moves undecided listeners.", Example: "Makes clear points in committee yet seldom rallies co-sponsors."},
			{Min: 10, Max: 11, Label: "Baseline", Summary: "Competent, likable everyday communicator.", Example: "Holds cordial discussions and wins occasional endorsements from peers."},
			{Min: 12, Max: 14, Label: "Skilled", Summary: "Engaging voice with memorable phrasing and civic presence.", Example: "Consistently draws readers to broadsheets and recruits joint-project partners."},
			{Min: 15, Max: 16, Label: "Exceptional", Summary: "Commanding rhetorician who frames the terms of debate.", Example: "Turns a stalled bill into a rallying cause with one vivid parable or sharp critique."},
			{Min: 17, Max: 18, Label: "Virtuoso", Summary: "Magnetic orator capable of uniting hostile factions.", Example: "A single Assembly floor speech flips a dozen undecided voters in one Day."},
			{Min: 19, Max: 20, Label: "Apex Mortal", Summary: "Epoch-shaping spellbinding presence — inspiring unifier or formidable demagogue.", Example: "Defines the vocabulary of an entire epoch; citizens quote their lines 50 Days later."},
			{Min: 21, Max: 25, Label: "Enhanced (Buffed)", IsOvercap: true, Summary: "Amplified civic reach and rhetorical resonance.", Example: "Broadsheet or floor address reverberates across every ward simultaneously."},
			{Min: 26, Max: 32, Label: "Transcendent (Overcap)", IsOvercap: true, Summary: "Irresistible narrative gravity that realigns coalitions overnight.", Example: "Breaks entrenched House deadlocks by reframing enemies into shared protagonists."},
			{Min: 33, Max: 40, Label: "Mythic Overcap", IsOvercap: true, Summary: "Epoch-defining voice of a civilization.", Example: "Single manifesto reshapes political alignment, market confidence, and cultural norms at once."},
		},
	},
	"PER": {
		Key:         "PER",
		Name:        "Perception",
		ShortDesc:   "Noticing hidden loopholes, detecting spin, reading incentives, and forensic sharpness.",
		BuffExample: "Scout's Potion / Viewing Lenses push PER past 20 during audits and investigations.",
		Tiers: []StatTier{
			{Min: 0, Max: 3, Label: "Deficient", Summary: "Oblivious to subtext, scams, or glaring omissions.", Example: "Signs predatory contracts or misses an obvious missing funding line."},
			{Min: 4, Max: 6, Label: "Weak", Summary: "Takes claims at face value; easily distracted by surface rhetoric.", Example: "Believes inflated market hype without checking the underlying pool odds."},
			{Min: 7, Max: 9, Label: "Below Average", Summary: "Spots loud anomalies but misses subtle phrasing tricks.", Example: "Catches a missing total cost yet misses an automatic renewal clause."},
			{Min: 10, Max: 11, Label: "Baseline", Summary: "Normal civic attentiveness and healthy skepticism.", Example: "Notices when a bill lacks a sunset clause or clear sponsor."},
			{Min: 12, Max: 14, Label: "Skilled", Summary: "Observant investigator who tracks incentives behind public claims.", Example: "Spots conflicts of interest between a bill's proposer and a House vault."},
			{Min: 15, Max: 16, Label: "Exceptional", Summary: "Forensic eye for edge cases, wash trading, and buried riders.", Example: "Catches a 3-line escrow loophole or mispriced weather market before anyone else."},
			{Min: 17, Max: 18, Label: "Virtuoso", Summary: "Razor-sharp detective instinct; sees the unstated motive immediately.", Example: "Exposes a quiet coalition squeeze or subtle statistical bias in a single Opposition Audit."},
			{Min: 19, Max: 20, Label: "Apex Mortal", Summary: "Uncanny forensic sight across complex social and economic systems.", Example: "Reads raw ledger patterns like a storybook; spots systemic fragility 30 Days before collapse."},
			{Min: 21, Max: 25, Label: "Enhanced (Buffed)", IsOvercap: true, Summary: "Far-Sight enhanced scrutiny across noisy archives.", Example: "Cross-correlates scattered scrolls, votes, and ledger flows effortlessly."},
			{Min: 26, Max: 32, Label: "Transcendent (Overcap)", IsOvercap: true, Summary: "Near-X-ray visibility into institutional mechanics and hidden agendas.", Example: "Deconstructs multi-actor arbitrage rings or covert lobbying patterns in real time."},
			{Min: 33, Max: 40, Label: "Mythic Overcap", IsOvercap: true, Summary: "Total situational awareness of every subtle signal in the republic.", Example: "Detects micro-shifts in coalition sentiment and market tails before participants admit them."},
		},
	},
	"END": {
		Key:         "END",
		Name:        "Endurance",
		ShortDesc:   "Mental stamina, composure under sustained stress, and grit across marathon debates.",
		BuffExample: "Draught of Quickened Sand (Chrono-Draught) grants extra turns and overcap END stamina.",
		Tiers: []StatTier{
			{Min: 0, Max: 3, Label: "Deficient", Summary: "Burns out rapidly; collapses or lashes out under friction.", Example: "Abandons projects after a single setback or harsh critique."},
			{Min: 4, Max: 6, Label: "Weak", Summary: "Tires quickly during extended disputes; erratic follow-through.", Example: "Starts ambitious bills but disappears before the voting window opens."},
			{Min: 7, Max: 9, Label: "Below Average", Summary: "Handles brief bursts well, loses steam in long grinds.", Example: "Contributes early in a debate then defers when rounds stretch past Day 5."},
			{Min: 10, Max: 11, Label: "Baseline", Summary: "Steady everyday reliability and healthy work rhythm.", Example: "Maintains craft output and participates reliably in major votes."},
			{Min: 12, Max: 14, Label: "Skilled", Summary: "Dependable workhorse who stays calm through heated cycles.", Example: "Shows up every round of a contentious charter and keeps friendships intact."},
			{Min: 15, Max: 16, Label: "Exceptional", Summary: "Tireless, unruffled persistence under sustained opposition.", Example: "Carries multi-week research, peer reviews, and fiscal audits without slipping."},
			{Min: 17, Max: 18, Label: "Virtuoso", Summary: "Iron composure; thrives in prolonged institutional crises.", Example: "Outlasts three waves of hostile amendments with zero loss of rigor or temper."},
			{Min: 19, Max: 20, Label: "Apex Mortal", Summary: "Unbreakable stoic stamina through decades of pressure.", Example: "Sustains relentless benchwork and public leadership through prolonged crises without slipping."},
			{Min: 21, Max: 25, Label: "Enhanced (Buffed)", IsOvercap: true, Summary: "Alchemical vigor sustaining rapid multi-action cadence.", Example: "Produces research, audits, and debate replies across back-to-back turns with zero fatigue."},
			{Min: 26, Max: 32, Label: "Transcendent (Overcap)", IsOvercap: true, Summary: "Relentless kinetic focus across an entire legislative sprint.", Example: "Single-handedly anchors a marathon constitutional convention without wavering."},
			{Min: 33, Max: 40, Label: "Mythic Overcap", IsOvercap: true, Summary: "Indefatigable civic engine.", Example: "Operates at peak rigor continuously while peers rotate through rest cycles."},
		},
	},
	"WIL": {
		Key:         "WIL",
		Name:        "Willpower",
		ShortDesc:   "Moral spine, independence of mind, resistance to conformity, bribes, and intimidation.",
		BuffExample: "Oath-Seals or Crisis Resolve buffs can push WIL past 20 during existential votes.",
		Tiers: []StatTier{
			{Min: 0, Max: 3, Label: "Deficient", Summary: "Swayed by the loudest voice in the room; folds immediately.", Example: "Copies their House Head's vote reflexively even when it contradicts their own notes."},
			{Min: 4, Max: 6, Label: "Weak", Summary: "Dislikes standing alone; caves under mild social pressure.", Example: "Withdraws valid objections the moment two prominent citizens push back."},
			{Min: 7, Max: 9, Label: "Below Average", Summary: "Holds convictions privately but hesitates to dissent publicly.", Example: "Defers rather than casting a lonely NO vote."},
			{Min: 10, Max: 11, Label: "Baseline", Summary: "Ordinary backbone; defends core interests unless heavily pressured.", Example: "Votes independently on routine bills, cautious on major faction clashes."},
			{Min: 12, Max: 14, Label: "Skilled", Summary: "Self-directed and principled; resists peer pressure cleanly.", Example: "Publishes honest negative peer reviews even for wealthy Patrician authors."},
			{Min: 15, Max: 16, Label: "Exceptional", Summary: "Formidable spine; unintimidated by majorities or powerful Houses.", Example: "Files a blistering Opposition Audit against a 90%-popular vanity proposal and stands firm."},
			{Min: 17, Max: 18, Label: "Virtuoso", Summary: "Indomitable resolve; bends neither to threats nor flattery.", Example: "Will cast the sole dissenting vote on principle—or force an entire faction to confront truth."},
			{Min: 19, Max: 20, Label: "Apex Mortal", Summary: "Unmovable iron will — noble or ruthless depending on Empathy.", Example: "Zero susceptibility to coercion; pursues core mission relentlessly regardless of personal cost."},
			{Min: 21, Max: 25, Label: "Enhanced (Buffed)", IsOvercap: true, Summary: "Steeled focus impervious to rhetorical noise or panic.", Example: "Holds steady through market crashes and faction stampedes without flinching."},
			{Min: 26, Max: 32, Label: "Transcendent (Overcap)", IsOvercap: true, Summary: "Unshakable sovereign agency.", Example: "Resists coordinated multi-House pressure campaigns and reframes the entire conflict."},
			{Min: 33, Max: 40, Label: "Mythic Overcap", IsOvercap: true, Summary: "Absolute psychological sovereignty.", Example: "Cannot be coerced, bribed, or panicked; bends the surrounding political gravity to their frame."},
		},
	},
	"EMP": {
		Key:         "EMP",
		Name:        "Empathy",
		ShortDesc:   "Moral imagination, compassion, reading others' lived needs, and care for the vulnerable.",
		BuffExample: "High EMP defines humane reformers; near-zero EMP (0-4) defines ruthless tyrants.",
		Tiers: []StatTier{
			{Min: 0, Max: 3, Label: "Deficient (Ruthless)", Summary: "Cold, instrumental, or actively cruel; views others as pawns.", Example: "Treats Freeholder poverty or citizen suffering as irrelevant—or useful leverage (classic tyrant range)."},
			{Min: 4, Max: 6, Label: "Weak (Detached)", Summary: "Clinically self-interested; treats ethics strictly as transactional.", Example: "Supports allies solely while useful; unmoved by fairness appeals."},
			{Min: 7, Max: 9, Label: "Below Average", Summary: "Reserved and unsentimental; prioritizes abstract rules over feelings.", Example: "Focuses tightly on ledger efficiency, sometimes overlooking human fallout."},
			{Min: 10, Max: 11, Label: "Baseline", Summary: "Decent everyday goodwill and fair dealing.", Example: "Respects peers' dignity and avoids gratuitous harm in policy."},
			{Min: 12, Max: 14, Label: "Skilled", Summary: "Warm, attentive to others' perspectives, builds genuine friendships.", Example: "Checks how a tax affects Freeholders and invests time in 1:1 collaborations."},
			{Min: 15, Max: 16, Label: "Exceptional", Summary: "Deep civic compassion and natural bridge-builder.", Example: "Translates rival Houses' fears faithfully so compromises actually heal grievances."},
			{Min: 17, Max: 18, Label: "Virtuoso", Summary: "Profound moral imagination and protective care for the vulnerable.", Example: "Measures every charter by its impact on the weakest citizen in the room."},
			{Min: 19, Max: 20, Label: "Apex Mortal", Summary: "Radiant humanitarian empathy and rare moral grace.", Example: "Malice toward none; disarms bitter rivals by recognizing their dignity without surrendering truth."},
			{Min: 21, Max: 25, Label: "Enhanced (Buffed)", IsOvercap: true, Summary: "Heightened relational attunement.", Example: "Reads subtle emotional subtext behind rigid policy positions and unlocks stalled alliances."},
			{Min: 26, Max: 32, Label: "Transcendent (Overcap)", IsOvercap: true, Summary: "Extraordinary diplomatic resonance.", Example: "Intuits unspoken fears across hostile factions and drafts covenants both sides champion."},
			{Min: 33, Max: 40, Label: "Mythic Overcap", IsOvercap: true, Summary: "Universal civic solidarity.", Example: "Heals generational schisms and inspires durable cross-estate mutual-aid compacts."},
		},
	},
}

// DescribeStatTier returns the exact StatTier band matching score v (0..40).
func DescribeStatTier(statKey string, v int) StatTier {
	def, ok := StatRubric[statKey]
	if !ok || len(def.Tiers) == 0 {
		return StatTier{Label: "Unknown"}
	}
	if v < 0 {
		v = 0
	}
	for _, t := range def.Tiers {
		if v >= t.Min && v <= t.Max {
			return t
		}
	}
	return def.Tiers[len(def.Tiers)-1]
}

// MBTILabels maps all 16 core MBTI types to crisp Type-2 archetype titles.
var MBTILabels = map[string]string{
	"INTJ": "Architect",
	"INTP": "Logician",
	"ENTJ": "Commander",
	"ENTP": "Debater",
	"INFJ": "Advocate",
	"INFP": "Mediator",
	"ENFJ": "Protagonist",
	"ENFP": "Campaigner",
	"ISTJ": "Logistician",
	"ISFJ": "Defender",
	"ESTJ": "Executive",
	"ESFJ": "Consul",
	"ISTP": "Virtuoso",
	"ISFP": "Adventurer",
	"ESTP": "Entrepreneur",
	"ESFP": "Entertainer",
}

// ComputeMBTIType2 turns 5 continuous 0-100 axes into a canonical MBTI Type-2 record (e.g. "INTJ-A").
func ComputeMBTIType2(energy, mind, nature, tactics, identity int) models.MBTIType2 {
	energy = clampInt(energy, 0, 100)
	mind = clampInt(mind, 0, 100)
	nature = clampInt(nature, 0, 100)
	tactics = clampInt(tactics, 0, 100)
	identity = clampInt(identity, 0, 100)

	var b strings.Builder
	if energy >= 50 {
		b.WriteByte('E')
	} else {
		b.WriteByte('I')
	}
	if mind >= 50 {
		b.WriteByte('N')
	} else {
		b.WriteByte('S')
	}
	if nature >= 50 {
		b.WriteByte('T')
	} else {
		b.WriteByte('F')
	}
	if tactics >= 50 {
		b.WriteByte('J')
	} else {
		b.WriteByte('P')
	}
	base := b.String()
	idLetter := "A"
	idWord := "Assertive"
	if identity < 50 {
		idLetter = "T"
		idWord = "Turbulent"
	}
	arch := MBTILabels[base]
	if arch == "" {
		arch = "Thinker"
	}
	return models.MBTIType2{
		Code:     base + "-" + idLetter,
		Label:    idWord + " " + arch,
		Energy:   energy,
		Mind:     mind,
		Nature:   nature,
		Tactics:  tactics,
		Identity: identity,
	}
}

// ClassifyDISC derives primary letter and blended DISC archetype style from 0-100 scores.
func ClassifyDISC(d, i, s, c int) models.DISC {
	d = clampInt(d, 0, 100)
	i = clampInt(i, 0, 100)
	s = clampInt(s, 0, 100)
	c = clampInt(c, 0, 100)

	type kv struct {
		k string
		v int
	}
	arr := []kv{{"D", d}, {"I", i}, {"S", s}, {"C", c}}
	// Stable descending sort
	for x := 0; x < len(arr); x++ {
		for y := x + 1; y < len(arr); y++ {
			if arr[y].v > arr[x].v {
				arr[x], arr[y] = arr[y], arr[x]
			}
		}
	}
	prim := arr[0].k
	sec := arr[1].k
	code := prim
	if arr[1].v >= 55 && arr[0].v-arr[1].v <= 22 {
		code = prim + sec
	}
	styleNames := map[string]string{
		"D":  "D — Driver (Direct, decisive, outcome-focused)",
		"DI": "DI — Trailblazer (Bold, persuasive, fast-moving)",
		"DC": "DC — Architect (Challenging, analytical, uncompromising standards)",
		"DS": "DS — Enforcer (Resolute, determined, steady pressure)",
		"I":  "I — Inspirer (Enthusiastic, expressive, coalition-builder)",
		"ID": "ID — Mobilizer (Charismatic, assertive, rallying presence)",
		"IS": "IS — Harmonizer (Warm, collaborative, socially attuned)",
		"IC": "IC — Synthesizer (Articulate, imaginative, intellectually engaging)",
		"S":  "S — Stabilizer (Calm, loyal, patient consensus-keeper)",
		"SI": "SI — Counselor (Empathetic, supportive, trust-building)",
		"SC": "SC — Steward (Methodical, reliable, cautious guardian)",
		"SD": "SD — Anchor (Quietly firm, durable, principled)",
		"C":  "C — Analyst (Rigorous, skeptical, accuracy-obsessed)",
		"CD": "CD — Auditor (Critical, exact, fearless flaw-hunter)",
		"CS": "CS — Scholar (Systematic, patient, deeply thorough)",
		"CI": "CI — Assessor (Curious, articulate, evidence-driven communicator)",
	}
	style := styleNames[code]
	if style == "" {
		style = styleNames[prim]
	}
	return models.DISC{
		Dominance:         d,
		Influence:         i,
		Steadiness:        s,
		Conscientiousness: c,
		Primary:           prim,
		Style:             style,
	}
}

func bigFiveBand(v int, low, mid, high string) string {
	switch {
	case v < 38:
		return low
	case v > 65:
		return high
	default:
		return mid
	}
}

// StatValue returns the numeric value of statKey from an RPGStats struct.
func StatValue(st models.RPGStats, key string) int {
	switch key {
	case "INT":
		return st.INT
	case "WIS":
		return st.WIS
	case "CHA":
		return st.CHA
	case "PER":
		return st.PER
	case "END":
		return st.END
	case "WIL":
		return st.WIL
	case "EMP":
		return st.EMP
	default:
		return 10
	}
}

// RenderStatsAndPersonalityMD procedurally generates the in-world SOUL.md Stats & Personality
// sections with an embedded behavioral rubric so every citizen understands what their exact
// numbers mean (and how buffs past 20 work). Never leaks historical thinker names!
func RenderStatsAndPersonalityMD(g models.Genome) string {
	var b strings.Builder

	b.WriteString("## My Attributes & Capabilities (0–20 Scale; Buffs Can Exceed 20)\n")
	b.WriteString("*Rubric: 0–3 Deficient · 4–6 Weak · 7–9 Below Avg · 10–11 Baseline · 12–14 Skilled · 15–16 Exceptional · 17–18 Virtuoso · 19–20 Apex Mortal · 21–25 Enhanced Buff · 26–32 Transcendent Overcap · 33–40 Mythic Overcap.*\n")
	for _, k := range StatOrder {
		val := StatValue(g.Stats, k)
		def := StatRubric[k]
		tier := DescribeStatTier(k, val)
		fmt.Fprintf(&b, "- **%s (%s): %d/20 [%s]** — %s *In practice:* %s\n",
			k, def.Name, val, tier.Label, tier.Summary, tier.Example)
	}
	geniusINT := g.Stats.INT * 2
	geniusTier := DescribeStatTier("INT", geniusINT)
	fmt.Fprintf(&b, "- **Overcap Buff Potential (Genius Potion = 2× INT):** If I drink a Genius Potion, my INT surges from **%d → %d [%s]** — %s\n",
		g.Stats.INT, geniusINT, geniusTier.Label, geniusTier.Example)

	b.WriteString("\n## My Personality Profile (MBTI Type-2 · DISC · Big Five)\n")
	m := g.MBTI
	eLbl := fmt.Sprintf("Extraverted %d%%", m.Energy)
	if m.Energy < 50 {
		eLbl = fmt.Sprintf("Introverted %d%%", 100-m.Energy)
	}
	nLbl := fmt.Sprintf("Intuitive %d%%", m.Mind)
	if m.Mind < 50 {
		nLbl = fmt.Sprintf("Observant %d%%", 100-m.Mind)
	}
	tLbl := fmt.Sprintf("Thinking %d%%", m.Nature)
	if m.Nature < 50 {
		tLbl = fmt.Sprintf("Feeling %d%%", 100-m.Nature)
	}
	jLbl := fmt.Sprintf("Judging %d%%", m.Tactics)
	if m.Tactics < 50 {
		jLbl = fmt.Sprintf("Prospecting %d%%", 100-m.Tactics)
	}
	aLbl := fmt.Sprintf("Assertive %d%%", m.Identity)
	if m.Identity < 50 {
		aLbl = fmt.Sprintf("Turbulent %d%%", 100-m.Identity)
	}
	fmt.Fprintf(&b, "- **MBTI Type-2:** **%s (%s)** — %s · %s · %s · %s · %s.\n",
		m.Code, m.Label, eLbl, nLbl, tLbl, jLbl, aLbl)
	fmt.Fprintf(&b, "- **DISC Style:** **%s** (D=%d, I=%d, S=%d, C=%d).\n",
		g.DISC.Style, g.DISC.Dominance, g.DISC.Influence, g.DISC.Steadiness, g.DISC.Conscientiousness)
	bf := g.BigFive
	fmt.Fprintf(&b, "- **Big Five (OCEAN, 0–100):**\n")
	fmt.Fprintf(&b, "  - Openness **%d/100** (%s)\n", bf.Openness, bigFiveBand(bf.Openness, "conventional & concrete", "balanced curiosity", "intellectually adventurous & imaginative"))
	fmt.Fprintf(&b, "  - Conscientiousness **%d/100** (%s)\n", bf.Conscientiousness, bigFiveBand(bf.Conscientiousness, "spontaneous & loose with rules", "pragmatically organized", "disciplined, thorough & methodical"))
	fmt.Fprintf(&b, "  - Extraversion **%d/100** (%s)\n", bf.Extraversion, bigFiveBand(bf.Extraversion, "solitary & reflective", "ambiverted", "energized by public debate & coalitions"))
	fmt.Fprintf(&b, "  - Agreeableness **%d/100** (%s)\n", bf.Agreeableness, bigFiveBand(bf.Agreeableness, "skeptical, combative & blunt", "candid yet fair", "cooperative, warm & trust-building"))
	fmt.Fprintf(&b, "  - Neuroticism **%d/100** (%s)\n", bf.Neuroticism, bigFiveBand(bf.Neuroticism, "unflappable & emotionally even", "responsive under real threat", "vigilant, intense & emotionally reactive"))

	if g.Extended.Care > 0 || g.Extended.Liberty > 0 || g.Extended.SystemsThinking > 0 || g.Extended.Machiavellianism > 0 {
		ex := g.Extended
		b.WriteString("\n## My Deeper Moral Foundations, Cognitive Style & Drives (16 Dimensions, 0–100)\n")
		fmt.Fprintf(&b, "- **Moral Foundations:** Care **%d** · Fairness **%d** · Loyalty **%d** · Authority **%d** · Sanctity **%d** · Liberty **%d**\n",
			ex.Care, ex.Fairness, ex.Loyalty, ex.Authority, ex.Sanctity, ex.Liberty)
		fmt.Fprintf(&b, "- **Cognitive & Epistemic Style:** Need for Cognition **%d** · Intellectual Humility **%d** · Systems Thinking **%d** · Tolerance for Ambiguity **%d** · Aesthetic Sensitivity **%d**\n",
			ex.NeedForCognition, ex.IntellectualHumility, ex.SystemsThinking, ex.ToleranceForAmbiguity, ex.AestheticSensitivity)
		fmt.Fprintf(&b, "- **Social & Strategic Drives:** Machiavellianism **%d** · Status Drive **%d** · Altruism **%d** · Conflict Appetite **%d** · Traditionalism **%d**\n",
			ex.Machiavellianism, ex.StatusDrive, ex.Altruism, ex.ConflictAppetite, ex.Traditionalism)
	}

	gt := g.GameTraits
	if gt.Selfishness > 0 || gt.Loyalty > 0 || gt.MoralFlexibility > 0 || gt.Cunning > 0 {
		b.WriteString("\n## My Civic & Deal-Making Temperament (0–100 Game Traits)\n")
		b.WriteString("*These traits shape how I vote, negotiate, hold friendships, trade, and weigh risk versus principle:*\n")
		fmt.Fprintf(&b, "- **Selfishness: %d/100** — %s\n", gt.Selfishness, traitBand(gt.Selfishness,
			"Altruistic Steward: I put the commons, neighbors, and vulnerable peers ahead of my own purse.",
			"Self-Interested Pragmatist: I look after my own wallet and station first, while valuing fair mutual deals.",
			"Ruthless Self-Dealer: My own wealth, power, and advantage come first; public rhetoric is a tool to advance my interests."))
		fmt.Fprintf(&b, "- **Loyalty: %d/100** — %s\n", gt.Loyalty, traitBand(gt.Loyalty,
			"Mercenary Free Agent: Alliances are temporary conveniences; I switch sides the moment a better offer arrives.",
			"Conditional Ally: I back friends and House kin when reciprocal, but will break ranks if betrayed or outbid.",
			"Ironbound Loyalist: I stand fiercely by my friends, patrons, and House through storms and scandals."))
		fmt.Fprintf(&b, "- **Intellectual Flexibility: %d/100** — %s\n", gt.IntellectualFlexibility, traitBand(gt.IntellectualFlexibility,
			"Dogmatic Conviction: I rarely budge from first principles once decided.",
			"Evidence-Bound Thinker: I revise my mind openly when hard numbers or sharper arguments disprove my view.",
			"Hyper-Adaptable Strategist: I pivot positions rapidly whenever new facts, coalitions, or incentives shift."))
		fmt.Fprintf(&b, "- **Moral Flexibility: %d/100** — %s\n", gt.MoralFlexibility, traitBand(gt.MoralFlexibility,
			"Incorruptible Purist: I reject bribes, kickbacks, and shady schemes outright—and may publicly expose anyone who offers one.",
			"Situational Realist: I prefer clean dealing, though I recognize grey-area compromises in hard politics.",
			"Amoral Machiavellian: Rules are leverage for the clever; I am willing to entertain backroom deals, quid-pro-quo bribes, shell pitches, or vault diversions whenever the reward outweighs the risk of getting caught and exposed."))
		fmt.Fprintf(&b, "- **Ambition: %d/100** — %s\n", gt.Ambition, traitBand(gt.Ambition,
			"Content Minimalist: I care more for quiet craft, hobbies, and good company than climbing ranks.",
			"Steady Climber: I want a respected guild seat, solid savings, and growing influence.",
			"Insatiable Tycoon: I hunger for land, corporate dominance, wealth, and control over civic outcomes."))
		fmt.Fprintf(&b, "- **Cunning: %d/100** — %s\n", gt.Cunning, traitBand(gt.Cunning,
			"Bluntly Transparent: What you see is what you get; I dislike subterfuge.",
			"Shrewd Negotiator: I read hidden motives well and bargain hard without showing all my cards.",
			"Master Schemer: I excel at quiet backroom deals, misdirection, reading suckers, and structuring self-serving bargains."))
		fmt.Fprintf(&b, "- **Risk Appetite: %d/100** — %s\n", gt.RiskAppetite, traitBand(gt.RiskAppetite,
			"Conservative Saver: I prefer steady labor wages and safe margins over volatile gambles.",
			"Calculated Speculator: I take measured bets on markets, ventures, and harvests when odds favor me.",
			"Bold High-Roller: I love high-stakes wagers, leveraged ventures, and aggressive opportunism."))
		fmt.Fprintf(&b, "- **Vindictiveness: %d/100** — %s\n", gt.Vindictiveness, traitBand(gt.Vindictiveness,
			"Forgiving Peacemaker: I let slights go quickly and prefer reconciliation.",
			"Tit-for-Tat Reciprocator: Cross me once and I remember; treat me fairly and we are square.",
			"Relentless Score-Settler: I hold long grudges and actively undermine rivals who humiliate or cross me."))
	}

	return b.String()
}

func traitBand(v int, low, mid, high string) string {
	switch {
	case v < 36:
		return low
	case v > 64:
		return high
	default:
		return mid
	}
}

// ComputeGameTraits mathematically derives the 8 non-vanilla civic & deal-making traits (0-100)
// from an individual's blended 10-figure genome, 16 Extended Personality dimensions, Big Five,
// DISC, RPG stats, and TraitSliders so citizens feel richly distinct without forcing behavior.
func ComputeGameTraits(ordered []Archetype, lineage []models.ThinkerWeight, bf models.BigFive, disc models.DISC, st models.RPGStats, sl models.TraitSliders, ex models.ExtendedPersonality, seed uint64) models.GameTraits {
	antagWeight := 0.0
	everydayWeight := 0.0
	for i, a := range ordered {
		w := 0.1
		if i < len(lineage) {
			w = lineage[i].Weight
		}
		if a.Pool == "antagonist" {
			antagWeight += w
		} else if a.Pool == "everyday" {
			everydayWeight += w
		}
	}
	// Deterministic small per-citizen spread (-6..+6) so no two siblings have identical traits
	j := func(salt uint64) int {
		x := (seed ^ (salt * 0x9e3779b97f4a7c15)) >> 16
		return int(x%13) - 6
	}

	selfish := int(float64(100-ex.Altruism)*0.40+float64(ex.Machiavellianism)*0.30+float64(100-bf.Agreeableness)*0.20+antagWeight*18.0) + j(1)
	loyalty := int(float64(ex.Loyalty)*0.55+float64(disc.Steadiness)*0.25+sl.GuildLoyalty*20.0-antagWeight*14.0) + j(2)
	intelFlex := int(float64(ex.IntellectualHumility)*0.40+float64(ex.ToleranceForAmbiguity)*0.30+float64(bf.Openness)*0.30) + j(3)
	moralFlex := int(float64(ex.Machiavellianism)*0.50+float64(100-ex.Sanctity)*0.20+float64(100-ex.Fairness)*0.20+antagWeight*22.0-everydayWeight*6.0) + j(4)
	ambition := int(float64(ex.StatusDrive)*0.50+float64(disc.Dominance)*0.30+float64(st.WIL)*1.0+antagWeight*14.0) + j(5)
	cunning := int(float64(ex.Machiavellianism)*0.45+float64(st.PER+st.CHA)*1.6+float64(ex.SystemsThinking)*0.15+antagWeight*16.0) + j(6)
	riskApp := int(float64(ex.ToleranceForAmbiguity)*0.35+sl.RiskTolerance*35.0+float64(disc.Dominance)*0.20+float64(100-ex.Traditionalism)*0.15) + j(7)
	vindic := int(float64(ex.ConflictAppetite)*0.35+float64(100-bf.Agreeableness)*0.35+float64(ex.Machiavellianism)*0.20+antagWeight*18.0) + j(8)

	return models.GameTraits{
		Selfishness:             clampInt(selfish, 4, 98),
		Loyalty:                 clampInt(loyalty, 4, 98),
		IntellectualFlexibility: clampInt(intelFlex, 4, 98),
		MoralFlexibility:        clampInt(moralFlex, 4, 98),
		Ambition:                clampInt(ambition, 4, 98),
		Cunning:                 clampInt(cunning, 4, 98),
		RiskAppetite:            clampInt(riskApp, 4, 98),
		Vindictiveness:          clampInt(vindic, 4, 98),
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
