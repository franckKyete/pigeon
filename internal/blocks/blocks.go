// SPDX-License-Identifier: GPL-3.0-only

// Package blocks is what pigeon does with the blocks of a text, whichever
// provider made them: writing them as plain text, cutting them into parts for
// the panel, and deciding which colours are shown.
package blocks

import (
	"strconv"
	"strings"

	"github.com/franckKyete/pigeon/internal/provider"
)

// Version is the version of the conversion from a message to blocks. Stored
// texts made with another one are fetched again. Raise it whenever the same
// message would now give other blocks or links.
const Version = 1

// Plain writes a text from its blocks, for previews, search and quoting. With
// links it adds each address behind the words that lead there, as forwarding
// wants it; without them pass nil. Quoted lines start with ">".
func Plain(list []provider.Block, links []provider.Link) string {
	var out strings.Builder
	written := map[int]bool{}
	var last *provider.Block
	for i := range list {
		b := &list[i]
		text := plainBlock(b, links, written)
		if text == "" {
			continue
		}
		quote := strings.Repeat(">", b.Quote)
		if last != nil {
			switch {
			case b.Kind == provider.ListItem && last.Kind == provider.ListItem && b.Quote == last.Quote:
				out.WriteByte('\n')
			case b.Quote > 0 && last.Quote > 0:
				out.WriteString("\n" + strings.Repeat(">", min(b.Quote, last.Quote)) + "\n")
			default:
				out.WriteString("\n\n")
			}
		}
		last = b
		if quote == "" {
			out.WriteString(text)
			continue
		}
		for n, line := range strings.Split(text, "\n") {
			if n > 0 {
				out.WriteByte('\n')
			}
			out.WriteString(strings.TrimRight(quote+" "+line, " "))
		}
	}
	return out.String()
}

const longAddress = 200

func plainBlock(b *provider.Block, links []provider.Link, written map[int]bool) string {
	switch b.Kind {
	case provider.Rule:
		return "---"
	case provider.PictureBlock:
		if b.Picture == nil {
			return ""
		}
		return plainSpans([]provider.Span{{Text: b.Picture.Alt, Link: b.Picture.Link}}, links, written)
	case provider.Table:
		var rows []string
		for _, row := range b.Rows {
			cells := make([]string, len(row))
			for i, cell := range row {
				cells[i] = strings.ReplaceAll(plainSpans(cell, links, written), "\n", " ")
			}
			rows = append(rows, strings.Join(cells, " | "))
		}
		return strings.Join(rows, "\n")
	case provider.ListItem:
		mark := "- "
		if b.Number > 0 {
			mark = strconv.Itoa(b.Number) + ". "
		}
		indent := strings.Repeat("  ", max(b.Level-1, 0))
		return indent + mark + strings.ReplaceAll(plainSpans(b.Spans, links, written), "\n", "\n"+indent+"  ")
	}
	return plainSpans(b.Spans, links, written)
}

// plainSpans writes each address once, behind the last of the spans that lead
// there, and not at all if the words are the address.
func plainSpans(spans []provider.Span, links []provider.Link, written map[int]bool) string {
	var out strings.Builder
	words := 0 // where the words of the current link start
	for i, s := range spans {
		if i == 0 || spans[i-1].Link != s.Link {
			words = out.Len()
		}
		out.WriteString(s.Text)
		if s.Link < 1 || s.Link > len(links) || i+1 < len(spans) && spans[i+1].Link == s.Link {
			continue
		}
		url := links[s.Link-1].URL
		// A long address is written once, however often the text leads there:
		// otherwise a small email could be written out as a huge one.
		if len(url) > longAddress {
			if written[s.Link] {
				continue
			}
			written[s.Link] = true
		}
		switch text := strings.TrimSpace(out.String()[words:]); {
		case text == url || "mailto:"+text == url:
		case text == "":
			out.WriteString("<" + url + ">")
		default:
			out.WriteString(" <" + url + ">")
		}
	}
	return out.String()
}
