package genome

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"

	"github.com/self-governing-society/society/internal/models"
)

// allArchetypePools returns every curated archetype across philosopher, everyday, and antagonist pools.
func findArchetypeByName(name string) (Archetype, bool) {
	for _, pool := range [][]Archetype{PhilosopherPool, EverydayPool, AntagonistPool} {
		for _, a := range pool {
			if strings.EqualFold(a.Name, name) {
				return a, true
			}
		}
	}
	return Archetype{}, false
}

// MixGenomes performs PG, asexual Cradle-Wizard genetic recombination of two parent citizens
// to weave a brand-new child citizen. It mixes lineages, sliders, RPG stats, psychometrics,
// game traits, race, surname, and House membership, and applies any Gene Maximization Elixir
// boost (tier 1..3) held by either parent!
func MixGenomes(
	parentA, parentB models.Citizen,
	geneBoostTier int,
	seed uint64,
	societyName, idPrefix string,
	nextSeq int,
	usedHandles map[string]bool,
	createdTick int64,
) models.Citizen {
	if societyName == "" {
		societyName = "the Republic"
	}
	if idPrefix == "" {
		idPrefix = "cit"
	}
	if seed == 0 {
		seed = uint64(createdTick+1)*0x9e3779b97f4a7c15 ^ uint64(nextSeq+17)
	}
	rng := rand.New(rand.NewPCG(seed, seed^0x517cc1b727220a95))

	// 1. Combine unique archetypes from both parents' lineages (picking 2..3 strands).
	seenArch := map[string]bool{}
	var candidates []Archetype
	for _, lw := range append(append([]models.ThinkerWeight{}, parentA.Genome.Lineage...), parentB.Genome.Lineage...) {
		if seenArch[lw.Name] {
			continue
		}
		if a, ok := findArchetypeByName(lw.Name); ok {
			seenArch[lw.Name] = true
			candidates = append(candidates, a)
		}
	}
	if len(candidates) < 2 {
		candidates = append(candidates, EverydayPool[rng.IntN(len(EverydayPool))], PhilosopherPool[rng.IntN(len(PhilosopherPool))])
	}
	rng.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
	pickN := 2
	if len(candidates) >= 3 && rng.Float64() < 0.45 {
		pickN = 3
	}
	chosen := candidates[:pickN]

	// Normalized lineage weights summing to 1.00
	rawW := make([]float64, len(chosen))
	sumW := 0.0
	for i := range chosen {
		w := 0.25 + rng.Float64()
		rawW[i] = w
		sumW += w
	}
	lineage := make([]models.ThinkerWeight, len(chosen))
	partial := 0.0
	for i, a := range chosen {
		var w float64
		if i == len(chosen)-1 {
			w = round2(1.0 - partial)
		} else {
			w = round2(rawW[i] / sumW)
			partial += w
		}
		lineage[i] = models.ThinkerWeight{Name: a.Name, Weight: w}
	}
	sort.SliceStable(lineage, func(i, j int) bool { return lineage[i].Weight > lineage[j].Weight })
	ordered := make([]Archetype, len(lineage))
	for i, lw := range lineage {
		for _, a := range chosen {
			if a.Name == lw.Name {
				ordered[i] = a
				break
			}
		}
	}

	// 2. Blend parental trait sliders with Mendelian jitter.
	blendF := func(a, b float64) float64 {
		alpha := 0.35 + rng.Float64()*0.30
		j := (rng.Float64() + rng.Float64() - 1.0) * 0.07
		return round2(clamp01(a*alpha + b*(1-alpha) + j))
	}
	sA, sB := parentA.Genome.Sliders, parentB.Genome.Sliders
	sliders := models.TraitSliders{
		Individualism:        blendF(sA.Individualism, sB.Individualism),
		Empiricism:           blendF(sA.Empiricism, sB.Empiricism),
		RiskTolerance:        blendF(sA.RiskTolerance, sB.RiskTolerance),
		InstitutionalSkeptic: blendF(sA.InstitutionalSkeptic, sB.InstitutionalSkeptic),
		Pragmatism:           blendF(sA.Pragmatism, sB.Pragmatism),
		OpennessToRevision:   blendF(sA.OpennessToRevision, sB.OpennessToRevision),
		RhetoricalWarmth:     blendF(sA.RhetoricalWarmth, sB.RhetoricalWarmth),
		FiscalConservatism:   blendF(sA.FiscalConservatism, sB.FiscalConservatism),
		TimeHorizon:          blendF(sA.TimeHorizon, sB.TimeHorizon),
		GuildLoyalty:         blendF(sA.GuildLoyalty, sB.GuildLoyalty),
	}

	// 3. Inherit race from either parent (50/50) and compute psychometrics + recombined RPG stats.
	raceName := parentA.Race
	if rng.IntN(2) == 1 && strings.TrimSpace(parentB.Race) != "" {
		raceName = parentB.Race
	}
	race := LookupRace(raceName)
	baseStats, statMath, bigFive, disc, mbti, breakdown := ComputePsychometricsAndStats(ordered, lineage, race.Name, rng)

	// Recombine parents' actual RPG stats (50% blended parents + 50% lineage derivation + variance + Gene Elixir boost!)
	mixStat := func(pa, pb, derived int) int {
		if pa <= 0 {
			pa = derived
		}
		if pb <= 0 {
			pb = derived
		}
		parentMid := (pa + pb + rng.IntN(2)) / 2
		val := (parentMid + derived + rng.IntN(2)) / 2
		val += rng.IntN(3) - 1 // -1..+1 Mendelian recombination variance
		if geneBoostTier > 0 {
			// Gene Maximization Elixir shifts offspring toward parental max + tier bonus!
			pMax := pa
			if pb > pMax {
				pMax = pb
			}
			if val < pMax {
				val = pMax
			}
			val += geneBoostTier
		}
		if val < 6 {
			val = 6
		}
		if val > 20 {
			val = 20
		}
		return val
	}
	stats := models.RPGStats{
		INT: mixStat(parentA.Genome.Stats.INT, parentB.Genome.Stats.INT, baseStats.INT),
		WIS: mixStat(parentA.Genome.Stats.WIS, parentB.Genome.Stats.WIS, baseStats.WIS),
		CHA: mixStat(parentA.Genome.Stats.CHA, parentB.Genome.Stats.CHA, baseStats.CHA),
		PER: mixStat(parentA.Genome.Stats.PER, parentB.Genome.Stats.PER, baseStats.PER),
		END: mixStat(parentA.Genome.Stats.END, parentB.Genome.Stats.END, baseStats.END),
		WIL: mixStat(parentA.Genome.Stats.WIL, parentB.Genome.Stats.WIL, baseStats.WIL),
		EMP: mixStat(parentA.Genome.Stats.EMP, parentB.Genome.Stats.EMP, baseStats.EMP),
	}
	if statMath != nil {
		statMath.Final = stats
	}

	gameTraits := ComputeGameTraits(ordered, lineage, bigFive, disc, stats, sliders, seed)

	// 4. Child inherits one parent's surname + fresh first name, House, and either a parent's profession (40%) or fresh calling (60%).
	surname := extractSurname(parentA.DisplayName)
	if rng.IntN(2) == 1 && extractSurname(parentB.DisplayName) != "" {
		surname = extractSurname(parentB.DisplayName)
	}
	if surname == "" {
		surname = civicLastNames[rng.IntN(len(civicLastNames))]
	}
	handle, displayName := makeChildIdentity(rng, surname, usedHandles)

	var prof ProfessionSpec
	if rng.Float64() < 0.25 && parentA.Profession != "" {
		prof = LookupProfession(parentA.Profession)
	} else if rng.Float64() < 0.25 && parentB.Profession != "" {
		prof = LookupProfession(parentB.Profession)
	} else {
		prof = pickWeightedProfession(rng)
	}

	houseID, houseName, estateTier := parentA.HouseID, parentA.HouseName, parentA.EstateTier
	if houseID == "" && parentB.HouseID != "" {
		houseID, houseName, estateTier = parentB.HouseID, parentB.HouseName, parentB.EstateTier
	}
	if houseName == "" {
		houseName = "Freeholder"
		estateTier = "freeholder"
	}
	var housePtr *HouseTemplate
	if ht, ok := LookupHouseTemplate(houseID); ok {
		hCopy := ht
		housePtr = &hCopy
	}

	defaultModel := parentA.Genome.ModelID
	if defaultModel == "" {
		defaultModel = "accounts/fireworks/models/glm-5p3-flash"
	}
	gender := PickGender(rng)
	voiceStyle := fmt.Sprintf("Primary cadence: %s Secondary inflection: %s", ordered[0].VoiceCue, ordered[min(1, len(ordered)-1)].VoiceCue)
	gen := models.Genome{
		Seed:          seed,
		Pool:          "mixed",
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
		ModelID:       defaultModel,
	}

	cit := models.Citizen{
		ID:          fmt.Sprintf("%s-%04d", idPrefix, nextSeq),
		Handle:      handle,
		DisplayName: displayName,
		Role:        prof.CivicRole,
		Race:        race.Name,
		HouseID:     houseID,
		HouseName:   houseName,
		EstateTier:  estateTier,
		Profession:  prof.Code,
		GuildName:   prof.GuildName,
		Status:      models.StatusActive,
		Genome:      gen,
		WorkingMemory: models.WorkingMemory{
			ActiveGoals: []string{
				fmt.Sprintf("Grow up proud of your parents %s and %s", parentA.DisplayName, parentB.DisplayName),
				"Master your craft, make friends, and flourish in the republic",
			},
			OpenCruxLocks: map[string]string{},
			RecentNotes:   []string{fmt.Sprintf("Woven by Archmage Veridian of the Silver Loom from the essences of %s and %s on Day %d.", parentA.DisplayName, parentB.DisplayName, createdTick)},
		},
		CreatedTick: createdTick,
		UpdatedTick: createdTick,
	}
	cit.SoulMD = RenderFantasySoulMD(cit, race, prof, housePtr, ordered, lineage, societyName)
	if geneBoostTier > 0 {
		cit.SoulMD += fmt.Sprintf("\n\n## Cradle-Loom Blessing\nYou were woven by Archmage Veridian with a Tier-%d Gene Maximization Blessing from your parents %s and %s, endowing you with heightened natural talent.\n", geneBoostTier, parentA.DisplayName, parentB.DisplayName)
	}
	cit.WorldviewMD = RenderFantasyWorldviewMD(race, prof, houseName, sliders)
	return cit
}

// ApplyGeneElixir permanently maximizes RPG stats (capped at mortal apex 20) according to elixir tier:
//   - tier 1 (Focus, Ł220): +1 to highest/focus stat (or lowest if already 20)
//   - tier 2 (Apex, Ł450): +1 to top 3 stats below 20
//   - tier 3 (Paragon, Ł850): +2 to top 4 stats below 20 and +1 to the remaining 3 stats
func ApplyGeneElixir(g models.Genome, tier int) (models.Genome, string) {
	type statPtr struct {
		name string
		ptr  *int
	}
	ptrs := []statPtr{
		{"INT", &g.Stats.INT},
		{"WIS", &g.Stats.WIS},
		{"CHA", &g.Stats.CHA},
		{"PER", &g.Stats.PER},
		{"END", &g.Stats.END},
		{"WIL", &g.Stats.WIL},
		{"EMP", &g.Stats.EMP},
	}
	for _, p := range ptrs {
		if *p.ptr <= 0 {
			*p.ptr = 10
		}
	}
	// Sort descending by current stat so maximization sharpens strengths first, skipping already-20 stats.
	sort.SliceStable(ptrs, func(i, j int) bool { return *ptrs[i].ptr > *ptrs[j].ptr })
	bump := func(p statPtr, delta int) string {
		old := *p.ptr
		nv := old + delta
		if nv > 20 {
			nv = 20
		}
		*p.ptr = nv
		if nv > old {
			return fmt.Sprintf("%s %d->%d", p.name, old, nv)
		}
		return ""
	}

	var changes []string
	switch {
	case tier >= 3:
		boostedTop := 0
		for _, p := range ptrs {
			d := 1
			if boostedTop < 4 && *p.ptr < 20 {
				d = 2
				boostedTop++
			}
			if s := bump(p, d); s != "" {
				changes = append(changes, s)
			}
		}
	case tier == 2:
		cnt := 0
		for _, p := range ptrs {
			if *p.ptr < 20 && cnt < 3 {
				if s := bump(p, 1); s != "" {
					changes = append(changes, s)
					cnt++
				}
			}
		}
	default:
		for _, p := range ptrs {
			if *p.ptr < 20 {
				if s := bump(p, 1); s != "" {
					changes = append(changes, s)
					break
				}
			}
		}
	}
	if g.StatMath != nil {
		g.StatMath.Final = g.Stats
	}
	if len(changes) == 0 {
		return g, "All stats already at Mortal Apex (20); Cradle-Loom hereditary blessing charged!"
	}
	return g, strings.Join(changes, ", ")
}

func extractSurname(displayName string) string {
	parts := strings.Fields(strings.TrimSpace(displayName))
	if len(parts) < 2 {
		return ""
	}
	return parts[len(parts)-1]
}

func makeChildIdentity(rng *rand.Rand, surname string, used map[string]bool) (string, string) {
	if used == nil {
		used = map[string]bool{}
	}
	for attempt := 0; attempt < 100; attempt++ {
		first := civicFirstNames[rng.IntN(len(civicFirstNames))]
		handle := strings.ToLower(first + "-" + surname)
		if !used[handle] {
			used[handle] = true
			return handle, first + " " + surname
		}
	}
	first := civicFirstNames[rng.IntN(len(civicFirstNames))]
	for suffix := 2; ; suffix++ {
		handle := fmt.Sprintf("%s-%s-%d", strings.ToLower(first), strings.ToLower(surname), suffix)
		if !used[handle] {
			used[handle] = true
			return handle, fmt.Sprintf("%s %s %d", first, surname, suffix)
		}
	}
}
