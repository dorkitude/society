package genome

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"github.com/self-governing-society/society/internal/models"
)

// findArchetypeByName resolves any figure in our 1,000-figure historical gene corpus.
func findArchetypeByName(name string) (Archetype, bool) {
	return LookupArchetype(name)
}

// RecombineLineages performs true ~50/50 Mendelian gene inheritance from two parents' lineages.
// Draws kA ~ Binomial(10, 0.5) weighted genes from Parent A and (10 - kA) weighted genes from Parent B,
// merges weights if both parents pass the same historical figure (homozygous reinforcement), and
// re-normalizes the child's weights to exact 1.00. Does NOT alter or inherit somatic stat buffs!
func RecombineLineages(parentALineage, parentBLineage []models.ThinkerWeight, rng *rand.Rand) ([]Archetype, []models.ThinkerWeight) {
	resolveParent := func(src []models.ThinkerWeight) ([]Archetype, []float64) {
		var archs []Archetype
		var ws []float64
		for _, lw := range src {
			if a, ok := LookupArchetype(lw.Name); ok {
				archs = append(archs, a)
				w := lw.Weight
				if w <= 0 {
					w = 0.05
				}
				ws = append(ws, w)
			}
		}
		return archs, ws
	}

	aArch, aW := resolveParent(parentALineage)
	bArch, bW := resolveParent(parentBLineage)

	// Draw kA ~ Binomial(DefaultGenesPerCitizen, 0.5) — naturally centered at 5/5 with genuine random spread!
	kA := 0
	for i := 0; i < DefaultGenesPerCitizen; i++ {
		if rng.IntN(2) == 0 {
			kA++
		}
	}
	if kA < 2 {
		kA = 2
	}
	if kA > DefaultGenesPerCitizen-2 {
		kA = DefaultGenesPerCitizen - 2
	}
	kB := DefaultGenesPerCitizen - kA

	// Weighted sampling without replacement from one parent's alleles.
	sampleK := func(archs []Archetype, ws []float64, k int) []struct {
		a Archetype
		w float64
	} {
		n := len(archs)
		if n == 0 || k <= 0 {
			return nil
		}
		used := make([]bool, n)
		var picked []struct {
			a Archetype
			w float64
		}
		for len(picked) < k && len(picked) < n {
			tot := 0.0
			for i := 0; i < n; i++ {
				if !used[i] {
					tot += ws[i]
				}
			}
			if tot <= 0 {
				break
			}
			r := rng.Float64() * tot
			acc := 0.0
			pickIdx := -1
			for i := 0; i < n; i++ {
				if used[i] {
					continue
				}
				acc += ws[i]
				if r <= acc {
					pickIdx = i
					break
				}
			}
			if pickIdx < 0 {
				for i := 0; i < n; i++ {
					if !used[i] {
						pickIdx = i
						break
					}
				}
			}
			used[pickIdx] = true
			// Small recombination weight jitter (0.80..1.20)
			jw := ws[pickIdx] * (0.80 + rng.Float64()*0.40)
			picked = append(picked, struct {
				a Archetype
				w float64
			}{archs[pickIdx], jw})
		}
		return picked
	}

	pickedA := sampleK(aArch, aW, kA)
	pickedB := sampleK(bArch, bW, kB)

	// Scale each parent's inherited alleles so Parent A contributes ~kA/10 and Parent B contributes ~kB/10!
	scaleGroup := func(grp []struct {
		a Archetype
		w float64
	}, targetShare float64) {
		sum := 0.0
		for _, g := range grp {
			sum += g.w
		}
		if sum <= 0 {
			return
		}
		for i := range grp {
			grp[i].w = (grp[i].w / sum) * targetShare
		}
	}
	shareA := float64(kA) / float64(DefaultGenesPerCitizen)
	shareB := float64(kB) / float64(DefaultGenesPerCitizen)
	scaleGroup(pickedA, shareA)
	scaleGroup(pickedB, shareB)

	combined := map[string]float64{}
	byName := map[string]Archetype{}
	for _, p := range append(pickedA, pickedB...) {
		combined[p.a.Name] += p.w
		byName[p.a.Name] = p.a
	}

	// If homozygous overlap reduced distinct gene count below 10, top up from remaining parental alleles first.
	if len(combined) < DefaultGenesPerCitizen {
		var leftovers []Archetype
		for _, a := range append(aArch, bArch...) {
			if _, exists := combined[a.Name]; !exists {
				leftovers = append(leftovers, a)
			}
		}
		rng.Shuffle(len(leftovers), func(i, j int) { leftovers[i], leftovers[j] = leftovers[j], leftovers[i] })
		for _, a := range leftovers {
			if len(combined) >= DefaultGenesPerCitizen {
				break
			}
			combined[a.Name] = 0.03 + rng.Float64()*0.03
			byName[a.Name] = a
		}
	}
	// Final fallback if parents themselves had fewer than 10 combined unique alleles (e.g. minimal unit tests).
	for len(combined) < DefaultGenesPerCitizen && len(CorpusPool) > 0 {
		cand := CorpusPool[rng.IntN(len(CorpusPool))]
		if _, exists := combined[cand.Name]; !exists {
			combined[cand.Name] = 0.03 + rng.Float64()*0.02
			byName[cand.Name] = cand
		}
	}

	// Sort descending and normalize cleanly to integer hundredths summing to exact 1.00.
	type pair struct {
		a Archetype
		w float64
	}
	arr := make([]pair, 0, len(combined))
	totW := 0.0
	for name, w := range combined {
		arr = append(arr, pair{byName[name], w})
		totW += w
	}
	sort.SliceStable(arr, func(i, j int) bool {
		if arr[i].w != arr[j].w {
			return arr[i].w > arr[j].w
		}
		return arr[i].a.Name < arr[j].a.Name
	})
	if len(arr) > DefaultGenesPerCitizen {
		arr = arr[:DefaultGenesPerCitizen]
		totW = 0
		for _, p := range arr {
			totW += p.w
		}
	}
	cents := make([]int, len(arr))
	usedCents := 0
	for i, p := range arr {
		c := int(math.Round((p.w / totW) * 100.0))
		if c < 1 {
			c = 1
		}
		cents[i] = c
		usedCents += c
	}
	for usedCents > 100 {
		maxI := 0
		for i := 1; i < len(cents); i++ {
			if cents[i] > cents[maxI] {
				maxI = i
			}
		}
		if cents[maxI] <= 1 {
			break
		}
		cents[maxI]--
		usedCents--
	}
	for usedCents < 100 && len(cents) > 0 {
		cents[0]++
		usedCents++
	}
	ordered := make([]Archetype, len(arr))
	lineage := make([]models.ThinkerWeight, len(arr))
	for i, p := range arr {
		ordered[i] = p.a
		lineage[i] = models.ThinkerWeight{
			Name:   p.a.Name,
			Weight: float64(cents[i]) / 100.0,
		}
	}
	return ordered, lineage
}

// MixGenomes performs PG, asexual Cradle-Wizard genetic recombination of two parent citizens
// to weave a brand-new child citizen. Genes inherit randomly ~50/50 from Parent A and Parent B
// (Binomial(10, 0.5)), and ALL child stats and personality dimensions derive STRICTLY from those
// inherited germline genes—parental stat potions/buffs NEVER alter germline genes or pass to children!
func MixGenomes(
	parentA, parentB models.Citizen,
	_ int, // deprecated somatic geneBoostTier — somatic parent stat buffs NEVER pass to offspring!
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

	// 1. Mendelian ~50/50 inheritance across both parents' 10-figure lineages.
	ordered, lineage := RecombineLineages(parentA.Genome.Lineage, parentB.Genome.Lineage, rng)

	// 2. Derive race (50/50 from either parent) and ALL sliders, stats, psychometrics, 16 extended dimensions,
	//    and 8 game traits PURELY from the child's inherited germline genes (zero Lamarckian stat inheritance!).
	raceName := parentA.Race
	if rng.IntN(2) == 1 && strings.TrimSpace(parentB.Race) != "" {
		raceName = parentB.Race
	}
	race := LookupRace(raceName)
	sliders := applyRaceNudge(blendSliders(ordered, lineage, rng), race.Nudge)
	stats, statMath, bigFive, disc, mbti, ext, breakdown := ComputePsychometricsAndStats(ordered, lineage, race.Name, rng)
	gameTraits := ComputeGameTraits(ordered, lineage, bigFive, disc, stats, sliders, ext, seed)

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
		Extended:      ext,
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
	cit.WorldviewMD = RenderFantasyWorldviewMD(race, prof, houseName, sliders)
	return cit
}

// ApplyGeneElixir permanently boosts the drinker's own somatic RPG stats (capped at mortal apex 20)
// without altering their germline historical genes (so these boosts do NOT pass on to children):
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
