// SPDX-License-Identifier: GPL-3.0-only

package blocks

import (
	"math"

	"github.com/franckKyete/pigeon/internal/provider"
)

const (
	card  = 0x171717 // what the panel writes on
	amber = 0xe9b44c // pigeon's own colour for warnings

	readable  = 4.5  // the least contrast that stays as it is
	lightened = 5.0  // what a darker colour is raised to
	amberHue  = 35.0 // degrees on either side
	grey      = 0.04 // less chroma than this is no colour
)

// Shown is what may be drawn of a sender's colour. An unset result means
// pigeon's normal text colour. Greys, black and white become that; a colour too
// dark for the card is made lighter in the same hue; and one close to amber is
// dropped. Hues and lightness are those of Oklab, in which the eye's sense of
// "the same colour" is measured.
func Shown(c provider.Colour) provider.Colour {
	if !c.Set {
		return provider.Colour{}
	}
	l, chroma, hue := oklch(c.RGB)
	if chroma < grey {
		return provider.Colour{}
	}
	rgb := c.RGB & 0xffffff
	if Contrast(rgb, card) < readable {
		low, high := l, 1.0
		for range 30 {
			mid := (low + high) / 2
			if Contrast(fromOklch(mid, chroma, hue), card) < lightened {
				low = mid
			} else {
				high = mid
			}
		}
		rgb = fromOklch(high, chroma, hue)
	}
	_, _, amberAt := oklch(amber)
	if d := math.Abs(math.Remainder(hue-amberAt, 360)); d <= amberHue {
		return provider.Colour{}
	}
	return provider.Colour{RGB: rgb, Set: true}
}

// Contrast is the contrast of two colours as WCAG counts it, from 1 to 21.
func Contrast(a, b uint32) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func luminance(rgb uint32) float64 {
	r, g, b := linear(rgb)
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func linear(rgb uint32) (r, g, b float64) {
	one := func(v uint32) float64 {
		c := float64(v&0xff) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return one(rgb >> 16), one(rgb >> 8), one(rgb)
}

func oklch(rgb uint32) (l, chroma, hue float64) {
	r, g, b := linear(rgb)
	x := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	y := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	z := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	l = 0.2104542553*x + 0.7936177850*y - 0.0040720468*z
	A := 1.9779984951*x - 2.4285922050*y + 0.4505937099*z
	B := 0.0259040371*x + 0.7827717662*y - 0.8086757660*z
	return l, math.Hypot(A, B), math.Atan2(B, A) * 180 / math.Pi
}

// fromOklch gives the screen's colour nearest to the one asked for: what the
// screen can't show loses chroma, not hue.
func fromOklch(l, chroma, hue float64) uint32 {
	sin, cos := math.Sincos(hue * math.Pi / 180)
	for ; ; chroma *= 0.97 {
		A, B := chroma*cos, chroma*sin
		cube := func(v float64) float64 { return v * v * v }
		x := cube(l + 0.3963377774*A + 0.2158037573*B)
		y := cube(l - 0.1055613458*A - 0.0638541728*B)
		z := cube(l - 0.0894841775*A - 1.2914855480*B)
		rgb := [3]float64{
			4.0767416621*x - 3.3077115913*y + 0.2309699292*z,
			-1.2684380046*x + 2.6097574011*y - 0.3413193965*z,
			-0.0041960863*x - 0.7034186147*y + 1.7076147010*z,
		}
		fits := true
		for _, v := range rgb {
			fits = fits && v > -0.001 && v < 1.001
		}
		if !fits && chroma > 0.001 {
			continue
		}
		var out uint32
		for _, v := range rgb {
			v = min(max(v, 0), 1)
			if v <= 0.0031308 {
				v *= 12.92
			} else {
				v = 1.055*math.Pow(v, 1/2.4) - 0.055
			}
			out = out<<8 | uint32(math.Round(v*255))
		}
		return out
	}
}
