// SPDX-License-Identifier: GPL-3.0-only

// Package convert turns the text of an email into blocks. Everything it reads is
// written by strangers: nothing in it is loaded or run, markup never leaves it,
// and it does a bounded amount of work whatever it is given.
package convert

import (
	"bytes"
	"errors"
	"unicode/utf8"

	"golang.org/x/net/html/charset"

	"github.com/franckKyete/pigeon/internal/blocks"
	"github.com/franckKyete/pigeon/internal/provider"
)

// Email is the text of one email, with its transfer encoding undone and, as far
// as its Content-Type names one, its character set turned into UTF-8.
type Email struct {
	HTML    []byte // the HTML part; empty if there is none
	Plain   []byte // the plain-text part; empty if there is none
	Subject string // tells a forwarded email from a reply
	// Pictures are the parts that the HTML can show: from the Content-ID,
	// without its angle brackets, to the part for Account.Attachment.
	Pictures map[string]string
}

const (
	// maxHTML is the size above which HTML counts as unreadable.
	maxHTML = 5 << 20
	// maxPlain is where plain text is cut off.
	maxPlain = 5 << 20
)

// errTooMuch stops the work on HTML that would take too much of it.
var errTooMuch = errors.New("too much to read")

// Body turns an email into what pigeon stores and shows. It fills in Text,
// Blocks, Links, Unreadable and Converter; the rest is the caller's. It never
// fails: what can't be read is left out.
func Body(e Email) provider.Body {
	var made document
	failed := false
	if len(e.HTML) > 0 {
		var err error
		if made, err = fromHTMLSafely(e); err != nil {
			made, failed = document{}, true
		}
	}
	if !made.hasText() {
		plain := fromPlain(e.Plain, e.Subject)
		switch {
		case plain.hasText():
			made = plain
		default:
			// Only pictures are left, if anything.
			made.pieces = picturesOf(made.pieces)
			made.unreadable = failed || made.dropped || len(made.pieces) > 0
		}
	}
	list, links := made.finish()
	return provider.Body{
		Text:       blocks.Plain(list, nil),
		Blocks:     list,
		Links:      links,
		Unreadable: made.unreadable,
		Converter:  blocks.Version,
	}
}

// fromHTMLSafely keeps an email that trips up the parser from stopping pigeon.
func fromHTMLSafely(e Email) (d document, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("the converter failed")
		}
	}()
	return fromHTML(e)
}

// utf8Text reads a text whose character set nobody named, or named wrongly.
func utf8Text(b []byte, kind string) []byte {
	if utf8.Valid(b) {
		return bytes.TrimPrefix(b, []byte("\ufeff"))
	}
	encoding, _, _ := charset.DetermineEncoding(b, kind)
	if out, err := encoding.NewDecoder().Bytes(b); err == nil {
		return out
	}
	return bytes.ToValidUTF8(b, []byte("\ufffd"))
}
