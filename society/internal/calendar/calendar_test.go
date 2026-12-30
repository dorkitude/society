package calendar_test

import (
	"testing"

	"github.com/self-governing-society/society/internal/calendar"
)

func TestCalendarDatesLeapYearsAndSeasons(t *testing.T) {
	d1 := calendar.DateForDay(1)
	if d1.Year != 1000 || d1.EarthYear != 2000 || d1.Month != 1 || d1.DayOfMonth != 1 || d1.Season != "Winter" || !d1.IsLeapYear {
		t.Fatalf("unexpected Day 1: %+v", d1)
	}

	// Day 60 of Year 1000 (mapped to Earth 2000) MUST be Feb 29 (leap day!).
	d60 := calendar.DateForDay(60)
	if d60.ShortDate != "1000-02-29" || d60.Month != 2 || d60.DayOfMonth != 29 {
		t.Fatalf("expected leap day 1000-02-29 on Day 60, got %+v", d60)
	}

	// Day 366 is Dec 31, Year 1000; Day 367 is Jan 1, Year 1001 (non-leap!).
	d366 := calendar.DateForDay(366)
	d367 := calendar.DateForDay(367)
	if d366.ShortDate != "1000-12-31" || d367.ShortDate != "1001-01-01" || d367.IsLeapYear {
		t.Fatalf("unexpected year rollover: d366=%+v d367=%+v", d366, d367)
	}

	// Verify all 4 seasons + non-empty seasonal forage catalogs.
	for _, tc := range []struct {
		day  int64
		want string
	}{
		{15, "Winter"},
		{120, "Spring"},
		{200, "Summer"},
		{290, "Autumn"},
	} {
		wd := calendar.DateForDay(tc.day)
		if wd.Season != tc.want {
			t.Fatalf("day %d: want season %s, got %s (%s)", tc.day, tc.want, wd.Season, wd.Formatted)
		}
		if len(calendar.SeasonalForageCatalog(wd.Season)) == 0 {
			t.Fatalf("empty forage catalog for %s", wd.Season)
		}
	}
}
