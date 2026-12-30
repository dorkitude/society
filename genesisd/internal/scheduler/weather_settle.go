package scheduler

import (
	"strings"

	"github.com/self-governing-society/genesisd/internal/weather"
)

// evaluateWeatherMarketOutcome resolves a weather prediction market question against the exact
// weather.Observation for m.ResolveTick (NEVER tick+2!). It isolates the leading proposition clause
// before trailing commentary ("—", "against", "as the") so secondary remarks like "against a record
// of wet calls" never invert a "CLEAR sky" market's polarity.
func evaluateWeatherMarketOutcome(question string, obs weather.Observation) string {
	q := strings.ToLower(strings.TrimSpace(question))
	primary := q
	for _, sep := range []string{" — ", " -- ", " against ", " as the ", " with the "} {
		if idx := strings.Index(primary, sep); idx > 12 {
			primary = primary[:idx]
		}
	}

	hasAny := func(s string, needles ...string) bool {
		for _, n := range needles {
			if strings.Contains(s, n) {
				return true
			}
		}
		return false
	}

	yes := false
	switch {
	case hasAny(primary, "clear night", "stargaz", "telescope"):
		yes = obs.IsClearNight()
	case hasAny(primary, "foraging closed", "foraging shut", "shut the woods", "close foraging"):
		yes = !obs.IsClearDay()
	case hasAny(primary, "clear sky", "clear day", "foraging open", "dry day", "sunny", "clear"):
		yes = obs.IsClearDay()
	case hasAny(primary, "rain", "drizzle", "wet front", "wet day", "storm", "snow", "shower", "precip"):
		yes = obs.IsRainyDay()
	case hasAny(primary, "fog", "overcast", "mist", "cloud deck"):
		yes = !obs.IsClearDay() && !obs.IsRainyDay()
	case hasAny(primary, "wind", "gale"):
		yes = obs.IsWindy()
	default:
		// Fallback to full question if primary clause had no recognized weather keyword
		switch {
		case hasAny(q, "clear sky", "clear day", "foraging open"):
			yes = obs.IsClearDay()
		default:
			yes = obs.IsRainyDay()
		}
	}

	if yes {
		return "yes"
	}
	return "no"
}
