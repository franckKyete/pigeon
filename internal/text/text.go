// SPDX-License-Identifier: GPL-3.0-only

// Package text cleans texts that strangers wrote.
package text

import (
	"strings"
	"unicode"
)

// maxLine is far longer than anyone reads in a list.
const maxLine = 1000

// Line makes one line of plain text: without control characters, which could
// change a terminal, and without marks that turn the reading direction around or
// can't be seen.
func Line(s string) string {
	var b strings.Builder
	space, n := false, 0
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
			space = b.Len() > 0
			continue
		case unicode.IsControl(r), hidden(r):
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

// hidden characters are left out. Two of them are needed to write some
// languages, and for emoji.
func hidden(r rune) bool {
	const nonJoiner, joiner = '\u200c', '\u200d'
	return unicode.Is(unicode.Cf, r) && r != nonJoiner && r != joiner || unicode.Is(unicode.Co, r)
}
