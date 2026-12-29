package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Observation captures the current physical sky & weather of Lux (secretly mapped to a real-world
// location in genesisd config—never revealing the real-world city name to citizens!).
type Observation struct {
	TempF              float64   `json:"temp_f"`
	FeelsLikeF         float64   `json:"feels_like_f"`
	PrecipIn           float64   `json:"precip_in"`
	CloudCoverPct      int       `json:"cloud_cover_pct"`
	WindMPH            float64   `json:"wind_mph"`
	Condition          string    `json:"condition"`
	DailyHighF         float64   `json:"daily_high_f"`
	DailyLowF          float64   `json:"daily_low_f"`
	DailyPrecipSumIn   float64   `json:"daily_precip_sum_in"`
	DailyRainChancePct int       `json:"daily_rain_chance_pct"`
	ObservedAt         time.Time `json:"observed_at"`
}

// FormatForLux renders an immersive in-world weather report with zero fourth-wall location leaks.
func (o Observation) FormatForLux() string {
	return o.FormatForLuxTick(0)
}

// FormatForLuxTick renders Lux's High Spire Sky-Watch with Day & Bell cadence and exact readings.
func (o Observation) FormatForLuxTick(tick int64) string {
	bells := []string{"Dawn-Bell", "High-Sun", "Dusk-Bell", "Star-Watch"}
	day := (tick / 4) + 1
	bell := bells[int(tick%4+4)%4]
	return fmt.Sprintf(
		"High Spire Sky-Watch [Day %d, %s — Cycle %d]: %.1f°F (feels like %.1f°F), %s | Cloud cover: %d%% | Wind: %.1f mph | Current rain: %.2f in | Full-day sky outlook: low %.1f°F / high %.1f°F, %.0f%% rain chance (expected 24h accumulation %.2f in)",
		day, bell, tick,
		o.TempF, o.FeelsLikeF, o.Condition, o.CloudCoverPct, o.WindMPH, o.PrecipIn,
		o.DailyLowF, o.DailyHighF, float64(o.DailyRainChancePct), o.DailyPrecipSumIn,
	)
}

// Oracle fetches real-world weather for a society's secret coordinates via Open-Meteo (zero API key)
// with short in-memory caching so 10-1,000 citizens share one clean lookup per tick.
type Oracle struct {
	lat        float64
	lon        float64
	httpClient *http.Client
	mu         sync.Mutex
	cached     Observation
	cachedAt   time.Time
}

// NewOracle constructs a weather oracle bound to secret coordinates (e.g., Berkeley for Lux).
func NewOracle(lat, lon float64) *Oracle {
	return &Oracle{
		lat:        lat,
		lon:        lon,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// Current returns the latest Lux sky observation (cached for 5 minutes).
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
