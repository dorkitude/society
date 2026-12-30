package calendar

import (
	"fmt"
	"time"
)

// EpochEarthYear is the real-world Earth year corresponding to In-World Year 1000.
// Using Earth Year 2000 gives exact Gregorian leap-year parity (2000 is a leap year)
// and aligns Day 1 with the canonical J2000.0 astronomical ephemeris epoch.
const (
	EpochWorldYear = 1000
	EpochEarthYear = 2000
	YearOffset     = EpochEarthYear - EpochWorldYear // +1000 years
)

// WorldDate represents an exact calendar date on the 365/366-day leap-year calendar.
type WorldDate struct {
	Day        int64     `json:"day"`         // 1-indexed society Day (tick)
	Year       int       `json:"year"`        // In-world year (starts at 1000)
	EarthYear  int       `json:"earth_year"`  // Offset astronomical year (starts at 2000)
	Month      int       `json:"month"`       // 1..12
	MonthName  string    `json:"month_name"`  // January..December
	DayOfMonth int       `json:"day_of_month"`
	DayOfYear  int       `json:"day_of_year"` // 1..366
	IsLeapYear bool      `json:"is_leap_year"`
	Season     string    `json:"season"`      // Winter | Spring | Summer | Autumn
	Formatted  string    `json:"formatted"`   // e.g. "May 29, Year 1000"
	ShortDate  string    `json:"short_date"`  // e.g. "1000-05-29"
	EarthTime  time.Time `json:"-"`           // Earth UTC date (at 00:00 UTC) for astronomy
}

// ForageSpec describes a wild seasonal food item discoverable by foraging.
type ForageSpec struct {
	Code      string
	Name      string
	Season    string
	MoodDelta int
	BaseValue int64
	Flavor    string
}

// IsLeapYear reports whether a Gregorian year has 366 days.
// Year 1000 maps to Earth Year 2000 (divisible by 400 -> leap year!).
func IsLeapYear(worldYear int) bool {
	ey := worldYear + YearOffset
	return (ey%4 == 0 && ey%100 != 0) || (ey%400 == 0)
}

// DateForDay converts a 1-indexed society Day (tick) into its exact calendar date & season.
// Day <= 0 clamps cleanly to Day 1 (January 1, Year 1000).
func DateForDay(day int64) WorldDate {
	if day < 1 {
		day = 1
	}
	// Compute on Earth Gregorian calendar starting 2000-01-01 so leap years (2000, 2004, 2008...) match astronomy 1:1.
	earth := time.Date(EpochEarthYear, time.January, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(day-1))
	wYear := earth.Year() - YearOffset
	m := int(earth.Month())
	d := earth.Day()
	doy := earth.YearDay()
	season := SeasonForDate(m, d)
	return WorldDate{
		Day:        day,
		Year:       wYear,
		EarthYear:  earth.Year(),
		Month:      m,
		MonthName:  earth.Month().String(),
		DayOfMonth: d,
		DayOfYear:  doy,
		IsLeapYear: IsLeapYear(wYear),
		Season:     season,
		Formatted:  fmt.Sprintf("%s %d, Year %d", earth.Month().String(), d, wYear),
		ShortDate:  fmt.Sprintf("%04d-%02d-%02d", wYear, m, d),
		EarthTime:  earth,
	}
}

// SeasonForDate returns the Northern Hemisphere astronomical season for a month/day.
func SeasonForDate(month, day int) string {
	md := month*100 + day
	switch {
	case md >= 320 && md < 621:
		return "Spring"
	case md >= 621 && md < 922:
		return "Summer"
	case md >= 922 && md < 1221:
		return "Autumn"
	default:
		return "Winter"
	}
}

// SeasonalForageCatalog returns the wild mushrooms, berries, greens, or roots available in season.
func SeasonalForageCatalog(season string) []ForageSpec {
	switch season {
	case "Spring":
		return []ForageSpec{
			{Code: "spring_morels", Name: "Wild Golden Morel Mushrooms", Season: "Spring", MoodDelta: 16, BaseValue: 5, Flavor: "Earthy spring morels gathered beneath damp oak groves."},
			{Code: "wild_ramps", Name: "Woodland Ramps & Wild Greens", Season: "Spring", MoodDelta: 13, BaseValue: 3, Flavor: "Bright garlicky shoots picked along misty creek banks."},
			{Code: "nettle_tea_leaves", Name: "Tender Spring Nettle & Mint Bundle", Season: "Spring", MoodDelta: 14, BaseValue: 4, Flavor: "Fresh aromatic greens prized for revitalizing hearth broths."},
		}
	case "Summer":
		return []ForageSpec{
			{Code: "wild_blackberries", Name: "Sun-Ripened Wild Blackberries", Season: "Summer", MoodDelta: 17, BaseValue: 4, Flavor: "Sweet dark bramble berries harvested at peak summer sun."},
			{Code: "elderflower_cordial", Name: "Wild Elderflower & Honey Berries", Season: "Summer", MoodDelta: 18, BaseValue: 5, Flavor: "Fragrant blossoms and wild berries prized for summer feasts."},
			{Code: "summer_figs", Name: "Hillside Wild Figs & Stone Fruit", Season: "Summer", MoodDelta: 16, BaseValue: 5, Flavor: "Warm sun-sweetened orchard-edge figs."},
		}
	case "Autumn":
		return []ForageSpec{
			{Code: "golden_chanterelles", Name: "Basket of Golden Chanterelle Mushrooms", Season: "Autumn", MoodDelta: 19, BaseValue: 6, Flavor: "Velvety apricot-scented chanterelles foraged after autumn rain."},
			{Code: "roasted_chestnuts", Name: "Wild Sweet Chestnuts & Hazelnuts", Season: "Autumn", MoodDelta: 16, BaseValue: 4, Flavor: "Rich woodland nuts gathered before the first frost."},
			{Code: "black_truffles", Name: "Rare Forest Black Truffles", Season: "Autumn", MoodDelta: 24, BaseValue: 12, Flavor: "Pungent prized autumn truffles coveted by patrician kitchens."},
		}
	default: // Winter
		return []ForageSpec{
			{Code: "winter_oyster_shrooms", Name: "Frost-Hardy Winter Oyster Mushrooms", Season: "Winter", MoodDelta: 15, BaseValue: 5, Flavor: "Pale winter fungi clustered on sheltered beech trunks."},
			{Code: "spruce_rosehip", Name: "Winter Rosehips & Pine-Needle Tea", Season: "Winter", MoodDelta: 14, BaseValue: 4, Flavor: "Tart crimson rosehips and evergreen needles rich in warmth."},
			{Code: "frost_parsnips", Name: "Sweetened Frost-Root & Burdock Bundle", Season: "Winter", MoodDelta: 13, BaseValue: 3, Flavor: "Starchy wild winter roots sweetened by hard frost."},
		}
	}
}

// SeasonalCropName returns a seasonal harvest name for farming parcels.
func SeasonalCropName(season, parcelName string) string {
	switch season {
	case "Spring":
		return fmt.Sprintf("Spring Pea & Early Barley Harvest (%s)", parcelName)
	case "Summer":
		return fmt.Sprintf("Sun-Ripe Orchard Fruit & Wheat Loaves (%s)", parcelName)
	case "Autumn":
		return fmt.Sprintf("Autumn Cider Apples, Squash & Grain (%s)", parcelName)
	default:
		return fmt.Sprintf("Winter Cellar Roots, Kale & Rye Bread (%s)", parcelName)
	}
}
