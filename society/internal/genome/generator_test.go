package genome_test

import (
	"math"
	"strings"
	"testing"

	"github.com/lux-society/society/internal/genome"
	"github.com/lux-society/society/internal/models"
)

func TestGenerateLuxCitizensDeterminismScaleAndIncrementalBirth(t *testing.T) {
	// Count == 0 returns nil (no accidental 50-citizen birth).
	if got := genome.GenerateLuxCitizens(genome.GenerateOptions{Seed: 1, Count: 0}); len(got) != 0 {
		t.Fatalf("expected nil/empty for Count=0, got %d", len(got))
	}

	a := genome.GenerateLuxCitizens(genome.GenerateOptions{Seed: 12345, Count: 50})
	b := genome.GenerateLuxCitizens(genome.GenerateOptions{Seed: 12345, Count: 50})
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

	// Verify expanded 66-thinker pool (36 Lux + 12 Normies + 18 Nox) & Nox 50/25/25 generation
	if len(genome.LuxGenePool) != 36 || len(genome.NormieGenePool) != 12 || len(genome.NoxGenePool) != 18 {
		t.Fatalf("expected 36 Lux + 12 Normie + 18 Nox thinkers, got %d + %d + %d", len(genome.LuxGenePool), len(genome.NormieGenePool), len(genome.NoxGenePool))
	}
	nox := genome.GenerateNoxCitizens(genome.GenerateOptions{Seed: 666, Count: 20})
	if len(nox) != 20 {
		t.Fatalf("expected 20 Nox citizens, got %d", len(nox))
	}
	poolCounts := map[string]int{}
	for _, nc := range nox {
		if nc.Genome.Pool != "nox" || len(nc.Genome.GeneBreakdown) == 0 {
			t.Fatalf("expected valid Nox citizen, got %+v", nc.Genome)
		}
		poolCounts[nc.Genome.GeneBreakdown[0].Pool]++
	}
	if poolCounts["normie"] != 10 || poolCounts["lux"] != 5 || poolCounts["nox"] != 5 {
		t.Fatalf("expected exact 50/25/25 Nox mix (10 normie / 5 philosopher / 5 supervillain), got %+v", poolCounts)
	}

	// Verify all 5 civic roles are populated.
	for _, r := range []models.CitizenRole{models.RoleGeneral, models.RoleScientist, models.RoleResearcher, models.RoleAuditor, models.RoleEconomist} {
		if roles[r] == 0 {
			t.Fatalf("expected non-zero count for role %s", r)
		}
	}

	// Verify incremental citizen birth at StartOffset=50 produces unique ID & handle without colliding.
	newborn := genome.GenerateLuxCitizens(genome.GenerateOptions{
		Seed:            12345,
		Count:           3,
		StartOffset:     50,
		DisablePresets:  true,
		ExistingHandles: seenHandles,
		CreatedTick:     120,
	})
	if len(newborn) != 3 || newborn[0].ID != "lux-0051" {
		t.Fatalf("unexpected incremental newborn: %+v", newborn)
	}
	for _, nb := range newborn {
		if seenHandles[nb.Handle] {
			t.Fatalf("newborn handle %q collided with existing handles", nb.Handle)
		}
	}

	// Verify 1,000-citizen scale produces 1,000 unique, non-numbered opaque handles.
	thousand := genome.GenerateLuxCitizens(genome.GenerateOptions{Seed: 999, Count: 1000})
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
