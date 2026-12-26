// SPDX-License-Identifier: GPL-3.0-only

package gmail

import (
	"strings"
	"time"
	"unicode"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/query"
)

// searchWords writes a query in Gmail's search syntax. The filters that the core
// doesn't know are Gmail's own, and go as they were typed.
func searchWords(q provider.Query) string {
	var all []string
	add := func(filter string, terms []query.Term) {
		for _, t := range terms {
			all = append(all, filter+word(t))
		}
	}
	add("", query.Terms(q.Words))
	add("from:", query.Terms(q.From))
	add("subject:", query.Terms(q.Subject))
	// to: here means also Cc and Bcc. Braces are Gmail's "any of these".
	for _, t := range query.Terms(q.To) {
		all = append(all, "{to:"+word(t)+" cc:"+word(t)+" bcc:"+word(t)+"}")
	}
	day := func(filter string, at time.Time) {
		if !at.IsZero() {
			all = append(all, filter+at.Format("2006/01/02"))
		}
	}
	day("after:", q.After)
	day("before:", q.Before)
	if q.UnreadOnly {
		all = append(all, "is:unread")
	}
	return strings.Join(append(all, q.Extra...), " ")
}

// word writes one word or phrase. Quotes keep Gmail from taking it for anything
// else than what to look for.
func word(t query.Term) string {
	plain := !strings.ContainsFunc(t.Text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !strings.ContainsRune("@._", r)
	})
	if plain && t.Prefix && t.Text != "OR" && t.Text != "AND" {
		return t.Text
	}
	return `"` + t.Text + `"`
}
