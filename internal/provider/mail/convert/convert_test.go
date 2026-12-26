// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/blocks"
	"github.com/franckKyete/pigeon/internal/provider"
)

// show writes blocks in a short form: one line each, with their marks.
func show(b provider.Body) string {
	var out strings.Builder
	spans := func(spans []provider.Span) {
		for _, s := range spans {
			t := strings.ReplaceAll(s.Text, "\n", "⏎")
			if s.Bold {
				t = "**" + t + "**"
			}
			if s.Italic {
				t = "_" + t + "_"
			}
			if s.Colour.Set {
				t = fmt.Sprintf("{%06x %s}", s.Colour.RGB, t)
			}
			if s.Link != 0 {
				t = fmt.Sprintf("[%s]%d", t, s.Link)
			}
			out.WriteString(t)
		}
	}
	for _, block := range b.Blocks {
		out.WriteString(strings.Repeat(">", block.Quote))
		if block.Folded {
			out.WriteString("(folded) ")
		}
		switch block.Kind {
		case provider.Heading:
			fmt.Fprintf(&out, "h%d ", block.Level)
		case provider.ListItem:
			fmt.Fprintf(&out, "li%d/%d ", block.Level, block.Number)
		case provider.Rule:
			out.WriteString("---")
		case provider.PictureBlock:
			p := block.Picture
			fmt.Fprintf(&out, "picture part=%q url=%q alt=%q %dx%d link=%d", p.Part, p.URL, p.Alt, p.Width, p.Height, p.Link)
		case provider.Table:
			fmt.Fprintf(&out, "table header=%t", block.Header)
			for _, row := range block.Rows {
				out.WriteString("\n  |")
				for _, cell := range row {
					spans(cell)
					out.WriteString("|")
				}
			}
		}
		spans(block.Spans)
		out.WriteByte('\n')
	}
	return out.String()
}

func fromString(html string) provider.Body { return Body(Email{HTML: []byte(html)}) }

func fromText(plain string) provider.Body { return Body(Email{Plain: []byte(plain)}) }

func file(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "emails", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wantShown(t *testing.T, got provider.Body, want string) {
	t.Helper()
	if s := show(got); s != strings.TrimPrefix(want, "\n") {
		t.Errorf("got:\n%s\nwant:%s", s, want)
	}
}

func TestNewsletter(t *testing.T) {
	b := fromString(file(t, "newsletter.html"))
	wantShown(t, b, `
picture part="" url="https://pictures.harbourbooks.example/logo.png" alt="Harbour Books" 200x60 link=0
h1 {1a5276 New this spring}
Three books **we liked **and [one you asked for]1.
table header=true
  |Title|Price|
  |The Long Tide|{c0392b **12**}|
  |Salt|{c0392b **9**}|
li1/0 Open late on Friday
li1/0 Closed Monday
li2/0 except in May
---
{999999 You get this because you signed up. }[Unsubscribe]2
`)
	want := []provider.Link{
		{URL: "https://click.harbourbooks.example/c?u=1&t=abc", Site: "click.harbourbooks.example"},
		{URL: "https://harbourbooks.example/leave", Site: "harbourbooks.example"},
	}
	if !slices.Equal(b.Links, want) {
		t.Errorf("links: %+v", b.Links)
	}
	if b.Converter != blocks.Version || b.Unreadable {
		t.Errorf("converter %d, unreadable %t", b.Converter, b.Unreadable)
	}
	if strings.Contains(b.Text, "http") || !strings.Contains(b.Text, "The Long Tide | 12") {
		t.Errorf("text: %q", b.Text)
	}
}

func TestPhishing(t *testing.T) {
	b := fromString(file(t, "phishing.html"))
	wantShown(t, b, `
Your account at
Sign in at [https://mybank.example/login]1
or [mybank.example]2
or [www.mybank.example]3
or [here]4
or this that
invoicegpj.exe and paypal
`)
	want := []provider.Link{
		{URL: "http://203.0.113.7/login", Site: "203.0.113.7", Suspicious: provider.BareNumber, Named: "mybank.example"},
		{URL: "https://mybank.example@evil.example/", Site: "evil.example", Suspicious: provider.HasUserName, Named: "mybank.example"},
		{URL: "https://evil.example/x", Site: "evil.example", Suspicious: provider.LooksElsewhere, Named: "www.mybank.example"},
		{URL: "https://xn--mybnk-3ve.example/", Site: "xn--mybnk-3ve.example", Suspicious: provider.MixedAlphabets},
	}
	// Named says something only with LooksElsewhere.
	for i := range want {
		if want[i].Suspicious != provider.LooksElsewhere {
			want[i].Named = ""
		}
	}
	if !slices.Equal(b.Links, want) {
		t.Errorf("links:\n%+v\nwant:\n%+v", b.Links, want)
	}
	for _, word := range []string{"gravel", "orchard", "zebra", "lantern", "magpie", "walnut", "thistle", "password", "Send"} {
		if strings.Contains(b.Text, word) {
			t.Errorf("%q should not be shown", word)
		}
	}
}

func TestReplyFoldsTheQuoteAndNotTheSignature(t *testing.T) {
	wantShown(t, fromString(file(t, "reply.html")), `
Friday works for me.
Ada
Ada Byron⏎Shop floor
(folded) On Tue, 3 Mar 2026 at 10:00, Bo <[bo@harbourbooks.example]1> wrote:
>(folded) Which day suits you?
>>(folded) Lunch?
`)
}

func TestOutlookReply(t *testing.T) {
	wantShown(t, fromString(file(t, "outlook.html")), `
Approved.
>(folded) **From: **Bo <bo@harbourbooks.example>⏎**Sent: **Tuesday⏎**To: **Ada⏎**Subject: **Order
>(folded) May I order ten?
`)
	forwarded := Body(Email{HTML: []byte(file(t, "outlook.html")), Subject: "FW: Order"})
	for _, block := range forwarded.Blocks {
		if block.Folded || block.Quote != 0 {
			t.Errorf("a forwarded email is folded or quoted: %+v", block)
		}
	}
}

func TestLanguagesAndEmojiKeepTheirMarks(t *testing.T) {
	b := fromString(file(t, "languages.html"))
	want := "مرحبًا\u200f، می\u200cخواهم\n\nשלום\u200f!\n\n👩\u200d👩\u200d👧 and 🏳\ufe0f\u200d🌈"
	if b.Text != want {
		t.Errorf("got %q", b.Text)
	}
}

func TestPlainText(t *testing.T) {
	b := fromText("Hello,\r\nsee https://harbourbooks.example/list. \r\n\r\nYes, Friday.\r\n\r\n-- \r\nAda\r\n\r\nOn Tue, Bo\r\nwrote:\r\n> Which day?\r\n>\r\n> > Lunch?\r\n")
	wantShown(t, b, `
Hello,⏎see [https://harbourbooks.example/list]1.
Yes, Friday.
--⏎Ada
(folded) On Tue, Bo⏎wrote:
>(folded) Which day?
>>(folded) Lunch?
`)
	if !strings.Contains(b.Text, "> Which day?\n>\n>> Lunch?") {
		t.Errorf("text: %q", b.Text)
	}
}

func TestWhatIsNotFolded(t *testing.T) {
	for name, b := range map[string]provider.Body{
		"an answer below":        fromText("On Tue, Bo wrote:\n> Which day?\n\nFriday."),
		"between the lines":      fromText("> Which day?\n\nFriday.\n\n> Which hour?\n\nNoon."),
		"only a quote":           fromText("On Tue, Bo wrote:\n> Which day?"),
		"only a quote, signed":   fromText("-- \nAda\n\n> Which day?"),
		"forwarded":              fromText("See below.\n\n---------- Forwarded message ---------\nFrom: Bo\n\n> Which day?"),
		"forwarded, Apple":       fromString(`<div>See below.</div><div>Begin forwarded message:</div><blockquote type="cite">Which day?</blockquote>`),
		"forwarded, only header": fromString(`<p>See below.</p><p>---------- Forwarded message ---------<br>From: Bo<br>Date: Tuesday<br>Subject: Day</p><p>Which day?</p>`),
	} {
		if slices.ContainsFunc(b.Blocks, func(b provider.Block) bool { return b.Folded }) {
			t.Errorf("%s is folded:\n%s", name, show(b))
		}
	}
	answered := fromText("Sure.\n\n> Which day?\n\nFriday.\n\n> Which hour?")
	wantShown(t, answered, `
Sure.
>Which day?
Friday.
>(folded) Which hour?
`)
}

func TestQuoteMarksInHTML(t *testing.T) {
	wantShown(t, fromString(`<p>Yes.</p><p>&gt; Which day?<br>&gt; And <b>when</b>?</p>`), `
Yes.
>(folded) Which day?⏎And **when**?
`)
}

func TestWhichPartIsUsed(t *testing.T) {
	const plain = "The plain words."
	for _, c := range []struct {
		name, html, plain, want string
		unreadable              bool
	}{
		{"HTML first", "<p>The formatted words.</p>", plain, "The formatted words.", false},
		{"no HTML", "", plain, plain, false},
		{"HTML without text", `<img src="https://a.example/x.png">`, plain, plain, false},
		{"all of it hidden", `<p style="display:none">no</p>`, plain, plain, false},
		{"too large", "<p>" + strings.Repeat("a", maxHTML) + "</p>", plain, plain, false},
		{"too deep", strings.Repeat("<div>", 600) + "a", plain, plain, false},
		{"too deep, nothing else", strings.Repeat("<div>", 600) + "a", "", "", true},
		{"all hidden, nothing else", `<p style="display:none">no</p>`, " \n", "", true},
		{"empty email", "", "", "", false},
		{"empty HTML", `<div dir="ltr"><br></div>`, "\n", "", false},
	} {
		b := Body(Email{HTML: []byte(c.html), Plain: []byte(c.plain)})
		if b.Text != c.want || b.Unreadable != c.unreadable {
			t.Errorf("%s: %q, unreadable %t", c.name, b.Text, b.Unreadable)
		}
	}
	pictures := fromString(`<p><img src="cid:one@x.example" alt="the menu"><img src="https://a.example/x.png"></p>`)
	if !pictures.Unreadable || len(pictures.Blocks) != 2 {
		t.Errorf("only pictures: %+v", pictures)
	}
}

// HTML that would take too much work is unreadable as a whole, so that nothing
// it hides is shown because a limit was reached.
func TestOverTheLimitsThePlainTextIsUsed(t *testing.T) {
	for name, html := range map[string]string{
		"elements":  strings.Repeat("<br>", maxElements+1),
		"tokens":    strings.Repeat("</x>", maxTokens+1),
		"style":     "<style>" + strings.Repeat(" ", maxCSS+1) + "</style>",
		"selectors": "<style>" + numbered("p.c%d{color:red}", maxSelectors+1) + "</style>",
	} {
		b := Body(Email{HTML: []byte(html + "<p>formatted</p>"), Plain: []byte("plain")})
		if b.Text != "plain" {
			t.Errorf("too many %s: %.40q", name, b.Text)
		}
	}
}

func TestHidden(t *testing.T) {
	for _, html := range []string{
		`<p style="display:none">X</p>`,
		`<p style="DISPLAY : NONE !important">X</p>`,
		`<p hidden>X</p>`,
		`<p style="visibility:hidden">X</p>`,
		`<p style="opacity:0">X</p>`,
		`<p style="font-size:0px">X</p>`,
		`<p style="font-size:1px">X</p>`,
		`<p style="font:0/0 a">X</p>`,
		`<div style="font-size:0"><span style="font-size:2em">X</span></div>`,
		`<div style="max-height:0;overflow:hidden">X</div>`,
		`<div style="width:0px;overflow:hidden">X</div>`,
		`<div style="position:absolute;left:-9999px">X</div>`,
		`<div style="text-indent:-9999px">X</div>`,
		`<p style="color:#fff">X</p>`,
		`<p style="color:#f6f6f6">X</p>`,
		`<p style="color:transparent">X</p>`,
		`<p style="color:rgba(0,0,0,0)">X</p>`,
		`<font color="white">X</font>`,
		`<font color="ffffff">X</font>`,
		`<table bgcolor="#000000"><tr><td>X</td></tr></table>`,
		`<div style="background:#336699;color:#336699">X</div>`,
		`<style>.h{display:none}</style><p class="a h">X</p>`,
		`<style>#h{display:none}</style><p id="h">X</p>`,
		`<style>p{display:none}</style><p>X</p>`,
		`<style>div.o > p{display:none}</style><div class="o"><p>X</p></div>`,
		`<style>.o span{display:none}</style><div class="o"><p><span>X</span></p></div>`,
		`<style>b, a{display:none}</style><b>X</b><a href="https://a.example">X</a>`,
		`<style>/* { */ .h { color : white }</style><p class="h">X</p>`,
		`<style><!-- .h{display:none} --></style><p class="h">X</p>`,
		`<table><tr style="display:none"><td>X</td><td>X</td></tr><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>`,
		`<noscript><p style="display:none">X</p></noscript>`,
		`<select><option>X</option></select>`,
		`<template><p>X</p></template>`,
		`<textarea>X</textarea><title>X</title>`,
	} {
		if b := fromString(html + "<div>ok</div>"); strings.Contains(b.Text, "X") || !strings.Contains(b.Text, "ok") {
			t.Errorf("%s gives %q", html, b.Text)
		}
	}
}

func TestShownThoughItLooksAlmostHidden(t *testing.T) {
	for _, html := range []string{
		`<div style="font-size:0"><span style="font-size:14px">X</span></div>`,
		`<div style="visibility:hidden"><span style="visibility:visible">X</span></div>`,
		`<table bgcolor="#000000"><tr><td style="color:#ffffff">X</td></tr></table>`,
		`<table bgcolor="#000000"><tr><td><a href="https://a.example">X</a></td></tr></table>`,
		`<table background="https://a.example/sea.png"><tr><td style="color:#ffffff">X</td></tr></table>`,
		`<div style="background-image:url('a;b.png');color:#fff">X</div>`,
		`<div style="background:url(x.png) #fff;color:#fff">X</div>`,
		`<div style="max-height:0">X</div>`,
		`<p style="color:#777">X</p>`,
		`<style>@media (max-width:600px){p{display:none}} @import "x"; p:hover{display:none}</style><p>X</p>`,
		`<noscript>X</noscript>`,
		`<svg/><p>X</p>`,
		`<p><font color="#cccccc">X</font></p>`,
	} {
		if b := fromString(html); !strings.Contains(b.Text, "X") {
			t.Errorf("%s gives %q", html, b.Text)
		}
	}
}

func TestSuspicious(t *testing.T) {
	for _, c := range []struct {
		href, words string
		want        provider.Suspicion
	}{
		{"https://click.shop.example/1", "www.shop.example", provider.NotSuspicious},
		{"https://shop.example/a/b", "https://shop.example/a/…", provider.NotSuspicious},
		{"https://click.counting.example/1", "www.shop.example", provider.LooksElsewhere},
		{"https://evil.example", "Visit harbourbooks.com today", provider.LooksElsewhere},
		{"https://evil.example", "HTTPS://harbourbooks.example", provider.LooksElsewhere},
		{"https://evil.example", "www.harbour\u200fbooks.example", provider.LooksElsewhere},
		{"https://evil.example", "ｗｗｗ．ｂａｎｋ．ｃｏｍ", provider.LooksElsewhere},
		{"https://evil.example", "раypal.com", provider.LooksElsewhere},
		{"https://evil.example", "bank.com/login", provider.LooksElsewhere},
		{"https://a.github.io", "b.github.io", provider.LooksElsewhere},
		{"https://evil.example", "Read more.", provider.NotSuspicious},
		{"https://evil.example", "version 2.5, e.g. this", provider.NotSuspicious},
		{"https://evil.example", "README.md and report.pdf", provider.NotSuspicious},
		{"https://evil.example", "write to bo@bank.example", provider.NotSuspicious},
		{"https://3232235777/", "here", provider.BareNumber},
		{"https://0x7f.0.0.1/", "here", provider.BareNumber},
		{"https://[2001:db8::1]:80/", "here", provider.BareNumber},
		{"https://%31%32%37.0.0.1/", "here", provider.BareNumber},
		{"https://１２７.０.０.１/", "here", provider.BareNumber},
		{"https://a:b@shop.example/", "here", provider.HasUserName},
		{"https://аpple.example/", "here", provider.MixedAlphabets},
		{"https://пример.example/", "here", provider.NotSuspicious},
		{"https://日本のサイト.example/", "here", provider.NotSuspicious},
		{"mailto:bo@shop.example", "Write to us", provider.NotSuspicious},
		{"mailto:bo@evil.example", "www.shop.example", provider.LooksElsewhere},
	} {
		l, ok := makeLink(c.href)
		if !ok {
			t.Errorf("%s isn't a link", c.href)
			continue
		}
		l.judge(c.words)
		if l.Suspicious != c.want {
			t.Errorf("%s as %q: %d, want %d (site %q)", c.href, c.words, l.Suspicious, c.want, l.Site)
		}
	}
}

// A name that mixes alphabets is never written as it looks, also when something
// else about the link is said first. What stands around it stays.
func TestMixedAlphabetsInTheAddress(t *testing.T) {
	const apple = "xn--pple-43d.example"
	for _, c := range []struct{ href, words, want string }{
		{"https://аpple.example/a?b#c", "here", "https://" + apple + "/a?b#c"},
		{"https://аpple.example", "paypal.com", "https://" + apple},
		{"HTTPS://bo:pw@аpple.example:8443/p@q", "here", "HTTPS://bo:pw@" + apple + ":8443/p@q"},
		{`https:\\x@%D0%B0pple.example?q=аpple`, "here", "https://x@" + apple + "?q=аpple"},
		{"mailto:bo@аpple.example?cc=al%40%D0%B0pple.example%2Cjo@shop.example", "here",
			"mailto:bo@" + apple + "?cc=al%40" + apple + "%2Cjo@shop.example"},
		{"https://пример.example/", "here", "https://пример.example/"},
	} {
		l, ok := makeLink(c.href)
		if l.judge(c.words); !ok || l.URL != c.want {
			t.Errorf("%s: %q, want %q", c.href, l.URL, c.want)
		}
	}
}

func TestLinkWordsOnSeveralLines(t *testing.T) {
	for _, words := range []string{"www.shop.example<br>Open", "<div>www.shop.example</div><div>Open</div>", "www.sho<b>p.exam</b>ple", `www.sho<span style="display:none">x</span>p.example`} {
		b := fromString(`<a href="https://evil.example">` + words + `</a>`)
		if len(b.Links) != 1 || b.Links[0].Suspicious != provider.LooksElsewhere || b.Links[0].Named != "www.shop.example" {
			t.Errorf("%s: %+v", words, b.Links)
		}
	}
}

func TestALinkEndsWhereItIsClosed(t *testing.T) {
	wantShown(t, fromString(`<center><a href="https://a.example">one<div>in</a> out</div>after</center>`), `
[one⏎in]1 out⏎after
`)
}

func TestForwardedBelowAHeaderIsNotAQuote(t *testing.T) {
	b := fromText("Look.\n\n-------- Forwarded Message --------\n\nFrom: Bo\nDate: Tuesday\nSubject: Day\n\nWhich day?")
	if slices.ContainsFunc(b.Blocks, func(b provider.Block) bool { return b.Quote > 0 || b.Folded }) {
		t.Errorf("%s", show(b))
	}
}

func TestAddresses(t *testing.T) {
	for _, c := range []struct{ href, url, site string }{
		{" https://Shop.Example./a?b=1#c ", "https://Shop.Example./a?b=1#c", "shop.example"},
		{"https://shop.example/100%", "https://shop.example/100%", "shop.example"},
		{"ht\ntps://shop.example", "https://shop.example", "shop.example"},
		{"https:shop.example", "https://shop.example", "shop.example"},
		{`http:\\evil.example\@shop.example`, "http://evil.example/@shop.example", "evil.example"},
		{"https://shop.example/a b\u202e", "https://shop.example/a%20b%E2%80%AE", "shop.example"},
		{"MAILTO:bo@shop.example?subject=a", "MAILTO:bo@shop.example?subject=a", "shop.example"},
		{"javascript:alert(1)", "", ""},
		{"data:text/html,x", "", ""},
		{"//shop.example", "", ""},
		{"/a", "", ""},
		{"https://", "", ""},
		{"https://a b.example", "", ""},
		{"https://<x>.example", "", ""},
		{"https://shop.example/" + strings.Repeat("a", maxURL), "", ""},
	} {
		l, ok := makeLink(c.href)
		if ok != (c.url != "") || l.URL != c.url || l.Site != c.site {
			t.Errorf("%.80q: %q %q %t", c.href, l.URL, l.Site, ok)
		}
	}
}

func TestPictures(t *testing.T) {
	b := Body(Email{HTML: []byte(`<p>a</p>
		<a href="https://shop.example"><img src="cid:menu%40x.example" alt="The menu" style="width:300px"></a>
		<img src="//shop.example/a.png" width="50%">
		<img src="http://shop.example/b.png">
		<img src="relative.png" alt="gone">
		<img src="data:image/png;base64,AAAA">
		<img src="https://t.example/1.gif" width="3">
		<img src="https://t.example/2.gif" style="height:0">
		<img src="https://t.example/3.gif" style="display:none">
		<div style="display:none"><img src="https://t.example/4.gif"></div>`),
		Pictures: map[string]string{"menu@x.example": "2"}})
	wantShown(t, b, `
a
picture part="2" url="" alt="The menu" 300x0 link=1
picture part="" url="https://shop.example/a.png" alt="" 0x0 link=0
picture part="" url="http://shop.example/b.png" alt="" 0x0 link=0
picture part="" url="" alt="gone" 0x0 link=0
`)
}

func TestLists(t *testing.T) {
	wantShown(t, fromString(`<ol start="3"><li><p>one</p><p>still one</p></li><li value="9">two</li><li>three<img src="cid:x" alt="pic">after</li></ol><ul><li>dot</li></ul>`), `
li1/3 one⏎still one
li1/9 two
li1/10 three
picture part="" url="" alt="pic" 0x0 link=0
after
li1/0 dot
`)
}

func TestLayoutTablesAreTextInOrder(t *testing.T) {
	wantShown(t, fromString(`<table><tr><td>Left<br>column</td><td><h2>Right</h2></td></tr><tr><td><table><tr><td>inner</td></tr></table></td><td>last</td></tr></table>`), `
Left⏎column
h2 Right
inner
last
`)
}

func TestLines(t *testing.T) {
	wantShown(t, fromString("<div>Hi,</div><div><br></div><div>How are\n   you?</div><div>Fine <b> here </b>too<br></div><div>Bye</div><pre>  a\n    b</pre><div>x</div><div>&nbsp;</div><div>y</div>"), `
Hi,
How are you?⏎Fine **here **too⏎Bye
  a⏎    b
x
y
`)
}

func TestCharacterSetNobodyNamed(t *testing.T) {
	latin := "<meta charset=\"iso-8859-1\"><p>caf\xe9</p>"
	if b := fromString(latin); b.Text != "café" {
		t.Errorf("%q", b.Text)
	}
	if b := fromText("caf\xe9"); b.Text != "café" {
		t.Errorf("%q", b.Text)
	}
}

func TestPlainWithAddresses(t *testing.T) {
	b := fromString(`<p>See <a href="https://a.example/1">them <b>all</b></a> and https: <a href="mailto:bo@a.example">bo@a.example</a></p>`)
	want := "See them all <https://a.example/1> and https: bo@a.example"
	if got := blocks.Plain(b.Blocks, b.Links); got != want {
		t.Errorf("%q", got)
	}
}
