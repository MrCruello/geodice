package grid

import (
	"math"
	"math/rand/v2"
	"testing"
)

const a, f = 6378137.0, 1 / 298.257223563

func ecef(lat, lon float64) (x, y, z float64) {
	e2 := f * (2 - f)
	p, l := lat*math.Pi/180, lon*math.Pi/180
	n := a / math.Sqrt(1-e2*math.Sin(p)*math.Sin(p))
	return n * math.Cos(p) * math.Cos(l), n * math.Cos(p) * math.Sin(l), n * (1 - e2) * math.Sin(p)
}

func dist(lat1, lon1, lat2, lon2 float64) float64 {
	x1, y1, z1 := ecef(lat1, lon1)
	x2, y2, z2 := ecef(lat2, lon2)
	return math.Sqrt((x1-x2)*(x1-x2) + (y1-y2)*(y1-y2) + (z1-z2)*(z1-z2))
}

func TestPi(t *testing.T) {
	if v, _ := piFixed.Float64(); math.Ldexp(v, -160) != math.Pi {
		t.Fatal("pi is wrong")
	}
}

func TestPrecisionIsUniform(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(1, 2))
	n := 400000
	if testing.Short() {
		n = 20000
	}
	bands := make([]float64, 9)
	for range n {
		// Uniform in latitude, so that polar regions are well covered.
		lat, lon := r.Float64()*180-90, r.Float64()*360-180
		c := Decode(Encode(lat, lon))
		d := dist(lat, lon, c.Lat, c.Lon)
		b := int(math.Abs(lat) / 10)
		bands[b] = max(bands[b], d)
	}
	for b, d := range bands {
		t.Logf("latitude %d-%d: max error %.3f m", b*10, b*10+10, d)
		if d < 0.64 || d > 0.69 {
			t.Errorf("latitude band %d: max error %.3f m", b*10, d)
		}
	}
}

func TestCellShape(t *testing.T) {
	t.Parallel()
	for lat := -89.99; lat < 90; lat += 0.37 {
		c := Decode(Encode(lat, 12.3))
		h := dist(c.South, c.Lon, c.North, c.Lon)
		w := dist(c.Lat, c.West, c.Lat, c.East)
		if area := h * w; math.Abs(area-0.90609) > 0.002 {
			t.Errorf("lat %.2f: area %.5f", lat, area)
		}
		if ratio := h / w; math.Abs(ratio-1) > 0.01 {
			t.Errorf("lat %.2f: %.4f x %.4f m", lat, h, w)
		}
	}
}

func TestPoles(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(3, 4))
	worst := 0.0
	for range 50000 {
		lat := 90 - r.Float64()*1e-4 // within 11 m
		if r.IntN(2) == 0 {
			lat = -lat
		}
		lon := r.Float64()*360 - 180
		c := Decode(Encode(lat, lon))
		worst = max(worst, dist(lat, lon, c.Lat, c.Lon))
	}
	t.Logf("worst error within 11 m of a pole: %.3f m", worst)
	if worst > 0.9 {
		t.Error("too large")
	}
}

func TestEveryCellRoundTrips(t *testing.T) {
	t.Parallel()
	check := func(cell uint64) {
		t.Helper()
		c := Decode(cell)
		if got := Encode(c.Lat, c.Lon); got != cell {
			t.Fatalf("cell %d -> %v -> %d", cell, c, got)
		}
		// Eight decimals, as displayed, must still identify the cell.
		rd := func(v float64) float64 { return math.Round(v*1e8) / 1e8 }
		if got := Encode(rd(c.Lat), rd(c.Lon)); got != cell {
			t.Fatalf("cell %d changes after rounding", cell)
		}
	}
	for i := uint64(0); i < 2000; i++ {
		check(i)
		check(Cells - 1 - i)
		check(Cells/2 - 1000 + i)
	}
	r := rand.New(rand.NewPCG(5, 6))
	for range 100000 {
		check(r.Uint64N(Cells))
	}
}

func TestEdges(t *testing.T) {
	for _, lat := range []float64{-90, -45, 0, 45, 90} {
		if Encode(lat, 180) != Encode(lat, -180) {
			t.Errorf("antimeridian differs at %v", lat)
		}
		if Encode(lat, 10) != Encode(lat, 370) {
			t.Errorf("wrap differs at %v", lat)
		}
	}
	if before(1) != 3 || before(Rings/2) != Cells/2 || before(Rings-1) != Cells-3 {
		t.Error("ring boundaries", before(1), before(Rings/2))
	}
}
