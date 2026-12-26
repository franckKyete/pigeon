// SPDX-License-Identifier: GPL-3.0-only

// Package files writes the attachments that the user opens or saves. Their names
// and their content are written by strangers.
package files

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/franckKyete/pigeon/internal/text"
	"github.com/franckKyete/pigeon/internal/weak"
)

const (
	// maxName leaves room for a number before the ending: a file system takes
	// 255 bytes.
	maxName = 200
	// maxEnding is how long an ending may be that stays when a name is cut.
	maxEnding = 20
)

// endings are for files without a name.
var endings = map[string]string{
	"application/pdf": ".pdf", "image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif",
	"image/webp": ".webp", "text/plain": ".txt", "text/calendar": ".ics", "message/rfc822": ".eml",
	"application/zip": ".zip",
}

// Name makes the name under which a file is shown, opened and saved, out of what
// the sender calls it: one name in one folder, neither hidden nor turned around,
// with its real ending where it can be seen.
func Name(said, mediaType string) string {
	if weak.Without(weak.PlainNames) && said != "" {
		return said
	}
	name := strings.Map(func(r rune) rune {
		switch {
		case r == '/' || r == '\\':
			return '_'
		case r == '\u2800' || unicode.IsSpace(r): // the empty Braille sign looks like a space
			return ' '
		}
		return r
	}, strings.ToValidUTF8(said, "_"))
	name = trim(text.Line(name))
	if name == "" {
		return "attachment" + endings[strings.ToLower(mediaType)]
	}
	if len(name) <= maxName {
		return name
	}
	ending := filepath.Ext(name)
	kept := len(ending) <= maxEnding
	if !kept {
		ending = ""
	}
	at := maxName - len(ending)
	for !utf8.RuneStart(name[at]) {
		at--
	}
	cut := trim(name[:at])
	if !kept {
		// What a dot now comes before was never the ending of the file.
		cut = strings.ReplaceAll(cut, ".", "_")
	}
	return cut + ending
}

// trim removes what would hide a file, or an ending.
func trim(name string) string { return strings.Trim(name, ". ") }
