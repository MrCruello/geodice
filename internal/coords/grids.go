package coords

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// ---- UTM and UPS ----

type utm struct {
	zone  int // 0 for UPS
	north bool
	e, n  float64
}

func toUTM(lat, lon float64) utm {
	if lat < -80 || lat >= 84 {
		x, y := upsForward(lat > 0, lat, lon)
		return utm{0, lat > 0, x + 2e6, y + 2e6}
	}
	z := int(math.Floor((lon+180)/6)) + 1
	z = max(1, min(60, z))
	switch { // the exceptions around Norway and Svalbard
	case lat >= 56 && lat < 64 && lon >= 3 && lon < 12:
		z = 32
	case lat >= 72 && lon >= 0 && lon < 42:
		z = 31 + 2*int((lon+3)/12)
	}
	x, y := tmForward(lat, lon-float64(6*z-183))
	u := utm{z, lat >= 0, x + 5e5, y}
	if !u.north {
		u.n += 1e7
	}
	return u
}

func fromUTM(u utm) (lat, lon float64, err error) {
	if u.zone == 0 {
		if u.e < 0 || u.e > 4e6 || u.n < 0 || u.n > 4e6 {
			return 0, 0, errors.New("the UPS easting or northing is out of range")
		}
		lat, lon = upsInverse(u.north, u.e-2e6, u.n-2e6)
		return
	}
	if u.zone < 1 || u.zone > 60 {
		return 0, 0, errors.New("the UTM zone must be between 1 and 60")
	}
	if u.e < 0 || u.e > 1e6 || u.n < 0 || u.n > 1e7 {
		return 0, 0, errors.New("the UTM easting or northing is out of range")
	}
	n := u.n
	if !u.north {
		n -= 1e7
	}
	lat, lon = tmInverse(u.e-5e5, n)
	return lat, normLon(lon + float64(6*u.zone-183)), nil
}

func (u utm) String() string {
	h := "S"
	if u.north {
		h = "N"
	}
	if u.zone == 0 {
		return fmt.Sprintf("UPS %s %.2fmE %.2fmN", h, u.e, u.n)
	}
	return fmt.Sprintf("%d%s %.2fmE %.2fmN", u.zone, h, u.e, u.n)
}

// ---- MGRS ----

const (
	letters  = "ABCDEFGHJKLMNPQRSTUVWXYZ" // no I or O
	bands    = "CDEFGHJKLMNPQRSTUVWX"
	polarCol = "ABCFGHJKLPQRSTUXYZ"
)

func toMGRS(lat, lon float64) string {
	u := toUTM(lat, lon)
	e, n := int(u.e), int(u.n)
	var head string
	if u.zone == 0 {
		var zone string
		var col, row int
		east := e >= 2000000
		if east {
			col = e/100000 - 20
		} else {
			col = e/100000 - 8 + 6
		}
		if u.north {
			zone, row = "Y", n/100000-13
			if east {
				zone = "Z"
			}
		} else {
			zone, row = "A", n/100000-8
			if east {
				zone = "B"
			}
		}
		head = zone + " " + polarCol[col:col+1] + letters[row:row+1]
	} else {
		band := bands[min(19, int((lat+80)/8))]
		col := (u.zone-1)%3*8 + e/100000 - 1
		row := n / 100000
		if u.zone%2 == 0 {
			row += 5
		}
		head = fmt.Sprintf("%d%c %c%c", u.zone, band, letters[col], letters[row%20])
	}
	return fmt.Sprintf("%s %05d %05d", head, e%100000, n%100000)
}

// fromMGRS returns the centre of the square and its size in metres.
func fromMGRS(zone int, band, col, row byte, digits string) (lat, lon, size float64, err error) {
	size = 100000
	var de, dn float64
	half := len(digits) / 2
	for i := range half {
		size /= 10
		de += float64(digits[i]-'0') * size
		dn += float64(digits[half+i]-'0') * size
	}
	de += size / 2
	dn += size / 2
	bad := errors.New("this MGRS square does not exist")
	r := strings.IndexByte(letters, row)
	if zone == 0 {
		north := band == 'Y' || band == 'Z'
		c := strings.IndexByte(polarCol, col)
		if c < 0 || r < 0 {
			return 0, 0, 0, bad
		}
		e := float64(20+c) * 1e5
		if band == 'A' || band == 'Y' {
			if c < 6 {
				return 0, 0, 0, bad
			}
			e = float64(8+c-6) * 1e5
		} else if c > 11 {
			return 0, 0, 0, bad
		}
		n := float64(8+r) * 1e5
		if north {
			n = float64(13+r) * 1e5
		}
		lat, lon, err = fromUTM(utm{0, north, e + de, n + dn})
		if err == nil && (north && lat < 83 || !north && lat > -79) {
			err = bad
		}
		return lat, lon, size, err
	}
	b := strings.IndexByte(bands, band)
	c := strings.IndexByte(letters, col) - (zone-1)%3*8
	if b < 0 || c < 0 || c > 7 || r < 0 || r > 19 || zone < 1 || zone > 60 {
		return 0, 0, 0, bad
	}
	if zone%2 == 0 {
		r = (r + 15) % 20
	}
	lo := float64(b*8 - 80)
	hi := lo + 8
	if band == 'X' {
		hi = 84
	}
	// Row letters repeat every 2000 km; the band tells which one is meant.
	best := math.Inf(1)
	for k := range 5 {
		n := float64(k)*2e6 + float64(r)*1e5 + dn
		la, lg, e := fromUTM(utm{zone, b >= 10, float64(c+1)*1e5 + de, n})
		if e != nil {
			continue
		}
		if d := max(0, lo-la, la-hi); d < best {
			best, lat, lon = d, la, lg
		}
	}
	if best > 1 { // a square cut by the band edge may have its centre outside
		return 0, 0, 0, bad
	}
	return lat, lon, size, nil
}

// ---- Plus Codes (Open Location Code) ----

const (
	olcDigits = "23456789CFGHJMPQRVWX"
	olcLat    = 8000 * 3125 // units per degree at 15 digits
	olcLon    = 8000 * 1024
)

func toPlusCode(lat, lon float64, length int) string {
	// Rounding first keeps values such as 78.2, which binary floating point
	// stores as slightly less, on the right side of a cell edge.
	floor := func(v float64) int64 { return int64(math.Floor(math.Round(v*1e6) / 1e6)) }
	la := floor((lat + 90) * olcLat)
	lo := floor((normLon(lon) + 180) * olcLon)
	la = max(0, min(180*olcLat-1, la))
	lo = max(0, lo) % (360 * olcLon)
	var c [15]byte
	for i := 14; i >= 10; i-- {
		c[i] = olcDigits[la%5*4+lo%4]
		la /= 5
		lo /= 4
	}
	for i := 8; i >= 0; i -= 2 {
		c[i], c[i+1] = olcDigits[la%20], olcDigits[lo%20]
		la /= 20
		lo /= 20
	}
	return string(c[:8]) + "+" + string(c[8:length])
}

// area is a decoded rectangle in degrees.
type area struct{ south, west, h, w float64 }

func (a area) centre() (lat, lon float64) { return a.south + a.h/2, a.west + a.w/2 }

func fromPlusCode(s string) (area, error) {
	plus := strings.IndexByte(s, '+')
	if plus != 8 {
		return area{}, errors.New("short Plus Codes need a place name to be understood; use the full code, such as 8FW4V75V+8Q")
	}
	d := s[:plus] + s[plus+1:]
	if t := strings.TrimRight(d[:8], "0"); len(t) < 8 {
		if len(d) != 8 || len(t) == 0 || len(t)%2 != 0 {
			return area{}, errors.New("this is not a valid Plus Code")
		}
		d = t
	}
	if len(d) == 9 || len(d) > 15 {
		return area{}, errors.New("this is not a valid Plus Code")
	}
	a := area{-90, -180, 400, 400}
	for i := 0; i < len(d); i++ {
		v := strings.IndexByte(olcDigits, d[i])
		switch {
		case v < 0:
			return area{}, errors.New("this is not a valid Plus Code")
		case i >= 10:
			a.h /= 5
			a.w /= 4
			a.south += float64(v/4) * a.h
			a.west += float64(v%4) * a.w
		case i%2 == 0:
			a.h /= 20
			a.south += float64(v) * a.h
		default:
			a.w /= 20
			a.west += float64(v) * a.w
		}
	}
	if a.south >= 90 || a.west >= 180 {
		return area{}, errors.New("this Plus Code is outside the Earth")
	}
	return a, nil
}

// ---- Geohash ----

const ghDigits = "0123456789bcdefghjkmnpqrstuvwxyz"

func toGeohash(lat, lon float64, length int) string {
	a := area{-90, -180, 180, 360}
	out := make([]byte, length)
	even := true
	for i := range out {
		v := 0
		for range 5 {
			v <<= 1
			if even {
				a.w /= 2
				if lon >= a.west+a.w {
					a.west += a.w
					v |= 1
				}
			} else {
				a.h /= 2
				if lat >= a.south+a.h {
					a.south += a.h
					v |= 1
				}
			}
			even = !even
		}
		out[i] = ghDigits[v]
	}
	return string(out)
}

func fromGeohash(s string) (area, error) {
	a := area{-90, -180, 180, 360}
	even := true
	for i := range len(s) {
		v := strings.IndexByte(ghDigits, s[i])
		if v < 0 || len(s) > 20 {
			return area{}, errors.New("this is not a valid Geohash")
		}
		for b := 4; b >= 0; b-- {
			bit := float64(v >> b & 1)
			if even {
				a.w /= 2
				a.west += bit * a.w
			} else {
				a.h /= 2
				a.south += bit * a.h
			}
			even = !even
		}
	}
	return a, nil
}

// ---- Maidenhead ----

func toMaidenhead(lat, lon float64, pairs int) string {
	x, y := (normLon(lon)+180)/360, math.Min((lat+90)/180, math.Nextafter(1, 0))
	var out []byte
	for i := range pairs {
		base, first := 24.0, byte('a')
		if i == 0 {
			base, first = 18, 'A'
		} else if i%2 == 1 {
			base, first = 10, '0'
		}
		x, y = x*base, y*base
		out = append(out, first+byte(x), first+byte(y))
		x, y = x-math.Floor(x), y-math.Floor(y)
	}
	return string(out)
}

func fromMaidenhead(s string) (area, error) {
	bad := errors.New("this is not a valid Maidenhead locator")
	s = strings.ToUpper(s)
	if len(s) < 2 || len(s) > 12 || len(s)%2 != 0 {
		return area{}, bad
	}
	a := area{-90, -180, 180, 360}
	for i := 0; i < len(s); i += 2 {
		base, first := 24, byte('A')
		if i == 0 {
			base = 18
		} else if i%4 == 2 {
			base, first = 10, '0'
		}
		x, y := int(s[i])-int(first), int(s[i+1])-int(first)
		if x < 0 || y < 0 || x >= base || y >= base {
			return area{}, bad
		}
		a.w /= float64(base)
		a.h /= float64(base)
		a.west += float64(x) * a.w
		a.south += float64(y) * a.h
	}
	return a, nil
}
