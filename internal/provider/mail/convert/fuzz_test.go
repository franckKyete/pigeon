// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/franckKyete/pigeon/internal/blocks"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/text"
)

// Run one with: go test -run '^$' -fuzz FuzzHTML ./internal/provider/mail/convert
// What breaks it is kept in testdata/fuzz and runs with every test from then on.

func seeds(f *testing.F) []string {
	names, err := filepath.Glob(filepath.Join("testdata", "emails", "*.html"))
	if err != nil || len(names) == 0 {
		f.Fatal("no made-up emails:", err)
	}
	var out []string
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		out = append(out, string(b))
	}
	return out
}

// sound checks what is true of every converted email.
func sound(t *testing.T, list []provider.Block, links []provider.Link) {
	t.Helper()
	clean := func(what, s string) {
		if !utf8.ValidString(s) || text.Clean(s) != s {
			t.Errorf("%s isn't clean: %q", what, s)
		}
	}
	link := func(n int) {
		if n < 0 || n > len(links) {
			t.Errorf("link %d of %d", n, len(links))
		}
	}
	spans := func(spans []provider.Span) {
		for _, s := range spans {
			clean("a span", s.Text)
			link(s.Link)
		}
	}
	for _, b := range list {
		spans(b.Spans)
		for _, row := range b.Rows {
			for _, cell := range row {
				spans(cell)
			}
		}
		if (b.Kind == provider.PictureBlock) != (b.Picture != nil) {
			t.Errorf("block of kind %d, picture %v", b.Kind, b.Picture)
		}
		if p := b.Picture; p != nil {
			clean("a description", p.Alt)
			link(p.Link)
			if p.URL != "" && !strings.HasPrefix(strings.ToLower(p.URL), "http") {
				t.Errorf("picture from %q", p.URL)
			}
		}
		if b.Quote < 0 || b.Quote > maxQuote || b.Level < 0 || b.Level > maxDepth || b.Number < 0 {
			t.Errorf("quote %d, level %d, number %d", b.Quote, b.Level, b.Number)
		}
	}
	for _, l := range links {
		clean("an address", l.URL)
		scheme, _, _ := strings.Cut(strings.ToLower(l.URL), ":")
		if scheme != "http" && scheme != "https" && scheme != "mailto" {
			t.Errorf("a link to %q", l.URL)
		}
		if strings.ContainsFunc(l.URL+l.Site+l.Named, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
			t.Errorf("a link with spaces or controls: %+v", l)
		}
	}
	var before, after strings.Builder
	for _, b := range list {
		for _, s := range b.Spans {
			before.WriteString(s.Text)
		}
	}
	for _, part := range blocks.Parts(list) {
		for _, b := range part {
			for _, s := range b.Spans {
				after.WriteString(s.Text)
			}
		}
	}
	if before.String() != after.String() {
		t.Error("cutting into parts changed the text")
	}
	blocks.Plain(list, links)
}

func quickly(t *testing.T, start time.Time) {
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it took %v", took)
	}
}

func FuzzHTML(f *testing.F) {
	for _, s := range seeds(f) {
		f.Add(s, "Re: order")
	}
	for _, s := range []string{
		"<a href='https://a.example'><table><tr><td><a href=https://b.example>x</table>y</a>",
		"<table><p><select><style></select><a></table><svg><desc><math><mi></p>",
		"<ol start=999999999999 type=a><li value=-1><ul><li></ol></li>",
		"<blockquote><div id=appendonsend></div><table><caption>a</caption><tr><th>b<th>c<tr><td>d<td>e",
		"<plaintext><b>x", "<noscript><style></noscript>x", "<img src=cid:%zz alt=x>",
	} {
		f.Add(s, "")
	}
	f.Fuzz(func(t *testing.T, html, subject string) {
		start := time.Now()
		// Not Body, which would hide a panic.
		d, err := fromHTML(Email{HTML: []byte(html), Subject: subject, Pictures: map[string]string{"a@b.example": "1"}})
		if err != nil {
			return
		}
		list, links := d.finish()
		sound(t, list, links)
		quickly(t, start)
	})
}

func FuzzPlain(f *testing.F) {
	f.Add("Hi\n\n> On a wrote:\n>> b https://a.example/x.\n-- \nAda", "Re: a")
	f.Add("a\nOn b\nwrote:\n> c\n-----Original Message-----\nFrom: d\n--\n", "")
	f.Fuzz(func(t *testing.T, plain, subject string) {
		start := time.Now()
		d := fromPlain([]byte(plain), subject)
		list, links := d.finish()
		sound(t, list, links)
		quickly(t, start)
	})
}

func FuzzStyles(f *testing.F) {
	f.Add("a > b.c#d, * {display:none; font: 0/0 a !important; color: rgb(1 2 3 / 50%)}", "background:url('x;y') #fff")
	f.Add("@media x { a { } } <!-- .a{width:0;overflow:hidden} --> /*", "max-height:-1e999px")
	f.Fuzz(func(t *testing.T, css, inline string) {
		var s sheet
		if err := s.add(css); err != nil {
			return
		}
		parent := &element{tag: "a", id: "d", classes: []string{"a", "c"}}
		d, err := s.cascade(&element{tag: "b", id: "d", classes: []string{"c"}, parent: parent}, inline)
		if err != nil {
			return
		}
		for _, v := range d {
			parseColour(v.value, true)
			length(v.value)
			noSize(v.value)
		}
	})
}

func FuzzLink(f *testing.F) {
	f.Add("https://a:b@[::1]:8/x", "www.shop.example or ｗｗｗ．a．com")
	f.Add(`hTtp:\\%41.example\@b`, "xn--a.com аpple.com")
	f.Add("mailto:%zz@a@b.example?x", "http://@/")
	f.Fuzz(func(t *testing.T, href, words string) {
		l, ok := makeLink(href)
		if !ok {
			return
		}
		l.judge(words)
		sound(t, nil, []provider.Link{l.Link})
		// Reading the address that is kept gives the same one again.
		again, ok := makeLink(l.URL)
		if !ok || again.URL != l.URL || again.Site != l.Site {
			t.Errorf("%q is kept as %q, which reads as %q (%t)", href, l.URL, again.URL, ok)
		}
	})
}
