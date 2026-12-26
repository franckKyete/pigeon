// SPDX-License-Identifier: GPL-3.0-only

package pictures

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

func asPNG(w, h int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

// claiming is a small PNG whose header says that it is huge.
func claiming(w, h int) []byte {
	b := asPNG(8, 8)
	binary.BigEndian.PutUint32(b[16:], uint32(w))
	binary.BigEndian.PutUint32(b[20:], uint32(h))
	binary.BigEndian.PutUint32(b[29:], crc32.ChecksumIEEE(b[12:29]))
	return b
}

// sideways is a JPEG, 40 wide and 20 high, that says it has to be turned.
func sideways(turn byte) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := range 20 {
		for x := range 20 {
			img.Set(x, y, color.White) // the left half
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, img, nil)
	exif := []byte("Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x00\x00\x00")
	exif[len(exif)-3] = turn
	data := b.Bytes()
	out := append([]byte{0xff, 0xd8, 0xff, 0xe1, 0, byte(len(exif) + 2)}, exif...)
	return append(out, data[2:]...)
}

const webpPicture = "UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoIAAgAAUAmJaACdLoB+AADsAD+8ut//NgVzXPv9//S4P0uD9Lg/9KQAAA="

func TestRemake(t *testing.T) {
	var g bytes.Buffer
	frame := func() *image.Paletted {
		return image.NewPaletted(image.Rect(0, 0, 10, 12), color.Palette{color.Black, color.White})
	}
	gif.EncodeAll(&g, &gif.GIF{Image: []*image.Paletted{frame(), frame()}, Delay: []int{1, 1}})
	web, err := base64.StdEncoding.DecodeString(webpPicture)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		data   []byte
		ending string
		w, h   int
	}{
		"png":       {asPNG(30, 20), ".png", 30, 20},
		"gif":       {g.Bytes(), ".png", 10, 12},
		"webp":      {web, ".png", 8, 8},
		"jpeg":      {sideways(1), ".jpg", 40, 20},
		"turned":    {sideways(6), ".jpg", 20, 40},
		"wide":      {asPNG(3200, 100), ".png", 1600, 50},
		"high":      {asPNG(100, 8000), ".png", 50, 4000},
		"by itself": {append(asPNG(30, 20), "<script>"...), ".png", 30, 20},
	} {
		got, err := remake(c.data)
		if err != nil {
			t.Error(name, err)
			continue
		}
		if got.ending != c.ending || got.width != c.w || got.height != c.h {
			t.Errorf("%s: %s %d x %d", name, got.ending, got.width, got.height)
		}
		if bytes.Contains(got.data, []byte("<script>")) || bytes.Contains(got.data, []byte("Exif")) {
			t.Errorf("%s: something else than the picture was kept", name)
		}
	}
	// The left half of the turned one is on top.
	turned, _ := remake(sideways(6))
	img, err := jpeg.Decode(bytes.NewReader(turned.data))
	if err != nil {
		t.Fatal(err)
	}
	top, _, _, _ := img.At(10, 5).RGBA()
	bottom, _, _, _ := img.At(10, 35).RGBA()
	if top < 0x8000 || bottom > 0x8000 {
		t.Error("turned the wrong way", top, bottom)
	}
}

func TestRemakeRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		data []byte
		why  error
	}{
		"svg":         {[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"/>`), errFormat},
		"html":        {[]byte("<img src=x>"), errFormat},
		"nothing":     {nil, errFormat},
		"cut off":     {asPNG(30, 20)[:40], errFormat},
		"144 million": {claiming(12000, 12000), errTooLarge},
		"overflowing": {claiming(1<<30, 1<<30), errFormat},
		"tracking":    {asPNG(1, 1), errTiny},
		"a line":      {asPNG(600, 3), errTiny},
	} {
		if _, err := remake(c.data); !errors.Is(err, c.why) {
			t.Error(name, err)
		}
	}
}

// rescanned is a progressive grey JPEG that goes over its points again and again:
// each scan takes a few bytes to send and every point of the picture to decode.
func rescanned(size, scans int) []byte {
	part := func(marker byte, data ...byte) []byte {
		return append([]byte{0xff, marker, byte((len(data) + 2) >> 8), byte(len(data) + 2)}, data...)
	}
	// A table with the one code "0", for a symbol.
	table := func(class, symbol byte) []byte {
		return part(0xc4, append(append([]byte{class, 1}, make([]byte, 15)...), symbol)...)
	}
	blocks := (size + 7) / 8 * ((size + 7) / 8)
	b := []byte{0xff, 0xd8}
	b = append(b, part(0xdb, append([]byte{0}, bytes.Repeat([]byte{1}, 64)...)...)...)
	b = append(b, part(0xc2, 8, byte(size>>8), byte(size), byte(size>>8), byte(size), 1, 1, 0x11, 0)...)
	b = append(b, table(0x00, 0)...)
	b = append(b, table(0x10, 0xe0)...) // no more in the next 16384 blocks or more
	b = append(b, part(0xda, 1, 1, 0, 0, 0, 0)...)
	b = append(b, make([]byte, (blocks+7)/8)...)
	for range scans - 1 {
		b = append(b, part(0xda, 1, 1, 0, 1, 63, 0x10)...)
		b = append(b, make([]byte, 2*(blocks/16384+1))...)
	}
	return append(b, 0xff, 0xd9)
}

func TestRemakeRefusesEndlessScans(t *testing.T) {
	if _, err := remake(rescanned(64, maxScans)); err != nil {
		t.Fatal("as many as are allowed:", err)
	}
	if _, err := remake(rescanned(64, maxScans+1)); !errors.Is(err, errTooLarge) {
		t.Fatal("one more:", err)
	}
}

// The worst that still is decoded takes seconds, not minutes.
func BenchmarkRemakeWorstScans(b *testing.B) {
	data := rescanned(5000, maxScans)
	for b.Loop() {
		if _, err := remake(data); err != nil {
			b.Fatal(err)
		}
	}
}
