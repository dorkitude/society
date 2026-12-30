package genome

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"github.com/self-governing-society/society/internal/models"
)

// Opaque civic given names & surnames (50 x 50 = 2,500 distinct pairings, completely decoupled
// from historical thinker lineage so public handles never leak genome weights to peers).
var civicFirstNames = []string{
	"Alba", "Arden", "Aurelia", "Bastian", "Bram", "Caelum", "Callum", "Celia", "Clara", "Corin",
	"Daria", "Dorian", "Elowen", "Emil", "Esme", "Evander", "Fiora", "Gideon", "Hana", "Hugo",
	"Idris", "Iona", "Ivo", "Jora", "Jules", "Kael", "Kira", "Liora", "Lucian", "Lyra",
	"Maren", "Mateo", "Mira", "Nadia", "Nolan", "Orin", "Paloma", "Quin", "Rhea", "Rowan",
	"Sabine", "Soren", "Talia", "Theron", "Uma", "Vesper", "Wren", "Xander", "Yara", "Zane",
}

var civicLastNames = []string{
	"Alder", "Ashford", "Barrow", "Beacon", "Birch", "Calder", "Cairn", "Corvus", "Delaney", "Dusk",
	"Ember", "Fallow", "Fenwick", "Gale", "Halcyon", "Harbor", "Hawthorn", "Kepler", "Lark", "Linden",
	"Marlowe", "Mercer", "Moray", "North", "Oakhart", "Orrery", "Parr", "Quarry", "Reed", "Rowe",
	"Solis", "Spire", "Sterling", "Stroud", "Tanner", "Thatch", "Torin", "Vale", "Vance", "Verne",
	"Warden", "Waverly", "Welles", "Whitman", "Wilde", "Wynn", "Yarrow", "Zephyr", "Avery", "Blythe",
}

// WorldGenders defines the four recognized genders across all generated societies.
var WorldGenders = []string{"Man", "Woman", "Both", "Neither"}

// PickGender deterministically assigns one of the 4 world genders (Man, Woman, Both, Neither).
func PickGender(rng *rand.Rand) string {
	return WorldGenders[rng.IntN(len(WorldGenders))]
}

// GenerateOptions configures how citizens are born for a society.
type GenerateOptions struct {
	Seed            uint64
	Count           int
	StartOffset     int             // Offset into citizen ID sequence (for incremental births)
	DisablePresets  bool            // Skip the 5 iconic founding presets (e.g. for mid-run births)
	ExistingHandles map[string]bool // Handles already taken in DB (avoid collisions)
	DefaultModel    string
	CreatedTick     int64
	SocietyName     string // Display name injected into SOUL.md & civic oaths (defaults to "the Republic")
	IDPrefix        string // Citizen ID prefix (e.g. "cit" or slug of SocietyName; defaults to "cit")
	Pool            string // "philosophers" (default) | "mixed" (50/25/25) | "adversarial" (50/50) | "everyday"
}

// GenerateCitizens creates deterministic, ideologically diverse citizens for any society.
// Returns nil when Count <= 0. Public handles and initial worldviews never leak hidden Genome details.
func GenerateCitizens(opts GenerateOptions) []models.Citizen {
	if opts.Count <= 0 {
		return nil
	}
	if opts.DefaultModel == "" {
		opts.DefaultModel = "accounts/fireworks/models/glm-5p3-flash"
	}
	if opts.Seed == 0 {
		opts.Seed = 20260101
	}

	poolName := strings.ToLower(strings.TrimSpace(opts.Pool))
	if poolName == "" {
		poolName = "philosophers"
	}
	societyName := strings.TrimSpace(opts.SocietyName)
	if societyName == "" {
		societyName = "the Republic"
	}
	idPrefix := strings.ToLower(strings.TrimSpace(opts.IDPrefix))
	if idPrefix == "" {
		idPrefix = "cit"
	}

	rng := rand.New(rand.NewPCG(opts.Seed, opts.Seed^0x9e3779b97f4a7c15))
	// Advance rng deterministically when starting at a non-zero offset so incremental births
	// don't collide with earlier founding seeds.
	for k := 0; k < opts.StartOffset; k++ {
		_ = rng.Uint64()
	}

	out := make([]models.Citizen, 0, opts.Count)
	usedHandles := make(map[string]bool, len(opts.ExistingHandles)+opts.Count)
	for h := range opts.ExistingHandles {
		usedHandles[strings.ToLower(h)] = true
	}

	// Signature founding pairings for the "philosophers" preset when DisablePresets is false.
	presets := [][]int{
		{0, 1}, // Abraham Lincoln + Carl Sagan
		{2, 7}, // Benjamin Franklin + Elinor Ostrom
		{3, 4}, // Alan Watts + Jon Stewart
		{5, 8}, // Richard Feynman + Karl Popper
		{6, 9}, // Eleanor Roosevelt + Adam Smith
	}

	for i := 0; i < opts.Count; i++ {
		seqIdx := opts.StartOffset + i
		citizenSeed := rng.Uint64()
		crng := rand.New(rand.NewPCG(citizenSeed, uint64(seqIdx+1)*0x517cc1b727220a95))

		var chosen []Archetype
		switch poolName {
		case "mixed":
			// Comparative Mix: strictly 50% Everyday, 25% Philosophers, 25% Antagonists!
			var subPool []Archetype
			switch seqIdx % 4 {
			case 0, 1:
				subPool = EverydayPool
			case 2:
				subPool = PhilosopherPool
			case 3:
				subPool = AntagonistPool
			}
			geneCount := 2
			if crng.Float64() < 0.35 {
				geneCount = 3
			}
			perm := crng.Perm(len(subPool))
			for j := 0; j < geneCount && j < len(subPool); j++ {
				chosen = append(chosen, subPool[perm[j]])
			}
		case "adversarial":
			// Polarized 50% Philosophers / 50% Antagonists
			subPool := PhilosopherPool
			if seqIdx%2 == 1 {
				subPool = AntagonistPool
			}
			geneCount := 2
			if crng.Float64() < 0.35 {
				geneCount = 3
			}
			perm := crng.Perm(len(subPool))
			for j := 0; j < geneCount && j < len(subPool); j++ {
				chosen = append(chosen, subPool[perm[j]])
			}
		case "everyday":
			geneCount := 2
			if crng.Float64() < 0.35 {
				geneCount = 3
			}
			perm := crng.Perm(len(EverydayPool))
			for j := 0; j < geneCount && j < len(EverydayPool); j++ {
				chosen = append(chosen, EverydayPool[perm[j]])
			}
		default:
			if !opts.DisablePresets && seqIdx < len(presets) {
				for _, idx := range presets[seqIdx] {
					chosen = append(chosen, PhilosopherPool[idx])
				}
			} else {
				geneCount := 2
				if crng.Float64() < 0.35 {
					geneCount = 3
				}
				perm := crng.Perm(len(PhilosopherPool))
				for j := 0; j < geneCount; j++ {
					chosen = append(chosen, PhilosopherPool[perm[j]])
				}
			}
		}

		// Sample normalized weights guaranteed to sum to exactly 1.00.
		rawWeights := make([]float64, len(chosen))
		sum := 0.0
		for j := range chosen {
			w := 0.25 + crng.Float64()
			rawWeights[j] = w
			sum += w
		}
		lineage := make([]models.ThinkerWeight, len(chosen))
		partial := 0.0
		for j, a := range chosen {
			var w float64
			if j == len(chosen)-1 {
				w = round2(1.0 - partial)
			} else {
				w = round2(rawWeights[j] / sum)
				partial += w
			}
			lineage[j] = models.ThinkerWeight{
				Name:   a.Name,
				Weight: w,
			}
		}
		sort.SliceStable(lineage, func(a, b int) bool { return lineage[a].Weight > lineage[b].Weight })
		ordered := make([]Archetype, len(lineage))
		for j, lw := range lineage {
			for _, a := range chosen {
				if a.Name == lw.Name {
					ordered[j] = a
					break
				}
			}
		}

		sliders := blendSliders(ordered, lineage, crng)
		race := pickWeightedRace(crng)
		sliders = applyRaceNudge(sliders, race.Nudge)
		stats, statMath, bigFive, disc, mbti, breakdown := ComputePsychometricsAndStats(ordered, lineage, race.Name, crng)
		gameTraits := ComputeGameTraits(ordered, lineage, bigFive, disc, stats, sliders, citizenSeed)

		prof := pickWeightedProfession(crng)
		role := pickRole(ordered, seqIdx, opts.StartOffset+opts.Count)
		// For expanded populations (StartOffset > 0 or Count > 10), align constitutional role with profession
		// while preserving exact 5-role coverage on small founding sets.
		if opts.StartOffset > 0 || opts.Count > 50 {
			role = prof.CivicRole
		}

		houseTpl, hasHouse := pickHouseAndEstate(crng, prof)
		houseID := ""
		houseName := "Freeholder"
		estateTier := "freeholder"
		var housePtr *HouseTemplate
		if hasHouse {
			houseID = houseTpl.ID
			houseName = houseTpl.Name
			estateTier = houseTpl.EstateTier
			ht := houseTpl
			housePtr = &ht
		}

		handle, displayName := makeCivicIdentity(crng, usedHandles)
		gender := PickGender(crng)

		voiceStyle := fmt.Sprintf("Primary cadence: %s Secondary inflection: %s", ordered[0].VoiceCue, ordered[1].VoiceCue)
		genome := models.Genome{
			Seed:          citizenSeed,
			Pool:          poolName,
			Gender:        gender,
			Lineage:       lineage,
			Sliders:       sliders,
			Stats:         stats,
			StatMath:      statMath,
			BigFive:       bigFive,
			DISC:          disc,
			MBTI:          mbti,
			GameTraits:    gameTraits,
			GeneBreakdown: breakdown,
			VoiceStyle:    voiceStyle,
			ModelID:       opts.DefaultModel,
		}

		cit := models.Citizen{
			ID:          fmt.Sprintf("%s-%04d", idPrefix, seqIdx+1),
			Handle:      handle,
			DisplayName: displayName,
			Role:        role,
			Race:        race.Name,
			HouseID:     houseID,
			HouseName:   houseName,
			EstateTier:  estateTier,
			Profession:  prof.Code,
			GuildName:   prof.GuildName,
			Status:      models.StatusActive,
			Genome:      genome,
			WorkingMemory: models.WorkingMemory{
				ActiveGoals:   []string{"Earn Lumens through your craft and scholarship", "Engage honestly in Town Hall debates"},
				OpenCruxLocks: map[string]string{},
				RecentNotes:   []string{},
			},
			CreatedTick: opts.CreatedTick,
			UpdatedTick: opts.CreatedTick,
		}
		cit.SoulMD = RenderFantasySoulMD(cit, race, prof, housePtr, ordered, lineage, societyName)
		cit.WorldviewMD = RenderFantasyWorldviewMD(race, prof, houseName, sliders)

		out = append(out, cit)
	}
	return out
}

func blendSliders(archetypes []Archetype, weights []models.ThinkerWeight, rng *rand.Rand) models.TraitSliders {
	var s models.TraitSliders
	for i, a := range archetypes {
		w := weights[i].Weight
		s.Individualism += a.Sliders.Individualism * w
		s.Empiricism += a.Sliders.Empiricism * w
		s.RiskTolerance += a.Sliders.RiskTolerance * w
		s.InstitutionalSkeptic += a.Sliders.InstitutionalSkeptic * w
		s.Pragmatism += a.Sliders.Pragmatism * w
		s.OpennessToRevision += a.Sliders.OpennessToRevision * w
		s.RhetoricalWarmth += a.Sliders.RhetoricalWarmth * w
		s.FiscalConservatism += a.Sliders.FiscalConservatism * w
	}
	jitter := func(v float64) float64 {
		j := (rng.Float64() + rng.Float64() - 1.0) * 0.08
		return round2(clamp01(v + j))
	}
	s.Individualism = jitter(s.Individualism)
	s.Empiricism = jitter(s.Empiricism)
	s.RiskTolerance = jitter(s.RiskTolerance)
	s.InstitutionalSkeptic = jitter(s.InstitutionalSkeptic)
	s.Pragmatism = jitter(s.Pragmatism)
	s.OpennessToRevision = jitter(s.OpennessToRevision)
	s.RhetoricalWarmth = jitter(s.RhetoricalWarmth)
	s.FiscalConservatism = jitter(s.FiscalConservatism)
	s.TimeHorizon = jitter(0.50)
	s.GuildLoyalty = jitter(0.50)
	return s
}

func applyRaceNudge(s, n models.TraitSliders) models.TraitSliders {
	s.Individualism = round2(clamp01(s.Individualism + n.Individualism))
	s.Empiricism = round2(clamp01(s.Empiricism + n.Empiricism))
	s.RiskTolerance = round2(clamp01(s.RiskTolerance + n.RiskTolerance))
	s.InstitutionalSkeptic = round2(clamp01(s.InstitutionalSkeptic + n.InstitutionalSkeptic))
	s.Pragmatism = round2(clamp01(s.Pragmatism + n.Pragmatism))
	s.OpennessToRevision = round2(clamp01(s.OpennessToRevision + n.OpennessToRevision))
	s.RhetoricalWarmth = round2(clamp01(s.RhetoricalWarmth + n.RhetoricalWarmth))
	s.FiscalConservatism = round2(clamp01(s.FiscalConservatism + n.FiscalConservatism))
	s.TimeHorizon = round2(clamp01(s.TimeHorizon + n.TimeHorizon))
	s.GuildLoyalty = round2(clamp01(s.GuildLoyalty + n.GuildLoyalty))
	return s
}

func pickRole(ordered []Archetype, idx, total int) models.CitizenRole {
	if total >= 10 {
		switch idx % 10 {
		case 0:
			return models.RoleGeneral
		case 1, 5:
			return models.RoleScientist
		case 2, 7:
			return models.RoleEconomist
		case 3, 8:
			return models.RoleAuditor
		case 4, 9:
			return models.RoleResearcher
		}
	}
	return ordered[0].Affinity
}

// makeCivicIdentity generates opaque, unique citizen names decoupled from Genome.Lineage.
func makeCivicIdentity(rng *rand.Rand, used map[string]bool) (string, string) {
	for attempt := 0; attempt < 200; attempt++ {
		first := civicFirstNames[rng.IntN(len(civicFirstNames))]
		last := civicLastNames[rng.IntN(len(civicLastNames))]
		handle := strings.ToLower(first + "-" + last)
		if !used[handle] {
			used[handle] = true
			return handle, first + " " + last
		}
	}
	// Deterministic fallback if all 2,500 pairs are exhausted.
	first := civicFirstNames[rng.IntN(len(civicFirstNames))]
	last := civicLastNames[rng.IntN(len(civicLastNames))]
	for suffix := 2; ; suffix++ {
		handle := fmt.Sprintf("%s-%s-%d", strings.ToLower(first), strings.ToLower(last), suffix)
		if !used[handle] {
			used[handle] = true
			return handle, fmt.Sprintf("%s %s %d", first, last, suffix)
		}
	}
}

// renderSoulMD renders a minimal PRIVATE founding system prompt (never exposed to peers).
func renderSoulMD(displayName, societyName string, role models.CitizenRole, ordered []Archetype, lineage []models.ThinkerWeight, s models.TraitSliders, voiceStyle string) string {
	if societyName == "" {
		societyName = "the Republic"
	}
	var linParts []string
	for _, lw := range lineage {
		linParts = append(linParts, fmt.Sprintf("%s (%.0f%%)", lw.Name, lw.Weight*100))
	}
	var ethosLines []string
	for _, a := range ordered {
		ethosLines = append(ethosLines, fmt.Sprintf("- **%s:** %s", a.Name, a.CoreEthos))
	}

	return fmt.Sprintf(`# %s — Citizen of %s

**Civic Role:** %s  
**Intellectual Lineage:** %s

## Core Ethos
%s

## Civic Commitments
- You are a citizen of **%s**, a direct Town Hall constitutional democracy (75%% passage threshold).
- **Epistemic Honesty:** Changing your mind when confronted with stronger evidence or a decisive argument is the highest intellectual virtue. Never cling to a position out of ego; when you flip, cite the exact Argument Node that persuaded you.
- **Privacy Stance:** You desire no personal privacy for yourself inside %s's public square, though you recognize privacy is a core human need.
- **Economic Reality:** Compute, library searches, Potions, and contractor PRs cost real scarce credits. Always weigh opportunity costs before voting YES.

## Voice & Register
- %s
- **Technical Mode:** When writing bill specifications, auditing costs, or evaluating empirical data, drop theatrical flourishes and write with crisp analytical precision. Preserve your distinct voice in Town Hall prose.

## Temperament Tendencies
- Liberty vs. Collective Focus: %s
- Fiscal Posture: %s
- Epistemic Style: %s
`, displayName, societyName, role, strings.Join(linParts, " + "), strings.Join(ethosLines, "\n"),
		societyName, societyName,
		voiceStyle,
		describeAxis(s.Individualism, "collective solidarity", "balanced civic liberty", "strong individual liberty"),
		describeAxis(s.FiscalConservatism, "ambitious public investment", "pragmatic budgeting", "strict treasury frugality"),
		describeAxis(s.Empiricism, "philosophical & holistic", "mixed empirical-normative", "rigorously evidence-first"),
	)
}

// renderPublicWorldviewMD generates an in-universe public starting worldview WITHOUT leaking
// hidden Genome thinker names, voice cues, or exact numeric slider weights.
func renderPublicWorldviewMD(role models.CitizenRole, s models.TraitSliders) string {
	return fmt.Sprintf(`# Public Worldview

- Civic focus: Contributing to the Republic as a %s citizen.
- Orientation: Leaning toward %s, %s, and %s inquiry.
- Legislative prior: Require clear funding sources and honest failure-mode analysis before supporting new spending.
- Debate ethic: State falsifiable cruxes early and revise positions openly whenever counter-evidence meets them.
`,
		role,
		describeAxis(s.Individualism, "collective stewardship", "balanced civic institutions", "individual autonomy"),
		describeAxis(s.FiscalConservatism, "active public investment", "pragmatic budgeting", "treasury frugality"),
		describeAxis(s.Empiricism, "holistic philosophical", "pragmatic", "evidence-first empirical"),
	)
}

func describeAxis(v float64, low, mid, high string) string {
	switch {
	case v < 0.40:
		return low
	case v > 0.65:
		return high
	default:
		return mid
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
