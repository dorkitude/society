package genome

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/self-governing-society/society/internal/models"
)

// DefaultGenesPerCitizen is the standard number of historical figure genes blended into every citizen.
const DefaultGenesPerCitizen = 10

//go:embed corpus_1000.json
var corpus1000JSON []byte

type rawCorpusFigure struct {
	Name       string                     `json:"name"`
	Pool       string                     `json:"pool"`
	Domain     string                     `json:"domain"`
	Cluster    string                     `json:"cluster"`
	Era        string                     `json:"era"`
	CorpusNote string                     `json:"corpus_note"`
	CoreEthos  string                     `json:"core_ethos"`
	VoiceCue   string                     `json:"voice_cue"`
	Stats      models.RPGStats            `json:"stats"`
	BigFive    models.BigFive             `json:"big_five"`
	DISC       struct {
		Dominance         int `json:"dominance"`
		Influence         int `json:"influence"`
		Steadiness        int `json:"steadiness"`
		Conscientiousness int `json:"conscientiousness"`
	} `json:"disc"`
	Ext models.ExtendedPersonality `json:"ext"`
}

// CorpusPool holds all 1,000 real historical figures loaded from embedded corpus_1000.json.
var CorpusPool []Archetype

// DomainPools groups the 1,000-figure corpus by domain key for balanced sampling and inspection.
var DomainPools = map[string][]Archetype{}

var archetypeByName = map[string]Archetype{}

// canonicalNameAliases maps shorter/legacy historical names to their exact canonical corpus_1000.json name.
var canonicalNameAliases = map[string]string{
	"seneca":                  "Seneca the Younger",
	"hypatia":                 "Hypatia of Alexandria",
	"nassim taleb":            "Nassim Nicholas Taleb",
	"emperor qin shi huang":   "Qin Shi Huang",
	"king leopold ii":         "King Leopold II of Belgium",
	"leopold ii":              "King Leopold II of Belgium",
	"cicero":                  "Marcus Tullius Cicero",
	"f.a. hayek":              "Friedrich Hayek",
	"friedrich von hayek":     "Friedrich Hayek",
	"machiavelli":             "Niccolò Machiavelli",
	"torquemada":              "Tomás de Torquemada",
	"dostoevsky":              "Fyodor Dostoevsky",
	"tolstoy":                 "Leo Tolstoy",
	"confucius":               "Confucius",
	"gandhi":                  "Mahatma Gandhi",
	"mlk":                     "Martin Luther King Jr.",
	"rbg":                     "Ruth Bader Ginsburg",
	"fdr":                     "Franklin D. Roosevelt",
	"jfk":                     "John F. Kennedy",
	"lbj":                     "Lyndon B. Johnson",
	"t.e. lawrence":           "T.E. Lawrence",
	"web du bois":             "W.E.B. Du Bois",
}

func init() {
	var raw []rawCorpusFigure
	if err := json.Unmarshal(corpus1000JSON, &raw); err != nil {
		panic(fmt.Sprintf("genome: failed to parse embedded corpus_1000.json: %v", err))
	}
	if len(raw) == 0 {
		panic("genome: embedded corpus_1000.json is empty")
	}

	CorpusPool = make([]Archetype, 0, len(raw))
	PhilosopherPool = make([]Archetype, 0, 600)
	EverydayPool = make([]Archetype, 0, 360)
	AntagonistPool = make([]Archetype, 0, 120)
	DomainPools = make(map[string][]Archetype, 12)
	archetypeByName = make(map[string]Archetype, len(raw)+32)

	for _, r := range raw {
		arch := hydrateArchetype(r)
		CorpusPool = append(CorpusPool, arch)
		DomainPools[arch.Domain] = append(DomainPools[arch.Domain], arch)
		archetypeByName[strings.ToLower(arch.Name)] = arch
		switch arch.Pool {
		case "antagonist":
			AntagonistPool = append(AntagonistPool, arch)
		case "everyday":
			EverydayPool = append(EverydayPool, arch)
		default:
			PhilosopherPool = append(PhilosopherPool, arch)
		}
	}
}

func hydrateArchetype(r rawCorpusFigure) Archetype {
	bf := r.BigFive
	ex := r.Ext
	disc := ClassifyDISC(r.DISC.Dominance, r.DISC.Influence, r.DISC.Steadiness, r.DISC.Conscientiousness)

	// Derive continuous MBTI Type-2 axes consistently from Big Five + Extended dimensions.
	energy := clampInt(bf.Extraversion, 5, 95)
	mind := clampInt(int(math.Round(float64(bf.Openness)*0.65+float64(ex.SystemsThinking)*0.20+float64(ex.AestheticSensitivity)*0.15)), 5, 95)
	nature := clampInt(int(math.Round(float64(100-bf.Agreeableness)*0.45+float64(ex.NeedForCognition)*0.30+float64(100-ex.Care)*0.25)), 5, 95)
	tactics := clampInt(int(math.Round(float64(bf.Conscientiousness)*0.65+float64(100-ex.ToleranceForAmbiguity)*0.20+float64(ex.Authority)*0.15)), 5, 95)
	identity := clampInt(int(math.Round(float64(100-bf.Neuroticism)*0.75+float64(r.Stats.WIL)*1.2)), 5, 95)
	mbti := ComputeMBTIType2(energy, mind, nature, tactics, identity)

	// Derive 10 civic trait sliders in [0,1] from ExtendedPersonality + BigFive + DISC.
	norm := func(v float64) float64 {
		if v < 0.02 {
			return 0.02
		}
		if v > 0.98 {
			return 0.98
		}
		return math.Round(v*100) / 100
	}
	sliders := models.TraitSliders{
		Individualism:        norm((float64(ex.Liberty)*0.55 + float64(100-ex.Loyalty)*0.25 + float64(100-ex.Authority)*0.20) / 100.0),
		Empiricism:           norm((float64(ex.NeedForCognition)*0.40 + float64(ex.SystemsThinking)*0.40 + float64(r.Stats.INT)*1.0) / 100.0),
		RiskTolerance:        norm((float64(ex.ToleranceForAmbiguity)*0.40 + float64(disc.Dominance)*0.30 + float64(100-ex.Traditionalism)*0.30) / 100.0),
		InstitutionalSkeptic: norm((float64(100-ex.Authority)*0.50 + float64(ex.Liberty)*0.30 + float64(ex.ConflictAppetite)*0.20) / 100.0),
		Pragmatism:           norm((float64(bf.Conscientiousness)*0.35 + float64(ex.SystemsThinking)*0.30 + float64(100-ex.Sanctity)*0.35) / 100.0),
		OpennessToRevision:   norm((float64(ex.IntellectualHumility)*0.55 + float64(bf.Openness)*0.30 + float64(ex.ToleranceForAmbiguity)*0.15) / 100.0),
		RhetoricalWarmth:     norm((float64(bf.Agreeableness)*0.40 + float64(ex.Care)*0.35 + float64(disc.Influence)*0.25) / 100.0),
		FiscalConservatism:   norm((float64(ex.Traditionalism)*0.35 + float64(bf.Conscientiousness)*0.35 + float64(100-ex.Altruism)*0.30) / 100.0),
		TimeHorizon:          norm((float64(ex.SystemsThinking)*0.45 + float64(bf.Conscientiousness)*0.35 + float64(r.Stats.WIS)*1.0) / 100.0),
		GuildLoyalty:         norm((float64(ex.Loyalty)*0.55 + float64(ex.Authority)*0.25 + float64(disc.Steadiness)*0.20) / 100.0),
	}

	affinity := models.RoleGeneral
	switch r.Domain {
	case "scientists_polymaths":
		affinity = models.RoleScientist
	case "economists_jurists":
		affinity = models.RoleEconomist
	case "historians_social", "essayists_satirists":
		affinity = models.RoleResearcher
	case "antagonists_schemers":
		affinity = models.RoleAuditor
	}

	return Archetype{
		Name:       r.Name,
		Pool:       r.Pool,
		Domain:     r.Domain,
		Cluster:    r.Cluster,
		Era:        r.Era,
		CorpusNote: r.CorpusNote,
		VoiceCue:   r.VoiceCue,
		CoreEthos:  r.CoreEthos,
		Sliders:    sliders,
		BigFive:    bf,
		DISC:       disc,
		MBTI:       mbti,
		Extended:   ex,
		Stats:      r.Stats,
		Affinity:   affinity,
	}
}

// LookupArchetype resolves any historical figure in the 1,000-figure corpus by exact name or alias.
func LookupArchetype(name string) (Archetype, bool) {
	k := strings.ToLower(strings.TrimSpace(name))
	if a, ok := archetypeByName[k]; ok {
		return a, true
	}
	if canon, ok := canonicalNameAliases[k]; ok {
		if a, ok2 := archetypeByName[strings.ToLower(canon)]; ok2 {
			return a, true
		}
	}
	return Archetype{}, false
}
