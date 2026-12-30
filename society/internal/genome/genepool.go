package genome

import (
	"math"
	"math/rand/v2"

	"github.com/self-governing-society/society/internal/models"
)

// Archetype defines one of the 1,000 real historical figures in the society gene corpus
// (philosophers, scientists, economists, novelists, essayists, statesmen, reformers, historians,
// strategists/builders, and antagonists/schemers).
// Every figure carries consistent 0-20 RPG Stats, Big Five (OCEAN), DISC, MBTI Type-2 (5 axes),
// 16 Extended Personality dimensions (Moral Foundations, Cognitive Style, Social Drives), and 10 civic sliders.
type Archetype struct {
	Name       string
	Pool       string // "philosopher" | "everyday" | "antagonist"
	Domain     string // one of 10 rich written-corpus domains
	Cluster    string
	Era        string
	CorpusNote string // notable books, essays, speeches, or treatises
	VoiceCue   string
	CoreEthos  string
	Sliders    models.TraitSliders
	BigFive    models.BigFive
	DISC       models.DISC
	MBTI       models.MBTIType2
	Extended   models.ExtendedPersonality
	Stats      models.RPGStats
	Affinity   models.CitizenRole
}

// PhilosopherPool, AntagonistPool, and EverydayPool are populated at init() from embedded corpus_1000.json.
var (
	PhilosopherPool []Archetype
	AntagonistPool  []Archetype
	EverydayPool    []Archetype
)

// AllGenePool returns all 1,000 historical figures in the embedded gene corpus.
func AllGenePool() []Archetype {
	out := make([]Archetype, len(CorpusPool))
	copy(out, CorpusPool)
	return out
}

// SampleGeneWeights generates n descending non-flat gene weights summing to exact 1.00
// (e.g., for n=10: ~21%, 16%, 13%, 11%, 9%, 8%, 7%, 6%, 5%, 4%) so every citizen has
// recognizable dominant anchors alongside subtle recessive influences.
func SampleGeneWeights(n int, rng *rand.Rand) []float64 {
	if n <= 0 {
		return nil
	}
	if n == 1 {
		return []float64{1.0}
	}
	raw := make([]float64, n)
	sum := 0.0
	for i := 0; i < n; i++ {
		decay := math.Exp(-0.18 * float64(i))
		w := decay * (0.72 + rng.Float64()*0.56)
		raw[i] = w
		sum += w
	}
	// Convert to integer hundredths summing to exactly 100, minimum 2% (0.02) each when n<=10.
	cents := make([]int, n)
	used := 0
	for i := 0; i < n; i++ {
		c := int(math.Round((raw[i] / sum) * 100.0))
		if c < 2 && n <= 12 {
			c = 2
		}
		cents[i] = c
		used += c
	}
	// Reconcile rounding delta onto the dominant genes so sum is exact 100.
	for used > 100 {
		// Trim 1 cent from largest gene above 2
		maxIdx := 0
		for i := 1; i < n; i++ {
			if cents[i] > cents[maxIdx] {
				maxIdx = i
			}
		}
		if cents[maxIdx] <= 1 {
			break
		}
		cents[maxIdx]--
		used--
	}
	for used < 100 {
		cents[0]++
		used++
	}
	// Sort descending cleanly
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if cents[j] > cents[i] {
				cents[i], cents[j] = cents[j], cents[i]
			}
		}
	}
	out := make([]float64, n)
	for i, c := range cents {
		out[i] = float64(c) / 100.0
	}
	return out
}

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
// RPGStats (clamped 0-20 baseline), full StatMath audit trail, BigFive, DISC, MBTI Type-2,
// 16 Extended Personality dimensions, and per-gene GeneContribution breakdown.
func ComputePsychometricsAndStats(
	ordered []Archetype,
	weights []models.ThinkerWeight,
	raceName string,
	rng *rand.Rand,
) (models.RPGStats, *models.StatMath, models.BigFive, models.DISC, models.MBTIType2, models.ExtendedPersonality, []models.GeneContribution) {
	blendedStats := map[string]float64{"INT": 0, "WIS": 0, "CHA": 0, "PER": 0, "END": 0, "WIL": 0, "EMP": 0}
	var oF, cF, eF, aF, nF float64
	var dF, iF, sF, dcF float64
	var enF, miF, naF, taF, idF float64
	var careF, fairF, loyF, authF, sancF, libF float64
	var nfcF, ihumF, sysF, ambF, aesF float64
	var machF, statF, altF, confF, tradF float64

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

		ex := arch.Extended
		careF += w * float64(ex.Care)
		fairF += w * float64(ex.Fairness)
		loyF += w * float64(ex.Loyalty)
		authF += w * float64(ex.Authority)
		sancF += w * float64(ex.Sanctity)
		libF += w * float64(ex.Liberty)
		nfcF += w * float64(ex.NeedForCognition)
		ihumF += w * float64(ex.IntellectualHumility)
		sysF += w * float64(ex.SystemsThinking)
		ambF += w * float64(ex.ToleranceForAmbiguity)
		aesF += w * float64(ex.AestheticSensitivity)
		machF += w * float64(ex.Machiavellianism)
		statF += w * float64(ex.StatusDrive)
		altF += w * float64(ex.Altruism)
		confF += w * float64(ex.ConflictAppetite)
		tradF += w * float64(ex.Traditionalism)

		breakdown = append(breakdown, models.GeneContribution{
			Name:         arch.Name,
			Pool:         arch.Pool,
			Domain:       arch.Domain,
			Cluster:      arch.Cluster,
			Era:          arch.Era,
			CorpusNote:   arch.CorpusNote,
			Weight:       w,
			CoreEthos:    arch.CoreEthos,
			Stats:        arch.Stats,
			BigFive:      arch.BigFive,
			DISC:         arch.DISC,
			MBTICode:     arch.MBTI.Code,
			Extended:     arch.Extended,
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
	ext := models.ExtendedPersonality{
		Care:                  jitter100(careF),
		Fairness:              jitter100(fairF),
		Loyalty:               jitter100(loyF),
		Authority:             jitter100(authF),
		Sanctity:              jitter100(sancF),
		Liberty:               jitter100(libF),
		NeedForCognition:      jitter100(nfcF),
		IntellectualHumility:  jitter100(ihumF),
		SystemsThinking:       jitter100(sysF),
		ToleranceForAmbiguity: jitter100(ambF),
		AestheticSensitivity:  jitter100(aesF),
		Machiavellianism:      jitter100(machF),
		StatusDrive:           jitter100(statF),
		Altruism:              jitter100(altF),
		ConflictAppetite:      jitter100(confF),
		Traditionalism:        jitter100(tradF),
	}

	return finalStats, statMath, bf, disc, mbti, ext, breakdown
}
