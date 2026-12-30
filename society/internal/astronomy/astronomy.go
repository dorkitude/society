package astronomy

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/self-governing-society/society/internal/calendar"
)

const (
	deg2rad = math.Pi / 180.0
	rad2deg = 180.0 / math.Pi
)

// SkyObject represents a planet, bright star, or deep-sky object computed above (lat, lon).
type SkyObject struct {
	Name          string  `json:"name"`
	Kind          string  `json:"kind"` // planet | star | deep_sky
	Constellation string  `json:"constellation"`
	AltitudeDeg   float64 `json:"altitude_deg"`
	AzimuthDeg    float64 `json:"azimuth_deg"`
	Compass       string  `json:"compass"`
	Magnitude     float64 `json:"magnitude"`
	TelescopeNote string  `json:"telescope_note"`
}

// SkyReport is a real J2000 astronomical sky observation above (lat, lon) on the Earth-offset date
// (In-world Year 1000 = Earth Year 2000) combined with current cloud-cover seeing conditions.
type SkyReport struct {
	InWorldDate        string      `json:"in_world_date"`
	Season             string      `json:"season"`
	EarthEphemerisDate string      `json:"earth_ephemeris_date"` // Stored for observer transparency, never shown as Earth date to citizens
	LocalSiderealHours float64     `json:"local_sidereal_hours"`
	CloudCoverPct      int         `json:"cloud_cover_pct"`
	SeeingQuality      string      `json:"seeing_quality"`
	MoonPhaseName      string      `json:"moon_phase_name"`
	MoonIllumPct       int         `json:"moon_illum_pct"`
	MoonAgeDays        float64     `json:"moon_age_days"`
	MoonAltitudeDeg    float64     `json:"moon_altitude_deg"`
	MoonConstellation  string      `json:"moon_constellation"`
	Planets            []SkyObject `json:"planets"`
	BrightStars        []SkyObject `json:"bright_stars"`
	DeepSky            []SkyObject `json:"deep_sky"`
	ActiveMeteorShower string      `json:"active_meteor_shower,omitempty"`
	SummaryProse       string      `json:"summary_prose"`
}

// Observe computes real astronomical positions above (latDeg, lonDeg) at local midnight on the
// society Day (where Day 1 = Year 1000-01-01 -> Earth J2000 2000-01-01).
// hasTelescope unlocks fainter planets (Uranus/Neptune), Galilean moons, ring details & Messier objects.
func Observe(day int64, latDeg, lonDeg float64, cloudCoverPct int, hasTelescope bool) SkyReport {
	if latDeg == 0 && lonDeg == 0 {
		latDeg = 37.8715
		lonDeg = -122.2730
	}
	wd := calendar.DateForDay(day)
	// Observe at local solar midnight (~00:00 local solar time -> UTC offset = -lonDeg/15 hours).
	utcMidnight := time.Date(wd.EarthYear, time.Month(wd.Month), wd.DayOfMonth, 0, 0, 0, 0, time.UTC)
	obsUTC := utcMidnight.Add(time.Duration(math.Round((-lonDeg / 15.0) * float64(time.Hour))))
	jd := julianDate(obsUTC)
	d := jd - 2451545.0 // Days since J2000.0 (2000-01-01 12:00 TT)

	// Greenwich & Local Mean Sidereal Time (degrees -> hours)
	gmst := normDeg(280.46061837 + 360.98564736629*d)
	lstDeg := normDeg(gmst + lonDeg)
	lstHours := lstDeg / 15.0

	// 1. Solar longitude (for Moon phase & planetary elongation)
	sunLon, _ := sunEclipticLon(d)
	// 2. Moon position & phase
	moonRA, moonDec, moonLon := moonEquatorial(d)
	moonAlt, _ := equToHoriz(moonRA, moonDec, lstDeg, latDeg)
	phaseAngle := normDeg(moonLon - sunLon)
	moonIllum := int(math.Round((1.0 - math.Cos(phaseAngle*deg2rad)) / 2.0 * 100.0))
	moonAge := math.Round((phaseAngle/360.0)*29.53059*10) / 10
	moonPhase := classifyMoonPhase(phaseAngle)
	moonConst := zodiacConstellation(moonLon)

	// Seeing / limiting magnitude based on cloud cover + telescope optics
	limMag := 5.2
	if hasTelescope {
		limMag = 9.5
	}
	seeing := "Crisp, steady dark skies"
	switch {
	case cloudCoverPct >= 85:
		seeing = "Heavy overcast — only brief cloud breaks revealing the brightest luminaries"
		limMag = 1.5
	case cloudCoverPct >= 55:
		seeing = "Broken cloud deck — intermittent clear windows"
		limMag -= 2.2
	case cloudCoverPct >= 25:
		seeing = "Partly clear with light high haze"
		limMag -= 0.8
	}
	if moonIllum >= 80 && moonAlt > 10 {
		limMag -= 0.9 // Bright moonlight washes out faint nebulae
	}

	// 3. Planets (real J2000 Keplerian elements -> geocentric RA/Dec -> Alt/Az above lat/lon!)
	var planets []SkyObject
	for _, pe := range planetElements {
		if !hasTelescope && pe.BaseMag > 5.5 {
			continue
		}
		ra, dec, eclLon, mag := computePlanet(pe, d)
		alt, az := equToHoriz(ra, dec, lstDeg, latDeg)
		if alt < 5.0 || mag > limMag {
			continue
		}
		note := pe.NakedEyeNote
		if hasTelescope {
			note = pe.TelescopeNote
		}
		planets = append(planets, SkyObject{
			Name:          pe.Name,
			Kind:          "planet",
			Constellation: zodiacConstellation(eclLon),
			AltitudeDeg:   round1(alt),
			AzimuthDeg:    round1(az),
			Compass:       compassDir(az),
			Magnitude:     round1(mag),
			TelescopeNote: note,
		})
	}
	sort.Slice(planets, func(i, j int) bool { return planets[i].AltitudeDeg > planets[j].AltitudeDeg })

	// 4. Bright Stars above horizon (> 15 deg altitude)
	var stars []SkyObject
	for _, st := range brightStarCatalog {
		if st.Mag > limMag {
			continue
		}
		alt, az := equToHoriz(st.RAHours*15.0, st.DecDeg, lstDeg, latDeg)
		if alt < 18.0 {
			continue
		}
		stars = append(stars, SkyObject{
			Name:          st.Name,
			Kind:          "star",
			Constellation: st.Constellation,
			AltitudeDeg:   round1(alt),
			AzimuthDeg:    round1(az),
			Compass:       compassDir(az),
			Magnitude:     st.Mag,
			TelescopeNote: st.Note,
		})
	}
	sort.Slice(stars, func(i, j int) bool { return stars[i].AltitudeDeg > stars[j].AltitudeDeg })
	if len(stars) > 6 {
		stars = stars[:6]
	}

	// 5. Deep-sky Messier objects (visible through Brass Refractor on clear/partly-clear nights)
	var deepSky []SkyObject
	if hasTelescope && cloudCoverPct < 75 {
		for _, ds := range deepSkyCatalog {
			if ds.Mag > limMag {
				continue
			}
			alt, az := equToHoriz(ds.RAHours*15.0, ds.DecDeg, lstDeg, latDeg)
			if alt < 20.0 {
				continue
			}
			deepSky = append(deepSky, SkyObject{
				Name:          ds.Name,
				Kind:          "deep_sky",
				Constellation: ds.Constellation,
				AltitudeDeg:   round1(alt),
				AzimuthDeg:    round1(az),
				Compass:       compassDir(az),
				Magnitude:     ds.Mag,
				TelescopeNote: ds.Note,
			})
		}
		sort.Slice(deepSky, func(i, j int) bool { return deepSky[i].AltitudeDeg > deepSky[j].AltitudeDeg })
		if len(deepSky) > 4 {
			deepSky = deepSky[:4]
		}
	}

	shower := activeMeteorShower(wd.Month, wd.DayOfMonth)

	// Build rich in-world observation summary (ZERO mention of Earth city names or Earth year 2000!)
	var sb strings.Builder
	optic := "Naked-Eye Watch"
	if hasTelescope {
		optic = "Brass Refractor Telescope Observation"
	}
	fmt.Fprintf(&sb, "%s — Night of %s (%s). Seeing: %s (cloud cover %d%%, LST %.1fh).\n",
		optic, wd.Formatted, wd.Season, seeing, cloudCoverPct, lstHours)
	if moonAlt > 0 {
		fmt.Fprintf(&sb, "Moon: %s (%d%% illuminated, age %.1f days) at alt %.1f° in %s.\n",
			moonPhase, moonIllum, moonAge, moonAlt, moonConst)
	} else {
		fmt.Fprintf(&sb, "Moon: %s (%d%% illuminated, age %.1f days) currently below the horizon — dark skies.\n",
			moonPhase, moonIllum, moonAge)
	}
	if len(planets) > 0 {
		var pParts []string
		for _, p := range planets {
			pParts = append(pParts, fmt.Sprintf("%s in %s (alt %.0f° %s, mag %.1f — %s)", p.Name, p.Constellation, p.AltitudeDeg, p.Compass, p.Magnitude, p.TelescopeNote))
		}
		fmt.Fprintf(&sb, "Visible Planets: %s.\n", strings.Join(pParts, "; "))
	} else {
		sb.WriteString("Visible Planets: None above the horizon at midnight.\n")
	}
	if len(stars) > 0 {
		var sParts []string
		for _, st := range stars[:minInt(4, len(stars))] {
			sParts = append(sParts, fmt.Sprintf("%s (%s, alt %.0f° %s)", st.Name, st.Constellation, st.AltitudeDeg, st.Compass))
		}
		fmt.Fprintf(&sb, "Overhead Stars: %s.\n", strings.Join(sParts, ", "))
	}
	if len(deepSky) > 0 {
		var dParts []string
		for _, ds := range deepSky {
			dParts = append(dParts, fmt.Sprintf("%s in %s (alt %.0f° %s — %s)", ds.Name, ds.Constellation, ds.AltitudeDeg, ds.Compass, ds.TelescopeNote))
		}
		fmt.Fprintf(&sb, "Deep-Sky Objects: %s.\n", strings.Join(dParts, "; "))
	}
	if shower != "" && cloudCoverPct < 75 {
		fmt.Fprintf(&sb, "Meteor Activity: %s active overhead.\n", shower)
	}

	return SkyReport{
		InWorldDate:        wd.Formatted,
		Season:             wd.Season,
		EarthEphemerisDate: obsUTC.Format("2006-01-02 15:04 UTC"),
		LocalSiderealHours: round1(lstHours),
		CloudCoverPct:      cloudCoverPct,
		SeeingQuality:      seeing,
		MoonPhaseName:      moonPhase,
		MoonIllumPct:       moonIllum,
		MoonAgeDays:        moonAge,
		MoonAltitudeDeg:    round1(moonAlt),
		MoonConstellation:  moonConst,
		Planets:            planets,
		BrightStars:        stars,
		DeepSky:            deepSky,
		ActiveMeteorShower: shower,
		SummaryProse:       strings.TrimSpace(sb.String()),
	}
}

// --- J2000.0 Orbital Mechanics & Coordinate Transforms ---

func julianDate(t time.Time) float64 {
	t = t.UTC()
	y := t.Year()
	m := int(t.Month())
	d := float64(t.Day()) + (float64(t.Hour())+float64(t.Minute())/60.0+float64(t.Second())/3600.0)/24.0
	if m <= 2 {
		y--
		m += 12
	}
	a := y / 100
	b := 2 - a + a/4
	return math.Floor(365.25*float64(y+4716)) + math.Floor(30.6001*float64(m+1)) + d + float64(b) - 1524.5
}

func sunEclipticLon(d float64) (lonDeg, rAU float64) {
	g := normDeg(357.529 + 0.98560028*d)
	q := normDeg(280.459 + 0.98564736*d)
	l := normDeg(q + 1.915*math.Sin(g*deg2rad) + 0.020*math.Sin(2*g*deg2rad))
	r := 1.00014 - 0.01671*math.Cos(g*deg2rad) - 0.00014*math.Cos(2*g*deg2rad)
	return l, r
}

func moonEquatorial(d float64) (raDeg, decDeg, lonDeg float64) {
	l := normDeg(218.316 + 13.176396*d)
	m := normDeg(134.963 + 13.064993*d)
	f := normDeg(93.272 + 13.229350*d)
	lon := normDeg(l + 6.289*math.Sin(m*deg2rad))
	lat := 5.128 * math.Sin(f*deg2rad)
	eps := (23.4393 - 3.563e-7*d) * deg2rad
	lonR, latR := lon*deg2rad, lat*deg2rad
	ra := math.Atan2(math.Sin(lonR)*math.Cos(eps)-math.Tan(latR)*math.Sin(eps), math.Cos(lonR)) * rad2deg
	dec := math.Asin(math.Sin(latR)*math.Cos(eps)+math.Cos(latR)*math.Sin(eps)*math.Sin(lonR)) * rad2deg
	return normDeg(ra), dec, lon
}

type planetElem struct {
	Name          string
	a, e, i       float64 // semi-major axis (AU), eccentricity, inclination (deg)
	N, w, M0, n   float64 // asc node, arg perihelion, mean anomaly at J2000, daily motion (deg/day)
	BaseMag       float64
	NakedEyeNote  string
	TelescopeNote string
}

// Standard J2000.0 Keplerian mean orbital elements (accurate to ~1 deg across 2000..2100).
var planetElements = []planetElem{
	{"Mercury", 0.387098, 0.205635, 7.0047, 48.3313, 29.1241, 168.6562, 4.0923344368, 0.2, "Elusive low twilight wanderer", "Tiny gibbous/crescent disk near the horizon"},
	{"Venus", 0.723330, 0.006773, 3.3946, 76.6799, 54.8910, 48.0052, 1.6021302244, -4.0, "Blazing evening/morning star", "Brilliant cloud-shrouded crescent/gibbous phase"},
	{"Mars", 1.523688, 0.093405, 1.8497, 49.5574, 286.5016, 18.6021, 0.5240207766, 0.4, "Distinct rust-red ember", "Ochre disk showing dark albedo markings and pale polar cap"},
	{"Jupiter", 5.20256, 0.048498, 1.3030, 100.4542, 273.8777, 19.8950, 0.0830853001, -2.2, "Steady creamy-white beacon", "Banded equatorial cloud belts with four bright Galilean moons aligned"},
	{"Saturn", 9.55475, 0.055546, 2.4886, 113.6634, 339.3939, 316.9670, 0.0334442282, 0.4, "Golden slow-moving star", "Luminous pale-gold globe encircled by crisp tilted ring system & Titan"},
	{"Uranus", 19.18171, 0.047318, 0.7733, 74.0005, 96.6612, 142.5905, 0.011725806, 5.7, "Faint limit-of-vision point", "Tiny pale cyan-green planetary disk distinct from field stars"},
	{"Neptune", 30.05826, 0.008606, 1.7700, 131.7806, 272.8461, 260.2471, 0.005995147, 7.8, "Invisible to naked eye", "Deep azure pinprick disk resolved cleanly at high magnification"},
}

func computePlanet(p planetElem, d float64) (raDeg, decDeg, eclLonDeg, mag float64) {
	// Heliocentric planet coords
	M := normDeg(p.M0 + p.n*d)
	E := solveKepler(M*deg2rad, p.e)
	xv := p.a * (math.Cos(E) - p.e)
	yv := p.a * math.Sqrt(1-p.e*p.e) * math.Sin(E)
	v := math.Atan2(yv, xv)
	r := math.Hypot(xv, yv)
	N, w, inc := p.N*deg2rad, p.w*deg2rad, p.i*deg2rad
	xh := r * (math.Cos(N)*math.Cos(v+w) - math.Sin(N)*math.Sin(v+w)*math.Cos(inc))
	yh := r * (math.Sin(N)*math.Cos(v+w) + math.Cos(N)*math.Sin(v+w)*math.Cos(inc))
	zh := r * (math.Sin(v+w) * math.Sin(inc))

	// Earth heliocentric coords (opposite of Sun geocentric)
	sunLon, rE := sunEclipticLon(d)
	eLon := normDeg(sunLon+180.0) * deg2rad
	xe := rE * math.Cos(eLon)
	ye := rE * math.Sin(eLon)

	// Geocentric ecliptic -> equatorial
	xg, yg, zg := xh-xe, yh-ye, zh
	eps := (23.4393 - 3.563e-7*d) * deg2rad
	xeq := xg
	yeq := yg*math.Cos(eps) - zg*math.Sin(eps)
	zeq := yg*math.Sin(eps) + zg*math.Cos(eps)
	ra := normDeg(math.Atan2(yeq, xeq) * rad2deg)
	dec := math.Atan2(zeq, math.Hypot(xeq, yeq)) * rad2deg
	eclLon := normDeg(math.Atan2(yg, xg) * rad2deg)
	return ra, dec, eclLon, p.BaseMag
}

func solveKepler(M, e float64) float64 {
	E := M + e*math.Sin(M)
	for iter := 0; iter < 5; iter++ {
		E = E - (E-e*math.Sin(E)-M)/(1-e*math.Cos(E))
	}
	return E
}

func equToHoriz(raDeg, decDeg, lstDeg, latDeg float64) (altDeg, azDeg float64) {
	ha := normDeg(lstDeg-raDeg) * deg2rad
	dec := decDeg * deg2rad
	lat := latDeg * deg2rad
	sinAlt := math.Sin(dec)*math.Sin(lat) + math.Cos(dec)*math.Cos(lat)*math.Cos(ha)
	alt := math.Asin(math.Max(-1, math.Min(1, sinAlt)))
	cosAz := (math.Sin(dec) - math.Sin(alt)*math.Sin(lat)) / math.Max(1e-9, math.Cos(alt)*math.Cos(lat))
	az := math.Acos(math.Max(-1, math.Min(1, cosAz))) * rad2deg
	if math.Sin(ha) > 0 {
		az = 360.0 - az
	}
	return alt * rad2deg, normDeg(az)
}

type fixedObj struct {
	Name, Constellation string
	RAHours, DecDeg     float64
	Mag                 float64
	Note                string
}

var brightStarCatalog = []fixedObj{
	{"Sirius", "Canis Major", 6.752, -16.716, -1.46, "Blazing blue-white diamond binary"},
	{"Arcturus", "Boötes", 14.261, 19.182, -0.05, "Bright amber-orange giant"},
	{"Vega", "Lyra", 18.615, 38.784, 0.03, "Sapphire-white zenith beacon"},
	{"Capella", "Auriga", 5.278, 45.998, 0.08, "Golden spectroscopic binary"},
	{"Rigel", "Orion", 5.242, -8.202, 0.13, "Blue supergiant with faint companion"},
	{"Procyon", "Canis Minor", 7.655, 5.225, 0.34, "Cream-white winter subgiant"},
	{"Betelgeuse", "Orion", 5.919, 7.407, 0.50, "Variable crimson-orange supergiant"},
	{"Altair", "Aquila", 19.846, 8.868, 0.76, "Fast-spinning white summer star"},
	{"Aldebaran", "Taurus", 4.599, 16.509, 0.86, "Fiery orange eye of the Bull"},
	{"Spica", "Virgo", 13.420, -11.161, 0.97, "Blue-white spring double"},
	{"Antares", "Scorpius", 16.490, -26.432, 0.96, "Deep ruby supergiant rival of Mars"},
	{"Pollux", "Gemini", 7.755, 28.026, 1.14, "Warm golden giant beside Castor"},
	{"Deneb", "Cygnus", 20.690, 45.280, 1.25, "Distant luminous white supergiant"},
	{"Regulus", "Leo", 10.139, 11.967, 1.35, "Heart of the Lion"},
	{"Polaris", "Ursa Minor", 2.530, 89.264, 1.98, "Steady northern pole star and close double"},
}

var deepSkyCatalog = []fixedObj{
	{"M42 Orion Nebula", "Orion", 5.588, -5.391, 4.0, "Glowing emerald-grey nursery cloud cradling the four Trapezium stars"},
	{"M45 The Pleiades", "Taurus", 3.790, 24.117, 1.6, "Glittering blue-white open cluster of seven sisters veiled in faint dust"},
	{"M31 Andromeda Galaxy", "Andromeda", 0.712, 41.269, 3.4, "Vast elliptical silver spindle accompanied by satellite cores M32 & M110"},
	{"M13 Great Hercules Cluster", "Hercules", 16.695, 36.461, 5.8, "Dense spherical swarm of hundreds of thousands of ancient stars"},
	{"M44 Beehive Cluster", "Cancer", 8.673, 19.667, 3.7, "Rich sparkling swarm of golden and white stars filling the eyepiece"},
	{"M8 Lagoon Nebula", "Sagittarius", 18.063, -24.383, 6.0, "Luminous summer nebula bisected by a dark dust lane"},
	{"M57 Ring Nebula", "Lyra", 18.893, 33.029, 8.8, "Delicate ghostly smoke-ring shell of a dying star"},
	{"M1 Crab Nebula", "Taurus", 5.575, 22.015, 8.4, "Faint filamentary supernova remnant mist"},
	{"M81 Bode's Galaxy", "Ursa Major", 9.926, 69.065, 6.9, "Crisp bright spiral core paired with cigar-shaped neighbor M82"},
}

func activeMeteorShower(month, day int) string {
	md := month*100 + day
	switch {
	case md >= 101 && md <= 106:
		return "Quadrantid Meteor Shower"
	case md >= 419 && md <= 425:
		return "Lyrid Meteor Shower"
	case md >= 503 && md <= 509:
		return "Eta Aquariid Meteor Shower"
	case md >= 809 && md <= 816:
		return "Perseid Meteor Shower (rich zenith meteors)"
	case md >= 1019 && md <= 1025:
		return "Orionid Meteor Shower"
	case md >= 1115 && md <= 1120:
		return "Leonid Meteor Shower"
	case md >= 1211 && md <= 1216:
		return "Geminid Meteor Shower (bright slow fireballs)"
	case md >= 1221 && md <= 1224:
		return "Ursid Meteor Shower"
	default:
		return ""
	}
}

func classifyMoonPhase(deg float64) string {
	switch {
	case deg < 22.5 || deg >= 337.5:
		return "New Moon"
	case deg < 67.5:
		return "Waxing Crescent"
	case deg < 112.5:
		return "First Quarter"
	case deg < 157.5:
		return "Waxing Gibbous"
	case deg < 202.5:
		return "Full Moon"
	case deg < 247.5:
		return "Waning Gibbous"
	case deg < 292.5:
		return "Last Quarter"
	default:
		return "Waning Crescent"
	}
}

func zodiacConstellation(eclLon float64) string {
	names := []string{"Aries", "Taurus", "Gemini", "Cancer", "Leo", "Virgo", "Libra", "Scorpius", "Sagittarius", "Capricornus", "Aquarius", "Pisces"}
	idx := int(math.Floor(normDeg(eclLon)/30.0)) % 12
	return names[idx]
}

func compassDir(az float64) string {
	dirs := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	return dirs[int(math.Floor((normDeg(az)+22.5)/45.0))%8]
}

func normDeg(v float64) float64 {
	r := math.Mod(v, 360.0)
	if r < 0 {
		r += 360.0
	}
	return r
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
