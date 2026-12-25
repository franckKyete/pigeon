// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"regexp"
	"strings"

	"github.com/franckKyete/pigeon/internal/provider"
)

// quotedByMark quotes the paragraphs that are written with ">" in HTML too: a
// paragraph of which every line starts with one. Any other stays as it is.
func quotedByMark(pieces []piece) []piece {
	for i := range pieces {
		p := &pieces[i]
		if p.Kind != provider.Paragraph || p.Quote > 0 {
			continue
		}
		if depth := markDepth(spansText(p.Spans)); depth > 0 {
			p.Spans, p.Quote = withoutMarks(p.Spans), depth
		}
	}
	return pieces
}

// markDepth is how deeply every line of a text is quoted: 0 if one isn't.
func markDepth(text string) int {
	depth := maxQuote
	for line := range strings.SplitSeq(text, "\n") {
		n, _ := unquote(line)
		if depth = min(depth, n); depth == 0 {
			break
		}
	}
	return depth
}

// withoutMarks copies spans without the ">" at the start of each line, wherever
// the spans are cut.
func withoutMarks(spans []provider.Span) []provider.Span {
	var out []provider.Span
	start, space := true, false // at the start of a line; behind a ">"
	for _, s := range spans {
		var kept strings.Builder
		for _, r := range s.Text {
			switch {
			case start && r == '>':
				space = true
				continue
			case start && space && r == ' ':
				space = false
				continue
			}
			start, space = r == '\n', false
			kept.WriteRune(r)
		}
		if s.Text = kept.String(); s.Text != "" {
			out = append(out, s)
		}
	}
	return out
}

// maxAttribution is longer than any line that says who wrote a quote.
const maxAttribution = 500

var (
	// "On Monday, Ada wrote:", in the languages met most.
	wrote = regexp.MustCompile(`(?i)(\bwrote|a écrit|\bschrieb\b[^:]{0,200}|escribió|escreveu|ha scritto|\bschreef\b[^:]{0,200})\s?:$`)

	outlookFrom    = regexp.MustCompile(`^\*?(From|Von|De|Da|Van)\s?:`)
	outlookDate    = regexp.MustCompile(`(?m)^\*?(Sent|Date|Gesendet|Datum|Envoyé|Enviado|Inviato|Verzonden)\s?:`)
	outlookSubject = regexp.MustCompile(`(?m)^\*?(Subject|Betreff|Objet|Asunto|Assunto|Oggetto|Onderwerp)\s?:`)
	originalLine   = regexp.MustCompile(`(?i)^-{2,}\s?(original message|ursprüngliche nachricht|message d'origine|mensaje original)\s?-{2,}`)
	forwardedLine  = regexp.MustCompile(`(?im)^(-{2,}\s?forwarded message|begin forwarded message:)`)
	forwardSubject = regexp.MustCompile(`(?i)^\s*(fwd?|wg|tr|rv|enc)\s?:`)
)

// recognise finds in the text itself what the HTML's marks don't say: the line
// before a quote, a signature, and the header block that Outlook writes above
// the email it answers, after which everything is quoted.
func recognise(pieces []piece, subject string) []piece {
	forward := forwardSubject.MatchString(subject)
	out := make([]piece, 0, len(pieces))
	signature, quotedFromHere := false, false
	for _, p := range pieces {
		// A signature ends where a quote begins: what is below is an answer.
		signature = signature && p.Quote == 0
		if p.Kind != provider.Paragraph {
			p.signature = p.signature || signature && p.Quote == 0
			if quotedFromHere {
				p.Quote = min(p.Quote+1, maxQuote)
			}
			out = append(out, p)
			continue
		}
		text := spansText(p.Spans)
		// What was forwarded is not a quote, whatever header stands above it.
		forward = forward || p.Quote == 0 && forwardedLine.MatchString(text)
		if p.Quote == 0 && !quotedFromHere && !forward && isOutlookHeader(text) {
			quotedFromHere = true
		}
		// The sender's signature starts with "-- " on a line of its own.
		if p.Quote == 0 && (text == "--" || strings.HasPrefix(text, "--\n")) {
			signature = true
		} else if p.Quote == 0 {
			if i := strings.Index(text, "\n--\n"); i >= 0 {
				before, after := cutSpans(p.Spans, i+1)
				head := p
				head.Spans = trimLine(before)
				out = append(out, head)
				p.Spans, text = after, text[i+1:]
				signature = true
			}
		}
		p.signature = p.signature || signature && p.Quote == 0
		if quotedFromHere {
			p.Quote = min(p.Quote+1, maxQuote)
			out = append(out, p)
			continue
		}
		// The line before a quote is often the last one of a paragraph.
		last := strings.LastIndexByte(text, '\n') + 1
		if last > 0 && !strings.HasPrefix(text[last:], "On ") && len(text)-last < maxAttribution && wrote.MatchString(text[last:]) {
			// It may have been wrapped onto two lines.
			if before := strings.LastIndexByte(text[:last-1], '\n') + 1; strings.HasPrefix(text[before:], "On ") {
				last = before
			}
		}
		if len(text)-last < maxAttribution && wrote.MatchString(text[last:]) {
			if last > 0 {
				before, after := cutSpans(p.Spans, last)
				head := p
				head.Spans = trimLine(before)
				out = append(out, head)
				p.Spans = after
			}
			p.attribution = true
		}
		out = append(out, p)
	}
	return out
}

func trimLine(spans []provider.Span) []provider.Span {
	if n := len(spans); n > 0 {
		spans[n-1].Text = strings.TrimRight(spans[n-1].Text, "\n ")
		if spans[n-1].Text == "" {
			spans = spans[:n-1]
		}
	}
	return spans
}

func isOutlookHeader(text string) bool {
	if originalLine.MatchString(text) {
		return true
	}
	return outlookFrom.MatchString(text) && outlookDate.MatchString(text) && outlookSubject.MatchString(text)
}

// fold marks the quoted text at the end: nothing of the sender's own follows it
// except a signature. An answer below a quote, a forwarded email and an email
// that is only a quote stay as they are.
func fold(pieces []piece, forward bool) {
	if forward {
		return
	}
	for _, p := range pieces {
		if p.Quote == 0 && len(p.Spans) > 0 && forwardedLine.MatchString(spansText(p.Spans)) {
			return
		}
	}
	end := len(pieces)
	for end > 0 && pieces[end-1].Quote == 0 && (pieces[end-1].signature || pieces[end-1].Kind == provider.Rule) {
		end--
	}
	start, quoted := end, false
	for start > 0 {
		p := pieces[start-1]
		switch {
		case p.Quote > 0:
			quoted = true
		case quoted && (p.attribution || p.Kind == provider.Rule):
		default:
			goto found
		}
		start--
	}
found:
	if !quoted {
		return
	}
	for _, p := range pieces[:start] {
		if !p.signature && p.Kind != provider.Rule && !p.attribution {
			for i := start; i < end; i++ {
				pieces[i].Folded = true
			}
			return
		}
	}
}
