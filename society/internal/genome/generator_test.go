package genome_test

import (
	"math"
	"strings"
	"testing"

	"github.com/self-governing-society/society/internal/genome"
	"github.com/self-governing-society/society/internal/models"
)

func TestGenerateCitizensDeterminismScaleAndIncrementalBirth(t *testing.T) {
	// Count == 0 returns nil (no accidental 50-citizen birth).
	if got := genome.GenerateCitizens(genome.GenerateOptions{Seed: 1, Count: 0}); len(got) != 0 {
		t.Fatalf("expected nil/empty for Count=0, got %d", len(got))
	}

	a := genome.GenerateCitizens(genome.GenerateOptions{Seed: 12345, Count: 50, SocietyName: "Solaria", IDPrefix: "sol"})
	b := genome.GenerateCitizens(genome.GenerateOptions{Seed: 12345, Count: 50, SocietyName: "Solaria", IDPrefix: "sol"})
	if len(a) != 50 {
		t.Fatalf("expected 50 citizens, got %d", len(a))
	}

	seenHandles := map[string]bool{}
	roles := map[models.CitizenRole]int{}
	for i := range a {
		if a[i].Handle != b[i].Handle || a[i].Genome.Seed != b[i].Genome.Seed {
			t.Fatalf("non-deterministic generation at index %d", i)
		}
		if seenHandles[a[i].Handle] {
			t.Fatalf("duplicate handle %q", a[i].Handle)
		}
		seenHandles[a[i].Handle] = true
		roles[a[i].Role]++

		// Lineage weights must sum to 1.00.
		sum := 0.0
		for _, lw := range a[i].Genome.Lineage {
			sum += lw.Weight
		}
		if math.Abs(sum-1.0) > 1e-9 {
			t.Fatalf("citizen %s lineage weights sum to %.4f, expected 1.00", a[i].ID, sum)
		}

		// Anti-cosplay guardrail in private SoulMD.
		if !strings.Contains(a[i].SoulMD, "Technical Mode") {
			t.Fatalf("expected Technical Mode guardrail in soul.md for %s", a[i].Handle)
		}
		// Public handle & worldview MUST NOT leak thinker names.
		for _, lw := range a[i].Genome.Lineage {
			if strings.Contains(a[i].WorldviewMD, lw.Name) {
				t.Fatalf("public worldview leaked thinker %q", lw.Name)
			}
		}
	}

	// Verify iconic Lincoln+Sagan founder is present in private Genome lineage and Values-based SoulMD (without Earth-name labels).
	if len(a[0].Genome.Lineage) < 2 || a[0].Genome.Lineage[0].Name != "Carl Sagan" && a[0].Genome.Lineage[1].Name != "Carl Sagan" {
		t.Fatalf("expected citizen 0 genome lineage to include Carl Sagan, got %+v", a[0].Genome.Lineage)
	}
	if !strings.Contains(a[0].SoulMD, "## What I Value") || !strings.Contains(a[0].SoulMD, "## My Red Lines") {
		t.Fatalf("expected citizen 0 private soul to state explicit values and red lines, got %s", a[0].SoulMD)
	}
	if !strings.Contains(a[0].SoulMD, "## My Attributes & Capabilities") || !strings.Contains(a[0].SoulMD, "## My Personality Profile (MBTI Type-2") || !strings.Contains(a[0].SoulMD, "Overcap Buff Potential") {
		t.Fatalf("expected citizen 0 soul to include procedural stats, rubric, overcap buffs, and MBTI/DISC/Big Five, got %s", a[0].SoulMD)
	}
	if a[0].Genome.Stats.INT <= 0 || a[0].Genome.Stats.INT > 20 || a[0].Genome.MBTI.Code == "" || a[0].Genome.DISC.Primary == "" || len(a[0].Genome.GeneBreakdown) < 2 {
		t.Fatalf("expected full psychometric & stat math breakdown on genome, got %+v", a[0].Genome)
	}

	// Verify 1,000-figure historical gene corpus & 10-gene stock citizens + mixed 50/25/25 generation
	if len(genome.AllGenePool()) != 1000 {
		t.Fatalf("expected 1,000 historical figures in gene corpus, got %d", len(genome.AllGenePool()))
	}
	if len(a[0].Genome.Lineage) != genome.DefaultGenesPerCitizen {
		t.Fatalf("expected %d genes on stock citizen, got %d", genome.DefaultGenesPerCitizen, len(a[0].Genome.Lineage))
	}
	if a[0].Genome.Extended.Liberty == 0 && a[0].Genome.Extended.SystemsThinking == 0 {
		t.Fatalf("expected 16 extended personality dimensions populated, got %+v", a[0].Genome.Extended)
	}
	mixed := genome.GenerateCitizens(genome.GenerateOptions{Seed: 666, Count: 20, Pool: "mixed", SocietyName: "TestRealm", IDPrefix: "tr", DisablePresets: true})
	if len(mixed) != 20 {
		t.Fatalf("expected 20 mixed citizens, got %d", len(mixed))
	}
	poolCounts := map[string]int{}
	for _, mc := range mixed {
		if mc.Genome.Pool != "mixed" || len(mc.Genome.Lineage) != genome.DefaultGenesPerCitizen || len(mc.Genome.GeneBreakdown) != genome.DefaultGenesPerCitizen {
			t.Fatalf("expected valid 10-gene mixed citizen, got len=%d", len(mc.Genome.Lineage))
		}
		poolCounts[mc.Genome.GeneBreakdown[0].Pool]++
	}
	if poolCounts["everyday"] != 10 || poolCounts["philosopher"] != 5 || poolCounts["antagonist"] != 5 {
		t.Fatalf("expected exact 50/25/25 mixed pool (10 everyday / 5 philosopher / 5 antagonist), got %+v", poolCounts)
	}

	// Verify all 5 civic roles are populated.
	for _, r := range []models.CitizenRole{models.RoleGeneral, models.RoleScientist, models.RoleResearcher, models.RoleAuditor, models.RoleEconomist} {
		if roles[r] == 0 {
			t.Fatalf("expected non-zero count for role %s", r)
		}
	}

	// Verify incremental citizen birth at StartOffset=50 produces unique ID & handle without colliding.
	newborn := genome.GenerateCitizens(genome.GenerateOptions{
		Seed:            12345,
		Count:           3,
		StartOffset:     50,
		DisablePresets:  true,
		ExistingHandles: seenHandles,
		CreatedTick:     120,
		IDPrefix:        "sol",
	})
	if len(newborn) != 3 || newborn[0].ID != "sol-0051" {
		t.Fatalf("unexpected incremental newborn: %+v", newborn)
	}
	for _, nb := range newborn {
		if seenHandles[nb.Handle] {
			t.Fatalf("newborn handle %q collided with existing handles", nb.Handle)
		}
	}

	// Verify 1,000-citizen scale produces 1,000 unique, non-numbered opaque handles.
	thousand := genome.GenerateCitizens(genome.GenerateOptions{Seed: 999, Count: 1000})
	if len(thousand) != 1000 {
		t.Fatalf("expected 1000 citizens, got %d", len(thousand))
	}
	h1000 := map[string]bool{}
	for _, c := range thousand {
		if h1000[c.Handle] {
			t.Fatalf("duplicate handle at 1000 scale: %s", c.Handle)
		}
		h1000[c.Handle] = true
	}
}

func TestMendelian5050InheritanceAndNoLamarckianStatPassing(t *testing.T) {
	parents := genome.GenerateCitizens(genome.GenerateOptions{Seed: 777, Count: 2, Pool: "mixed", DisablePresets: true})
	pA, pB := parents[0], parents[1]
	aGenes := map[string]bool{}
	for _, lw := range pA.Genome.Lineage {
		aGenes[lw.Name] = true
	}
	bGenes := map[string]bool{}
	for _, lw := range pB.Genome.Lineage {
		bGenes[lw.Name] = true
	}

	// Across 60 births, inherited share from Parent A should average near 50% (0.40..0.60) and every child should have 10 genes summing to 1.00.
	totalShareA := 0.0
	for k := 1; k <= 60; k++ {
		child := genome.MixGenomes(pA, pB, 0, uint64(1000+k), "TestRealm", "tr", k+10, map[string]bool{}, 10)
		if len(child.Genome.Lineage) != genome.DefaultGenesPerCitizen {
			t.Fatalf("child %d expected 10 genes, got %d", k, len(child.Genome.Lineage))
		}
		sum := 0.0
		shareA := 0.0
		for _, lw := range child.Genome.Lineage {
			sum += lw.Weight
			if aGenes[lw.Name] && !bGenes[lw.Name] {
				shareA += lw.Weight
			} else if aGenes[lw.Name] && bGenes[lw.Name] {
				shareA += lw.Weight * 0.5
			}
		}
		if math.Abs(sum-1.0) > 1e-6 {
			t.Fatalf("child %d weights sum to %.4f, expected 1.00", k, sum)
		}
		totalShareA += shareA
	}
	meanA := totalShareA / 60.0
	if meanA < 0.40 || meanA > 0.60 {
		t.Fatalf("expected ~50/50 Mendelian inheritance across 60 births, got mean Parent-A share %.3f", meanA)
	}

	// ZERO Lamarckian inheritance: buffing BOTH parents' somatic stats to 20/20 + geneBoostTier=3
	// MUST produce IDENTICAL child stats & genes for the same seed!
	pABuffed := pA
	pBBuffed := pB
	pABuffed.Genome.Stats = models.RPGStats{INT: 20, WIS: 20, CHA: 20, PER: 20, END: 20, WIL: 20, EMP: 20}
	pBBuffed.Genome.Stats = models.RPGStats{INT: 20, WIS: 20, CHA: 20, PER: 20, END: 20, WIL: 20, EMP: 20}

	cNatural := genome.MixGenomes(pA, pB, 0, 99999, "TestRealm", "tr", 101, map[string]bool{}, 20)
	cFromBuffed := genome.MixGenomes(pABuffed, pBBuffed, 3, 99999, "TestRealm", "tr", 101, map[string]bool{}, 20)
	if cNatural.Genome.Stats != cFromBuffed.Genome.Stats || cNatural.Genome.Extended != cFromBuffed.Genome.Extended {
		t.Fatalf("Lamarckian leak! Child stats changed when parents' somatic stats were buffed:\n natural=%+v\n buffed =%+v", cNatural.Genome.Stats, cFromBuffed.Genome.Stats)
	}
}
