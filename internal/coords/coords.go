package coords

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Point is a parsed coordinate.
type Point struct {
	Lat, Lon float64
	Format   string  // identifier from Formats
	Error    float64 // how far, in metres, the notation itself may be off
	Warnings []string
}

// Format describes a supported notation.
type Format struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Example string `json:"example"`
}

// Formats lists the notations in display order.
var Formats = []Format{
	{"dd", "Decimal degrees", "48.8583701, 2.2944813"},
	{"dms", "Degrees, minutes, seconds", `48°51'30.132"N 2°17'40.133"E`},
	{"ddm", "Degrees, decimal minutes", "48°51.50221'N 2°17.66888'E"},
	{"utm", "UTM / UPS", "31N 448250.60mE 5411951.60mN"},
	{"mgrs", "MGRS / USNG", "31U DQ 48250 11951"},
	{"plus", "Plus Code", "8FW4V75V+8QXV"},
	{"geohash", "Geohash", "u09tunqu9k36"},
	{"maidenhead", "Maidenhead locator", "JN18du56ia12"},
	{"mercator", "Web Mercator (EPSG:3857)", "255420.49, 6250863.84"},
	{"ecef", "ECEF X, Y, Z (metres)", "4200938.38, 168321.83, 4780210.85"},
	{"geo", "geo: URI", "geo:48.8583701,2.2944813"},
}

// Name returns the display name of a format identifier.
func Name(id string) string {
	for _, f := range Formats {
		if f.ID == id {
			return f.Name
		}
	}
	return id
}

func normLon(l float64) float64 {
	l = math.Mod(l+180, 360)
	if l < 0 {
		l += 360
	}
	return l - 180
}

// Render writes a point in every notation, keyed by format identifier. A
// notation that does not cover the point is left out.
func Render(lat, lon float64) map[string]string {
	lon = normLon(lon)
	x, y, z := toECEF(lat, lon)
	m := map[string]string{
		"dd":         fmt.Sprintf("%.7f, %.7f", lat, lon),
		"geo":        fmt.Sprintf("geo:%.7f,%.7f", lat, lon),
		"dms":        sexagesimal(lat, "NS", true) + " " + sexagesimal(lon, "EW", true),
		"ddm":        sexagesimal(lat, "NS", false) + " " + sexagesimal(lon, "EW", false),
		"utm":        toUTM(lat, lon).String(),
		"mgrs":       toMGRS(lat, lon),
		"plus":       toPlusCode(lat, lon, 13),
		"geohash":    toGeohash(lat, lon, 12),
		"maidenhead": toMaidenhead(lat, lon, 6),
		"ecef":       fmt.Sprintf("%.2f, %.2f, %.2f", x, y, z),
	}
	if math.Abs(lat) <= webMercatorMax {
		mx, my := toWebMercator(lat, lon)
		m["mercator"] = fmt.Sprintf("%.2f, %.2f", mx, my)
	}
	return m
}

func sexagesimal(v float64, hemi string, seconds bool) string {
	h := hemi[0]
	if v < 0 {
		h, v = hemi[1], -v
	}
	// Whole units avoid results such as 59.9999 rounding up to 60.
	if seconds {
		u := int64(math.Round(v * 3600e3))
		return fmt.Sprintf("%d°%02d'%02d.%03d\"%c", u/3600e3, u/60e3%60, u/1e3%60, u%1e3, h)
	}
	u := int64(math.Round(v * 60e5))
	return fmt.Sprintf("%d°%02d.%05d'%c", u/60e5, u/1e5%60, u%1e5, h)
}

var (
	reUTM = regexp.MustCompile(`^(?:UTM\s*)?(?:ZONE\s*)?(\d{1,2})\s*(NORTH|SOUTH|[C-HJ-NP-X])[\s,]+(\d+(?:\.\d+)?)\s*(?:M?E|M)?[\s,]+(\d+(?:\.\d+)?)\s*(?:M?N|M)?$`)
	reUPS = regexp.MustCompile(`^(?:UPS\s*(NORTH|SOUTH|[NSABYZ])|([ABYZ]))[\s,]+(\d+(?:\.\d+)?)\s*(?:M?E|M)?[\s,]+(\d+(?:\.\d+)?)\s*(?:M?N|M)?$`)
	reMGR = regexp.MustCompile(`^(?:MGRS|USNG)?(\d{1,2})?([A-HJ-NP-Z])([A-HJ-NP-Z])([A-HJ-NP-Z])(\d*)$`)
	rePls = regexp.MustCompile(`^[23456789CFGHJMPQRVWX0]{2,8}\+[23456789CFGHJMPQRVWX]*$`)
	reMai = regexp.MustCompile(`^[A-R]{2}\d{2}(?:[A-X]{2}(?:\d{2}(?:[A-X]{2}(?:\d{2})?)?)?)?$`)
	reGeo = regexp.MustCompile(`^[0-9B-HJKMNP-Z]{1,20}$`)
	reURI = regexp.MustCompile(`^GEO:([-+]?\d+(?:\.\d+)?),([-+]?\d+(?:\.\d+)?)(?:,([-+]?\d+(?:\.\d+)?))?((?:;[^?]*)?)(?:\?.*)?$`)
	reNum = regexp.MustCompile(`^[-+]?(?:\d+(?:\.\d*)?|\.\d+)$`)
	// Two numbers with a comma as the decimal sign, as written in much of Europe.
	reEur = regexp.MustCompile(`^([-+]?\d+),(\d+)(?:\s*;\s*|\s+)([-+]?\d+),(\d+)$`)
)

var errUnknown = errors.New("this coordinate was not recognised; check it, or choose its format from the list")

// Parse reads a coordinate. The format is an identifier from Formats, or
// empty or "auto" to detect it.
func Parse(text, format string) (Point, error) {
	s := strings.TrimSpace(clean.Replace(text))
	if len(s) > 200 {
		return Point{}, errors.New("this text is too long to be a coordinate")
	}
	if s == "" {
		return Point{}, errors.New("enter a coordinate")
	}
	s = strings.ToUpper(s)
	auto := format == "" || format == "auto"
	var p Point
	var err error
	if auto {
		p, err = detect(s)
	} else {
		p, err = parseAs(s, format)
	}
	if err != nil {
		return Point{}, err
	}
	if math.IsNaN(p.Lat) || math.IsNaN(p.Lon) || p.Lat < -90.0000001 || p.Lat > 90.0000001 {
		return Point{}, errors.New("the latitude must be between -90 and 90 degrees")
	}
	p.Lat = max(-90, min(90, p.Lat))
	p.Lon = normLon(p.Lon)
	return p, nil
}

var clean = strings.NewReplacer(
	"\u2212", "-", "\u2013", "-", "\u2010", "-", "\u2011", "-",
	"\u00a0", " ", "\u202f", " ", "\u2009", " ", "\u200b", "", "\ufeff", "", "\u200e", "", "\u200f", "",
	"\u2032", "'", "\u2019", "'", "\u2018", "'", "\u00b4", "'", "`", "'",
	"\u2033", "\"", "\u201d", "\"", "\u201c", "\"", "''", "\"",
	"\u00ba", "°", "\u02da", "°", "\t", " ", "\n", " ", "\r", " ",
)

func detect(s string) (Point, error) {
	if strings.HasPrefix(s, "GEO:") {
		return parseAs(s, "geo")
	}
	if reUTM.MatchString(s) || reUPS.MatchString(s) {
		return parseAs(s, "utm")
	}
	joined := strings.ReplaceAll(s, " ", "")
	if rePls.MatchString(joined) {
		return parseAs(s, "plus")
	}
	if nums, ok := plainNumbers(s); ok {
		switch {
		case len(nums) == 3 && math.Abs(math.Sqrt(nums[0]*nums[0]+nums[1]*nums[1]+nums[2]*nums[2])-6.37e6) < 1e6:
			return parseAs(s, "ecef")
		case len(nums) == 2 && (math.Abs(nums[0]) > 1000 || math.Abs(nums[1]) > 1000):
			p, err := parseAs(s, "mercator")
			p.Warnings = append(p.Warnings, "Read as Web Mercator metres. If this is UTM, add the zone, for example 31N.")
			return p, err
		}
	}
	// Notations made of one group of letters and digits can overlap.
	var found []Point
	for _, f := range []string{"mgrs", "maidenhead", "geohash"} {
		if f != "mgrs" && strings.Contains(s, " ") {
			continue
		}
		// Short text made only of letters is more likely a word than a Geohash.
		if f == "geohash" && (len(s) < 4 || len(s) < 10 && !strings.ContainsAny(s, "0123456789") || !strings.ContainsAny(s, "BCDEFGHJKMNPQRSTUVWXYZ")) {
			continue
		}
		if p, err := parseAs(s, f); err == nil {
			found = append(found, p)
		}
	}
	if len(found) > 0 {
		p := found[0]
		for _, o := range found[1:] {
			p.Warnings = append(p.Warnings, fmt.Sprintf("Read as %s, but this could also be a %s. Choose the format if this is wrong.", Name(p.Format), Name(o.Format)))
		}
		return p, nil
	}
	if reMGR.MatchString(joined) {
		return parseAs(s, "mgrs") // for its more helpful error
	}
	return parseDegrees(s, "")
}

func parseAs(s, format string) (Point, error) {
	joined := strings.ReplaceAll(s, " ", "")
	p := Point{Format: format}
	fromArea := func(a area, err error) (Point, error) {
		if err != nil {
			return Point{}, err
		}
		p.Lat, p.Lon = a.centre()
		p.Error = math.Hypot(a.h/2, a.w/2*math.Cos(p.Lat*rad)) * 111320
		return p, nil
	}
	switch format {
	case "dd", "dms", "ddm":
		return parseDegrees(s, format)
	case "geo":
		m := reURI.FindStringSubmatch(joined)
		if m == nil {
			return Point{}, errors.New("this is not a valid geo: URI")
		}
		if c := strings.Index(m[4], ";CRS="); c >= 0 && !strings.HasPrefix(m[4][c+5:]+";", "WGS84;") {
			return Point{}, errors.New("only WGS84 geo: URIs are supported")
		}
		q, err := parseDegrees(m[1]+","+m[2], "dd")
		q.Format = "geo"
		if m[3] != "" {
			q.Warnings = append(q.Warnings, "The altitude was ignored.")
		}
		return q, err
	case "utm":
		var u utm
		if m := reUTM.FindStringSubmatch(s); m != nil {
			u.zone, _ = strconv.Atoi(m[1])
			if u.zone == 0 {
				return Point{}, errors.New("the UTM zone must be between 1 and 60")
			}
			switch m[2] {
			case "N", "NORTH":
				u.north = true
			case "S", "SOUTH":
				if m[2] == "S" {
					p.Warnings = append(p.Warnings, "S was read as the southern hemisphere, not as latitude band S.")
				}
			default:
				u.north = m[2][0] > 'M'
			}
			u.e, _ = strconv.ParseFloat(m[3], 64)
			u.n, _ = strconv.ParseFloat(m[4], 64)
			p.Error = decimalsError(m[3], 1)
		} else if m := reUPS.FindStringSubmatch(s); m != nil {
			u.north = strings.Contains("N NORTH Y Z", m[1]+m[2])
			u.e, _ = strconv.ParseFloat(m[3], 64)
			u.n, _ = strconv.ParseFloat(m[4], 64)
			p.Error = decimalsError(m[3], 1)
		} else {
			return Point{}, errors.New("write UTM as zone, hemisphere, easting, northing: 31N 448250.60 5411951.60")
		}
		var err error
		p.Lat, p.Lon, err = fromUTM(u)
		return p, err
	case "mgrs":
		m := reMGR.FindStringSubmatch(joined)
		if m == nil || len(m[5])%2 != 0 || len(m[5]) > 10 {
			return Point{}, errors.New("write MGRS like 31U DQ 48250 11951, with as many digits for the easting as for the northing")
		}
		polar := strings.Contains("ABYZ", m[2])
		if polar != (m[1] == "") {
			return Point{}, errors.New("this MGRS zone does not exist")
		}
		zone, _ := strconv.Atoi(m[1])
		var size float64
		var err error
		if !polar && zone == 0 {
			return Point{}, errors.New("this MGRS zone does not exist")
		}
		p.Lat, p.Lon, size, err = fromMGRS(zone, m[2][0], m[3][0], m[4][0], m[5])
		p.Error = size * math.Sqrt2 / 2
		return p, err
	case "plus":
		if !rePls.MatchString(joined) {
			return Point{}, errors.New("this is not a valid Plus Code")
		}
		return fromArea(fromPlusCode(joined))
	case "geohash":
		if !reGeo.MatchString(s) {
			return Point{}, errors.New("this is not a valid Geohash")
		}
		return fromArea(fromGeohash(strings.ToLower(s)))
	case "maidenhead":
		if !reMai.MatchString(s) && len(s) != 2 {
			return Point{}, errors.New("this is not a valid Maidenhead locator")
		}
		return fromArea(fromMaidenhead(s))
	case "mercator":
		n, ok := plainNumbers(s)
		if !ok || len(n) != 2 {
			return Point{}, errors.New("write Web Mercator as X, Y in metres")
		}
		if math.Abs(n[0]) > 20037508.35 || math.Abs(n[1]) > 20037508.35 {
			return Point{}, errors.New("these values are outside the Web Mercator map; for UTM, add the zone, for example 31N")
		}
		p.Lat, p.Lon = fromWebMercator(n[0], n[1])
		p.Error = decimalsError(firstNumber(s), 1)
		return p, nil
	case "ecef":
		n, ok := plainNumbers(s)
		if !ok || len(n) != 3 {
			return Point{}, errors.New("write ECEF as X, Y, Z in metres")
		}
		if math.Sqrt(n[0]*n[0]+n[1]*n[1]+n[2]*n[2]) < 1e6 {
			return Point{}, errors.New("this ECEF point is too close to the centre of the Earth")
		}
		var h float64
		p.Lat, p.Lon, h = fromECEF(n[0], n[1], n[2])
		p.Error = decimalsError(firstNumber(s), 1)
		if math.Abs(h) > 1 {
			p.Warnings = append(p.Warnings, fmt.Sprintf("The height of %.0f m was ignored.", h))
		}
		return p, nil
	}
	return Point{}, fmt.Errorf("unknown format %q", format)
}

func plainNumbers(s string) ([]float64, bool) {
	if m := reEur.FindStringSubmatch(s); m != nil {
		s = m[1] + "." + m[2] + " " + m[3] + "." + m[4]
	}
	var out []float64
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' || r == ';' }) {
		if !reNum.MatchString(f) {
			return nil, false
		}
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return nil, false
		}
		out = append(out, v)
	}
	return out, len(out) > 0
}

func firstNumber(s string) string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' || r == ';' })[0]
}

// decimalsError is the rounding error, in metres, of two values written like
// num in a unit of the given length.
func decimalsError(num string, unit float64) float64 {
	d := 0
	if i := strings.IndexByte(num, '.'); i >= 0 {
		d = len(num) - i - 1
	}
	return unit * math.Pow(10, -float64(d)) / 2 * math.Sqrt2
}

type angle struct {
	value    float64
	parts    int
	hemi     byte // N, S, E, W or 0
	accuracy float64
}

// parseDegrees reads latitude and longitude in degrees, with optional minutes
// and seconds. want is "dd", "ddm", "dms" or empty for any of them.
func parseDegrees(s, want string) (Point, error) {
	if m := reEur.FindStringSubmatch(s); m != nil {
		s = m[1] + "." + m[2] + ", " + m[3] + "." + m[4]
	}
	a, b, err := splitAngles(s)
	if err != nil {
		return Point{}, err
	}
	x, err := parseAngle(a)
	if err != nil {
		return Point{}, err
	}
	y, err := parseAngle(b)
	if err != nil {
		return Point{}, err
	}
	isLon := func(h byte) bool { return h == 'E' || h == 'W' }
	isLat := func(h byte) bool { return h == 'N' || h == 'S' }
	if isLon(x.hemi) && !isLon(y.hemi) || isLat(y.hemi) && !isLat(x.hemi) {
		x, y = y, x
	}
	if isLon(x.hemi) || isLat(y.hemi) {
		return Point{}, errors.New("one value must be a latitude (N or S) and the other a longitude (E or W)")
	}
	if math.Abs(x.value) > 90 {
		return Point{}, errors.New("the latitude must be between -90 and 90 degrees; write the latitude first, or add N/S and E/W")
	}
	if math.Abs(y.value) > 360 {
		return Point{}, errors.New("the longitude is out of range")
	}
	format := []string{"", "dd", "ddm", "dms"}[max(x.parts, y.parts)]
	if want != "" && want != format {
		return Point{}, fmt.Errorf("this is not in the format %q", Name(want))
	}
	p := Point{Lat: x.value, Lon: y.value, Format: format}
	p.Error = math.Hypot(x.accuracy, y.accuracy*math.Cos(x.value*rad)) * 111320
	return p, nil
}

var reAngleTokens = regexp.MustCompile(`[-+]?(?:\d+(?:\.\d*)?|\.\d+)|[NSEW]|[°'",;:]`)

func splitAngles(s string) (a, b []string, err error) {
	s = strings.NewReplacer("LATITUDE", " ", "LONGITUDE", " ", "LAT", " ", "LONG", " ", "LON", " ", "DEG", "°", "=", " ").Replace(s)
	s = strings.NewReplacer("NORTH", "N", "SOUTH", "S", "EAST", "E", "WEST", "W").Replace(s)
	s = strings.TrimPrefix(strings.TrimSpace(s), ":")
	if strings.TrimSpace(reAngleTokens.ReplaceAllString(s, "")) != "" {
		return nil, nil, errUnknown
	}
	tok := reAngleTokens.FindAllString(s, -1)
	for i, t := range tok {
		if t == "," || t == ";" {
			return tok[:i], tok[i+1:], nil
		}
	}
	var hemi, nums []int
	for i, t := range tok {
		if strings.Contains("NSEW", t) {
			hemi = append(hemi, i)
		} else if t[0] == '-' || t[0] == '+' || t[0] == '.' || t[0] >= '0' && t[0] <= '9' {
			nums = append(nums, i)
		}
	}
	if len(hemi) == 2 && len(nums) >= 2 {
		cut := hemi[0] + 1
		if hemi[0] < nums[0] { // letters come before the numbers
			cut = hemi[1]
		}
		return tok[:cut], tok[cut:], nil
	}
	if len(hemi) != 0 || len(nums)%2 != 0 || len(nums) == 0 || len(nums) > 6 {
		return nil, nil, errUnknown
	}
	cut := nums[len(nums)/2]
	return tok[:cut], tok[cut:], nil
}

func parseAngle(tok []string) (angle, error) {
	var a angle
	var nums []string
	units := "°'\""
	neg := false
	closed := false // a letter after the numbers ends the angle
	for _, t := range tok {
		if closed {
			return a, errUnknown
		}
		switch {
		case strings.Contains("NSEW", t):
			if a.hemi != 0 {
				return a, errUnknown
			}
			a.hemi = t[0]
			closed = len(nums) > 0
		case t == ":":
		case strings.Contains(units, t):
			// A unit sign must match the position of the number before it.
			if len(nums) == 0 || len(nums) > 3 || []string{"°", "'", "\""}[len(nums)-1] != t {
				return a, errors.New("the degree, minute and second signs are not in order")
			}
		case t == "," || t == ";":
			return a, errUnknown
		default:
			nums = append(nums, t)
		}
	}
	if len(nums) == 0 || len(nums) > 3 {
		return a, errUnknown
	}
	a.parts = len(nums)
	scale := 1.0
	for i, n := range nums {
		if i == 0 && n[0] == '-' {
			neg = true
			n = n[1:]
		} else if i == 0 && n[0] == '+' {
			n = n[1:]
		}
		v, err := strconv.ParseFloat(n, 64)
		if err != nil || n[0] == '-' || n[0] == '+' {
			return a, errUnknown
		}
		if i > 0 && v >= 60 {
			return a, errors.New("minutes and seconds must be below 60")
		}
		if i < len(nums)-1 && strings.Contains(n, ".") && v != math.Trunc(v) {
			return a, errors.New("only the last part of an angle may have decimals")
		}
		a.value += v / scale
		a.accuracy = decimalsError(n, 1/scale) / math.Sqrt2
		scale *= 60
	}
	if neg && a.hemi != 0 {
		return a, errors.New("use either a minus sign or N/S/E/W, not both")
	}
	if neg || a.hemi == 'S' || a.hemi == 'W' {
		a.value = -a.value
	}
	return a, nil
}
