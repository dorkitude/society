package weather

import (
	"context"
	"strings"
	"testing"
)

func TestProceduralWeatherDeterminismAndSeasons(t *testing.T) {
	ctx := context.Background()
	o1 := NewProceduralOracle(BiomeTemperateCoastal, 20260101)
	o2 := NewProceduralOracle(BiomeTemperateCoastal, 20260101)

	for d := int64(1); d <= 400; d++ {
		a, err := o1.ForDay(ctx, d)
		if err != nil {
			t.Fatalf("day %d err: %v", d, err)
		}
		b, err := o2.ForDay(ctx, d)
		if err != nil {
			t.Fatalf("day %d err: %v", d, err)
		}
		if a != b {
			t.Fatalf("non-deterministic day %d: %+v vs %+v", d, a, b)
		}
		if a.DailyHighF < a.DailyLowF {
			t.Fatalf("day %d inverted high/low: %.1f < %.1f", d, a.DailyHighF, a.DailyLowF)
		}
	}

	// Verify seasonal temperature cycle across a full year: July warmer than January!
	var janSum, julSum float64
	for d := int64(1); d <= 31; d++ {
		obs, _ := o1.ForDay(ctx, d)
		janSum += obs.TempF
	}
	for d := int64(183); d <= 213; d++ {
		obs, _ := o1.ForDay(ctx, d)
		julSum += obs.TempF
	}
	if julSum/31.0 <= janSum/31.0+8.0 {
		t.Fatalf("expected summer mean clearly warmer than winter: jan=%.1f jul=%.1f", janSum/31.0, julSum/31.0)
	}
}

func TestAllBiomesGenerateVariedFrontsAndBlooms(t *testing.T) {
	ctx := context.Background()
	for _, biome := range KnownBiomes() {
		o := NewProceduralOracle(biome, 998877)
		clearDays, rainyDays, blooms, snowDays, streaks := 0, 0, 0, 0, 0
		var prev Observation
		for d := int64(1); d <= 730; d++ {
			obs, err := o.ForDay(ctx, d)
			if err != nil {
				t.Fatalf("%s day %d: %v", biome, d, err)
			}
			if obs.IsClearDay() {
				clearDays++
			}
			if obs.IsRainyDay() {
				rainyDays++
			}
			if d > 1 && prev.IsRainyDay() && obs.IsClearDay() {
				blooms++
			}
			if obs.WMOCode >= 71 && obs.WMOCode <= 75 {
				snowDays++
			}
			if d > 1 && prev.Regime == obs.Regime {
				streaks++
			}
			prev = obs
		}
		if clearDays < 150 || rainyDays < 40 {
			t.Fatalf("biome %s imbalanced over 2 yrs: clear=%d rainy=%d", biome, clearDays, rainyDays)
		}
		if blooms < 15 {
			t.Fatalf("biome %s too few post-rain blooms over 2 yrs: %d", biome, blooms)
		}
		if streaks < 180 {
			t.Fatalf("biome %s lacks Markov front persistence: same-regime consecutive days=%d", biome, streaks)
		}
		if biome == BiomeSubarcticMaritime && snowDays < 10 {
			t.Fatalf("subarctic_maritime should experience winter snowfall, got %d snow days", snowDays)
		}
		t.Logf("biome=%-24s (730d): clear=%d (%.0f%%) rainy=%d (%.0f%%) blooms=%d snow=%d persistence=%.0f%%",
			biome, clearDays, float64(clearDays)/7.3, rainyDays, float64(rainyDays)/7.3, blooms, snowDays, float64(streaks)/7.29)
	}
}

func TestFormatForDayWithOutlookIncludesBarometerAndShip(t *testing.T) {
	ctx := context.Background()
	o := NewProceduralOracle(BiomeSubarcticMaritime, 20260404)
	obs, _ := o.ForDay(ctx, 13)
	prev, _ := o.ForDay(ctx, 12)
	p1, _ := o.ForDay(ctx, 14) // Day 14 = Merchant Galleon!
	p2, _ := o.ForDay(ctx, 15)

	txt := FormatForDayWithOutlook(13, obs, prev, p1, p2)
	if !strings.Contains(txt, "Barometer:") {
		t.Fatalf("expected barometer pressure in report: %s", txt)
	}
	if !strings.Contains(txt, "MERCHANT GALLEON DOCKS THIS DAY") {
		t.Fatalf("expected Day 14 Merchant Galleon hint in outlook: %s", txt)
	}
}

func TestInferBiomeBackwardsCompatible(t *testing.T) {
	if got := InferBiome("", 37.8715, -122.2730); got != BiomeTemperateCoastal {
		t.Fatalf("Berkeley lat/lon expected temperate_coastal, got %s", got)
	}
	if got := InferBiome("", 64.1466, -21.9426); got != BiomeSubarcticMaritime {
		t.Fatalf("Reykjavik lat/lon expected subarctic_maritime, got %s", got)
	}
	if got := InferBiome("arid_highland", 64.1466, -21.9426); got != BiomeAridHighland {
		t.Fatalf("explicit biome should override lat/lon, got %s", got)
	}
}
