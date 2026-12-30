package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Observation captures the physical sky & weather of the society (secretly mapped to a
// real-world location in genesisd config—never revealing the real-world city name to citizens!).
type Observation struct {
	TempF              float64   `json:"temp_f"`
	FeelsLikeF         float64   `json:"feels_like_f"`
	PrecipIn           float64   `json:"precip_in"`
	CloudCoverPct      int       `json:"cloud_cover_pct"`
	WindMPH            float64   `json:"wind_mph"`
	WMOCode            int       `json:"wmo_code"`
	Condition          string    `json:"condition"`
	DailyHighF         float64   `json:"daily_high_f"`
	DailyLowF          float64   `json:"daily_low_f"`
	DailyPrecipSumIn   float64   `json:"daily_precip_sum_in"`
	DailyRainChancePct int       `json:"daily_rain_chance_pct"`
	ObservedAt         time.Time `json:"observed_at"`
}

func isWetWMO(code int) bool {
	return code >= 51
}

// IsRainyDay reports whether measurable rain/drizzle/snow/storms occur today.
func (o Observation) IsRainyDay() bool {
	return o.PrecipIn >= 0.02 || o.DailyPrecipSumIn >= 0.02 || isWetWMO(o.WMOCode)
}

// IsClearDay reports whether skies are clear enough for wild foraging (dry & cloud cover <= 65%,
// or explicit clear/partly-cloudy WMO code 0-2 without rain).
func (o Observation) IsClearDay() bool {
	if o.IsRainyDay() {
		return false
	}
	if o.WMOCode == 45 || o.WMOCode == 48 {
		return false
	}
	if o.WMOCode >= 0 && o.WMOCode <= 2 {
		return true
	}
	return o.CloudCoverPct <= 65
}

// IsClearNight reports whether night visibility is good for telescopic stargazing (dry & <= 50% clouds).
func (o Observation) IsClearNight() bool {
	return !o.IsRainyDay() && o.CloudCoverPct <= 50
}

// IsWindy reports brisk wind (>= 10 mph).
func (o Observation) IsWindy() bool {
	return o.WindMPH >= 10.0
}

// SkyBand returns "CLEAR", "RAINY", or "OVERCAST/FOGGY".
func (o Observation) SkyBand() string {
	if o.IsRainyDay() {
		return "RAINY"
	}
	if o.IsClearDay() {
		return "CLEAR"
	}
	return "OVERCAST/FOGGY"
}

// FormatForSociety renders an immersive in-world weather report with zero fourth-wall location leaks.
func (o Observation) FormatForSociety() string {
	return o.FormatForTick(0)
}

// FormatForTick renders the society's High Spire Sky-Watch for a single Day with clear/rainy classification.
func (o Observation) FormatForTick(day int64) string {
	forageNote := "CLEAR DAY — Wild Foraging OPEN"
	if !o.IsClearDay() {
		forageNote = fmt.Sprintf("%s — Wild Foraging CLOSED (Clear day required)", o.SkyBand())
	}
	return fmt.Sprintf(
		"High Spire Sky-Watch [Day %d]: %.1f°F (low %.1f°F / high %.1f°F), %s [%s] | Cloud cover: %d%% | Wind: %.1f mph | Rain: %.2f in",
		day, o.TempF, o.DailyLowF, o.DailyHighF, o.Condition, forageNote, o.CloudCoverPct, o.WindMPH, math.Max(o.PrecipIn, o.DailyPrecipSumIn),
	)
}

// FormatForDayWithOutlook renders today's exact sky reading plus a realistic (uncertain!) Barometer &
// Sky-Omen Outlook for Day+1 and Day+2 so citizens can gamble on forward-booked rental tools & weather markets.
func FormatForDayWithOutlook(day int64, today, prev, plus1, plus2 Observation) string {
	var b strings.Builder
	b.WriteString(today.FormatForTick(day))
	if prev.IsRainyDay() && today.IsClearDay() {
		b.WriteString("\n  * RIPE WILD BLOOM ACTIVE TODAY: Yesterday's rain soaked the woods and today broke CLEAR — foraging yields +1 bonus unit per run (tripled with a booked Foraging Basket)!")
	}
	if today.IsClearNight() {
		b.WriteString("\n  * NIGHT SKY: Crisp & clear enough for deep-sky telescope observations tonight.")
	} else {
		b.WriteString("\n  * NIGHT SKY: Cloud/rain decks will obscure deep-sky Equatorial Lens observations tonight.")
	}

	// Deterministic noisy barometer outlook for T+1 (~78% accurate) and T+2 (~66% accurate)
	b.WriteString("\n  * HIGH SPIRE BAROMETER OUTLOOK (uncertain weathercraft — NOT guaranteed!):")
	for _, step := range []struct {
		offset int64
		obs    Observation
		acc    int // accuracy percent
	}{
		{1, plus1, 78},
		{2, plus2, 66},
	} {
		targetDay := day + step.offset
		h := fnv.New64a()
		_, _ = fmt.Fprintf(h, "outlook:%d:%d", day, targetDay)
		roll := int(h.Sum64() % 100)
		actualClear := step.obs.IsClearDay()
		actualRain := step.obs.IsRainyDay()
		// With (100-acc)% probability, the barometer misreads the approaching front!
		predictedClear := actualClear
		predictedRain := actualRain
		if roll >= step.acc {
			predictedClear = !actualClear
			predictedRain = !actualRain && !predictedClear
		}
		var omen string
		switch {
		case predictedClear:
			omen = fmt.Sprintf("Barometer rising — favors a CLEAR sky (~%d%% confidence; good candidate for Foraging Basket / Equatorial Lens)", step.acc)
		case predictedRain:
			omen = fmt.Sprintf("Barometer falling — approaching wet front (~%d%% confidence; foraging likely CLOSED, River Seine Net favored)", step.acc)
		default:
			omen = fmt.Sprintf("Barometer flat — coastal mist/overcast likely (~%d%% confidence; foraging risky, Tracker's Snare / indoor Lathe safe)", step.acc)
		}
		bloomHint := ""
		if step.offset == 1 && today.IsRainyDay() && predictedClear {
			bloomHint = " [Post-rain RIPE BLOOM likely if skies clear!]"
		} else if step.offset == 2 && (today.IsRainyDay() || plus1.IsRainyDay()) && predictedClear {
			bloomHint = " [Soaked woods may trigger a RIPE WILD BLOOM if skies clear!]"
		}
		shipHint := ""
		if targetDay > 0 && targetDay%7 == 0 {
			shipHint = " [MERCHANT GALLEON DOCKS THIS DAY — ideal for Dockside Dray rental!]"
		}
		b.WriteString(fmt.Sprintf("\n    - Day %d (+%dd): %s%s%s", targetDay, step.offset, omen, bloomHint, shipHint))
	}
	return b.String()
}

// Oracle fetches real-world weather for a society's secret coordinates via Open-Meteo (zero API key),
// mapping in-game calendar Days (Year 1000 = Earth Year 2000) to authentic historical daily weather
// with seamless caching and live fallback.
type Oracle struct {
	lat        float64
	lon        float64
	httpClient *http.Client
	mu         sync.Mutex
	cached     Observation
	cachedAt   time.Time
	dayCache   map[string]Observation
}

// NewOracle constructs a weather oracle bound to secret real-world coordinates.
func NewOracle(lat, lon float64) *Oracle {
	return &Oracle{
		lat:        lat,
		lon:        lon,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		dayCache:   make(map[string]Observation),
	}
}

func earthDateForWorldDay(worldDay int64) time.Time {
	if worldDay < 1 {
		worldDay = 1
	}
	return time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(worldDay-1))
}

// ForDay returns the authentic historical daily weather for the Earth date mapped to worldDay
// (Year 1000 = Earth Year 2000), fetching 14-day chunks from Open-Meteo Archive and caching them.
// Falls back cleanly to Current(ctx) if archive is unreachable or out of range.
func (o *Oracle) ForDay(ctx context.Context, worldDay int64) (Observation, error) {
	ed := earthDateForWorldDay(worldDay)
	key := ed.Format("2006-01-02")

	o.mu.Lock()
	if obs, ok := o.dayCache[key]; ok {
		o.mu.Unlock()
		return obs, nil
	}
	o.mu.Unlock()

	// Fetch a 14-day window starting 2 days prior (so prev, today, T+1, T+2 are all warmed in 1 call!)
	startD := ed.AddDate(0, 0, -2)
	if startD.Year() < 1940 {
		startD = ed
	}
	endD := ed.AddDate(0, 0, 11)
	yesterday := time.Now().UTC().AddDate(0, 0, -2)
	if endD.After(yesterday) {
		return o.Current(ctx)
	}

	url := fmt.Sprintf(
		"https://archive-api.open-meteo.com/v1/archive?latitude=%.4f&longitude=%.4f&start_date=%s&end_date=%s&daily=weather_code,temperature_2m_max,temperature_2m_min,precipitation_sum,wind_speed_10m_max,cloud_cover_mean&temperature_unit=fahrenheit&wind_speed_unit=mph&precipitation_unit=inch&timezone=auto",
		o.lat, o.lon, startD.Format("2006-01-02"), endD.Format("2006-01-02"),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return o.Current(ctx)
	}
	resp, err := o.httpClient.Do(req)
	if err != nil {
		return o.Current(ctx)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil || resp.StatusCode != http.StatusOK {
		return o.Current(ctx)
	}

	var parsed struct {
		Daily struct {
			Time      []string  `json:"time"`
			WMOCode   []int     `json:"weather_code"`
			HighF     []float64 `json:"temperature_2m_max"`
			LowF      []float64 `json:"temperature_2m_min"`
			PrecipSum []float64 `json:"precipitation_sum"`
			WindMax   []float64 `json:"wind_speed_10m_max"`
			CloudMean []int     `json:"cloud_cover_mean"`
		} `json:"daily"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Daily.Time) == 0 {
		return o.Current(ctx)
	}

	o.mu.Lock()
	if o.dayCache == nil {
		o.dayCache = make(map[string]Observation)
	}
	for i, ds := range parsed.Daily.Time {
		wmo := 0
		if i < len(parsed.Daily.WMOCode) {
			wmo = parsed.Daily.WMOCode[i]
		}
		hi, lo, pr, wi := 62.0, 48.0, 0.0, 6.0
		cl := 30
		if i < len(parsed.Daily.HighF) {
			hi = parsed.Daily.HighF[i]
		}
		if i < len(parsed.Daily.LowF) {
			lo = parsed.Daily.LowF[i]
		}
		if i < len(parsed.Daily.PrecipSum) {
			pr = parsed.Daily.PrecipSum[i]
		}
		if i < len(parsed.Daily.WindMax) {
			wi = parsed.Daily.WindMax[i]
		}
		if i < len(parsed.Daily.CloudMean) {
			cl = parsed.Daily.CloudMean[i]
		}
		midT := math.Round(((hi+lo)/2.0)*10) / 10
		cond := describeWMO(wmo)
		// Refine condition wording when dry & sunny vs dry & cloudy (Open-Meteo daily WMO uses worst hour)
		if pr < 0.02 && !isWetWMO(wmo) {
			if cl <= 30 {
				cond = "Clear sky"
			} else if cl <= 65 {
				cond = "Partly sunny & clear"
			} else {
				cond = "Coastal fog & overcast"
			}
		}
		rainChance := 10
		if pr >= 0.02 {
			rainChance = 85
		} else if cl > 70 {
			rainChance = 35
		}
		o.dayCache[ds] = Observation{
			TempF:              midT,
			FeelsLikeF:         midT,
			PrecipIn:           pr,
			CloudCoverPct:      cl,
			WindMPH:            wi,
			WMOCode:            wmo,
			Condition:          cond,
			DailyHighF:         hi,
			DailyLowF:          lo,
			DailyPrecipSumIn:   pr,
			DailyRainChancePct: rainChance,
			ObservedAt:         time.Now().UTC(),
		}
	}
	obs, ok := o.dayCache[key]
	o.mu.Unlock()
	if ok {
		return obs, nil
	}
	return o.Current(ctx)
}

// Current returns the latest sky observation (cached for 5 minutes).
func (o *Oracle) Current(ctx context.Context) (Observation, error) {
	o.mu.Lock()
	if !o.cachedAt.IsZero() && time.Since(o.cachedAt) < 5*time.Minute {
		obs := o.cached
		o.mu.Unlock()
		return obs, nil
	}
	o.mu.Unlock()

	url := fmt.Sprintf(
		"https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&current=temperature_2m,apparent_temperature,precipitation,cloud_cover,wind_speed_10m,weather_code&daily=temperature_2m_max,temperature_2m_min,precipitation_sum,precipitation_probability_max&temperature_unit=fahrenheit&wind_speed_unit=mph&precipitation_unit=inch&timezone=auto&forecast_days=1",
		o.lat, o.lon,
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Observation{}, err
	}
	resp, err := o.httpClient.Do(req)
	if err != nil {
		return Observation{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return Observation{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return Observation{}, fmt.Errorf("weather oracle HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Current struct {
			TempF      float64 `json:"temperature_2m"`
			FeelsLikeF float64 `json:"apparent_temperature"`
			PrecipIn   float64 `json:"precipitation"`
			CloudPct   int     `json:"cloud_cover"`
			WindMPH    float64 `json:"wind_speed_10m"`
			WMOCode    int     `json:"weather_code"`
		} `json:"current"`
		Daily struct {
			HighF     []float64 `json:"temperature_2m_max"`
			LowF      []float64 `json:"temperature_2m_min"`
			PrecipSum []float64 `json:"precipitation_sum"`
			RainProb  []int     `json:"precipitation_probability_max"`
		} `json:"daily"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return Observation{}, err
	}

	obs := Observation{
		TempF:         parsed.Current.TempF,
		FeelsLikeF:    parsed.Current.FeelsLikeF,
		PrecipIn:      parsed.Current.PrecipIn,
		CloudCoverPct: parsed.Current.CloudPct,
		WindMPH:       parsed.Current.WindMPH,
		WMOCode:       parsed.Current.WMOCode,
		Condition:     describeWMO(parsed.Current.WMOCode),
		ObservedAt:    time.Now().UTC(),
	}
	if len(parsed.Daily.HighF) > 0 {
		obs.DailyHighF = parsed.Daily.HighF[0]
	}
	if len(parsed.Daily.LowF) > 0 {
		obs.DailyLowF = parsed.Daily.LowF[0]
	}
	if len(parsed.Daily.PrecipSum) > 0 {
		obs.DailyPrecipSumIn = parsed.Daily.PrecipSum[0]
	}
	if len(parsed.Daily.RainProb) > 0 {
		obs.DailyRainChancePct = parsed.Daily.RainProb[0]
	}

	o.mu.Lock()
	o.cached = obs
	o.cachedAt = time.Now()
	o.mu.Unlock()
	return obs, nil
}

func describeWMO(code int) string {
	switch code {
	case 0:
		return "Clear sky"
	case 1:
		return "Mainly clear"
	case 2:
		return "Partly cloudy"
	case 3:
		return "Overcast"
	case 45, 48:
		return "Foggy"
	case 51, 53, 55:
		return "Light drizzle"
	case 61:
		return "Light rain"
	case 63:
		return "Moderate rain"
	case 65:
		return "Heavy rain"
	case 71, 73, 75:
		return "Snowfall"
	case 80, 81, 82:
		return "Rain showers"
	case 95, 96, 99:
		return "Thunderstorm"
	default:
		return "Shifting skies"
	}
}
