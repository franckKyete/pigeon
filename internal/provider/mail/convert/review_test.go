// SPDX-License-Identifier: GPL-3.0-only

package convert

import (
	"slices"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/provider"
)

// Words that once disappeared.
func TestNoWordIsLost(t *testing.T) {
	for _, c := range []struct{ html, want string }{
		{`<p>&gt; Which day?<br>Friday.</p>`, "> Which day?\nFriday."},
		{"<pre>&gt; a question\nan answer\n&gt; b question\nb answer</pre>", "> a question\nan answer\n> b question\nb answer"},
		{"<pre>&gt; \tfoo\n&gt; bar</pre>", "> \tfoo\n> bar"},
		{`<p>&gt; <b>one</b><br><i>&gt;</i><i> two</i></p>`, "> one\n> two"},
		{`<table border=1><tr><th>A</th><th>B</th></tr><tr><td>first<br><br>second</td><td>x</td></tr></table>`, "A | B\nfirst second | x"},
		{`<table border=1><tr><th>A</th><th>B</th></tr><tr><td>first<div id=appendonsend></div>second<menu>third</menu></td><td>x</td></tr></table>`, "A | B\nfirst second third | x"},
	} {
		if b := fromString(c.html); b.Text != c.want {
			t.Errorf("%q gives %q, want %q", c.html, b.Text, c.want)
		}
	}
}

func TestAVerdictStays(t *testing.T) {
	spaces := strings.Repeat(" ", maxLinkText+1)
	filler := strings.Repeat("word ", maxLinkText)
	for name, words := range map[string]string{
		"spaces after it":                  "mybank.example<span>" + spaces + "</span><span>&nbsp;</span>",
		"much text after it":               "mybank.example <span>" + filler + "</span><span>shop</span>",
		"across the cut":                   "<span>" + strings.Repeat("a ", maxLinkText/2-3) + "mybank.ex</span><span>ample</span><span> b</span>",
		"behind many of the site itself":   strings.Repeat("evil.example ", 50) + "mybank.example",
		"behind many of the site, in span": "<span>" + strings.Repeat("evil.example ", 500) + "</span><span>mybank.example</span>",
	} {
		b := fromString(`<a href="https://evil.example/">` + words + `</a>`)
		if len(b.Links) != 1 || b.Links[0].Suspicious != provider.LooksElsewhere || b.Links[0].Named != "mybank.example" {
			t.Errorf("%s: %+v", name, b.Links)
		}
	}
	l, _ := makeLink("https://xn--mybnk-3ve.example/")
	l.judge("mybank.example")
	l.judge("more")
	if l.Suspicious != provider.LooksElsewhere {
		t.Errorf("%+v", l.Link)
	}
}

func TestNothingWrittenAgainstAnAddressHidesIt(t *testing.T) {
	words := []string{
		"mybank.example—secure login", "Visit:mybank.example", "//mybank.example/login", `https:\\mybank.example`,
		"mybank.example\ufe0f", "“mybank.example”", "(mybank.example)!", "»mybank.example/a?b=c", "-mybank.example-",
		"Login→mybank.example",
	}
	for _, c := range []string{"✓", "🔒", "→", "*", "…", "-", "_", "=", "+", "~", "^", "|", "$", "%", "&", "'", "`", "}", "™", "®", "·", "•", "✓️"} {
		words = append(words, "mybank.example"+c, c+"mybank.example", "mybank.example "+c)
	}
	for _, w := range words {
		l, _ := makeLink("https://evil.example/")
		l.judge(w)
		if l.Suspicious != provider.LooksElsewhere || l.Named != "mybank.example" {
			t.Errorf("%q: %d %q", w, l.Suspicious, l.Named)
		}
	}
	for _, w := range []string{
		"https://evil.example/go?to=mybank.example", "evil.example/mybank.example", "bo@mybank.example", "bo.smith@mybank.example.",
		"Read more…", "version 2.5/3.0", "e.g. this, i.e. that", "U.S./U.K.", "today.Then", "24/7", "@evil.example",
	} {
		l, _ := makeLink("https://evil.example/")
		l.judge(w)
		if l.Suspicious != provider.NotSuspicious {
			t.Errorf("%q: %d %q", w, l.Suspicious, l.Named)
		}
	}
}

func TestEveryRecipientOfAMailtoIsCompared(t *testing.T) {
	for _, href := range []string{
		"mailto:x@evil.example,y@mybank.example", "mailto:y@mybank.example,x@evil.example",
		"mailto:x@evil.example%2Cy@mybank.example", "mailto:y@mybank.example?cc=x@evil.example",
		"mailto:?to=x@evil.example", "mailto:y@mybank.example?subject=a&BCC=x%40evil.example",
	} {
		b := fromString(`<a href="` + href + `">mybank.example</a>`)
		if len(b.Links) != 1 || b.Links[0].Suspicious != provider.LooksElsewhere || b.Links[0].Site != "evil.example" {
			t.Errorf("%s: %+v", href, b.Links)
		}
	}
}

func TestMoreThatIsHidden(t *testing.T) {
	for _, html := range []string{
		`<p style="display:none/**/">X</p>`,
		`<p style="display:/*x*/none">X</p>`,
		`<p style="/* a; */display:none">X</p>`,
		`<style>a{font-family:"/*"} .x{display:none}</style><p class=x>X</p>`,
		`<style>a{b:url(/*)} .x{display:none}</style><p class=x>X</p>`,
		`<style>.x{display:none/**/}</style><p class=x>X</p>`,
		`<p style="color:hsl(0,0%,100%)">X</p>`,
		`<p style="color:hsla(120deg 100% 100% / 0.9)">X</p>`,
		`<p style="color:hsl(0,0%,0%,0)">X</p>`,
		`<p style="font-size:1%">X</p>`,
		`<p style="font-size:0.01em">X</p>`,
		`<p style="font-size:.05rem">X</p>`,
		`<div style="font-size:0"><span style="font-size:100%">X</span></div>`,
	} {
		if b := fromString(html + "<div>ok</div>"); strings.Contains(b.Text, "X") || !strings.Contains(b.Text, "ok") {
			t.Errorf("%s gives %q", html, b.Text)
		}
	}
	for _, html := range []string{
		`<p style="color:hsl(240,100%,30%)">X</p>`, `<p style="font-size:90%">X</p>`, `<p style="font-size:0.8em">X</p>`,
		`<div style="font-size:0"><span style="font-size:1rem">X</span></div>`, `<p style="font-family:'/*';color:red">X</p>`,
	} {
		if b := fromString(html); !strings.Contains(b.Text, "X") {
			t.Errorf("%s gives %q", html, b.Text)
		}
	}
	if rgb, _, ok := parseColour("hsl(120, 100%, 25%)", false); !ok || rgb != 0x008000 {
		t.Errorf("%06x %t", rgb, ok)
	}
}

func TestASignatureEndsAtAQuote(t *testing.T) {
	b := fromText("hi\n--\n\n> q\n\nmy answer")
	if slices.ContainsFunc(b.Blocks, func(b provider.Block) bool { return b.Folded }) {
		t.Errorf("%s", show(b))
	}
}

func TestNothingFoldsInAForwardedEmail(t *testing.T) {
	for _, e := range []Email{
		{Plain: []byte("see below\n\n> original\n> mail"), Subject: "Fwd: x"},
		{HTML: []byte("<p>see below</p><blockquote>original mail</blockquote>"), Subject: "FW: x"},
	} {
		if b := Body(e); slices.ContainsFunc(b.Blocks, func(b provider.Block) bool { return b.Folded }) {
			t.Errorf("%s", show(b))
		}
	}
	// A reply to a forwarded email is a reply.
	b := Body(Email{Plain: []byte("Sure.\n\n> original"), Subject: "Re: Fwd: x"})
	if !b.Blocks[len(b.Blocks)-1].Folded {
		t.Errorf("%s", show(b))
	}
}
