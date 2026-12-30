// Package grid divides the WGS84 ellipsoid into exactly 2^49 numbered cells
// that have the same area, and nearly the same shape, everywhere on Earth.
//
// Rings are equally spaced in authalic latitude, on which area behaves as on
// a sphere. Ring boundaries in the cell numbering are computed with integers
// only, so every platform numbers the cells identically.
package grid

import (
	"math"
	"math/big"
)

const (
	// Bits is the size of a cell number.
	Bits = 49
	// Cells is the number of cells on Earth.
	Cells = uint64(1) << Bits
	// Rings is the number of latitude rings, chosen so that cells are square.
	Rings = 21027122

	frac = 160 // fractional bits of the fixed-point arithmetic
)

// Fourier coefficients of (authalic - geodetic) latitude for WGS84.
var authalic = [...]float64{
	-0.0022392098386786397982, 2.1308606513250222674e-6, -2.5592576864191225327e-9,
	3.370196525542269215e-12, -4.6675430156255860259e-15, 6.6762882804931336901e-18,
}

func authalicDelta(phi float64) float64 {
	s := 0.0
	for k := len(authalic); k >= 1; k-- {
		s += authalic[k-1] * math.Sin(float64(2*k)*phi)
	}
	return s
}

// piFixed is floor(pi * 2^160).
var piFixed = machinPi()

func machinPi() *big.Int {
	// Machin: pi = 16 atan(1/5) - 4 atan(1/239), with 32 guard bits.
	const guard = 32
	one := new(big.Int).Lsh(big.NewInt(1), frac+guard)
	atanInv := func(x int64) *big.Int {
		sum, term := new(big.Int), new(big.Int).Quo(one, big.NewInt(x))
		x2 := big.NewInt(x * x)
		for n := int64(1); term.Sign() != 0; n += 2 {
			t := new(big.Int).Quo(term, big.NewInt(n))
			if n%4 == 1 {
				sum.Add(sum, t)
			} else {
				sum.Sub(sum, t)
			}
			term.Quo(term, x2)
		}
		return sum
	}
	pi := new(big.Int).Mul(atanInv(5), big.NewInt(16))
	pi.Sub(pi, new(big.Int).Mul(atanInv(239), big.NewInt(4)))
	return pi.Rsh(pi, guard)
}

// before returns how many cells lie in rings 0..i-1, counted from the south
// pole: round(2^49 * sin^2(pi*i / (2*Rings))).
func before(i int64) uint64 {
	if i <= 0 {
		return 0
	}
	if i >= Rings {
		return Cells
	}
	if i > Rings/2 {
		return Cells - before(Rings-i)
	}
	x := new(big.Int).Mul(piFixed, big.NewInt(i))
	x.Quo(x, big.NewInt(2*Rings))
	x2 := new(big.Int).Mul(x, x)
	x2.Rsh(x2, frac)
	sum, term := new(big.Int).Set(x), new(big.Int).Set(x)
	for n := int64(2); ; n += 2 {
		term.Mul(term, x2)
		term.Rsh(term, frac)
		term.Quo(term, big.NewInt(n*(n+1)))
		if term.Sign() == 0 {
			break
		}
		if n%4 == 2 {
			sum.Sub(sum, term)
		} else {
			sum.Add(sum, term)
		}
	}
	sum.Mul(sum, sum)
	sum.Rsh(sum, 2*frac-Bits-1) // one extra bit, for rounding
	return (sum.Uint64() + 1) >> 1
}

// Encode returns the cell that contains a point in degrees. The latitude must
// be within [-90, 90]; any finite longitude is accepted.
func Encode(lat, lon float64) uint64 {
	phi := lat * math.Pi / 180
	beta := phi + authalicDelta(phi)
	i := int64(math.Floor((beta/math.Pi + 0.5) * Rings))
	i = max(0, min(Rings-1, i))
	lo := before(i)
	n := before(i+1) - lo
	return lo + column(lon, n)
}

func column(lon float64, n uint64) uint64 {
	f := math.Mod(lon+180, 360)
	if f < 0 {
		f += 360
	}
	j := uint64(f / 360 * float64(n))
	if j >= n {
		j = 0
	}
	return j
}

// Cell describes one grid cell. All values are in degrees.
type Cell struct {
	Lat, Lon                 float64
	South, North, West, East float64
}

// Decode returns the cell with the given number, which must be below Cells.
func Decode(cell uint64) Cell {
	if cell >= Cells {
		panic("grid: cell out of range")
	}
	// Floating point gets close; integer boundaries decide.
	est := 2 / math.Pi * math.Asin(math.Sqrt((float64(cell)+0.5)/float64(Cells))) * Rings
	i := max(0, min(Rings-1, int64(est)))
	for before(i) > cell {
		i--
	}
	for before(i+1) <= cell {
		i++
	}
	lo := before(i)
	n := float64(before(i+1) - lo)
	j := float64(cell - lo)
	return Cell{
		Lat:   latitude(float64(i) + 0.5),
		Lon:   (j+0.5)/n*360 - 180,
		South: latitude(float64(i)), North: latitude(float64(i + 1)),
		West: j/n*360 - 180, East: (j+1)/n*360 - 180,
	}
}

func latitude(ring float64) float64 {
	beta := (ring/Rings - 0.5) * math.Pi
	phi := beta
	for range 10 { // each step gains more than two digits
		phi = beta - authalicDelta(phi)
	}
	return max(-90, min(90, phi*180/math.Pi))
}
