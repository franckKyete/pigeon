// SPDX-License-Identifier: GPL-3.0-only

package blocks

import (
	"strings"
	"unicode/utf8"

	"github.com/franckKyete/pigeon/internal/provider"
)

const (
	// PartText is how much text the panel gets at once.
	PartText = 200_000
	// partPieces keeps a part of very many tiny pieces small enough for one
	// line on the socket, where each piece costs more than its text.
	partPieces = 3000
)

// Parts cuts a text into the parts that the panel gets one after the other, each
// with at most PartText bytes of text. A block that doesn't fit is cut in two.
// Colours are replaced by those that may be shown, see Shown. Links stay
// numbers in the whole text's links. The given blocks are not changed. A text
// with no blocks has no parts.
func Parts(list []provider.Block) [][]provider.Block {
	c := cutter{}
	for _, b := range list {
		c.add(b)
	}
	c.end()
	return c.parts
}

type cutter struct {
	parts        [][]provider.Block
	part         []provider.Block
	text, pieces int
}

func (c *cutter) end() {
	if len(c.part) > 0 {
		c.parts = append(c.parts, c.part)
	}
	c.part, c.text, c.pieces = nil, 0, 0
}

func (c *cutter) full(text, pieces int) bool {
	return c.text+text > PartText || c.pieces+pieces > partPieces
}

func (c *cutter) take(b provider.Block, text, pieces int) {
	c.part = append(c.part, b)
	c.text += text
	c.pieces += pieces
}

func (c *cutter) add(b provider.Block) {
	switch b.Kind {
	case provider.Table:
		c.table(b)
	case provider.PictureBlock:
		text := 0
		if b.Picture != nil {
			text = len(b.Picture.Alt) + len(b.Picture.URL)
		}
		if c.full(text, 1) {
			c.end()
		}
		c.take(b, text, 1)
	default:
		c.spans(b)
	}
}

func (c *cutter) spans(b provider.Block) {
	rest := shownSpans(b.Spans)
	for {
		if c.full(1, 1) {
			c.end()
		}
		var here []provider.Span
		text, pieces := 0, 1
		for len(rest) > 0 && c.pieces+pieces < partPieces {
			s := rest[0]
			room := PartText - c.text - text
			if len(s.Text) <= room {
				here, rest = append(here, s), rest[1:]
			} else {
				at := cutAt(s.Text, room)
				if at == 0 {
					break
				}
				head := s
				head.Text, s.Text = s.Text[:at], s.Text[at:]
				here, rest = append(here, head), append([]provider.Span{s}, rest[1:]...)
			}
			text += len(here[len(here)-1].Text)
			pieces++
		}
		if len(here) > 0 || len(b.Spans) == 0 {
			head := b
			head.Spans = here
			c.take(head, text, pieces)
		}
		if len(rest) == 0 {
			return
		}
		c.end()
		b.Number = 0 // the rest of a list item doesn't count again
	}
}

func (c *cutter) table(b provider.Block) {
	head := b
	head.Rows = nil
	text, pieces := 0, 1
	flush := func() {
		if len(head.Rows) > 0 {
			c.take(head, text, pieces)
		}
		head.Rows, text, pieces = nil, 0, 1
	}
	for _, row := range b.Rows {
		n, size := 1, 0
		shown := make([]provider.Cell, len(row))
		for i, cell := range row {
			shown[i] = shownSpans(cell)
			n += 1 + len(cell)
			for _, s := range cell {
				size += len(s.Text)
			}
		}
		if c.full(text+size, pieces+n) && (len(head.Rows) > 0 || len(c.part) > 0) {
			if len(head.Rows) > 0 {
				flush()
				head.Header = false
			}
			c.end()
		}
		head.Rows = append(head.Rows, shown)
		text += size
		pieces += n
	}
	flush()
}

func shownSpans(spans []provider.Span) []provider.Span {
	out := make([]provider.Span, len(spans))
	for i, s := range spans {
		if s.Link != 0 { // colours on links are ignored
			s.Colour = provider.Colour{}
		}
		s.Colour = Shown(s.Colour)
		out[i] = s
	}
	return out
}

// cutAt is where to cut a text that is longer than room: behind a line or a
// word if that wastes little, and never inside a character.
func cutAt(s string, room int) int {
	if room <= 0 {
		return 0
	}
	for !utf8.RuneStart(s[room]) {
		room--
	}
	from := max(room-200, 0)
	if i := strings.LastIndexByte(s[from:room], '\n'); i >= 0 {
		return from + i + 1
	}
	if i := strings.LastIndexByte(s[from:room], ' '); i >= 0 {
		return from + i + 1
	}
	return room
}
