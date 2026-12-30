package coords

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/MrCruello/geodice/internal/grid"
)

func metres(lat1, lon1, lat2, lon2 float64) float64 {
	x1, y1, z1 := toECEF(lat1, lon1)
	x2, y2, z2 := toECEF(lat2, lon2)
	return math.Sqrt((x1-x2)*(x1-x2) + (y1-y2)*(y1-y2) + (z1-z2)*(z1-z2))
}

// reference.json was produced by independent libraries: PROJ (UTM, UPS, Web
// Mercator, ECEF), GEOTRANS (MGRS), Google's Open Location Code and pygeohash.
func TestAgainstReferenceLibraries(t *testing.T) {
	raw, err := os.ReadFile("testdata/reference.json")
	if err != nil {
		t.Fatal(err)
	}
	var refs []struct {
		Lat, Lon, E, N, X, Y, Z, Mx, My float64
		Zone                            int
		North                           bool
		Mgrs, Plus, Geohash             string
	}
	if err := json.Unmarshal(raw, &refs); err != nil {
		t.Fatal(err)
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.0005 }
	for _, r := range refs {
		u := toUTM(r.Lat, r.Lon)
		if u.zone != r.Zone || u.north != r.North || !near(u.e, r.E) || !near(u.n, r.N) {
			t.Errorf("%v %v: UTM %+v, want %d %v %f %f", r.Lat, r.Lon, u, r.Zone, r.North, r.E, r.N)
		}
		m := strings.ReplaceAll(toMGRS(r.Lat, r.Lon), " ", "")
		// MGRS cuts off decimals, so a tiny difference can change the last digit.
		onEdge := math.Abs(r.E-math.Round(r.E)) < 0.001 || math.Abs(r.N-math.Round(r.N)) < 0.001
		if m != strings.TrimLeft(r.Mgrs, "0 ") && !onEdge {
			t.Errorf("%v %v: MGRS %s, want %s", r.Lat, r.Lon, m, r.Mgrs)
		}
		if p, err := Parse(r.Mgrs, "mgrs"); err != nil || metres(p.Lat, p.Lon, r.Lat, r.Lon) > 0.75 {
			t.Errorf("%s: read as %+v (%v), want %v %v", r.Mgrs, p, err, r.Lat, r.Lon)
		}
		if p := toPlusCode(r.Lat, r.Lon, 12); p != r.Plus {
			t.Errorf("%v %v: Plus Code %s, want %s", r.Lat, r.Lon, p, r.Plus)
		}
		if g := toGeohash(r.Lat, r.Lon, 12); g != r.Geohash {
			t.Errorf("%v %v: Geohash %s, want %s", r.Lat, r.Lon, g, r.Geohash)
		}
		if x, y, z := toECEF(r.Lat, r.Lon); !near(x, r.X) || !near(y, r.Y) || !near(z, r.Z) {
			t.Errorf("%v %v: ECEF", r.Lat, r.Lon)
		}
		if math.Abs(r.Lat) < 85 {
			if x, y := toWebMercator(r.Lat, r.Lon); !near(x, r.Mx) || !near(y, r.My) {
				t.Errorf("%v %v: Web Mercator", r.Lat, r.Lon)
			}
		}
	}
}

func TestEveryNotationRoundTrips(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 1))
	pts := [][2]float64{{90, 0}, {-90, 0}, {0, 0}, {0, 180}, {0, -180}, {84, 5}, {-80, 5}, {83.9999, 179.9999}, {59.99999999, 9.99999999}, {-1e-9, -1e-9}}
	for range 30000 {
		pts = append(pts, [2]float64{r.Float64()*180 - 90, r.Float64()*360 - 180})
	}
	for _, f := range Formats {
		if p, err := Parse(f.Example, ""); err != nil || p.Format != f.ID || metres(p.Lat, p.Lon, 48.8583701, 2.2944813) > 3 {
			t.Errorf("example for %s: %+v %v", f.ID, p, err)
		}
	}
	limit := map[string]float64{"dd": 0.01, "geo": 0.01, "dms": 0.03, "ddm": 0.02, "utm": 0.01, "mgrs": 0.75, "plus": 0.15, "geohash": 0.03, "maidenhead": 2.3, "mercator": 0.01, "ecef": 0.02}
	for _, p := range pts {
		for id, text := range Render(p[0], p[1]) {
			for _, f := range []string{id, "auto"} {
				if f == "auto" && strings.Trim(text, "0123456789") == "" {
					continue // a Geohash without letters needs its format chosen
				}
				q, err := Parse(text, f)
				if err != nil {
					t.Fatalf("%v %s %q: %v", p, f, text, err)
				}
				if f == "auto" && (len(q.Warnings) > 0 || id == "mercator" && math.Abs(p[0])+math.Abs(p[1]) < 0.03) {
					continue // overlapping notations, reported to the user
				}
				if q.Format != id {
					t.Fatalf("%q detected as %s, want %s", text, q.Format, id)
				}
				if d := metres(p[0], p[1], q.Lat, q.Lon); d > limit[id] {
					t.Fatalf("%v %q: %.3f m off", p, text, d)
				}
			}
		}
	}
}

// Showing a decoded cell in a precise notation and reading it back must lead
// to the same cell, and so to the same words.
func TestNotationsKeepTheCell(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 2))
	for range 20000 {
		cell := r.Uint64N(grid.Cells)
		c := grid.Decode(cell)
		m := Render(c.Lat, c.Lon)
		for _, id := range []string{"dd", "geo", "dms", "ddm", "utm", "plus", "geohash", "mercator", "ecef"} {
			if m[id] == "" {
				continue
			}
			p, err := Parse(m[id], id)
			if err != nil || grid.Encode(p.Lat, p.Lon) != cell {
				t.Fatalf("%s %q changes the cell (%v)", id, m[id], err)
			}
		}
	}
}

func TestParse(t *testing.T) {
	const lat, lon = 48.858370, 2.294481
	for in, format := range map[string]string{
		"48.858370, 2.294481":                  "dd",
		"48.858370 2.294481":                   "dd",
		"48,858370 2,294481":                   "dd",
		"48,858370; 2,294481":                  "dd",
		"N48.858370 E2.294481":                 "dd",
		"2.294481E 48.858370N":                 "dd",
		"lat: 48.858370, lon: 2.294481":        "dd",
		"48.858370° N, 2.294481° E":            "dd",
		"48°51'30.132\"N 2°17'40.1316\"E":      "dms",
		"48°51′30.132″N, 2°17′40.1316″E":       "dms",
		"N 48 51 30.132 E 2 17 40.1316":        "dms",
		"48:51:30.132 2:17:40.1316":            "dms",
		"48 51.5022 2 17.66886":                "ddm",
		"48°51.5022'N 2°17.66886'E":            "ddm",
		"geo:48.858370,2.294481;u=10":          "geo",
		"8FW4V75V+8Q":                          "plus",
		"31N 448250.6 5411951.6":               "utm",
		"31U 448250.6 5411951.6":               "utm",
		"UTM zone 31 North 448250.6 5411951.6": "utm",
		"31UDQ4825011951":                      "mgrs",
		"31u dq 48250 11951":                   "mgrs",
		"MGRS 31U DQ 48250 11951":              "mgrs",
		"u09tunquc":                            "geohash",
	} {
		p, err := Parse(in, "")
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if d := metres(p.Lat, p.Lon, lat, lon); p.Format != format || d > 12 {
			t.Errorf("%q: %+v, %.1f m off", in, p, d)
		}
	}
	for _, in := range []string{
		"", "hello", "91, 0", "0, 400", "48", "1 2 3", "48°61'N 2°E", "48.5°30'N 2°E", "-48N 2E", "48N 2N",
		"48' 2°", "99Z 1 2", "61N 448251 5411932", "31U DQ 4825 11932", "31U ZZ 11 11", "V75V+8Q",
		"geo:48,2;crs=nad27", "0,0;0", "NaN, NaN", "1e5, 3", "Inf Inf", "31U DG 48250 11951", strings.Repeat("1", 300),
	} {
		if p, err := Parse(in, ""); err == nil {
			t.Errorf("%q accepted as %+v", in, p)
		}
	}
	if p, _ := Parse("48.86, 2.29", ""); p.Error < 300 || p.Error > 1200 {
		t.Errorf("error estimate %v", p.Error)
	}
	if p, _ := Parse("4QFJ12345678", ""); p.Format != "mgrs" || len(p.Warnings) == 0 {
		t.Errorf("overlap not reported: %+v", p)
	}
}

func FuzzParse(f *testing.F) {
	for _, x := range Formats {
		f.Add(x.Example, x.ID)
	}
	f.Fuzz(func(t *testing.T, s, format string) {
		for _, id := range []string{format, "", "mgrs", "geohash", "dms", "utm"} {
			if p, err := Parse(s, id); err == nil {
				if !(p.Lat >= -90 && p.Lat <= 90 && p.Lon >= -180 && p.Lon < 180.0000001) {
					t.Fatalf("%q: %+v", s, p)
				}
				Render(p.Lat, p.Lon)
			}
		}
	})
}
