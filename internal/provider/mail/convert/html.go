// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"bytes"
	"io"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

const (
	// Real newsletters have some ten thousand elements.
	maxElements = 100_000
	maxTokens   = 400_000
)

// renamed elements get another name before the parser sees them. It gives these
// a special treatment that can take time and memory without end: the formatting
// ones are opened again in every paragraph that follows, hundreds at a time,
// and svg and math change the rules for all that is inside.
var renamed = map[string]bool{
	"a": true, "b": true, "big": true, "code": true, "em": true, "font": true, "i": true, "nobr": true,
	"s": true, "small": true, "strike": true, "strong": true, "tt": true, "u": true,
	"svg": true, "math": true, "select": true, "template": true,
}

// linkEnd is written behind every "</a>". The parser ignores an end tag that
// crosses a block, as in "<a><div>x</a>y</div>", and renamed it no longer mends
// that itself: this tells the walker where the link's words stop.
const linkEnd = "x-linkend"

// swallowed elements hold text that isn't the email's: the parser never sees it.
var swallowed = map[string]bool{
	"script": true, "style": true, "title": true, "textarea": true, "iframe": true,
	"noembed": true, "noframes": true, "xmp": true,
}

// The attributes that are looked at, with their longest useful value.
var attributes = map[string]int{
	"style": 8 << 10, "class": 2 << 10, "id": 200, "href": maxURL, "src": maxURL, "alt": 2 << 10,
	"width": 20, "height": 20, "color": 40, "bgcolor": 40, "background": 20, "hidden": 10,
	"type": 20, "role": 20, "border": 10, "start": 10, "value": 10,
}

// tidy writes the HTML again with nothing that the converter doesn't read, and
// collects the style sheets. What comes out is linear in what went in, and so is
// the parser's work on it.
func tidy(src []byte, styles *sheet) ([]byte, error) {
	z := html.NewTokenizer(bytes.NewReader(src))
	var out bytes.Buffer
	var css strings.Builder
	elements, tokens, sheets := 0, 0, 0
	inside := "" // the swallowed element being passed over
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return nil, z.Err()
			}
			break
		}
		if tokens++; tokens > maxTokens {
			return nil, errTooMuch
		}
		switch kind {
		case html.TextToken:
			switch inside {
			case "":
				out.WriteString(html.EscapeString(string(z.Text())))
			case "style":
				if sheets += len(z.Raw()); sheets > maxCSS {
					return nil, errTooMuch
				}
				css.Write(z.Text())
				css.WriteByte('\n')
			}
		case html.DoctypeToken:
			out.Write(z.Raw())
		case html.StartTagToken, html.SelfClosingTagToken:
			if elements++; elements > maxElements {
				return nil, errTooMuch
			}
			raw, more := z.TagName()
			name := string(raw)
			if name == "noscript" || name == "plaintext" {
				z.NextIsNotRawText() // there are no scripts, so it is shown
			}
			if swallowed[name] {
				inside = name
				continue
			}
			switch {
			case name == "plaintext" || name == "frameset" || name == "frame":
				continue
			case name == "image":
				name = "img"
			case (name == "svg" || name == "math") && kind == html.SelfClosingTagToken:
				continue
			}
			if renamed[name] {
				name = "x-" + name
			}
			out.WriteByte('<')
			out.WriteString(name)
			for more {
				var key, value []byte
				key, value, more = z.TagAttr()
				limit, known := attributes[string(key)]
				if !known {
					continue
				}
				if len(value) > limit {
					if string(key) == "href" || string(key) == "src" {
						value = value[:0] // half an address is worse than none
					} else {
						value = value[:limit]
					}
				}
				out.WriteByte(' ')
				out.Write(key)
				out.WriteString(`="`)
				out.WriteString(html.EscapeString(string(value)))
				out.WriteByte('"')
			}
			out.WriteByte('>')
		case html.EndTagToken:
			raw, _ := z.TagName()
			name := string(raw)
			switch {
			case name == inside:
				inside = ""
				continue
			case swallowed[name] || name == "plaintext" || name == "frameset" || name == "frame" || inside != "":
				continue
			case renamed[name]:
				name = "x-" + name
			}
			out.WriteString("</" + name + ">")
			if name == "x-a" {
				out.WriteString("<" + linkEnd + "></" + linkEnd + ">")
			}
		}
	}
	if err := styles.add(strings.ToValidUTF8(css.String(), "")); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func attr(n *html.Node, key string) string {
	i := slices.IndexFunc(n.Attr, func(a html.Attribute) bool { return a.Key == key })
	if i < 0 {
		return ""
	}
	return n.Attr[i].Val
}

func has(n *html.Node, key string) bool {
	return slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == key })
}

// fromHTML reads the HTML part.
func fromHTML(e Email) (document, error) {
	if len(e.HTML) > maxHTML {
		return document{}, errTooMuch
	}
	w := walker{email: e, forward: forwardSubject.MatchString(e.Subject), numbers: map[*html.Node]int{}}
	tidied, err := tidy(utf8Text(e.HTML, "text/html"), &w.styles)
	if err != nil {
		return document{}, err
	}
	// The parser gives up above 512 nested elements.
	root, err := html.ParseWithOptions(bytes.NewReader(tidied), html.ParseOptionEnableScripting(false))
	if err != nil {
		return document{}, err
	}
	w.survey(root)
	if err := w.children(root, initial()); err != nil {
		return document{}, err
	}
	w.flush()
	w.doc.pieces = recognise(quotedByMark(w.doc.pieces), e.Subject)
	w.doc.forwarded = w.forward
	return w.doc, nil
}
