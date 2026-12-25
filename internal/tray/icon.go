// SPDX-License-Identifier: GPL-3.0-only

package tray

import (
	"image"
	"image/color"
	"image/draw"
	"strconv"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// size is the icon's width and height. Trays make it smaller, usually to about
// 20, so everything in it is large and simple.
const size = 64

// colours are opaque, also those of the dimmed icon, because trays disagree about
// what half-transparent means. The outline keeps the icon visible on a light bar.
type colours struct{ paper, outline, badge, mark, number color.Color }

var (
	bright = colours{grey(0xf3), grey(0x30), color.NRGBA{0xb4, 0x23, 0x2f, 0xff}, color.NRGBA{0x3d, 0x5a, 0x80, 0xff}, color.White}
	dimmed = colours{grey(0x80), grey(0x30), grey(0x50), grey(0x50), grey(0xc8)}
)

func grey(v uint8) color.Color { return color.NRGBA{v, v, v, 0xff} }

// Mark is a sign in the corner opposite the number.
type Mark int

const (
	NoMark  Mark = iota
	Warning      // something needs the user
	Silent       // popups wait
	marks
)

// Icon draws an envelope with the number of new messages: nothing for 0, and "9+"
// above 9. It is dimmed while an account is offline.
func Icon(s State) *image.NRGBA {
	c := bright
	if s.Dimmed {
		c = dimmed
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	fill(img, c.outline, box(1, 9, 63, 55, 8))
	fill(img, c.paper, box(4, 12, 60, 52, 5))
	fill(img, c.outline, flap)
	if s.Number > 0 {
		label(img, c, s.Number)
	}
	switch s.Mark {
	case Silent:
		disc(img, c.mark)
		fill(img, c.number, box(8, 8, 12, 22, 2))
		fill(img, c.number, box(16, 8, 20, 22, 2))
	case Warning:
		// Never dimmed, because it matters more than the rest.
		disc(img, amber)
		fill(img, bright.outline, box(11, 5, 17, 17, 3))
		fill(img, bright.outline, box(11, 19, 17, 25, 3))
	}
	// The library behind the tray gets the colour of half-transparent points
	// wrong. As trays make the icon smaller, its edge is smooth without them.
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+3] < 0x80 {
			clear(img.Pix[i : i+4])
		} else {
			img.Pix[i+3] = 0xff
		}
	}
	return img
}

// amber is the colour of problems, as in the panel.
var amber = color.NRGBA{0xe9, 0xb4, 0x4c, 0xff}

// disc is what a mark is drawn on.
func disc(img draw.Image, c color.Color) {
	fill(img, bright.outline, box(-2, -1, 30, 31, 16))
	fill(img, c, box(0, 1, 28, 29, 14))
}

// label puts the number in the corner.
func label(img draw.Image, c colours, number int) {
	text, left := strconv.Itoa(number), float32(24)
	if number > 9 {
		text, left = "9+", 8
	}
	fill(img, c.outline, box(left-3, 21, size, size, 14))
	fill(img, c.badge, box(left, 24, size, size, 11))
	write(img, c.number, text, (left+size)/2)
}

type outline func(*vector.Rasterizer)

func fill(img draw.Image, c color.Color, shape outline) {
	r := vector.NewRasterizer(size, size)
	shape(r)
	r.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{})
}

// box is a rectangle with round corners.
func box(left, top, right, bottom, round float32) outline {
	return func(r *vector.Rasterizer) {
		r.MoveTo(left+round, top)
		r.LineTo(right-round, top)
		r.QuadTo(right, top, right, top+round)
		r.LineTo(right, bottom-round)
		r.QuadTo(right, bottom, right-round, bottom)
		r.LineTo(left+round, bottom)
		r.QuadTo(left, bottom, left, bottom-round)
		r.LineTo(left, top+round)
		r.QuadTo(left, top, left+round, top)
		r.ClosePath()
	}
}

// flap is the thick line of a closed envelope.
func flap(r *vector.Rasterizer) {
	r.MoveTo(5, 14)
	r.LineTo(32, 36)
	r.LineTo(59, 14)
	r.LineTo(59, 21)
	r.LineTo(32, 43)
	r.LineTo(5, 21)
	r.ClosePath()
}

// numbers is the Go font, which is part of the program and has Go's own licence.
var numbers = sync.OnceValue(func() font.Face {
	f, err := opentype.Parse(gobold.TTF)
	if err != nil {
		panic(err) // the font never changes
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 45, DPI: 72})
	if err != nil {
		panic(err)
	}
	return face
})

// writing guards the font, which keeps parts of its work for the next time.
var writing sync.Mutex

func write(img draw.Image, c color.Color, text string, middle float32) {
	writing.Lock()
	defer writing.Unlock()
	d := font.Drawer{Dst: img, Src: image.NewUniform(c), Face: numbers()}
	d.Dot = fixed.Point26_6{X: fixed.Int26_6(middle*64) - d.MeasureString(text)/2, Y: fixed.I(60)}
	d.DrawString(text)
}
