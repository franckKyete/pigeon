// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"slices"
	"strings"
	"unicode"

	"github.com/franckKyete/pigeon/internal/provider"
)

// piece is a block with what is only needed to decide what to fold.
type piece struct {
	provider.Block
	signature   bool // part of the sender's signature
	attribution bool // the line that says who wrote what follows
}

// document is an email on its way to blocks.
type document struct {
	pieces     []piece
	links      linkSet
	dropped    bool // text was left out because nobody could see it
	forwarded  bool // the subject says so: nothing is folded
	unreadable bool
}

func (d *document) hasText() bool {
	for _, p := range d.pieces {
		if p.Kind == provider.PictureBlock || p.Kind == provider.Rule {
			continue
		}
		if len(p.Spans) > 0 || len(p.Rows) > 0 {
			return true
		}
	}
	return false
}

func picturesOf(pieces []piece) []piece {
	var out []piece
	for _, p := range pieces {
		if p.Kind == provider.PictureBlock {
			out = append(out, p)
		}
	}
	return out
}

// finish drops the dividing lines that divide nothing, marks what folds, and
// numbers the links that are still there.
func (d *document) finish() ([]provider.Block, []provider.Link) {
	var kept []piece
	for _, p := range d.pieces {
		if p.Kind == provider.Rule && (len(kept) == 0 || kept[len(kept)-1].Kind == provider.Rule) {
			continue
		}
		kept = append(kept, p)
	}
	if n := len(kept); n > 0 && kept[n-1].Kind == provider.Rule {
		kept = kept[:n-1]
	}
	fold(kept, d.forwarded)
	var list []provider.Block
	number := d.links.numbering()
	for _, p := range kept {
		b := p.Block
		for i := range b.Spans {
			b.Spans[i].Link = number(b.Spans[i].Link)
		}
		for _, row := range b.Rows {
			for _, cell := range row {
				for i := range cell {
					cell[i].Link = number(cell[i].Link)
				}
			}
		}
		if b.Picture != nil {
			b.Picture.Link = number(b.Picture.Link)
		}
		list = append(list, b)
	}
	return list, d.links.out
}

// writer collects the spans of one paragraph, the way HTML shows them: runs of
// space are one space, and there is none at the start or the end of a line.
type writer struct {
	spans   []provider.Span
	text    strings.Builder // of the span being written
	style   provider.Span   // of the span being written
	space   bool
	breaks  int  // line breaks before the next character
	blank   bool // the line so far holds only spaces that don't break
	visible bool
	marks   int
}

func (w *writer) newline(atLeast int) {
	if w.blank {
		w.breaks++
		w.blank = false
	}
	w.breaks = max(w.breaks, atLeast)
}

func (w *writer) br() {
	w.breaks++
	w.blank = false
}

// add writes clean text in one style. split is called when an empty line ends
// the paragraph before it.
func (w *writer) add(s string, style provider.Span, pre bool, split func()) {
	style.Text = ""
	for _, r := range s {
		switch {
		case pre && r == '\n':
			w.br()
			continue
		case pre && r != '\n':
		case r == '\u00a0' && w.text.Len() == 0 && len(w.spans) == 0, r == '\u00a0' && w.breaks > 0:
			w.blank = true
			continue
		case unicode.IsSpace(r) && r != '\u00a0':
			w.space = true
			continue
		}
		if unicode.Is(unicode.Mn, r) {
			if w.marks++; w.marks > 32 {
				continue
			}
		} else {
			w.marks = 0
		}
		if w.breaks >= 2 {
			split()
		}
		separator := ""
		if len(w.spans) > 0 || w.text.Len() > 0 {
			switch {
			case w.breaks > 0:
				separator = "\n"
			case w.space:
				separator = " "
			}
		}
		w.space, w.breaks, w.blank = false, 0, false
		if style != w.style {
			// A space belongs to the words before it, so that bold text
			// doesn't start with one, but never to a link: it would be
			// underlined.
			switch {
			case w.style.Link == 0 || w.style.Link == style.Link:
				w.text.WriteString(separator)
				separator = ""
			case style.Link != 0:
				w.close()
				w.spans = append(w.spans, provider.Span{Text: separator})
				separator = ""
			}
			w.close()
			w.style = style
		}
		w.text.WriteString(separator)
		w.text.WriteRune(r)
		w.visible = w.visible || !unicode.IsSpace(r) && !unicode.Is(unicode.Cf, r) && !unicode.Is(unicode.Mn, r)
	}
}

func (w *writer) close() {
	if w.text.Len() == 0 {
		return
	}
	s := w.style
	s.Text = w.text.String()
	w.spans = append(w.spans, s)
	w.text.Reset()
}

// take ends the paragraph and returns its spans, or nothing if none of it would
// be seen.
func (w *writer) take() []provider.Span {
	w.close()
	spans, visible := w.spans, w.visible
	*w = writer{}
	if !visible {
		return nil
	}
	for len(spans) > 0 {
		last := &spans[len(spans)-1]
		if last.Text = strings.TrimRightFunc(last.Text, unicode.IsSpace); last.Text != "" {
			break
		}
		spans = spans[:len(spans)-1]
	}
	return spans
}

// cutSpans cuts spans at a byte offset in their text. The given spans are not
// changed.
func cutSpans(spans []provider.Span, at int) (before, after []provider.Span) {
	for i, s := range spans {
		if at >= len(s.Text) {
			at -= len(s.Text)
			continue
		}
		before = slices.Clone(spans[:i])
		if at > 0 {
			head := s
			head.Text = s.Text[:at]
			before = append(before, head)
		}
		after = slices.Clone(spans[i:])
		after[0].Text = s.Text[at:]
		return before, after
	}
	return spans, nil
}

func spansText(spans []provider.Span) string {
	if len(spans) == 1 {
		return spans[0].Text
	}
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}
