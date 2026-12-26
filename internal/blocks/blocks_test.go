// SPDX-License-Identifier: GPL-3.0-only

package blocks

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/franckKyete/pigeon/internal/provider"
)

func set(rgb uint32) provider.Colour { return provider.Colour{RGB: rgb, Set: true} }

func TestShown(t *testing.T) {
	none := provider.Colour{}
	for _, c := range []struct {
		in   uint32
		kept bool
	}{
		{0x000000, false}, {0xffffff, false}, {0x777777, false}, {0x333344, false}, // greys
		{0xe9b44c, false}, {0xff9900, false}, {0xffff00, false}, {0xffd700, false}, // amber
		{0xff6600, true}, {0xff0000, true}, {0x000080, true}, {0x0000ee, true}, {0x1a5276, true}, {0x008000, true}, {0x800080, true},
	} {
		got := Shown(set(c.in))
		if got.Set != c.kept {
			t.Errorf("%06x: %+v", c.in, got)
			continue
		}
		if !got.Set {
			continue
		}
		if ratio := Contrast(got.RGB, card); ratio < readable {
			t.Errorf("%06x gives %06x with contrast %.2f", c.in, got.RGB, ratio)
		}
		if Contrast(c.in, card) >= readable && got.RGB != c.in {
			t.Errorf("%06x was readable and became %06x", c.in, got.RGB)
		}
		_, _, before := oklch(c.in)
		if _, _, after := oklch(got.RGB); after-before > 4 || before-after > 4 {
			t.Errorf("%06x gives %06x, another hue: %.0f and %.0f", c.in, got.RGB, before, after)
		}
	}
	if Shown(none) != none {
		t.Error("no colour became one")
	}
}

func TestEveryColourIsReadableOrNone(t *testing.T) {
	for r := 0; r < 256; r += 15 {
		for g := 0; g < 256; g += 15 {
			for b := 0; b < 256; b += 15 {
				if got := Shown(set(uint32(r<<16 | g<<8 | b))); got.Set && Contrast(got.RGB, card) < readable {
					t.Fatalf("%02x%02x%02x gives %06x", r, g, b, got.RGB)
				}
			}
		}
	}
}

func textOf(parts [][]provider.Block) (all string, largest, pieces int) {
	var b strings.Builder
	for _, part := range parts {
		size, n := 0, 0
		for _, block := range part {
			n++
			spans := block.Spans
			for _, row := range block.Rows {
				n++
				for _, cell := range row {
					n++
					spans = append(spans[:len(spans):len(spans)], cell...)
				}
			}
			for _, s := range spans {
				n++
				size += len(s.Text)
				b.WriteString(s.Text)
			}
		}
		largest, pieces = max(largest, size), max(pieces, n)
	}
	return b.String(), largest, pieces
}

func TestParts(t *testing.T) {
	long := strings.Repeat("word é ", 100_000) // 800 kB
	var rows [][]provider.Cell
	for range 2000 {
		rows = append(rows, []provider.Cell{{{Text: strings.Repeat("a", 200)}}, {{Text: "b"}}})
	}
	list := []provider.Block{
		{Kind: provider.ListItem, Number: 4, Spans: []provider.Span{{Text: long, Colour: set(0x000080)}, {Text: "end", Link: 1, Colour: set(0xff0000)}}},
		{Kind: provider.Rule},
		{Kind: provider.Table, Header: true, Rows: rows},
		{Kind: provider.Paragraph, Spans: []provider.Span{{Text: strings.Repeat("é", PartText)}}},
	}
	for range 10_000 {
		list = append(list, provider.Block{Kind: provider.Paragraph, Spans: []provider.Span{{Text: "."}}})
	}
	before := Plain(list, nil)
	parts := Parts(list)
	want, _, _ := textOf([][]provider.Block{list})
	got, largest, pieces := textOf(parts)
	if got != want {
		t.Error("the parts hold another text")
	}
	if largest > PartText || pieces > 2*partPieces {
		t.Errorf("a part has %d bytes and %d pieces", largest, pieces)
	}
	headers := 0
	for _, part := range parts {
		if len(part) == 0 {
			t.Error("an empty part")
		}
		for _, b := range part {
			if b.Header {
				headers++
			}
			for _, s := range b.Spans {
				if !utf8.ValidString(s.Text) {
					t.Fatal("a character was cut in two")
				}
				if s.Link != 0 && s.Colour.Set {
					t.Error("a link kept its colour")
				}
			}
		}
	}
	if headers != 1 {
		t.Errorf("%d tables have a header", headers)
	}
	if first := parts[0][0]; first.Number != 4 || first.Spans[0].Colour == set(0x000080) {
		t.Errorf("the first block: number %d, colour %+v", first.Number, first.Spans[0].Colour)
	}
	if second := parts[1][0]; second.Number != 0 {
		t.Error("the rest of a list item counts again")
	}
	if Plain(list, nil) != before || !reflect.DeepEqual(list[0].Spans[0].Colour, set(0x000080)) {
		t.Error("the blocks given were changed")
	}
	if len(Parts(nil)) != 0 {
		t.Error("no blocks give a part")
	}
}
