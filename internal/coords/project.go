// Package coords reads and writes common notations for WGS84 coordinates.
package coords

import "math"

// WGS84 ellipsoid.
const (
	wgsA  = 6378137.0
	wgsF  = 1 / 298.257223563
	wgsE2 = wgsF * (2 - wgsF)
	wgsN  = wgsF / (2 - wgsF)
	rad   = math.Pi / 180
)

var (
	wgsE       = math.Sqrt(wgsE2)
	rectifying = wgsA / (1 + wgsN) * (1 + wgsN*wgsN/4 + math.Pow(wgsN, 4)/64 + math.Pow(wgsN, 6)/256)

	// Krueger series to sixth order in the third flattening.
	krAlpha = series([6][6]float64{
		{1. / 2, -2. / 3, 5. / 16, 41. / 180, -127. / 288, 7891. / 37800},
		{0, 13. / 48, -3. / 5, 557. / 1440, 281. / 630, -1983433. / 1935360},
		{0, 0, 61. / 240, -103. / 140, 15061. / 26880, 167603. / 181440},
		{0, 0, 0, 49561. / 161280, -179. / 168, 6601661. / 7257600},
		{0, 0, 0, 0, 34729. / 80640, -3418889. / 1995840},
		{0, 0, 0, 0, 0, 212378941. / 319334400},
	})
	krBeta = series([6][6]float64{
		{1. / 2, -2. / 3, 37. / 96, -1. / 360, -81. / 512, 96199. / 604800},
		{0, 1. / 48, 1. / 15, -437. / 1440, 46. / 105, -1118711. / 3870720},
		{0, 0, 17. / 480, -37. / 840, -209. / 4480, 5569. / 90720},
		{0, 0, 0, 4397. / 161280, -11. / 504, -830251. / 7257600},
		{0, 0, 0, 0, 4583. / 161280, -108847. / 3991680},
		{0, 0, 0, 0, 0, 20648693. / 638668800},
	})
)

func series(c [6][6]float64) (out [6]float64) {
	for j := range c {
		for k := 5; k >= 0; k-- {
			out[j] = (out[j] + c[j][k]) * wgsN
		}
	}
	return
}

// conformal returns the tangent of the conformal latitude.
func conformal(tau float64) float64 {
	h := math.Hypot(1, tau)
	s := math.Sinh(wgsE * math.Atanh(wgsE*tau/h))
	return tau*math.Hypot(1, s) - s*h
}

// geodetic reverses conformal by Newton's method.
func geodetic(tauC float64) float64 {
	tau := tauC / (1 - wgsE2)
	for range 8 {
		t := conformal(tau)
		d := (tauC - t) / math.Hypot(1, t) * (1 + (1-wgsE2)*tau*tau) / ((1 - wgsE2) * math.Hypot(1, tau))
		tau += d
		if math.Abs(d) < 1e-15*math.Max(1, math.Abs(tau)) {
			break
		}
	}
	return tau
}

const utmK0 = 0.9996

// tmForward is the transverse Mercator projection with the UTM scale factor;
// lon is relative to the central meridian.
func tmForward(lat, lon float64) (x, y float64) {
	t := conformal(math.Tan(lat * rad))
	sinL, cosL := math.Sincos(lon * rad)
	xi := math.Atan2(t, cosL)
	eta := math.Asinh(sinL / math.Hypot(t, cosL))
	x, y = eta, xi
	for j, c := range krAlpha {
		k := float64(2 * (j + 1))
		y += c * math.Sin(k*xi) * math.Cosh(k*eta)
		x += c * math.Cos(k*xi) * math.Sinh(k*eta)
	}
	return x * rectifying * utmK0, y * rectifying * utmK0
}

func tmInverse(x, y float64) (lat, lon float64) {
	xi, eta := y/(rectifying*utmK0), x/(rectifying*utmK0)
	xi0, eta0 := xi, eta
	for j, c := range krBeta {
		k := float64(2 * (j + 1))
		xi0 -= c * math.Sin(k*xi) * math.Cosh(k*eta)
		eta0 -= c * math.Cos(k*xi) * math.Sinh(k*eta)
	}
	sh, cos := math.Sinh(eta0), math.Cos(xi0)
	return math.Atan(geodetic(math.Sin(xi0)/math.Hypot(sh, cos))) / rad, math.Atan2(sh, cos) / rad
}

// Polar stereographic projection as used by UPS, without false origin.
var upsScale = 2 * 0.994 * wgsA / math.Sqrt(math.Pow(1+wgsE, 1+wgsE)*math.Pow(1-wgsE, 1-wgsE))

func upsForward(north bool, lat, lon float64) (x, y float64) {
	if !north {
		lat = -lat
	}
	rho := 0.0
	if lat < 90 {
		t := conformal(math.Tan(lat * rad))
		rho = upsScale / (math.Hypot(1, t) + t)
	}
	sin, cos := math.Sincos(lon * rad)
	if north {
		return rho * sin, -rho * cos
	}
	return rho * sin, rho * cos
}

func upsInverse(north bool, x, y float64) (lat, lon float64) {
	rho := math.Hypot(x, y)
	if rho == 0 {
		lat = 90
	} else {
		t := rho / upsScale
		lat = math.Atan(geodetic((1/t-t)/2)) / rad
		if north {
			lon = math.Atan2(x, -y) / rad
		} else {
			lon = math.Atan2(x, y) / rad
		}
	}
	if !north {
		lat = -lat
	}
	return
}

func toECEF(lat, lon float64) (x, y, z float64) {
	sp, cp := math.Sincos(lat * rad)
	sl, cl := math.Sincos(lon * rad)
	n := wgsA / math.Sqrt(1-wgsE2*sp*sp)
	return n * cp * cl, n * cp * sl, n * (1 - wgsE2) * sp
}

func fromECEF(x, y, z float64) (lat, lon, h float64) {
	p := math.Hypot(x, y)
	phi := math.Atan2(z, p*(1-wgsE2))
	for range 20 {
		s := math.Sin(phi)
		n := wgsA / math.Sqrt(1-wgsE2*s*s)
		phi = math.Atan2(z+wgsE2*n*s, p)
	}
	s, c := math.Sincos(phi)
	n := wgsA / math.Sqrt(1-wgsE2*s*s)
	h = p*c + z*s - wgsA*wgsA/n
	return phi / rad, math.Atan2(y, x) / rad, h
}

// webMercatorMax is the latitude limit of EPSG:3857 maps.
const webMercatorMax = 85.0511287798066

func toWebMercator(lat, lon float64) (x, y float64) {
	return wgsA * lon * rad, wgsA * math.Asinh(math.Tan(lat*rad))
}

func fromWebMercator(x, y float64) (lat, lon float64) {
	return math.Atan(math.Sinh(y/wgsA)) / rad, x / wgsA / rad
}
