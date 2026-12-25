// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/blocks"
	"github.com/franckKyete/pigeon/internal/provider"
)

const megabyte = 1 << 20

// up repeats a piece until it has about that many bytes.
func up(piece string, size int) string { return strings.Repeat(piece, size/len(piece)) }

func numbered(format string, n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, format, i)
	}
	return b.String()
}

// Nothing a sender writes may make pigeon work for long or take much memory. The
// limits are far above what was measured, for slow and busy machines: each of
// these took under a second and allocated under 400 MB in all.
func TestHostileSizesAreBounded(t *testing.T) {
	longLink := "https://a.example/" + strings.Repeat("x", 15_000)
	for name, html := range map[string]string{
		"deep divs":              up("<div>", 5*megabyte),
		"deep lists":             up("<ul><li>a", 5*megabyte),
		"deep tables":            up("<table><tr><td>a", 5*megabyte),
		"formatting misnested":   up("<b><p></b>x", 5*megabyte),
		"links misnested":        up("<a href=https://a.example><div></a>x</div>", 5*megabyte),
		"many body tags":         numbered("<body a%d=1>", 90_000),
		"many attributes":        "<p " + numbered("a%d ", 400_000) + ">x",
		"text around junk":       "<table>" + up("a</x>", 5*megabyte),
		"end tags":               up("<div>", 2500) + up("</x></span>", 5*megabyte-2500),
		"a huge data table":      "<table border=1>" + up("<tr><td>a</td><td>b</td></tr>", 2*megabyte) + "</table>",
		"a wide table":           "<table border=1><tr>" + up("<td>a</td>", 2*megabyte) + "</tr></table>",
		"many small tables":      up("<table border=1><tr><th>a</th><th>b</th></tr><tr><td>1</td><td>2</td></tr></table>", 2*megabyte),
		"a huge list":            "<ol>" + up("<li>a</li>", megabyte) + "</ol>",
		"a huge style sheet":     "<style>" + up(".a{color:red}", 2*megabyte) + "</style><p class=a>x",
		"many selectors":         "<style>" + numbered("p.c%d{color:red}", 6000) + "</style><p>x",
		"selectors that match":   "<style>" + numbered("div div div span.a, .a.b%d, * p{color:red}", 1500) + "</style>" + up("<p class=a>x</p>", megabyte),
		"too much to match":      "<style>" + numbered(".no%d .a{display:none}", 4000) + "</style>" + strings.Repeat("<div>", 400) + strings.Repeat("<p class=a>x</p>", 20_000),
		"a link around it all":   `<a href="` + longLink + `">` + strings.Repeat("<p>x</p>", 40_000),
		"descendants that don't": "<style>" + numbered(".no%d * * * * * span{display:none}", 2000) + "</style>" + up("<div>", 2000) + up("<span>x</span>", megabyte),
		"braces in styles":       "<style>" + up("{", 500_000) + "</style>x",
		"quotes in styles":       "<style>" + up(`a{b:"`, 500_000) + "</style>x",
		"comments in styles":     "<style>" + up("/**/", 500_000) + "</style>x",
		"a huge style attribute": `<p style="` + up("a:b;", 5*megabyte) + `">x`,
		"many links":             numbered(`<a href="https://a.example/%d">www.b.example</a> `, 60_000),
		"one long link often":    strings.Repeat(`<a href="`+longLink+`">a</a> b `, 300),
		"a long link's words":    `<a href="https://a.example">` + up("www.b.example ", 4*megabyte) + "</a>",
		"many breaks":            up("a<br>", 400_000),
		"lines in pre":           "<pre>" + up("a\n\n", 5*megabyte),
		"quoted lines in HTML":   "<p>" + up("&gt; <b>a</b><br>", megabyte),
		"a long attribution":     "<p>" + up("schrieb ", 5*megabyte) + ":",
		"accents":                "<p>a" + up("\u0301", 5*megabyte),
		"entities":               up("&amp;", 5*megabyte),
		"less-than signs":        up("<<", 5*megabyte),
		"unclosed comment":       "<!--" + up("a-", 5*megabyte),
		"many pictures":          up(`<img src=https://a.example/a.png alt=a>x`, 3*megabyte),
	} {
		t.Run(name, func(t *testing.T) { bounded(t, Email{HTML: []byte(html), Plain: []byte("plain")}) })
	}
	for name, plain := range map[string]string{
		"quote depths":       up("a\n> a\n", 5*megabyte),
		"deep quote":         up(">", 5*megabyte),
		"signature marks":    up("-- \n\n", 5*megabyte),
		"many addresses":     up("https://a.example/1 ", 5*megabyte),
		"paragraphs":         up("a\n\n", 8*megabyte),
		"one paragraph":      up("On a wrote:\n", 5*megabyte),
		"a long line":        up("schrieb ", 5*megabyte) + ":",
		"not in any charset": up("\xff\xfe\xfd", 5*megabyte),
	} {
		t.Run("plain, "+name, func(t *testing.T) { bounded(t, Email{Plain: []byte(plain)}) })
	}
}

// The parser would take minutes or all the memory for some of these if it saw
// them as they are. They are small enough to be read, and are read.
func TestWhatTheParserMustNotSee(t *testing.T) {
	for name, c := range map[string]struct {
		html   string
		blocks int
	}{
		"formatting reopened in every paragraph": {"<p>" + numbered("<b id=%d>", 500) + "x</p>" + strings.Repeat("<p>x</p>", 30_000), 20_000},
		"svg that changes the rules":             {"<svg><style><b a=1></style></svg><p>x</p>", 1},
	} {
		t.Run(name, func(t *testing.T) {
			if b := bounded(t, Email{HTML: []byte(c.html)}); len(b.Blocks) < c.blocks || b.Unreadable {
				t.Errorf("%d blocks, unreadable %t", len(b.Blocks), b.Unreadable)
			}
		})
	}
}

func bounded(t *testing.T, e Email) provider.Body {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	b := Body(e)
	blocks.Parts(b.Blocks)
	forwarded := blocks.Plain(b.Blocks, b.Links)
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	allocated := (after.TotalAlloc - before.TotalAlloc) / megabyte
	t.Logf("%v, %d MB allocated, %d blocks, %d links, %d kB of text", took.Round(time.Millisecond), allocated, len(b.Blocks), len(b.Links), len(b.Text)/1024)
	if took > time.Minute || allocated > 1500 {
		t.Errorf("%v and %d MB", took, allocated)
	}
	if len(forwarded) > 30*megabyte {
		t.Errorf("written out, it has %d bytes", len(forwarded))
	}
	return b
}
