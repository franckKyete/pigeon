// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/text"
)

// maxParagraphs is where a text stops being cut into paragraphs.
const maxParagraphs = 20_000

var address = regexp.MustCompile(`(?i)\b(https?://|mailto:)[^\s<>"]+`)

// fromPlain makes the same blocks from a plain-text email: paragraphs at empty
// lines, quotes by their ">", and addresses as links.
func fromPlain(raw []byte, subject string) document {
	var d document
	cutOff := len(raw) > maxPlain
	if cutOff {
		n := maxPlain
		for n > maxPlain-utf8.UTFMax && !utf8.RuneStart(raw[n]) {
			n--
		}
		raw = raw[:n]
	}
	s := string(utf8Text(raw, "text/plain"))
	s = text.Clean(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s))

	var lines []string
	depth := 0
	end := func() {
		if len(lines) == 0 {
			return
		}
		d.pieces = append(d.pieces, piece{Block: provider.Block{
			Kind: provider.Paragraph, Quote: depth, Spans: d.linked(strings.Join(lines, "\n")),
		}})
		lines = lines[:0]
	}
	for line := range strings.SplitSeq(s, "\n") {
		quote, line := unquote(line)
		line = strings.TrimRight(line, " \t")
		if quote != depth && len(d.pieces) < maxParagraphs {
			end()
			depth = quote
		}
		switch {
		case strings.TrimSpace(line) == "":
			if len(d.pieces) < maxParagraphs {
				end()
			}
			continue
		case line == "--" && len(d.pieces) < maxParagraphs:
			end()
		}
		lines = append(lines, line)
	}
	end()
	if cutOff {
		d.pieces = append(d.pieces, piece{Block: provider.Block{
			Kind:  provider.Paragraph,
			Spans: []provider.Span{{Text: "The rest of this email is too long to show.", Italic: true}},
		}})
	}
	d.pieces = recognise(d.pieces, subject)
	d.forwarded = forwardSubject.MatchString(subject)
	return d
}

// unquote takes the ">" off the start of a line and counts them, up to a depth
// that is still worth drawing.
func unquote(line string) (int, string) {
	depth := 0
	for strings.HasPrefix(line, ">") {
		depth++
		line = strings.TrimPrefix(line[1:], " ")
	}
	return min(depth, maxQuote), line
}

// linked cuts a text into spans, one for every address in it.
func (d *document) linked(s string) []provider.Span {
	var spans []provider.Span
	done := 0
	// No more are looked for than can be kept.
	for _, at := range address.FindAllStringIndex(s, maxLinks) {
		found := strings.TrimRight(s[at[0]:at[1]], ".,;:!?)]}'*")
		link, ok := makeLink(found)
		if !ok {
			continue
		}
		link.judge(found)
		id := d.links.add(link.Link)
		if id == 0 {
			continue
		}
		if at[0] > done {
			spans = append(spans, provider.Span{Text: s[done:at[0]]})
		}
		spans = append(spans, provider.Span{Text: found, Link: id})
		done = at[0] + len(found)
	}
	if done < len(s) {
		spans = append(spans, provider.Span{Text: s[done:]})
	}
	return spans
}
