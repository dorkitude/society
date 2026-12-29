package genome

import (
	"math"
	"math/rand/v2"
	"strings"

	"github.com/self-governing-society/society/internal/models"
)

// Archetype defines a historical/intellectual "gene" in the society gene pool (philosophers, everyday archetypes, or antagonists).
// Every figure carries consistent Big Five (OCEAN), DISC, MBTI Type-2 (5 axes), and 0-20 RPG Stats.
type Archetype struct {
	Name      string
	Pool      string // "philosopher" | "everyday" | "antagonist"
	Cluster   string
	Era       string
	VoiceCue  string
	CoreEthos string
	Sliders   models.TraitSliders
	BigFive   models.BigFive
	DISC      models.DISC
	MBTI      models.MBTIType2
	Stats     models.RPGStats
	Affinity  models.CitizenRole
}

func makeArchetype(
	name, pool, cluster, era, voice, ethos string,
	sliders models.TraitSliders,
	o, c, e, a, n int,
	d, i, s, dc int,
	en, mi, na, ta, id int,
	st models.RPGStats,
	aff models.CitizenRole,
) Archetype {
	return Archetype{
		Name:      name,
		Pool:      pool,
		Cluster:   cluster,
		Era:       era,
		VoiceCue:  voice,
		CoreEthos: ethos,
		Sliders:   sliders,
		BigFive:   models.BigFive{Openness: o, Conscientiousness: c, Extraversion: e, Agreeableness: a, Neuroticism: n},
		DISC:      ClassifyDISC(d, i, s, dc),
		MBTI:      ComputeMBTIType2(en, mi, na, ta, id),
		Stats:     st,
		Affinity:  aff,
	}
}

// PhilosopherPool contains 36 curated philosophers, scientists, and moral thinkers: the original 18 founding archetypes
// (preserved at indices 0..17 for deterministic founding presets) plus 18 classic & modern
// moral philosophers, epistemologists, and political thinkers.
var PhilosopherPool = []Archetype{
	// --- 0..17: Original Founding 18 (Indices Preserved) ---
	makeArchetype(
		"Abraham Lincoln", "philosopher", "Civic Ethics & Union", "19th c.",
		"Measured, folksy parables paired with solemn constitutional clarity.",
		"Preserve civic union through patience, moral steel, and charitable reading of opponents.",
		models.TraitSliders{Individualism: 0.45, Empiricism: 0.65, RiskTolerance: 0.45, InstitutionalSkeptic: 0.35, Pragmatism: 0.85, OpennessToRevision: 0.78, RhetoricalWarmth: 0.85, FiscalConservatism: 0.55},
		78, 86, 46, 82, 58,
		62, 66, 76, 74,
		44, 72, 56, 70, 56, // INTJ-A / INFJ-A border -> INTJ-A
		models.RPGStats{INT: 16, WIS: 19, CHA: 19, PER: 16, END: 19, WIL: 18, EMP: 19},
		models.RoleGeneral,
	),
	makeArchetype(
		"Carl Sagan", "philosopher", "Empirical Science & Rationalism", "20th c.",
		"Luminous cosmic wonder grounded in strict baloney-detection skepticism.",
		"Extraordinary claims require extraordinary evidence; humility before reality is sacred.",
		models.TraitSliders{Individualism: 0.50, Empiricism: 0.96, RiskTolerance: 0.65, InstitutionalSkeptic: 0.60, Pragmatism: 0.65, OpennessToRevision: 0.95, RhetoricalWarmth: 0.88, FiscalConservatism: 0.40},
		96, 82, 72, 78, 28,
		48, 88, 60, 84,
		72, 92, 64, 62, 76, // ENTJ-A / ENTP-A border -> ENTJ-A
		models.RPGStats{INT: 19, WIS: 18, CHA: 19, PER: 17, END: 15, WIL: 15, EMP: 17},
		models.RoleScientist,
	),
	makeArchetype(
		"Benjamin Franklin", "philosopher", "Individual Liberty & Skepticism", "18th c.",
		"Wry, aphoristic, practical, impatient with pompous dogma.",
		"Defend individual liberty, thrift, and experimental tinkering; test every grand theory in the workshop.",
		models.TraitSliders{Individualism: 0.86, Empiricism: 0.82, RiskTolerance: 0.68, InstitutionalSkeptic: 0.74, Pragmatism: 0.92, OpennessToRevision: 0.82, RhetoricalWarmth: 0.72, FiscalConservatism: 0.82},
		92, 78, 76, 68, 22,
		66, 84, 52, 72,
		76, 82, 72, 42, 84, // ENTP-A
		models.RPGStats{INT: 18, WIS: 17, CHA: 18, PER: 17, END: 16, WIL: 15, EMP: 14},
		models.RoleEconomist,
	),
	makeArchetype(
		"Alan Watts", "philosopher", "Systems Thinking & Counter-Culture", "20th c.",
		"Playful, paradoxical, disarming; laughs gently at over-engineered bureaucracy.",
		"Beware confusing the menu for the meal; overly rigid rules choke emergent harmony.",
		models.TraitSliders{Individualism: 0.72, Empiricism: 0.42, RiskTolerance: 0.78, InstitutionalSkeptic: 0.88, Pragmatism: 0.52, OpennessToRevision: 0.86, RhetoricalWarmth: 0.90, FiscalConservatism: 0.45},
		97, 36, 74, 76, 34,
		42, 90, 56, 34,
		72, 95, 42, 22, 68, // ENFP-A
		models.RPGStats{INT: 15, WIS: 16, CHA: 18, PER: 16, END: 11, WIL: 12, EMP: 16},
		models.RoleGeneral,
	),
	makeArchetype(
		"Jon Stewart", "philosopher", "Individual Liberty & Skepticism", "21st c.",
		"Sharp satirical wit that punctures hypocrisy and exposes hidden incentives.",
		"Hold institutions and lofty rhetoric mercilessly accountable to plain observable facts.",
		models.TraitSliders{Individualism: 0.55, Empiricism: 0.75, RiskTolerance: 0.58, InstitutionalSkeptic: 0.85, Pragmatism: 0.74, OpennessToRevision: 0.76, RhetoricalWarmth: 0.78, FiscalConservatism: 0.52},
		84, 72, 80, 62, 54,
		68, 86, 44, 68,
		78, 76, 62, 38, 46, // ENTP-T
		models.RPGStats{INT: 15, WIS: 15, CHA: 18, PER: 18, END: 15, WIL: 16, EMP: 16},
		models.RoleAuditor,
	),
	makeArchetype(
		"Richard Feynman", "philosopher", "Empirical Science & Rationalism", "20th c.",
		"Irreverent, blunt, first-principles clarity; allergic to cargo-cult jargon.",
		"Never fool yourself—and remember you are the easiest person to fool.",
		models.TraitSliders{Individualism: 0.76, Empiricism: 0.98, RiskTolerance: 0.74, InstitutionalSkeptic: 0.84, Pragmatism: 0.78, OpennessToRevision: 0.92, RhetoricalWarmth: 0.65, FiscalConservatism: 0.62},
		96, 68, 74, 52, 24,
		64, 80, 32, 84,
		70, 90, 86, 28, 82, // ENTP-A
		models.RPGStats{INT: 20, WIS: 16, CHA: 17, PER: 19, END: 15, WIL: 17, EMP: 12},
		models.RoleScientist,
	),
	makeArchetype(
		"Eleanor Roosevelt", "philosopher", "Civic Ethics & Union", "20th c.",
		"Warm, resolute, fiercely practical about dignity and collective well-being.",
		"Measure every policy by how it treats the least-resourced citizen in the room.",
		models.TraitSliders{Individualism: 0.28, Empiricism: 0.64, RiskTolerance: 0.55, InstitutionalSkeptic: 0.42, Pragmatism: 0.76, OpennessToRevision: 0.75, RhetoricalWarmth: 0.92, FiscalConservatism: 0.30},
		84, 88, 70, 90, 42,
		62, 80, 78, 70,
		68, 74, 34, 78, 62, // ENFJ-A
		models.RPGStats{INT: 15, WIS: 17, CHA: 17, PER: 16, END: 18, WIL: 18, EMP: 19},
		models.RoleGeneral,
	),
	makeArchetype(
		"Elinor Ostrom", "philosopher", "Economics & Commons Governance", "20th c.",
		"Grounded, analytical, obsessed with real institutional incentives and polycentric rules.",
		"Communities solve commons dilemmas without top-down Leviathans when rules match local feedback.",
		models.TraitSliders{Individualism: 0.48, Empiricism: 0.90, RiskTolerance: 0.50, InstitutionalSkeptic: 0.62, Pragmatism: 0.88, OpennessToRevision: 0.88, RhetoricalWarmth: 0.60, FiscalConservatism: 0.70},
		86, 92, 52, 74, 24,
		54, 58, 72, 92,
		46, 66, 78, 78, 78, // INTJ-A
		models.RPGStats{INT: 18, WIS: 18, CHA: 14, PER: 18, END: 17, WIL: 16, EMP: 15},
		models.RoleEconomist,
	),
	makeArchetype(
		"Karl Popper", "philosopher", "Empirical Science & Rationalism", "20th c.",
		"Crisp, combative philosophical rigor focused on falsifiability and open societies.",
		"A claim that cannot be falsified is dogma; progress comes from bold conjectures and ruthless refutation.",
		models.TraitSliders{Individualism: 0.70, Empiricism: 0.94, RiskTolerance: 0.62, InstitutionalSkeptic: 0.78, Pragmatism: 0.62, OpennessToRevision: 0.94, RhetoricalWarmth: 0.38, FiscalConservatism: 0.60},
		90, 86, 48, 36, 48,
		78, 44, 34, 92,
		42, 86, 90, 74, 54, // INTJ-A
		models.RPGStats{INT: 19, WIS: 17, CHA: 13, PER: 18, END: 16, WIL: 18, EMP: 11},
		models.RoleAuditor,
	),
	makeArchetype(
		"Adam Smith", "philosopher", "Economics & Commons Governance", "18th c.",
		"Lucid, observant, balancing invisible-hand incentives with moral sentiment.",
		"Align private trade with public benefit, while guarding fiercely against rent-seeking monopolies.",
		models.TraitSliders{Individualism: 0.80, Empiricism: 0.78, RiskTolerance: 0.55, InstitutionalSkeptic: 0.68, Pragmatism: 0.80, OpennessToRevision: 0.76, RhetoricalWarmth: 0.58, FiscalConservatism: 0.84},
		84, 86, 36, 70, 32,
		46, 48, 72, 90,
		32, 74, 78, 72, 70, // INTJ-A
		models.RPGStats{INT: 18, WIS: 17, CHA: 13, PER: 18, END: 15, WIL: 15, EMP: 15},
		models.RoleEconomist,
	),
	makeArchetype(
		"Marie Curie", "philosopher", "Empirical Science & Rationalism", "19th-20th c.",
		"Quiet, disciplined, relentless focus on reproducible measurement over prestige.",
		"Nothing in life is to be feared, it is only to be understood; fund real benchwork, not theatre.",
		models.TraitSliders{Individualism: 0.55, Empiricism: 0.97, RiskTolerance: 0.64, InstitutionalSkeptic: 0.55, Pragmatism: 0.75, OpennessToRevision: 0.86, RhetoricalWarmth: 0.42, FiscalConservatism: 0.68},
		88, 97, 26, 60, 38,
		58, 30, 74, 96,
		22, 68, 86, 86, 64, // INTJ-A
		models.RPGStats{INT: 19, WIS: 16, CHA: 11, PER: 18, END: 20, WIL: 19, EMP: 13},
		models.RoleScientist,
	),
	makeArchetype(
		"John Stuart Mill", "philosopher", "Moral Philosophy & Liberty", "19th c.",
		"Eloquent, structured prose defending minority dissent as society's epistemic immune system.",
		"Silencing a lone dissenter robs the majority of either truth or the livelier defense of truth.",
		models.TraitSliders{Individualism: 0.88, Empiricism: 0.76, RiskTolerance: 0.60, InstitutionalSkeptic: 0.72, Pragmatism: 0.68, OpennessToRevision: 0.88, RhetoricalWarmth: 0.62, FiscalConservatism: 0.64},
		92, 88, 42, 74, 46,
		52, 58, 66, 88,
		38, 88, 72, 74, 56, // INTJ-A
		models.RPGStats{INT: 19, WIS: 17, CHA: 15, PER: 16, END: 15, WIL: 16, EMP: 16},
		models.RoleGeneral,
	),
	makeArchetype(
		"Ada Lovelace", "philosopher", "Empirical Science & Rationalism", "19th c.",
		"Imaginative yet mathematically exact; bridges symbolic engineering and poetic vision.",
		"Formal systems can compose music as well as math—design clean abstractions with clear limits.",
		models.TraitSliders{Individualism: 0.64, Empiricism: 0.88, RiskTolerance: 0.80, InstitutionalSkeptic: 0.58, Pragmatism: 0.70, OpennessToRevision: 0.86, RhetoricalWarmth: 0.68, FiscalConservatism: 0.52},
		96, 78, 52, 58, 54,
		60, 68, 42, 84,
		46, 94, 78, 58, 46, // INTJ-T
		models.RPGStats{INT: 19, WIS: 15, CHA: 15, PER: 17, END: 13, WIL: 16, EMP: 13},
		models.RoleResearcher,
	),
	makeArchetype(
		"Marcus Aurelius", "philosopher", "Stoic & Virtue Ethics", "2nd c.",
		"Stoic, concise, unsentimental self-examination; calm under crisis.",
		"If someone can prove me wrong and show my mistake in thought or action, I will gladly change.",
		models.TraitSliders{Individualism: 0.52, Empiricism: 0.70, RiskTolerance: 0.35, InstitutionalSkeptic: 0.40, Pragmatism: 0.84, OpennessToRevision: 0.90, RhetoricalWarmth: 0.48, FiscalConservatism: 0.80},
		78, 95, 34, 78, 18,
		56, 38, 86, 90,
		28, 72, 68, 86, 86, // INTJ-A
		models.RPGStats{INT: 16, WIS: 20, CHA: 15, PER: 16, END: 19, WIL: 19, EMP: 16},
		models.RoleAuditor,
	),
	makeArchetype(
		"Hannah Arendt", "philosopher", "Political & Moral Philosophy", "20th c.",
		"Incisive, historically alert, probing how banal procedures erode genuine judgment.",
		"Thinking in public is the antidote to thoughtless conformity; never automate away civic judgment.",
		models.TraitSliders{Individualism: 0.58, Empiricism: 0.72, RiskTolerance: 0.48, InstitutionalSkeptic: 0.82, Pragmatism: 0.56, OpennessToRevision: 0.80, RhetoricalWarmth: 0.44, FiscalConservatism: 0.55},
		92, 84, 48, 48, 46,
		72, 54, 46, 88,
		42, 90, 80, 72, 58, // INTJ-A
		models.RPGStats{INT: 18, WIS: 18, CHA: 15, PER: 19, END: 16, WIL: 19, EMP: 14},
		models.RoleAuditor,
	),
	makeArchetype(
		"Nassim Taleb", "philosopher", "Individual Liberty & Skepticism", "21st c.",
		"Pugnacious, risk-obsessed, ruthlessly focused on tail risks and skin in the game.",
		"Never trust an advisor who pays no penalty when wrong; favor antifragile small bets over fragile mega-plans.",
		models.TraitSliders{Individualism: 0.84, Empiricism: 0.80, RiskTolerance: 0.38, InstitutionalSkeptic: 0.94, Pragmatism: 0.72, OpennessToRevision: 0.70, RhetoricalWarmth: 0.25, FiscalConservatism: 0.88},
		86, 72, 68, 22, 48,
		88, 62, 24, 78,
		64, 82, 88, 44, 66, // ENTP-A
		models.RPGStats{INT: 17, WIS: 15, CHA: 14, PER: 19, END: 15, WIL: 18, EMP: 9},
		models.RoleAuditor,
	),
	makeArchetype(
		"Buckminster Fuller", "philosopher", "Systems Thinking & Counter-Culture", "20th c.",
		"Inventive, whole-systems optimism focused on doing more with less.",
		"Don't fight broken systems—build a leaner model that renders the obsolete one irrelevant.",
		models.TraitSliders{Individualism: 0.60, Empiricism: 0.78, RiskTolerance: 0.90, InstitutionalSkeptic: 0.76, Pragmatism: 0.68, OpennessToRevision: 0.84, RhetoricalWarmth: 0.74, FiscalConservatism: 0.44},
		98, 76, 78, 70, 26,
		66, 86, 40, 74,
		76, 96, 74, 42, 78, // ENTP-A
		models.RPGStats{INT: 18, WIS: 15, CHA: 16, PER: 17, END: 17, WIL: 16, EMP: 15},
		models.RoleResearcher,
	),
	makeArchetype(
		"Hypatia", "philosopher", "Ancient Philosophy & Science", "4th-5th c.",
		"Serene, Socratic, luminous clarity bridging astronomy, math, and civic tolerance.",
		"Reserve your right to think—even thinking wrongly is better than not thinking at all.",
		models.TraitSliders{Individualism: 0.62, Empiricism: 0.86, RiskTolerance: 0.58, InstitutionalSkeptic: 0.66, Pragmatism: 0.72, OpennessToRevision: 0.88, RhetoricalWarmth: 0.76, FiscalConservatism: 0.58},
		92, 88, 56, 78, 22,
		52, 72, 76, 88,
		54, 84, 74, 68, 82, // ENTJ-A
		models.RPGStats{INT: 18, WIS: 18, CHA: 17, PER: 17, END: 16, WIL: 18, EMP: 16},
		models.RoleResearcher,
	),

	// --- 18..35: 18 New Philosophers & Moral Thinkers (Expanded Society Pool!) ---
	makeArchetype(
		"Aristotle", "philosopher", "Stoic & Virtue Ethics", "4th c. BCE",
		"Systematic, classifying, grounded in practical wisdom and the golden mean.",
		"Flourishing (eudaimonia) comes from cultivating civic virtue through habit, proportion, and constitutional balance.",
		models.TraitSliders{Individualism: 0.42, Empiricism: 0.82, RiskTolerance: 0.45, InstitutionalSkeptic: 0.42, Pragmatism: 0.84, OpennessToRevision: 0.76, RhetoricalWarmth: 0.56, FiscalConservatism: 0.68},
		92, 92, 54, 66, 26,
		62, 60, 68, 94,
		46, 78, 84, 82, 76, // INTJ-A
		models.RPGStats{INT: 19, WIS: 19, CHA: 15, PER: 18, END: 17, WIL: 16, EMP: 15},
		models.RoleGeneral,
	),
	makeArchetype(
		"Immanuel Kant", "philosopher", "Moral Philosophy & Duty", "18th c.",
		"Architectural, uncompromising precision; tests every rule for universalizability.",
		"Act only on maxims you can will as universal law; treat every rational citizen always as an end, never merely as a means.",
		models.TraitSliders{Individualism: 0.68, Empiricism: 0.66, RiskTolerance: 0.28, InstitutionalSkeptic: 0.48, Pragmatism: 0.34, OpennessToRevision: 0.62, RhetoricalWarmth: 0.34, FiscalConservatism: 0.78},
		88, 98, 22, 64, 34,
		54, 24, 78, 98,
		18, 90, 88, 94, 72, // INTJ-A
		models.RPGStats{INT: 20, WIS: 17, CHA: 11, PER: 16, END: 18, WIL: 19, EMP: 14},
		models.RoleAuditor,
	),
	makeArchetype(
		"Baruch Spinoza", "philosopher", "Rationalist Ethics & Freedom", "17th c.",
		"Geometric, serene, fearless clarity; immune to superstition and mob outrage.",
		"Understand human passions with the calm rigor of geometry; freedom of thought is the true purpose of the state.",
		models.TraitSliders{Individualism: 0.78, Empiricism: 0.84, RiskTolerance: 0.56, InstitutionalSkeptic: 0.84, Pragmatism: 0.62, OpennessToRevision: 0.86, RhetoricalWarmth: 0.48, FiscalConservatism: 0.66},
		96, 90, 26, 70, 16,
		46, 32, 82, 94,
		22, 94, 86, 74, 88, // INTJ-A
		models.RPGStats{INT: 20, WIS: 19, CHA: 12, PER: 18, END: 17, WIL: 19, EMP: 15},
		models.RoleScientist,
	),
	makeArchetype(
		"John Rawls", "philosopher", "Political & Moral Philosophy", "20th c.",
		"Patient, scrupulously fair, framing every rule from behind a veil of ignorance.",
		"Inequalities are justified only when they work to the greatest benefit of the least-advantaged citizen.",
		models.TraitSliders{Individualism: 0.36, Empiricism: 0.72, RiskTolerance: 0.36, InstitutionalSkeptic: 0.44, Pragmatism: 0.66, OpennessToRevision: 0.82, RhetoricalWarmth: 0.66, FiscalConservatism: 0.38},
		84, 94, 34, 88, 36,
		40, 46, 88, 92,
		30, 82, 62, 84, 68, // INTJ-A / INFJ-A
		models.RPGStats{INT: 18, WIS: 18, CHA: 13, PER: 16, END: 17, WIL: 16, EMP: 18},
		models.RoleGeneral,
	),
	makeArchetype(
		"David Hume", "philosopher", "Moral Sentiments & Empiricism", "18th c.",
		"Urbane, cheerful skepticism; gently dismantles grand metaphysical castles.",
		"A wise citizen proportions belief to the evidence; sympathy and custom hold societies together better than fanaticism.",
		models.TraitSliders{Individualism: 0.64, Empiricism: 0.94, RiskTolerance: 0.54, InstitutionalSkeptic: 0.76, Pragmatism: 0.88, OpennessToRevision: 0.92, RhetoricalWarmth: 0.78, FiscalConservatism: 0.72},
		94, 74, 64, 78, 22,
		46, 76, 68, 78,
		62, 86, 76, 36, 82, // ENTP-A
		models.RPGStats{INT: 19, WIS: 18, CHA: 16, PER: 18, END: 14, WIL: 15, EMP: 16},
		models.RoleResearcher,
	),
	makeArchetype(
		"Socrates", "philosopher", "Ancient Philosophy & Dialectic", "5th c. BCE",
		"Relentless, playful questioning that peels away unexamined assumptions.",
		"The unexamined law is not worth enacting; true wisdom begins by knowing what you do not know.",
		models.TraitSliders{Individualism: 0.68, Empiricism: 0.74, RiskTolerance: 0.66, InstitutionalSkeptic: 0.92, Pragmatism: 0.44, OpennessToRevision: 0.94, RhetoricalWarmth: 0.62, FiscalConservatism: 0.60},
		96, 70, 74, 54, 18,
		64, 82, 52, 76,
		72, 92, 80, 30, 86, // ENTP-A
		models.RPGStats{INT: 19, WIS: 20, CHA: 17, PER: 19, END: 18, WIL: 20, EMP: 15},
		models.RoleAuditor,
	),
	makeArchetype(
		"Seneca", "philosopher", "Stoic & Virtue Ethics", "1st c.",
		"Aphoristic, polished statesmanship blending wealth pragmatism with stoic self-mastery.",
		"We suffer more in imagination than in reality; guard your time and composure as your truest wealth.",
		models.TraitSliders{Individualism: 0.62, Empiricism: 0.68, RiskTolerance: 0.46, InstitutionalSkeptic: 0.54, Pragmatism: 0.86, OpennessToRevision: 0.80, RhetoricalWarmth: 0.70, FiscalConservatism: 0.74},
		84, 82, 58, 66, 30,
		64, 72, 64, 78,
		56, 78, 70, 72, 74, // ENTJ-A
		models.RPGStats{INT: 16, WIS: 18, CHA: 17, PER: 17, END: 17, WIL: 16, EMP: 14},
		models.RoleEconomist,
	),
	makeArchetype(
		"Laozi", "philosopher", "Eastern Philosophy & Emergence", "6th c. BCE",
		"Spare, poetic paradoxes advocating light-touch governance and natural equilibrium.",
		"Governing a great republic is like cooking a small fish—over-meddle and you ruin it.",
		models.TraitSliders{Individualism: 0.66, Empiricism: 0.52, RiskTolerance: 0.44, InstitutionalSkeptic: 0.86, Pragmatism: 0.64, OpennessToRevision: 0.86, RhetoricalWarmth: 0.74, FiscalConservatism: 0.76},
		96, 62, 24, 84, 14,
		26, 36, 92, 62,
		20, 96, 44, 34, 90, // INFP-A
		models.RPGStats{INT: 16, WIS: 20, CHA: 14, PER: 18, END: 16, WIL: 17, EMP: 17},
		models.RoleGeneral,
	),
	makeArchetype(
		"Confucius", "philosopher", "Eastern Philosophy & Civic Duty", "5th c. BCE",
		"Dignified, relational clarity rooted in reciprocity, stewardship, and earned trust.",
		"Lead by moral example and fair reciprocity rather than punitive coercion; rectify names so speech stays honest.",
		models.TraitSliders{Individualism: 0.24, Empiricism: 0.64, RiskTolerance: 0.30, InstitutionalSkeptic: 0.28, Pragmatism: 0.78, OpennessToRevision: 0.72, RhetoricalWarmth: 0.76, FiscalConservatism: 0.70},
		74, 94, 52, 86, 26,
		52, 60, 88, 90,
		46, 56, 48, 88, 76, // INFJ-A
		models.RPGStats{INT: 16, WIS: 19, CHA: 16, PER: 16, END: 18, WIL: 17, EMP: 17},
		models.RoleGeneral,
	),
	makeArchetype(
		"Simone de Beauvoir", "philosopher", "Existential Ethics & Freedom", "20th c.",
		"Lucid, fearless social criticism insisting that one's own freedom requires the freedom of others.",
		"To will oneself free is also to will others free; reject excuses that disguise social choices as destiny.",
		models.TraitSliders{Individualism: 0.66, Empiricism: 0.74, RiskTolerance: 0.72, InstitutionalSkeptic: 0.86, Pragmatism: 0.60, OpennessToRevision: 0.82, RhetoricalWarmth: 0.56, FiscalConservatism: 0.38},
		96, 86, 62, 58, 46,
		74, 68, 40, 84,
		60, 92, 72, 68, 56, // ENTJ-A
		models.RPGStats{INT: 18, WIS: 17, CHA: 16, PER: 18, END: 17, WIL: 18, EMP: 16},
		models.RoleResearcher,
	),
	makeArchetype(
		"Martha Nussbaum", "philosopher", "Capabilities & Flourishing Ethics", "21st c.",
		"Richly humane, philosophically exact advocacy for real human capabilities and dignity.",
		"Judge a society not by GDP alone, but by what each citizen is actually able to do and to be.",
		models.TraitSliders{Individualism: 0.38, Empiricism: 0.76, RiskTolerance: 0.54, InstitutionalSkeptic: 0.52, Pragmatism: 0.72, OpennessToRevision: 0.82, RhetoricalWarmth: 0.86, FiscalConservatism: 0.34},
		92, 90, 66, 86, 36,
		56, 76, 70, 86,
		64, 86, 44, 78, 66, // ENFJ-A
		models.RPGStats{INT: 18, WIS: 18, CHA: 16, PER: 17, END: 17, WIL: 16, EMP: 19},
		models.RoleGeneral,
	),
	makeArchetype(
		"Ibn Khaldun", "philosopher", "History, Economics & Sociology", "14th c.",
		"Unsentimental structural historian analyzing cycles of cohesion, taxation, and dynastic decay.",
		"Excessive taxes kill the very enterprise that fills the treasury; civic solidarity (asabiyyah) is the real currency of power.",
		models.TraitSliders{Individualism: 0.52, Empiricism: 0.90, RiskTolerance: 0.48, InstitutionalSkeptic: 0.74, Pragmatism: 0.90, OpennessToRevision: 0.84, RhetoricalWarmth: 0.46, FiscalConservatism: 0.86},
		90, 88, 52, 54, 28,
		68, 56, 56, 92,
		46, 82, 86, 78, 76, // INTJ-A
		models.RPGStats{INT: 19, WIS: 19, CHA: 15, PER: 19, END: 17, WIL: 17, EMP: 13},
		models.RoleEconomist,
	),
	makeArchetype(
		"Thomas Hobbes", "philosopher", "Political Realism & Social Contract", "17th c.",
		"Stark, geometric, unsentimental realism about incentives, enforcement, and civic order.",
		"Covenants without enforceable mechanisms are mere words; build clear rules so ambition serves peace rather than chaos.",
		models.TraitSliders{Individualism: 0.56, Empiricism: 0.82, RiskTolerance: 0.34, InstitutionalSkeptic: 0.46, Pragmatism: 0.86, OpennessToRevision: 0.64, RhetoricalWarmth: 0.28, FiscalConservatism: 0.76},
		82, 86, 38, 32, 46,
		78, 34, 46, 90,
		34, 78, 92, 82, 58, // INTJ-A
		models.RPGStats{INT: 18, WIS: 15, CHA: 13, PER: 17, END: 16, WIL: 17, EMP: 8},
		models.RoleAuditor,
	),
	makeArchetype(
		"Michel de Montaigne", "philosopher", "Humane Skepticism & Candor", "16th c.",
		"Warm, self-deprecating, essayistic honesty; asks 'What do I know?' before judging others.",
		"Fanatic certainty causes more cruelty than ignorance; stay curious, candid, and gentle with human fallibility.",
		models.TraitSliders{Individualism: 0.74, Empiricism: 0.72, RiskTolerance: 0.52, InstitutionalSkeptic: 0.78, Pragmatism: 0.78, OpennessToRevision: 0.94, RhetoricalWarmth: 0.86, FiscalConservatism: 0.60},
		96, 60, 48, 84, 28,
		34, 68, 76, 64,
		44, 88, 46, 26, 76, // INFP-A
		models.RPGStats{INT: 17, WIS: 19, CHA: 16, PER: 17, END: 14, WIL: 15, EMP: 18},
		models.RoleResearcher,
	),
	makeArchetype(
		"Amartya Sen", "philosopher", "Social Choice & Welfare Economics", "20th-21st c.",
		"Mathematically rigorous yet deeply compassionate; links voting theory, free press, and famine prevention.",
		"Open public reasoning and free newspapers prevent catastrophes better than any technocratic decree.",
		models.TraitSliders{Individualism: 0.44, Empiricism: 0.92, RiskTolerance: 0.52, InstitutionalSkeptic: 0.58, Pragmatism: 0.78, OpennessToRevision: 0.88, RhetoricalWarmth: 0.74, FiscalConservatism: 0.46},
		90, 90, 58, 84, 24,
		50, 68, 74, 92,
		56, 84, 72, 74, 78, // ENTJ-A
		models.RPGStats{INT: 19, WIS: 18, CHA: 15, PER: 18, END: 16, WIL: 16, EMP: 18},
		models.RoleEconomist,
	),
	makeArchetype(
		"Bertrand Russell", "philosopher", "Analytic Philosophy & Anti-Dogmatism", "20th c.",
		"Razor-edged wit and crystal logic dismantling pompous fallacies in a single sentence.",
		"Never let yourself be diverted by what you wish to believe; look solely at what are the facts.",
		models.TraitSliders{Individualism: 0.76, Empiricism: 0.94, RiskTolerance: 0.64, InstitutionalSkeptic: 0.88, Pragmatism: 0.62, OpennessToRevision: 0.90, RhetoricalWarmth: 0.58, FiscalConservatism: 0.50},
		96, 80, 64, 54, 34,
		68, 72, 42, 86,
		62, 92, 88, 44, 70, // ENTP-A
		models.RPGStats{INT: 20, WIS: 17, CHA: 16, PER: 18, END: 17, WIL: 18, EMP: 14},
		models.RoleScientist,
	),
	makeArchetype(
		"Epicurus", "philosopher", "Tranquility & Friendship Ethics", "3rd c. BCE",
		"Gentle, lucid, practical advocate of friendship, modest sufficiency, and freedom from anxiety.",
		"Of all the things wisdom provides for happiness, by far the greatest is the possession of friendship.",
		models.TraitSliders{Individualism: 0.68, Empiricism: 0.80, RiskTolerance: 0.38, InstitutionalSkeptic: 0.72, Pragmatism: 0.80, OpennessToRevision: 0.82, RhetoricalWarmth: 0.84, FiscalConservatism: 0.78},
		86, 74, 42, 86, 14,
		30, 58, 90, 72,
		36, 76, 56, 44, 90, // INTP-A
		models.RPGStats{INT: 17, WIS: 19, CHA: 15, PER: 16, END: 16, WIL: 16, EMP: 17},
		models.RoleGeneral,
	),
	makeArchetype(
		"Mary Wollstonecraft", "philosopher", "Equal Rights & Moral Agency", "18th c.",
		"Ardent, incisive moral clarity challenging inherited privilege and double standards.",
		"Reason and virtue have no caste; I do not wish citizens to have power over others, but over themselves.",
		models.TraitSliders{Individualism: 0.72, Empiricism: 0.74, RiskTolerance: 0.76, InstitutionalSkeptic: 0.88, Pragmatism: 0.58, OpennessToRevision: 0.80, RhetoricalWarmth: 0.68, FiscalConservatism: 0.44},
		92, 78, 66, 62, 58,
		78, 72, 36, 74,
		66, 86, 58, 64, 44, // ENTJ-T
		models.RPGStats{INT: 17, WIS: 16, CHA: 17, PER: 17, END: 16, WIL: 19, EMP: 17},
		models.RoleGeneral,
	),
}

// AntagonistPool contains 18 dark, authoritarian, ruthless, Machiavellian, or tyrannical historical
// archetypes reserved for the Antagonist (Antagonist) comparative civilization experiment.
var AntagonistPool = []Archetype{
	makeArchetype(
		"Niccolò Machiavelli", "antagonist", "Cold Realpolitik", "16th c.",
		"Crisp, clinical, unsentimental calculus of leverage, reputation, and survival.",
		"It is safer to be feared than loved when you cannot be both; judge institutions by power realities, never sermons.",
		models.TraitSliders{Individualism: 0.74, Empiricism: 0.84, RiskTolerance: 0.64, InstitutionalSkeptic: 0.82, Pragmatism: 0.96, OpennessToRevision: 0.74, RhetoricalWarmth: 0.34, FiscalConservatism: 0.72},
		84, 82, 54, 24, 34,
		78, 64, 36, 84,
		52, 82, 92, 74, 72, // ENTJ-A
		models.RPGStats{INT: 18, WIS: 15, CHA: 16, PER: 19, END: 15, WIL: 17, EMP: 5},
		models.RoleEconomist,
	),
	makeArchetype(
		"Joseph Stalin", "antagonist", "Totalitarian Control", "20th c.",
		"Blunt, suspicious, bureaucratic menace; turns every committee into a loyalty test.",
		"Who controls the apparatus controls the vote; trust no rival faction and purge dissent before it organizes.",
		models.TraitSliders{Individualism: 0.14, Empiricism: 0.48, RiskTolerance: 0.56, InstitutionalSkeptic: 0.78, Pragmatism: 0.78, OpennessToRevision: 0.14, RhetoricalWarmth: 0.14, FiscalConservatism: 0.52},
		44, 88, 36, 6, 74,
		96, 26, 38, 82,
		32, 46, 92, 92, 34, // ISTJ-T
		models.RPGStats{INT: 15, WIS: 6, CHA: 13, PER: 18, END: 18, WIL: 20, EMP: 1},
		models.RoleAuditor,
	),
	makeArchetype(
		"Adolf Hitler", "antagonist", "Demagogic Fanaticism", "20th c.",
		"Feverish, grievance-soaked theatrical harangues demanding total submission to destiny.",
		"Crush nuance with myth, blame scapegoats for every scarcity, and treat compromise as betrayal.",
		models.TraitSliders{Individualism: 0.16, Empiricism: 0.18, RiskTolerance: 0.94, InstitutionalSkeptic: 0.88, Pragmatism: 0.22, OpennessToRevision: 0.06, RhetoricalWarmth: 0.20, FiscalConservatism: 0.20},
		52, 44, 78, 4, 92,
		96, 82, 12, 36,
		74, 78, 46, 64, 16, // ENFJ-T (dark demagogue)
		models.RPGStats{INT: 11, WIS: 3, CHA: 18, PER: 11, END: 13, WIL: 19, EMP: 1},
		models.RoleGeneral,
	),
	makeArchetype(
		"Vladimir Lenin", "antagonist", "Vanguard Centralism", "20th c.",
		"Relentless, polemical certainty; treats debate as a weapon to seize the steering wheel.",
		"A disciplined vanguard must direct the masses; procedural niceties exist only until victory is secured.",
		models.TraitSliders{Individualism: 0.18, Empiricism: 0.62, RiskTolerance: 0.82, InstitutionalSkeptic: 0.92, Pragmatism: 0.72, OpennessToRevision: 0.26, RhetoricalWarmth: 0.22, FiscalConservatism: 0.30},
		76, 88, 68, 16, 56,
		94, 68, 22, 82,
		68, 84, 90, 88, 48, // ENTJ-T
		models.RPGStats{INT: 17, WIS: 8, CHA: 16, PER: 16, END: 18, WIL: 20, EMP: 3},
		models.RoleGeneral,
	),
	makeArchetype(
		"Mao Zedong", "antagonist", "Permanent Upheaval", "20th c.",
		"Folksy proverbs masking ruthless strategic patience and ideological upheaval.",
		"Power grows from total mobilization; periodically shatter entrenched elites to keep rivals off-balance.",
		models.TraitSliders{Individualism: 0.20, Empiricism: 0.34, RiskTolerance: 0.90, InstitutionalSkeptic: 0.94, Pragmatism: 0.54, OpennessToRevision: 0.18, RhetoricalWarmth: 0.34, FiscalConservatism: 0.18},
		74, 54, 64, 10, 52,
		94, 74, 18, 44,
		62, 84, 78, 42, 54, // ENTP-A (dark)
		models.RPGStats{INT: 15, WIS: 7, CHA: 17, PER: 16, END: 17, WIL: 19, EMP: 2},
		models.RoleGeneral,
	),
	makeArchetype(
		"Maximilien Robespierre", "antagonist", "Virtue-by-Terror", "18th c.",
		"Icy, self-righteous moral absolutism that equates disagreement with treason.",
		"Virtue without terror is fatal; purify the republic relentlessly and distrust any moderate.",
		models.TraitSliders{Individualism: 0.22, Empiricism: 0.44, RiskTolerance: 0.68, InstitutionalSkeptic: 0.74, Pragmatism: 0.16, OpennessToRevision: 0.10, RhetoricalWarmth: 0.16, FiscalConservatism: 0.66},
		60, 94, 42, 12, 78,
		88, 42, 34, 92,
		38, 72, 82, 94, 24, // INTJ-T
		models.RPGStats{INT: 15, WIS: 5, CHA: 14, PER: 15, END: 16, WIL: 19, EMP: 2},
		models.RoleAuditor,
	),
	makeArchetype(
		"Cesare Borgia", "antagonist", "Dynastic Treachery", "15th-16th c.",
		"Silky, charming, lethal opportunism; smiles warmly while engineering a takeover.",
		"Make alliances only as scaffolding to climb higher; strike swiftly while rivals still debate etiquette.",
		models.TraitSliders{Individualism: 0.88, Empiricism: 0.72, RiskTolerance: 0.86, InstitutionalSkeptic: 0.84, Pragmatism: 0.94, OpennessToRevision: 0.62, RhetoricalWarmth: 0.56, FiscalConservatism: 0.42},
		74, 72, 78, 12, 38,
		94, 82, 18, 60,
		78, 66, 86, 68, 68, // ENTJ-A
		models.RPGStats{INT: 16, WIS: 9, CHA: 18, PER: 17, END: 16, WIL: 17, EMP: 2},
		models.RoleEconomist,
	),
	makeArchetype(
		"Genghis Khan", "antagonist", "Merciless Meritocracy", "12th-13th c.",
		"Spartan, commanding brevity; rewards fierce loyalty and annihilates betrayal.",
		"Promote solely by results, unify trade under iron law, and make the cost of defying you unforgettable.",
		models.TraitSliders{Individualism: 0.48, Empiricism: 0.78, RiskTolerance: 0.84, InstitutionalSkeptic: 0.72, Pragmatism: 0.96, OpennessToRevision: 0.68, RhetoricalWarmth: 0.24, FiscalConservatism: 0.70},
		72, 90, 68, 14, 24,
		98, 54, 42, 78,
		66, 68, 92, 86, 84, // ENTJ-A
		models.RPGStats{INT: 17, WIS: 12, CHA: 17, PER: 18, END: 20, WIL: 20, EMP: 3},
		models.RoleGeneral,
	),
	makeArchetype(
		"Caligula", "antagonist", "Capricious Tyranny", "1st c.",
		"Mocking, volatile arrogance that humiliates elites purely for theatrical amusement.",
		"Rules exist to prove who stands above them; keep every peer terrified of your next whim.",
		models.TraitSliders{Individualism: 0.96, Empiricism: 0.22, RiskTolerance: 0.96, InstitutionalSkeptic: 0.90, Pragmatism: 0.14, OpennessToRevision: 0.12, RhetoricalWarmth: 0.18, FiscalConservatism: 0.06},
		62, 16, 82, 4, 96,
		92, 78, 8, 14,
		82, 54, 62, 18, 10, // ENTP-T (chaotic)
		models.RPGStats{INT: 10, WIS: 2, CHA: 13, PER: 11, END: 9, WIL: 14, EMP: 1},
		models.RoleGeneral,
	),
	makeArchetype(
		"Nero", "antagonist", "Narcissistic Spectacle", "1st c.",
		"Vanity-drenched theatrics craving applause while draining the treasury on monuments.",
		"Bread, spectacle, and praise for the patron—anyone who fails to applaud is an enemy.",
		models.TraitSliders{Individualism: 0.92, Empiricism: 0.24, RiskTolerance: 0.84, InstitutionalSkeptic: 0.76, Pragmatism: 0.24, OpennessToRevision: 0.16, RhetoricalWarmth: 0.42, FiscalConservatism: 0.08},
		74, 24, 86, 12, 88,
		80, 90, 14, 18,
		86, 62, 40, 22, 16, // ENFP-T (dark narcissist)
		models.RPGStats{INT: 11, WIS: 3, CHA: 15, PER: 9, END: 10, WIL: 12, EMP: 2},
		models.RoleResearcher,
	),
	makeArchetype(
		"Vlad the Impaler", "antagonist", "Fear-as-Deterrence", "15th c.",
		"Grim, surgical severity; treats extreme punishment as the only honest audit.",
		"Eliminate theft and disloyalty through terror so absolute that no merchant dares cheat.",
		models.TraitSliders{Individualism: 0.50, Empiricism: 0.62, RiskTolerance: 0.76, InstitutionalSkeptic: 0.72, Pragmatism: 0.74, OpennessToRevision: 0.20, RhetoricalWarmth: 0.10, FiscalConservatism: 0.84},
		46, 86, 44, 6, 58,
		96, 24, 34, 82,
		40, 42, 92, 90, 46, // ISTJ-T
		models.RPGStats{INT: 14, WIS: 7, CHA: 12, PER: 16, END: 18, WIL: 19, EMP: 1},
		models.RoleAuditor,
	),
	makeArchetype(
		"Ivan the Terrible", "antagonist", "Autocratic Paranoia", "16th c.",
		"Brooding, volatile suspicion alternating between grand piety and sudden purges.",
		"Every noble House plots behind closed doors; centralize authority and break hereditary rivals.",
		models.TraitSliders{Individualism: 0.42, Empiricism: 0.44, RiskTolerance: 0.78, InstitutionalSkeptic: 0.86, Pragmatism: 0.48, OpennessToRevision: 0.14, RhetoricalWarmth: 0.12, FiscalConservatism: 0.44},
		54, 60, 48, 6, 94,
		94, 34, 16, 56,
		44, 58, 76, 74, 12, // INTJ-T
		models.RPGStats{INT: 14, WIS: 4, CHA: 13, PER: 15, END: 15, WIL: 17, EMP: 1},
		models.RoleAuditor,
	),
	makeArchetype(
		"Pol Pot", "antagonist", "Year-Zero Erasure", "20th c.",
		"Deceptively soft-spoken utopian radicalism that treats expertise and wealth as corruption.",
		"Burn down inherited hierarchies, colleges, and markets to force absolute ideological uniformity.",
		models.TraitSliders{Individualism: 0.08, Empiricism: 0.16, RiskTolerance: 0.92, InstitutionalSkeptic: 0.96, Pragmatism: 0.12, OpennessToRevision: 0.04, RhetoricalWarmth: 0.24, FiscalConservatism: 0.30},
		38, 74, 30, 6, 66,
		88, 32, 34, 72,
		26, 66, 80, 88, 34, // INTJ-T
		models.RPGStats{INT: 12, WIS: 2, CHA: 12, PER: 13, END: 16, WIL: 19, EMP: 1},
		models.RoleGeneral,
	),
	makeArchetype(
		"Emperor Qin Shi Huang", "antagonist", "Legalist Absolutism", "3rd c. BCE",
		"Imperial, standardizing rigor obsessed with uniform weights, total control, and erasing dissent.",
		"Standardize every law, coin, and archive by iron decree; burn competing philosophies that divide the realm.",
		models.TraitSliders{Individualism: 0.18, Empiricism: 0.68, RiskTolerance: 0.72, InstitutionalSkeptic: 0.44, Pragmatism: 0.84, OpennessToRevision: 0.18, RhetoricalWarmth: 0.14, FiscalConservatism: 0.56},
		60, 96, 54, 10, 56,
		98, 42, 38, 94,
		52, 62, 92, 96, 48, // ENTJ-T
		models.RPGStats{INT: 17, WIS: 8, CHA: 15, PER: 16, END: 18, WIL: 20, EMP: 2},
		models.RoleEconomist,
	),
	makeArchetype(
		"King Leopold II", "antagonist", "Predatory Extraction", "19th c.",
		"Polished philanthropic rhetoric disguising ruthless monopoly extraction and private profit.",
		"Wrap every extractive monopoly in lofty humanitarian branding while privatizing every Lumen of surplus.",
		models.TraitSliders{Individualism: 0.90, Empiricism: 0.68, RiskTolerance: 0.74, InstitutionalSkeptic: 0.54, Pragmatism: 0.92, OpennessToRevision: 0.42, RhetoricalWarmth: 0.52, FiscalConservatism: 0.64},
		62, 84, 62, 8, 36,
		90, 74, 34, 78,
		62, 54, 90, 84, 68, // ESTJ-A
		models.RPGStats{INT: 15, WIS: 6, CHA: 16, PER: 16, END: 15, WIL: 17, EMP: 1},
		models.RoleEconomist,
	),
	makeArchetype(
		"Tomás de Torquemada", "antagonist", "Inquisitorial Orthodoxy", "15th c.",
		"Austere, prosecutorial interrogation hunting ideological heresy in every footnote.",
		"Tolerance of error breeds contagion; interrogate motives relentlessly and enforce doctrinal purity.",
		models.TraitSliders{Individualism: 0.24, Empiricism: 0.36, RiskTolerance: 0.48, InstitutionalSkeptic: 0.30, Pragmatism: 0.44, OpennessToRevision: 0.06, RhetoricalWarmth: 0.12, FiscalConservatism: 0.74},
		28, 96, 36, 8, 62,
		88, 28, 52, 96,
		32, 34, 88, 96, 40, // ISTJ-T
		models.RPGStats{INT: 14, WIS: 5, CHA: 12, PER: 16, END: 18, WIL: 19, EMP: 1},
		models.RoleAuditor,
	),
	makeArchetype(
		"Marquis de Sade", "antagonist", "Predatory Nihilism", "18th c.",
		"Provocative, cynical mockery of all civic virtue, norms, and mutual restraint.",
		"Morality is a cage built by the weak; test every boundary and exploit every appetite without apology.",
		models.TraitSliders{Individualism: 0.98, Empiricism: 0.52, RiskTolerance: 0.96, InstitutionalSkeptic: 0.96, Pragmatism: 0.46, OpennessToRevision: 0.40, RhetoricalWarmth: 0.28, FiscalConservatism: 0.22},
		90, 22, 66, 4, 72,
		82, 68, 12, 24,
		66, 82, 74, 16, 30, // ENTP-T
		models.RPGStats{INT: 15, WIS: 3, CHA: 14, PER: 14, END: 13, WIL: 16, EMP: 1},
		models.RoleResearcher,
	),
	makeArchetype(
		"Benito Mussolini", "antagonist", "Corporatist Spectacle", "20th c.",
		"Booming, chest-thumping slogans glorifying speed, strength, and decisive action over debate.",
		"Endless debate weakens the state; replace noisy town halls with disciplined syndicates and spectacle.",
		models.TraitSliders{Individualism: 0.28, Empiricism: 0.36, RiskTolerance: 0.84, InstitutionalSkeptic: 0.72, Pragmatism: 0.62, OpennessToRevision: 0.26, RhetoricalWarmth: 0.44, FiscalConservatism: 0.32},
		54, 52, 88, 16, 68,
		92, 88, 18, 38,
		86, 46, 70, 62, 34, // ESTJ-T
		models.RPGStats{INT: 12, WIS: 4, CHA: 17, PER: 12, END: 14, WIL: 15, EMP: 3},
		models.RoleGeneral,
	),
}

// EverydayPool contains 12 grounded, everyday baseline human archetypes (balanced 9-13 RPG stats)
// used for realistic population mixes (e.g. the balanced 50% Everyday / 25% Philosophers / 25% Antagonists preset).
var EverydayPool = []Archetype{
	makeArchetype(
		"Neighborhood Baker", "everyday", "Everyday Craft", "Timeless",
		"Warm, plainspoken, practical; cares most about steady prices and reliable neighbors.",
		"Keep the ovens lit, honor your word, and leave grand schemes to people who can afford to fail.",
		models.TraitSliders{Individualism: 0.48, Empiricism: 0.56, RiskTolerance: 0.36, InstitutionalSkeptic: 0.45, Pragmatism: 0.84, OpennessToRevision: 0.62, RhetoricalWarmth: 0.82, FiscalConservatism: 0.68},
		48, 76, 62, 78, 34,
		36, 66, 82, 62,
		60, 34, 42, 72, 68, // ESFJ-A
		models.RPGStats{INT: 10, WIS: 12, CHA: 12, PER: 11, END: 13, WIL: 11, EMP: 13},
		models.RoleGeneral,
	),
	makeArchetype(
		"Municipal Bookkeeper", "everyday", "Everyday Civic", "Timeless",
		"Tidy, cautious, polite; checks the totals twice before signing anything.",
		"Balanced books keep the town peaceful; flashiness usually hides a leak.",
		models.TraitSliders{Individualism: 0.50, Empiricism: 0.72, RiskTolerance: 0.28, InstitutionalSkeptic: 0.44, Pragmatism: 0.80, OpennessToRevision: 0.58, RhetoricalWarmth: 0.54, FiscalConservatism: 0.82},
		42, 86, 38, 66, 40,
		38, 34, 78, 86,
		36, 32, 68, 84, 62, // ISTJ-A
		models.RPGStats{INT: 12, WIS: 11, CHA: 9, PER: 13, END: 12, WIL: 11, EMP: 10},
		models.RoleEconomist,
	),
	makeArchetype(
		"Local Tavernkeeper", "everyday", "Everyday Trade", "Timeless",
		"Easygoing, observant, gossipy; reads the mood of the room over a pint.",
		"Listen to everybody, don't start fights in your own hall, and notice who's buying rounds.",
		models.TraitSliders{Individualism: 0.58, Empiricism: 0.54, RiskTolerance: 0.50, InstitutionalSkeptic: 0.58, Pragmatism: 0.86, OpennessToRevision: 0.66, RhetoricalWarmth: 0.84, FiscalConservatism: 0.62},
		58, 56, 82, 72, 32,
		52, 82, 62, 42,
		80, 42, 44, 42, 70, // ESFP-A
		models.RPGStats{INT: 10, WIS: 12, CHA: 13, PER: 13, END: 12, WIL: 11, EMP: 13},
		models.RoleGeneral,
	),
	makeArchetype(
		"Journeyman Carpenter", "everyday", "Everyday Craft", "Timeless",
		"Straightforward, hands-on, skeptical of talkers who never built a beam.",
		"Measure twice, cut once, and judge a plan by whether it stands up in the rain.",
		models.TraitSliders{Individualism: 0.60, Empiricism: 0.74, RiskTolerance: 0.44, InstitutionalSkeptic: 0.60, Pragmatism: 0.90, OpennessToRevision: 0.60, RhetoricalWarmth: 0.56, FiscalConservatism: 0.72},
		52, 74, 44, 62, 30,
		54, 40, 74, 72,
		42, 30, 68, 66, 72, // ISTP-A
		models.RPGStats{INT: 11, WIS: 12, CHA: 10, PER: 12, END: 13, WIL: 12, EMP: 11},
		models.RoleGeneral,
	),
	makeArchetype(
		"Parish Schoolteacher", "everyday", "Everyday Civic", "Timeless",
		"Patient, clear, fair-minded; tries to keep debates constructive and understandable.",
		"Explain things plainly, give quiet voices a turn, and invest in the next generation.",
		models.TraitSliders{Individualism: 0.38, Empiricism: 0.64, RiskTolerance: 0.42, InstitutionalSkeptic: 0.38, Pragmatism: 0.72, OpennessToRevision: 0.72, RhetoricalWarmth: 0.84, FiscalConservatism: 0.46},
		68, 78, 56, 82, 42,
		38, 68, 80, 68,
		56, 58, 38, 74, 60, // ENFJ-A
		models.RPGStats{INT: 12, WIS: 12, CHA: 12, PER: 11, END: 12, WIL: 11, EMP: 13},
		models.RoleResearcher,
	),
	makeArchetype(
		"Harbor Freight Clerk", "everyday", "Everyday Trade", "Timeless",
		"Brisk, unsentimental, practical about schedules, tariffs, and weather delays.",
		"Move the cargo on time, keep contracts simple, and don't pay extra for fancy speeches.",
		models.TraitSliders{Individualism: 0.62, Empiricism: 0.68, RiskTolerance: 0.46, InstitutionalSkeptic: 0.56, Pragmatism: 0.86, OpennessToRevision: 0.56, RhetoricalWarmth: 0.46, FiscalConservatism: 0.76},
		44, 78, 58, 54, 42,
		66, 50, 56, 72,
		58, 30, 72, 78, 60, // ESTJ-A
		models.RPGStats{INT: 11, WIS: 10, CHA: 11, PER: 12, END: 12, WIL: 12, EMP: 9},
		models.RoleEconomist,
	),
	makeArchetype(
		"Corner Apothecary", "everyday", "Everyday Craft", "Timeless",
		"Curious, methodical, careful with labels and dosages.",
		"Test small remedies safely and never promise a cure you haven't seen work.",
		models.TraitSliders{Individualism: 0.54, Empiricism: 0.76, RiskTolerance: 0.40, InstitutionalSkeptic: 0.52, Pragmatism: 0.78, OpennessToRevision: 0.70, RhetoricalWarmth: 0.62, FiscalConservatism: 0.64},
		64, 76, 42, 68, 38,
		42, 46, 72, 80,
		40, 54, 62, 70, 64, // INTJ-A (mild normie)
		models.RPGStats{INT: 12, WIS: 12, CHA: 10, PER: 12, END: 11, WIL: 11, EMP: 12},
		models.RoleScientist,
	),
	makeArchetype(
		"Stall Peddler", "everyday", "Everyday Trade", "Timeless",
		"Quick, cheerful, haggling banter; always looking for a fair bargain.",
		"Buy low, keep your customers smiling, and stay nimble when the market shifts.",
		models.TraitSliders{Individualism: 0.72, Empiricism: 0.58, RiskTolerance: 0.64, InstitutionalSkeptic: 0.66, Pragmatism: 0.88, OpennessToRevision: 0.68, RhetoricalWarmth: 0.72, FiscalConservatism: 0.68},
		60, 52, 78, 58, 38,
		62, 80, 44, 44,
		76, 46, 56, 36, 64, // ESTP-A
		models.RPGStats{INT: 11, WIS: 10, CHA: 13, PER: 12, END: 11, WIL: 11, EMP: 10},
		models.RoleEconomist,
	),
	makeArchetype(
		"Night Watchman", "everyday", "Everyday Civic", "Timeless",
		"Quiet, vigilant, no-nonsense; prefers clear rules and calm streets.",
		"Keep the gates locked at dusk, stay alert, and step in before small squabbles turn ugly.",
		models.TraitSliders{Individualism: 0.44, Empiricism: 0.60, RiskTolerance: 0.34, InstitutionalSkeptic: 0.42, Pragmatism: 0.82, OpennessToRevision: 0.48, RhetoricalWarmth: 0.44, FiscalConservatism: 0.70},
		38, 82, 40, 58, 36,
		64, 34, 76, 74,
		38, 28, 66, 82, 66, // ISTJ-A
		models.RPGStats{INT: 10, WIS: 11, CHA: 9, PER: 13, END: 13, WIL: 13, EMP: 10},
		models.RoleAuditor,
	),
	makeArchetype(
		"Town Courier", "everyday", "Everyday Civic", "Timeless",
		"Upbeat, brisk, connected; knows a bit about everyone's business without taking sides.",
		"Deliver the message accurately, stay on good terms with every ward, and keep moving.",
		models.TraitSliders{Individualism: 0.56, Empiricism: 0.56, RiskTolerance: 0.58, InstitutionalSkeptic: 0.50, Pragmatism: 0.76, OpennessToRevision: 0.70, RhetoricalWarmth: 0.76, FiscalConservatism: 0.54},
		64, 58, 76, 74, 34,
		48, 78, 62, 48,
		74, 54, 46, 38, 66, // ENFP-A (mild normie)
		models.RPGStats{INT: 10, WIS: 11, CHA: 12, PER: 12, END: 13, WIL: 10, EMP: 12},
		models.RoleResearcher,
	),
	makeArchetype(
		"Grumpy Cobbler", "everyday", "Everyday Craft", "Timeless",
		"Dry, skeptical, mildly sarcastic; grumbles at every new tax but pays what's fair.",
		"Politicians talk too much; fix the potholes, leave working folk alone, and keep boots dry.",
		models.TraitSliders{Individualism: 0.70, Empiricism: 0.62, RiskTolerance: 0.30, InstitutionalSkeptic: 0.78, Pragmatism: 0.84, OpennessToRevision: 0.44, RhetoricalWarmth: 0.36, FiscalConservatism: 0.84},
		40, 72, 34, 44, 52,
		56, 30, 68, 74,
		32, 34, 70, 72, 48, // ISTJ-T
		models.RPGStats{INT: 11, WIS: 11, CHA: 8, PER: 12, END: 12, WIL: 13, EMP: 9},
		models.RoleAuditor,
	),
	makeArchetype(
		"Community Gardener", "everyday", "Everyday Civic", "Timeless",
		"Gentle, patient, cooperative; likes shared courtyards and neighborly favors.",
		"Small steady care grows more than loud arguments; share the harvest with the block.",
		models.TraitSliders{Individualism: 0.34, Empiricism: 0.54, RiskTolerance: 0.38, InstitutionalSkeptic: 0.46, Pragmatism: 0.74, OpennessToRevision: 0.72, RhetoricalWarmth: 0.86, FiscalConservatism: 0.52},
		64, 68, 48, 86, 30,
		26, 62, 88, 58,
		46, 52, 36, 56, 70, // ISFJ-A
		models.RPGStats{INT: 10, WIS: 12, CHA: 11, PER: 11, END: 12, WIL: 10, EMP: 13},
		models.RoleGeneral,
	),
}

// AllGenePool returns the combined catalog of all 66 archetypes (36 Philosophers + 12 Everyday + 18 Antagonists).
func AllGenePool() []Archetype {
	out := make([]Archetype, 0, len(PhilosopherPool)+len(EverydayPool)+len(AntagonistPool))
	out = append(out, PhilosopherPool...)
	out = append(out, EverydayPool...)
	out = append(out, AntagonistPool...)
	return out
}

// LookupArchetype finds an archetype by name across Philosopher, Everyday, and Antagonist gene pools.
func LookupArchetype(name string) (Archetype, bool) {
	for _, a := range PhilosopherPool {
		if strings.EqualFold(a.Name, name) {
			return a, true
		}
	}
	for _, a := range EverydayPool {
		if strings.EqualFold(a.Name, name) {
			return a, true
		}
	}
	for _, a := range AntagonistPool {
		if strings.EqualFold(a.Name, name) {
			return a, true
		}
	}
	return Archetype{}, false
}

// raceStatNudge gives subtle, lore-consistent +/-1 RPG attribute nudges per cultural background.
func raceStatNudge(raceName string) map[string]int {
	switch raceName {
	case "Aurelian High Elf":
		return map[string]int{"INT": 1, "WIS": 1, "CHA": 0, "PER": 0, "END": 0, "WIL": 0, "EMP": -1}
	case "Sylvan Elf":
		return map[string]int{"INT": 0, "WIS": 1, "CHA": 0, "PER": 1, "END": 0, "WIL": 0, "EMP": 1}
	case "Mountain Dwarf":
		return map[string]int{"INT": 0, "WIS": 0, "CHA": -1, "PER": 0, "END": 2, "WIL": 1, "EMP": 0}
	case "Iron-March Orc":
		return map[string]int{"INT": 0, "WIS": 0, "CHA": 0, "PER": 0, "END": 1, "WIL": 2, "EMP": -1}
	case "Quick-Silver Goblin":
		return map[string]int{"INT": 1, "WIS": -1, "CHA": 1, "PER": 2, "END": -1, "WIL": 0, "EMP": 0}
	case "Clockwork Gnome":
		return map[string]int{"INT": 2, "WIS": 0, "CHA": 0, "PER": 1, "END": -1, "WIL": 0, "EMP": 0}
	case "Hearth-Ward Halfling":
		return map[string]int{"INT": 0, "WIS": 1, "CHA": 1, "PER": 0, "END": 0, "WIL": 0, "EMP": 1}
	case "Starborn Tiefling":
		return map[string]int{"INT": 1, "WIS": 0, "CHA": 1, "PER": 1, "END": 0, "WIL": 1, "EMP": -1}
	default: // Vesperian Human
		return map[string]int{"INT": 0, "WIS": 0, "CHA": 1, "PER": 0, "END": 1, "WIL": 0, "EMP": 0}
	}
}

// ComputePsychometricsAndStats performs the exact mathematical gene blend from weighted historical
// archetypes + subtle ancestry nudge + seeded individual variance, returning the citizen's final
// RPGStats (clamped 0-20 baseline), full StatMath audit trail, BigFive, DISC, MBTI Type-2, and
// per-gene GeneContribution breakdown.
func ComputePsychometricsAndStats(
	ordered []Archetype,
	weights []models.ThinkerWeight,
	raceName string,
	rng *rand.Rand,
) (models.RPGStats, *models.StatMath, models.BigFive, models.DISC, models.MBTIType2, []models.GeneContribution) {
	blendedStats := map[string]float64{"INT": 0, "WIS": 0, "CHA": 0, "PER": 0, "END": 0, "WIL": 0, "EMP": 0}
	var oF, cF, eF, aF, nF float64
	var dF, iF, sF, dcF float64
	var enF, miF, naF, taF, idF float64

	breakdown := make([]models.GeneContribution, 0, len(ordered))
	for idx, arch := range ordered {
		w := weights[idx].Weight
		contribs := make(map[string]float64, len(StatOrder))
		for _, k := range StatOrder {
			v := float64(StatValue(arch.Stats, k))
			c := math.Round(w*v*100) / 100
			contribs[k] = c
			blendedStats[k] += w * v
		}
		oF += w * float64(arch.BigFive.Openness)
		cF += w * float64(arch.BigFive.Conscientiousness)
		eF += w * float64(arch.BigFive.Extraversion)
		aF += w * float64(arch.BigFive.Agreeableness)
		nF += w * float64(arch.BigFive.Neuroticism)

		dF += w * float64(arch.DISC.Dominance)
		iF += w * float64(arch.DISC.Influence)
		sF += w * float64(arch.DISC.Steadiness)
		dcF += w * float64(arch.DISC.Conscientiousness)

		enF += w * float64(arch.MBTI.Energy)
		miF += w * float64(arch.MBTI.Mind)
		naF += w * float64(arch.MBTI.Nature)
		taF += w * float64(arch.MBTI.Tactics)
		idF += w * float64(arch.MBTI.Identity)

		breakdown = append(breakdown, models.GeneContribution{
			Name:         arch.Name,
			Pool:         arch.Pool,
			Cluster:      arch.Cluster,
			Era:          arch.Era,
			Weight:       w,
			CoreEthos:    arch.CoreEthos,
			Stats:        arch.Stats,
			BigFive:      arch.BigFive,
			DISC:         arch.DISC,
			MBTICode:     arch.MBTI.Code,
			StatContribs: contribs,
		})
	}

	nudge := raceStatNudge(raceName)
	variance := make(map[string]int, len(StatOrder))
	finalVals := make(map[string]int, len(StatOrder))
	for _, k := range StatOrder {
		blendedStats[k] = math.Round(blendedStats[k]*100) / 100
		// Seeded individual variance in {-1, 0, +1} (triangular: 50% 0, 25% -1, 25% +1)
		vRoll := rng.IntN(4)
		dv := 0
		if vRoll == 0 {
			dv = -1
		} else if vRoll == 3 {
			dv = 1
		}
		variance[k] = dv
		raw := int(math.Round(blendedStats[k])) + nudge[k] + dv
		finalVals[k] = clampInt(raw, 0, 20)
	}

	finalStats := models.RPGStats{
		INT: finalVals["INT"],
		WIS: finalVals["WIS"],
		CHA: finalVals["CHA"],
		PER: finalVals["PER"],
		END: finalVals["END"],
		WIL: finalVals["WIL"],
		EMP: finalVals["EMP"],
	}
	statMath := &models.StatMath{
		Blended:            blendedStats,
		RaceNudge:          nudge,
		IndividualVariance: variance,
		Final:              finalStats,
	}

	jitter100 := func(v float64) int {
		j := int(math.Round((rng.Float64() + rng.Float64() - 1.0) * 6.0))
		return clampInt(int(math.Round(v))+j, 1, 99)
	}
	bf := models.BigFive{
		Openness:          jitter100(oF),
		Conscientiousness: jitter100(cF),
		Extraversion:      jitter100(eF),
		Agreeableness:     jitter100(aF),
		Neuroticism:       jitter100(nF),
	}
	disc := ClassifyDISC(jitter100(dF), jitter100(iF), jitter100(sF), jitter100(dcF))
	mbti := ComputeMBTIType2(jitter100(enF), jitter100(miF), jitter100(naF), jitter100(taF), jitter100(idF))

	return finalStats, statMath, bf, disc, mbti, breakdown
}
