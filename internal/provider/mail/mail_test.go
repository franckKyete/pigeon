// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/franckKyete/pigeon/internal/provider"
)

func TestParseServer(t *testing.T) {
	for text, want := range map[string]Server{
		"imap.a.example":                {"imap.a.example", 993, false},
		" IMAP.a.example. ":             {"imap.a.example", 993, false},
		"imap.a.example:993":            {"imap.a.example", 993, false},
		"imap.a.example:143":            {"imap.a.example", 143, true},
		"imap.a.example:9000":           {"imap.a.example", 9000, false},
		"starttls://imap.a.example":     {"imap.a.example", 143, true},
		"starttls://imap.a.example:900": {"imap.a.example", 900, true},
		"[::1]:9000":                    {"::1", 9000, false},
		"127.0.0.1":                     {"127.0.0.1", 993, false},
	} {
		got, err := receiving.parse(text)
		if err != nil || got != want {
			t.Errorf("%s: got %v, %v", text, got, err)
		}
		if again, err := receiving.parse(receiving.format(got)); err != nil || again != got {
			t.Errorf("%s: written as %s, read as %v, %v", text, receiving.format(got), again, err)
		}
	}
	for _, text := range []string{"", "a b", "a.example:0", "a.example:99999", "a.example:x", "http://a.example", "-a.example", "a..example", "a/b"} {
		if s, err := receiving.parse(text); !errors.Is(err, provider.ErrSettings) {
			t.Errorf("%q was read as %v, %v", text, s, err)
		}
	}
}

func TestCheckAddress(t *testing.T) {
	for address, ok := range map[string]bool{
		"a@b.example": true, "a.b+c@b.example": true, "": false, "a": false, "a@": false, "A <a@b.example>": false,
		"a@b.example/x": false, "a@b.example, c@b.example": false,
	} {
		if err := checkAddress(address); (err == nil) != ok {
			t.Errorf("%q: %v", address, err)
		}
	}
}

type web map[string]string

func (w web) RoundTrip(r *http.Request) (*http.Response, error) {
	text, ok := w[r.URL.String()]
	if !ok {
		return nil, errors.New("unreachable")
	}
	answer := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(text)), Request: r}
	if to, moved := strings.CutPrefix(text, "to "); moved {
		answer.StatusCode = 302
		answer.Header.Set("Location", to)
	}
	return answer, nil
}

const autoconfigFile = `<?xml version="1.0"?><clientConfig version="1.1"><emailProvider id="a.example">
<incomingServer type="pop3"><hostname>pop.a.example</hostname><port>995</port><socketType>SSL</socketType></incomingServer>
<incomingServer type="imap"><hostname>plain.a.example</hostname><port>143</port><socketType>plain</socketType></incomingServer>
<incomingServer type="imap"><hostname>in.%EMAILDOMAIN%</hostname><port>993</port><socketType>SSL</socketType><username>%EMAILLOCALPART%</username></incomingServer>
<outgoingServer type="smtp"><hostname>out.a.example</hostname><port>587</port><socketType>STARTTLS</socketType></outgoingServer>
</emailProvider></clientConfig>`

func TestLookUp(t *testing.T) {
	const url = "https://autoconfig.a.example/mail/config-v1.1.xml"
	const wellKnown = "https://a.example/.well-known/autoconfig/mail/config-v1.1.xml"
	full := map[string]string{"imaps": "imap.a.example.:993", "submissions": "smtp.a.example.:465"}
	for name, c := range map[string]struct {
		dns  map[string]string
		web  web
		want published
	}{
		"DNS":                      {full, nil, published{"imap.a.example:993", "smtp.a.example:465", ""}},
		"DNS wins":                 {full, web{url: autoconfigFile}, published{"imap.a.example:993", "smtp.a.example:465", ""}},
		"DNS, upgrading":           {map[string]string{"imaps": ".:0", "imap": "i.a.example.:143", "submission": "s.a.example.:2587"}, nil, published{"i.a.example:143", "starttls://s.a.example:2587", ""}},
		"file":                     {nil, web{url: autoconfigFile}, published{"in.a.example:993", "out.a.example:587", "me"}},
		"file, well known":         {nil, web{wellKnown: autoconfigFile}, published{"in.a.example:993", "out.a.example:587", "me"}},
		"file, moved":              {nil, web{url: "to " + wellKnown, wellKnown: autoconfigFile}, published{"in.a.example:993", "out.a.example:587", "me"}},
		"never without encryption": {nil, web{url: "to http://a.example/x", "http://a.example/x": autoconfigFile}, published{}},
		"broken":                   {map[string]string{"imaps": "a/b.:993"}, web{url: "<clientConfig>", wellKnown: ""}, published{}},
		"nothing":                  {nil, nil, published{}},
	} {
		f := finder{web: c.web, srv: func(_ context.Context, service, proto, domain string) (string, []*net.SRV, error) {
			host, port, err := net.SplitHostPort(c.dns[service])
			if err != nil || proto != "tcp" || domain != "a.example" {
				return "", nil, errors.New("no such entry")
			}
			n, _ := net.LookupPort("tcp", port)
			return "", []*net.SRV{{Target: host, Port: uint16(n)}}, nil
		}}
		if got := f.find(t.Context(), "a.example", "me@a.example"); got != c.want {
			t.Errorf("%s: got %+v, want %+v", name, got, c.want)
		}
	}
}

func TestLookUpGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := finder{web: web{}, srv: func(ctx context.Context, _, _, _ string) (string, []*net.SRV, error) {
			<-ctx.Done()
			return "", nil, ctx.Err()
		}}
		if got := f.find(t.Context(), "a.example", "me@a.example"); got != (published{}) {
			t.Errorf("got %v", got)
		}
	})
}

func TestFormSuggests(t *testing.T) {
	// Servers are given, so nothing is looked up.
	known, ask, err := Form(t.Context(), provider.Settings{"address": "me@a.example", "receiving": "i.a.example", "sending": "s.a.example"})
	if err != nil || known["address"] != "me@a.example" {
		t.Fatal(known, err)
	}
	if len(ask) != 2 || ask[0].Name != "user" || ask[0].Value != "me@a.example" || ask[1].Name != "password" || !ask[1].Secret {
		t.Errorf("asks for %+v", ask)
	}
	if _, _, err := Form(t.Context(), provider.Settings{"address": "nonsense"}); !errors.Is(err, provider.ErrSettings) {
		t.Errorf("got %v", err)
	}
}

// What follows an upgrade must come through the encryption.
func TestUpgradeReadsNoFurther(t *testing.T) {
	for _, p := range []protocol{receiving, sending} {
		ours, theirs := net.Pipe()
		answers := map[string]string{
			"p1 CAPABILITY": "* CAPABILITY IMAP4rev1 STARTTLS\r\np1 OK\r\n", "p2 STARTTLS": "p2 OK\r\ninjected",
			"EHLO localhost": "250-hi\r\n250-SIZE 5\r\n250 STARTTLS\r\n", "STARTTLS": "220 go\r\ninjected",
		}
		go func() {
			io.WriteString(theirs, p.greeting)
			l := &lineConn{theirs}
			for {
				line, err := l.line()
				if err != nil {
					return
				}
				io.WriteString(theirs, answers[line])
			}
		}()
		offered, err := p.upgrade(&lineConn{ours})
		if !offered || err != nil {
			t.Errorf("%s: %v, %v", p.name, offered, err)
		}
		rest := make([]byte, 8)
		if _, err := io.ReadFull(ours, rest); err != nil || string(rest) != "injected" {
			t.Errorf("%s: read too far, %q is left", p.name, rest)
		}
		ours.Close()
	}
}
