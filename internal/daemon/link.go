// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/provider"
)

var errNoLink = &protocol.Error{Kind: protocol.NotFound, Text: "This link is gone"}

// linkOf reads the link of a message that a client named.
func linkOf(ctx context.Context, open *opened, f protocol.LinkFields) (provider.Link, error) {
	m, err := messageText(ctx, open, f.Message)
	if err != nil {
		return provider.Link{}, err
	}
	if f.Link < 1 || f.Link > len(m.body.Links) {
		return provider.Link{}, errNoLink
	}
	return m.body.Links[f.Link-1], nil
}

// opens says whether a link leads to a web page. Nothing else is opened.
func opens(l provider.Link) bool {
	scheme, _, found := strings.Cut(l.URL, "://")
	return found && (strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https"))
}

// shownAddress is a link's address as the user sees it, and as it is opened. A
// name that mixes alphabets is written in its technical form.
func shownAddress(l provider.Link) string {
	if l.Suspicious != provider.MixedAlphabets || !opens(l) {
		return l.URL
	}
	scheme, rest, _ := strings.Cut(l.URL, "://")
	authority, after := rest, ""
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority, after = rest[:i], rest[i:]
	}
	port := ""
	if i := strings.LastIndexByte(authority, ':'); i >= 0 && strings.Trim(authority[i+1:], "0123456789") == "" {
		port = authority[i:]
	}
	return scheme + "://" + l.Site + port + after
}

// maxSite is how much of a site's name a warning holds: its end, which says
// whose it is.
const maxSite = 80

func shortSite(site string) string {
	if len(site) <= maxSite {
		return site
	}
	at := len(site) - maxSite
	for !utf8.RuneStart(site[at]) {
		at++
	}
	return "…" + site[at:]
}

// linkWarning says why a link is suspicious, or "" if it isn't.
func linkWarning(l provider.Link) string {
	site, goes := shortSite(l.Site), "Goes to"
	if !opens(l) {
		goes = "Writes to"
	}
	switch l.Suspicious {
	case provider.LooksElsewhere:
		return fmt.Sprintf("%s %s, not %s", goes, site, shortSite(l.Named))
	case provider.HasUserName:
		return fmt.Sprintf("%s %s. What stands before the @ isn't the site", goes, site)
	case provider.BareNumber:
		return fmt.Sprintf("%s a bare number, %s, not a named site", goes, site)
	case provider.MixedAlphabets:
		return fmt.Sprintf("%s %s, a name that mixes alphabets", goes, site)
	}
	return ""
}

// maxWarnings keeps the warnings of a part on the socket's line, however many
// sites an email makes up.
const maxWarnings = 100_000

// warnings are about the suspicious links that the blocks have, each text once.
// A link past what fits is still asked about when it is opened.
func warnings(list []protocol.Block, links []provider.Link) (out []protocol.LinkWarning) {
	seen := map[int]bool{}
	at := map[string]int{}
	size := 0
	add := func(n int) {
		if n < 1 || n > len(links) || seen[n] {
			return
		}
		seen[n] = true
		words := linkWarning(links[n-1])
		if words == "" || size > maxWarnings {
			return
		}
		i, ok := at[words]
		if !ok {
			i, at[words] = len(out), len(out)
			out = append(out, protocol.LinkWarning{Text: words})
			size += len(words)
		}
		out[i].Links = append(out[i].Links, n)
		size += 6
	}
	spans := func(all []protocol.Span) {
		for _, s := range all {
			add(s.Link)
		}
	}
	for _, b := range list {
		spans(b.Spans)
		for _, row := range b.Rows {
			for _, cell := range row {
				spans(cell)
			}
		}
		add(b.Link)
	}
	return out
}
