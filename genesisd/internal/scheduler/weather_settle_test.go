package scheduler

import (
	"testing"

	"github.com/self-governing-society/genesisd/internal/weather"
)

func TestEvaluateWeatherMarketOutcomeRegression(t *testing.T) {
	rainyObs := weather.Observation{
		Day:              158,
		PrecipIn:         0.23,
		DailyPrecipSumIn: 0.23,
		CloudCoverPct:    97,
		WMOCode:          51,
		Condition:        "Light drizzle",
	}
	foggyObs := weather.Observation{
		Day:           183,
		PrecipIn:      0,
		CloudCoverPct: 67,
		WMOCode:       45,
		Condition:     "Mist & heavy fog",
	}
	clearObs := weather.Observation{
		Day:           166,
		PrecipIn:      0,
		CloudCoverPct: 22,
		WMOCode:       1,
		Condition:     "Mainly clear",
		WindMPH:       5.0,
	}

	// Regression: Nox Day 158 actual market question on a RAINY day MUST resolve "no"!
	q158 := "Will Day 158 deliver a CLEAR sky (dry, cloud cover <=65%, foraging OPEN) as the High Spire Barometer Outlook projects at ~78% confidence — with the Spire's calibration now under formal audit and a falling barometer conceding a wet front at 66%?"
	if got := evaluateWeatherMarketOutcome(q158, rainyObs); got != "no" {
		t.Fatalf("Day 158 CLEAR market on rainy day: want no, got %s", got)
	}
	if got := evaluateWeatherMarketOutcome(q158, clearObs); got != "yes" {
		t.Fatalf("Day 158 CLEAR market on clear day: want yes, got %s", got)
	}

	// Regression: Nox Day 183 CLEAR market on a FOGGY day MUST resolve "no"!
	q183 := "Will Day 183 deliver a CLEAR sky (dry, cloud cover <=65%, foraging OPEN) as the High Spire Barometer Outlook projects at ~78% confidence — against a Spire record of repeated misses at quoted confidence (Days 149, 152, 158, and the Day-174 wet call)?"
	if got := evaluateWeatherMarketOutcome(q183, foggyObs); got != "no" {
		t.Fatalf("Day 183 CLEAR market on foggy day: want no, got %s", got)
	}

	// Regression: Nox Day 185 RAIN market ("Will Day 185 deliver RAIN (>=0.05 in)... against Day-183 clear call")
	q185 := "Will Day 185 deliver RAIN (>=0.05 in) as the High Spire Barometer Outlook projects at ~78% confidence — against a Spire record of five straight misses at quoted confidence (Days 149, 152, 158, the Day-174 wet call, and the Day-183 clear call)?"
	if got := evaluateWeatherMarketOutcome(q185, rainyObs); got != "yes" {
		t.Fatalf("Day 185 RAIN market on rainy day: want yes, got %s", got)
	}
	if got := evaluateWeatherMarketOutcome(q185, clearObs); got != "no" {
		t.Fatalf("Day 185 RAIN market on clear day: want no, got %s", got)
	}

	// Clear night / stargazing polarity
	qNight := "Will Day 170 offer a clear night for stargazing despite recent rain?"
	if got := evaluateWeatherMarketOutcome(qNight, clearObs); got != "yes" {
		t.Fatalf("clear night on clear obs: want yes, got %s", got)
	}
	if got := evaluateWeatherMarketOutcome(qNight, foggyObs); got != "no" {
		t.Fatalf("clear night on foggy obs: want no, got %s", got)
	}
}
