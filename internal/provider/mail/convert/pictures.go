// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/text"
)

const maxPictures = 200

func (w *walker) picture(n *html.Node, d declarations, s state) {
	alt := text.Line(attr(n, "alt"))
	if r := []rune(alt); len(r) > 500 {
		alt = string(r[:500]) + "…"
	}
	if w.cell || s.invisible {
		if w.cell && alt != "" {
			w.write(alt, s)
		}
		return
	}
	size := func(p property, name string) int {
		v, unit, ok := length(d[p].value)
		if !ok {
			v, unit, ok = length(strings.ToLower(strings.TrimSpace(attr(n, name))))
		}
		if !ok || unit != "" && unit != "px" {
			return 0
		}
		if v <= 3 {
			return -1
		}
		return int(min(v, 100_000))
	}
	p := provider.Picture{Alt: alt, Width: size(width, "width"), Height: size(height, "height")}
	if p.Width < 0 || p.Height < 0 {
		return // too small to be seen: it only counts who looks
	}
	src := strings.TrimSpace(attr(n, "src"))
	if strings.HasPrefix(src, "//") {
		src = "https:" + src
	}
	if id, ok := cutPrefixFold(src, "cid:"); ok {
		if decoded, err := url.PathUnescape(id); err == nil {
			id = decoded
		}
		p.Part = w.email.Pictures[id]
	} else if l, ok := makeLink(src); ok && !l.mail {
		p.URL = l.URL
	}
	if p.Part == "" && p.URL == "" && p.Alt == "" {
		return
	}
	if s.link != nil {
		p.Link = s.link.number
		s.link.hear(" " + alt + " ")
	}
	if w.pictures++; w.pictures > maxPictures {
		if alt != "" {
			w.write(alt, s)
		}
		return
	}
	w.flush()
	w.doc.pieces = append(w.doc.pieces, piece{
		Block:     provider.Block{Kind: provider.PictureBlock, Quote: w.quoteOf(s), Picture: &p},
		signature: s.signature,
	})
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):], true
	}
	return s, false
}
