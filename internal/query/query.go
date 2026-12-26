// SPDX-License-Identifier: GPL-3.0-only

// Package query reads what someone typed to search their mail.
//
// A query holds words, "quoted phrases" and filters. Each field of a
// provider.Query keeps them as they were typed, and Terms takes them apart again.
package query

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/franckKyete/pigeon/internal/provider"
)

// Limits of a search, so that no database or server has to take a huge one.
const (
	maxLength = 1000 // runes
	maxParts  = 32
)

var (
	// ErrTooLong means that the search has too much in it.
	ErrTooLong = errors.New("this search is too long")
	// ErrDate means that before: or after: isn't followed by a date.
	ErrDate = errors.New("before: and after: need a date, such as 2026-03-14")
)

// gmail are filters that only Gmail's own search knows.
var gmail = []string{
	"bcc", "category", "cc", "deliveredto", "filename", "has", "in", "label", "larger", "list",
	"newer", "newer_than", "older", "older_than", "rfc822msgid", "size", "smaller",
}

// Parse reads a search. Dates are days where loc is.
func Parse(typed string, loc *time.Location) (q provider.Query, err error) {
	typed = strings.Map(func(r rune) rune {
		switch {
		case r == '“' || r == '”' || r == '„':
			return '"'
		case unicode.IsControl(r):
			return ' '
		}
		return r
	}, strings.ToValidUTF8(typed, " "))
	if utf8.RuneCountInString(typed) > maxLength {
		return q, ErrTooLong
	}
	parts := split(typed)
	if len(parts) > maxParts {
		return q, ErrTooLong
	}
	add := func(field *string, value string) {
		if value != "" {
			*field = strings.TrimPrefix(*field+" "+value, " ")
		}
	}
	for _, p := range joinOr(parts) {
		name, value, filter := strings.Cut(p, ":")
		if strings.HasPrefix(p, `"`) {
			filter = false
		}
		name = strings.ToLower(name)
		switch {
		case len(p) > 1 && p[0] == '-' || slices.Contains(split(p), "OR"):
			q.Extra = append(q.Extra, p)
		case !filter:
			add(&q.Words, p)
		case name == "from":
			add(&q.From, value)
		case name == "to":
			add(&q.To, value)
		case name == "subject":
			add(&q.Subject, value)
		case name == "before" || name == "after":
			if strings.Trim(value, `"`) == "" {
				continue // still being typed
			}
			day, err := date(strings.Trim(value, `"`), loc)
			if err != nil {
				return provider.Query{}, err
			}
			// The narrowest of several counts.
			if name == "before" && (q.Before.IsZero() || day.Before(q.Before)) {
				q.Before = day
			} else if name == "after" && day.After(q.After) {
				q.After = day
			}
		case name == "is" && strings.EqualFold(value, "unread"):
			q.UnreadOnly = true
		case name == "is" && value == "":
		case name == "is" || slices.Contains(gmail, name):
			q.Extra = append(q.Extra, p)
		default:
			add(&q.Words, p) // such as "re:" or a time
		}
	}
	return q, nil
}

// joinOr makes one part of what OR stands between, as only a server that knows
// it can tell what belongs together.
func joinOr(parts []string) (joined []string) {
	for i := 0; i < len(parts); i++ {
		if parts[i] == "OR" && len(joined) > 0 && i+1 < len(parts) {
			joined[len(joined)-1] += " OR " + parts[i+1]
			i++
			continue
		}
		joined = append(joined, parts[i])
	}
	return joined
}

func date(s string, loc *time.Location) (time.Time, error) {
	for _, layout := range []string{"2006-1-2", "2006/1/2"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, ErrDate
}

// split cuts a text at spaces that aren't between quotes. The quotes stay.
func split(s string) (parts []string) {
	quoted := false
	start := -1
	for i, r := range s {
		if start < 0 {
			if unicode.IsSpace(r) {
				continue
			}
			start = i
		}
		switch {
		case r == '"':
			quoted = !quoted
			// A closing quote ends the part, also without a space after it.
			if !quoted {
				parts, start = append(parts, s[start:i+1]), -1
			}
		case unicode.IsSpace(r) && !quoted:
			parts, start = append(parts, s[start:i]), -1
		}
	}
	if start >= 0 {
		parts = append(parts, s[start:])
	}
	return parts
}

// Nothing says that a query has nothing to look for, or a filter that can't be
// met, such as from:&.
func Nothing(q provider.Query) bool {
	for _, field := range []string{q.From, q.To, q.Subject} {
		if field != "" && len(Terms(field)) == 0 {
			return true
		}
	}
	return len(Terms(q.Words))+len(Terms(q.From))+len(Terms(q.To))+len(Terms(q.Subject))+len(q.Extra) == 0 &&
		!q.UnreadOnly && q.Before.IsZero() && q.After.IsZero()
}

// Term is one word or phrase to look for.
type Term struct {
	Text string // without quotes
	// Prefix says that the last word of Text may only be its beginning.
	Prefix bool
}

// Terms takes a field of a query apart. What has nothing to look for, such as a
// lone "&", is left out.
//
// Words match from their beginning once two letters are there. A phrase between
// two quotes matches as it is.
func Terms(field string) (terms []Term) {
	for _, p := range split(field) {
		closed := len(p) > 1 && strings.HasPrefix(p, `"`) && strings.HasSuffix(p, `"`)
		text := strings.TrimSpace(strings.ReplaceAll(p, `"`, " "))
		if n := lastWord(text); n > 0 {
			terms = append(terms, Term{Text: text, Prefix: !closed && n > 1})
		}
	}
	return terms
}

// lastWord is how many letters and digits the last word of a text has.
func lastWord(s string) (n int) {
	between := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Co, r):
			if between {
				n, between = 0, false
			}
			n++
		case unicode.Is(unicode.Mn, r): // an accent written by itself
		default:
			between = true
		}
	}
	return n
}
