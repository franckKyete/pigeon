// SPDX-License-Identifier: GPL-3.0-only

package pictures

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

const (
	// maxPixels is checked before a picture is decoded: a small file can claim a
	// huge one.
	maxPixels = 25_000_000
	// maxWidth and maxHeight are what a saved picture is scaled down to. The
	// panel draws it far smaller.
	maxWidth, maxHeight = 1600, 4000
	// tracking is the size up to which a picture only counts who looks.
	tracking = 3
	// maxScans is how often a JPEG may go over its points. Real ones do it about
	// ten times. Each time costs seconds for a large picture, and a few bytes to
	// ask for.
	maxScans = 100
)

var (
	errFormat   = errors.New("this kind of picture isn't shown")
	errTooLarge = errors.New("the picture is too large")
	errTiny     = errors.New("too small to be seen")
)

type remade struct {
	data          []byte
	ending        string
	width, height int
}

type format struct {
	starts string // what such a file starts with; "?" is any byte
	config func([]byte) (image.Config, error)
	decode func([]byte) (image.Image, error)
}

func reading[T any](f func(*bytes.Reader) (T, error)) func([]byte) (T, error) {
	return func(b []byte) (T, error) { return f(bytes.NewReader(b)) }
}

// The formats that are shown. Of a GIF only the first frame is read.
var (
	jpegFormat = format{"\xff\xd8\xff", reading(func(r *bytes.Reader) (image.Config, error) { return jpeg.DecodeConfig(r) }),
		reading(func(r *bytes.Reader) (image.Image, error) { return jpeg.Decode(r) })}
	pngFormat = format{"\x89PNG\r\n\x1a\n", reading(func(r *bytes.Reader) (image.Config, error) { return png.DecodeConfig(r) }),
		reading(func(r *bytes.Reader) (image.Image, error) { return png.Decode(r) })}
	gifFormat = format{"GIF8?a", reading(func(r *bytes.Reader) (image.Config, error) { return gif.DecodeConfig(r) }),
		reading(func(r *bytes.Reader) (image.Image, error) { return gif.Decode(r) })}
	webpFormat = format{"RIFF????WEBPVP8", reading(func(r *bytes.Reader) (image.Config, error) { return webp.DecodeConfig(r) }),
		reading(func(r *bytes.Reader) (image.Image, error) { return webp.Decode(r) })}
)

// formatOf goes by the file's first bytes, never by what the sender calls it.
func formatOf(data []byte) (format, bool) {
next:
	for _, f := range []format{jpegFormat, pngFormat, gifFormat, webpFormat} {
		if len(data) < len(f.starts) {
			continue
		}
		for i := range len(f.starts) {
			if f.starts[i] != '?' && f.starts[i] != data[i] {
				continue next
			}
		}
		return f, true
	}
	return format{}, false
}

// remake decodes a picture and encodes it anew: a JPEG as JPEG, the others as
// PNG. Nothing but the points of the picture is kept.
func remake(data []byte) (out remade, err error) {
	// A file that trips up a decoder must not stop pigeon.
	defer func() {
		if recover() != nil {
			err = errFormat
		}
	}()
	f, ok := formatOf(data)
	if !ok {
		return out, errFormat
	}
	// Every scan starts with these two bytes, and inside a scan's own data they
	// can't stand. Counting them all can't be led past a scan the decoder reads.
	if f.starts == jpegFormat.starts && bytes.Count(data, []byte("\xff\xda")) > maxScans {
		return out, errTooLarge
	}
	c, err := f.config(data)
	switch {
	case err != nil:
		return out, errFormat
	case c.Width <= 0 || c.Height <= 0 || c.Width > maxPixels/c.Height:
		return out, errTooLarge
	case c.Width <= tracking || c.Height <= tracking:
		return out, errTiny
	}
	img, err := f.decode(data)
	if err != nil {
		return out, errFormat
	}
	// The file may have told another size than it then had.
	if b := img.Bounds(); b.Dx() > c.Width || b.Dy() > c.Height {
		return out, errTooLarge
	}
	turn := 1
	if f.starts == jpegFormat.starts {
		turn = orientation(data)
	}
	img = upright(scaled(img, turn), turn)
	var w bytes.Buffer
	if f.starts == jpegFormat.starts {
		out.ending = ".jpg"
		err = jpeg.Encode(&w, img, &jpeg.Options{Quality: 90})
	} else {
		out.ending = ".png"
		err = png.Encode(&w, img)
	}
	out.data, out.width, out.height = w.Bytes(), img.Bounds().Dx(), img.Bounds().Dy()
	return out, err
}

// scaled makes a picture that fits into the largest one that is saved, once it
// stands upright.
func scaled(img image.Image, turn int) image.Image {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	mw, mh := maxWidth, maxHeight
	if turn >= 5 {
		mw, mh = mh, mw
	}
	if w <= mw && h <= mh {
		return img
	}
	if w*mh > h*mw {
		w, h = mw, max(h*mw/w, 1)
	} else {
		w, h = max(w*mh/h, 1), mh
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(out, out.Bounds(), img, img.Bounds(), draw.Src, nil)
	return out
}

// upright turns or mirrors a picture as its orientation says, which is how
// cameras save a photo that was held sideways.
func upright(img image.Image, turn int) image.Image {
	if turn < 2 || turn > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if turn >= 5 {
		w, h = h, w
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			sx, sy := x, y
			switch turn {
			case 2:
				sx = w - 1 - x
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sy = h - 1 - y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, w-1-x
			case 7:
				sx, sy = h-1-y, w-1-x
			case 8:
				sx, sy = h-1-y, x
			}
			out.Set(x, y, img.At(b.Min.X+sx, b.Min.Y+sy))
		}
	}
	return out
}

// orientation reads the one thing pigeon needs from a JPEG's Exif data: a number
// from 1, which is upright, to 8.
func orientation(data []byte) int {
	for at := 2; at+4 <= len(data) && data[at] == 0xff; {
		marker, size := data[at+1], int(binary.BigEndian.Uint16(data[at+2:]))
		if marker == 0xda || size < 2 || at+2+size > len(data) {
			break
		}
		part := data[at+4 : at+2+size]
		at += 2 + size
		if marker != 0xe1 || !bytes.HasPrefix(part, []byte("Exif\x00\x00")) {
			continue
		}
		tiff := part[6:]
		if len(tiff) < 8 {
			break
		}
		var order binary.ByteOrder = binary.BigEndian
		if tiff[0] == 'I' {
			order = binary.LittleEndian
		}
		first := int(order.Uint32(tiff[4:]))
		if first < 8 || first > len(tiff)-2 {
			break
		}
		for i := range int(order.Uint16(tiff[first:])) {
			entry := first + 2 + 12*i
			if entry+12 > len(tiff) {
				break
			}
			if order.Uint16(tiff[entry:]) == 0x0112 {
				return int(order.Uint16(tiff[entry+8:]))
			}
		}
		break
	}
	return 1
}
