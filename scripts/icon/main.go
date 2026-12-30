// Command icon draws the program icon: a globe with the six of a die.
package main

import (
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
)

const size, over = 256, 4

func main() {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			var r, g, b, a float64
			for sy := range over {
				for sx := range over {
					// Coordinates on the 64-unit canvas of web/ui/icon.svg.
					px := (float64(x) + (float64(sx)+.5)/over) * 64 / size
					py := (float64(y) + (float64(sy)+.5)/over) * 64 / size
					if c, ok := at(px, py); ok {
						r, g, b, a = r+c[0], g+c[1], b+c[2], a+1
					}
				}
			}
			if a > 0 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(255 * a / (over * over))})
			}
		}
	}
	f, err := os.Create(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

func at(x, y float64) ([3]float64, bool) {
	cx, cy := math.Max(math.Abs(x-32)-18, 0), math.Max(math.Abs(y-32)-18, 0)
	if math.Hypot(cx, cy) > 14 {
		return [3]float64{}, false
	}
	for _, px := range []float64{21, 43} {
		for _, py := range []float64{19, 32, 45} {
			if math.Hypot(x-px, y-py) <= 5 {
				return [3]float64{255, 255, 255}, true
			}
		}
	}
	d := math.Hypot(x-32, y-32)
	e := math.Hypot((x-32)/10, (y-32)/24)
	line := math.Abs(d-24) < 1.25 || d < 24 && (math.Abs(e-1) < .1 || math.Abs(y-32) < 1.25 || math.Abs(math.Abs(y-32)-13) < 1.25)
	if line {
		return [3]float64{120, 169, 159}, true
	}
	return [3]float64{10, 99, 80}, true
}
