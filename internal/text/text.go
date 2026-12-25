// SPDX-License-Identifier: GPL-3.0-only

// Package text cleans texts that strangers wrote.
package text

import (
	"strings"
	"unicode"
)

const (
	// maxLine is far longer than anyone reads in a list.
	maxLine = 1000
	// maxMarks is far more accents than any language puts on one letter. More
	// of them only paint over the lines around.
	maxMarks = 32
)

// Line makes one line of plain text: without control characters, which could
// change a terminal, and without marks that turn the reading direction around or
// can't be seen. It is for subjects, names and file names.
func Line(s string) string {
	var b strings.Builder
	space, n := false, 0
	for _, r := range Clean(s) {
		if unicode.IsSpace(r) {
			space = b.Len() > 0
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		if n++; n > maxLine {
			b.WriteRune('…')
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Clean removes what Line removes, and keeps the lines and spaces as they are.
// Cleaning a clean text changes nothing.
func Clean(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	marks, tags := 0, false
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
		case unicode.IsSpace(r):
			if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
				r = ' '
			}
		case tag(r):
			// Invisible letters that only belong behind a black flag, where
			// they say which region's flag it is.
			if !tags {
				continue
			}
			tags = r != cancelTag
		case unicode.IsControl(r), hidden(r):
			continue
		}
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) {
			if marks++; marks > maxMarks {
				continue
			}
		} else {
			marks = 0
		}
		if !tag(r) {
			tags = r == blackFlag
		}
		b.WriteRune(r)
	}
	return b.String()
}

const (
	blackFlag = '\U0001F3F4'
	cancelTag = '\U000E007F'
)

func tag(r rune) bool { return r >= '\U000E0000' && r <= cancelTag }

// hidden characters are left out. Some invisible ones are needed to write some
// languages, and for emoji: the two joiners, and the three marks that say which
// way the punctuation beside them reads, which turn no letter around. Some that
// Unicode counts as formatting are visible signs of Arabic and other scripts.
func hidden(r rune) bool {
	switch {
	case r == '\u200c' || r == '\u200d': // non-joiner and joiner
		return false
	case r == '\u200e' || r == '\u200f' || r == '\u061c': // left-to-right, right-to-left and Arabic letter marks
		return false
	case unicode.Is(unicode.Prepended_Concatenation_Mark, r), r >= '\U00013430' && r <= '\U0001343F':
		return false
	// Letters and marks that show nothing.
	case r == '\u115f' || r == '\u1160' || r == '\u3164' || r == '\uffa0' || r == '\u17b4' || r == '\u17b5':
		return true
	}
	return unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Co, r) || unicode.Is(unicode.Noncharacter_Code_Point, r)
}
