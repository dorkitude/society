package astronomy_test

import (
	"strings"
	"testing"

	"github.com/self-governing-society/society/internal/astronomy"
)

func TestObserveBerkeleyYear1000EqualsEarth2000(t *testing.T) {
	// Day 1 = Jan 1, Year 1000 -> Earth 2000-01-01 above Berkeley (37.8715, -122.2730)
	rep := astronomy.Observe(1, 37.8715, -122.2730, 10, true)
	if rep.InWorldDate != "January 1, Year 1000" || !strings.HasPrefix(rep.EarthEphemerisDate, "2000-01-01") {
		t.Fatalf("unexpected dates: %+v", rep)
	}
	if len(rep.BrightStars) == 0 || len(rep.DeepSky) == 0 {
		t.Fatalf("expected clear winter night above Berkeley to show stars & M42/M45, got stars=%d deep=%d", len(rep.BrightStars), len(rep.DeepSky))
	}
	// Verify no fourth-wall Earth city/year leaked into citizen-facing SummaryProse!
	if strings.Contains(rep.SummaryProse, "Berkeley") || strings.Contains(rep.SummaryProse, "2000") {
		t.Fatalf("fourth-wall leak in SummaryProse: %s", rep.SummaryProse)
	}

	// Verify heavy overcast blocks deep-sky objects!
	cloudy := astronomy.Observe(1, 37.8715, -122.2730, 95, true)
	if len(cloudy.DeepSky) != 0 {
		t.Fatalf("expected 95%% overcast to hide deep-sky objects, got %+v", cloudy.DeepSky)
	}

	// Verify Perseid meteor shower detected around August 12, Year 1000 (Day 225 in leap year 1000!)
	aug12 := astronomy.Observe(225, 37.8715, -122.2730, 5, true)
	if !strings.Contains(aug12.ActiveMeteorShower, "Perseid") {
		t.Fatalf("expected Perseid meteor shower on %s, got %q", aug12.InWorldDate, aug12.ActiveMeteorShower)
	}
}
