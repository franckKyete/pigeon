// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-smtp"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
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
		"imap.bücher.example":           {"imap.xn--bcher-kva.example", 993, false},
	} {
		got, err := receiving.parse(text)
		if err != nil || got != want {
			t.Errorf("%s: got %v, %v", text, got, err)
		}
		if again, err := receiving.parse(receiving.format(got)); err != nil || again != got {
			t.Errorf("%s: written as %s, read as %v, %v", text, receiving.format(got), again, err)
		}
	}
	for _, text := range []string{"", "a b", "a.example:0", "a.example:99999", "a.example:x", "http://a.example", "-a.example", "a..example", "a/b", "a\u009b.example", "a\u202e.example"} {
		if s, err := receiving.parse(text); !errors.Is(err, provider.ErrSettings) {
			t.Errorf("%q was read as %v, %v", text, s, err)
		}
	}
}

// Only an answer about the password may count as a refused sign-in, because
// pigeon stops trying after one.
func TestRefusedOrNot(t *testing.T) {
	s := Server{Host: "a.example"}
	for code, want := range map[imap.ResponseCode]error{
		"": provider.ErrSignIn, imap.ResponseCodeAuthenticationFailed: provider.ErrSignIn, imap.ResponseCodeExpired: provider.ErrSignIn,
		imap.ResponseCodeUnavailable: provider.ErrOffline, imap.ResponseCodeInUse: provider.ErrOffline, imap.ResponseCodeContactAdmin: provider.ErrOffline,
	} {
		answer := &imap.Error{Type: imap.StatusResponseTypeNo, Code: code}
		if err := imapProblem(account{receiving: s}, answer); !errors.Is(err, want) {
			t.Errorf("%q: got %v", code, err)
		}
	}

	for _, c := range []struct {
		greeting, hello, auth string
		want                  error
	}{
		{"554 blocked for spam", "", "", provider.ErrOffline},
		{"220 hi", "502 no", "", provider.ErrOffline},
		{"220 hi", "250 AUTH PLAIN", "535 no", provider.ErrSignIn},
		{"220 hi", "250 AUTH PLAIN", "530 encrypt first", provider.ErrOffline},
		{"220 hi", "250 AUTH PLAIN", "454 later", provider.ErrOffline},
		{"220 hi", "250 AUTH GSSAPI", "", provider.ErrSettings},
	} {
		ours, theirs := net.Pipe()
		go func() {
			io.WriteString(theirs, c.greeting+"\r\n")
			l := &lineConn{theirs}
			for {
				line, err := l.line()
				if err != nil {
					return
				}
				switch {
				case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
					if strings.HasPrefix(c.hello, "250") {
						io.WriteString(theirs, "250-hi\r\n")
					}
					io.WriteString(theirs, c.hello+"\r\n")
				case strings.HasPrefix(line, "AUTH"):
					io.WriteString(theirs, c.auth+"\r\n")
				default:
					io.WriteString(theirs, "500 what\r\n")
				}
			}
		}()
		if err := signInSending(ours, account{sending: s, user: "user", password: "password"}); !errors.Is(err, c.want) {
			t.Errorf("%+v: got %v", c, err)
		}
		theirs.Close()
	}
}

func TestServerCodesAreLogged(t *testing.T) {
	secret := testkit.Marker("address")
	for want, err := range map[string]error{
		"OVERQUOTA":                    &imap.Error{Type: imap.StatusResponseTypeNo, Code: imap.ResponseCodeOverQuota, Text: secret},
		"refused without a known code": &imap.Error{Type: imap.StatusResponseTypeNo, Code: imap.ResponseCode(secret), Text: secret},
		"code 454":                     &smtp.SMTPError{Code: 454, Message: secret},
	} {
		if got := logs.KindOf(fmt.Errorf("it failed: %w", err)); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var r retries
		n := 0
		for start := time.Now(); time.Since(start) < quicklyFor; n++ {
			time.Sleep(r.next())
		}
		if n != 60 {
			t.Errorf("%d tries in the first 30 seconds", n)
		}
		var waits []time.Duration
		for range 8 {
			waits = append(waits, r.next())
		}
		s := time.Second
		if want := []time.Duration{s, 2 * s, 4 * s, 8 * s, 16 * s, 32 * s, 60 * s, 60 * s}; !slices.Equal(waits, want) {
			t.Errorf("waited %v", waits)
		}
		if w := (&retries{short: 3}).next(); w != s {
			t.Errorf("a server that throws pigeon out is tried again after %v", w)
		}
		// After a long outage, one that works for a moment is tried quickly again.
		r.lost(30 * time.Second)
		if w := r.next(); w != quickly {
			t.Errorf("the first loss after an outage is followed by %v", w)
		}
		r.lost(0)
		r.lost(0)
		if a, b := r.next(), r.next(); a != s || b != 2*s {
			t.Errorf("a server that throws pigeon out is tried after %v and %v", a, b)
		}
		r.lost(0)
		if w := r.next(); w != 4*s {
			t.Errorf("and then after %v", w)
		}
	})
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
			if err != nil || proto != "tcp" || domain != "a.example." {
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
		f := finder{web: web{"https://autoconfig.a.example/mail/config-v1.1.xml": autoconfigFile}, srv: func(ctx context.Context, _, _, _ string) (string, []*net.SRV, error) {
			<-ctx.Done()
			return "", nil, ctx.Err()
		}}
		if got := f.find(t.Context(), "a.example", "me@a.example"); got.receiving != "in.a.example:993" {
			t.Errorf("a silent DNS server kept the file from being used: %v", got)
		}
	})
}

const never = time.Hour

// Go's resolver needs five seconds to notice a lost question, and the rest of
// the time has to be enough for the others.
func TestLookUpAsksAtOnce(t *testing.T) {
	const url = "https://autoconfig.a.example/mail/config-v1.1.xml"
	const wellKnown = "https://a.example/.well-known/autoconfig/mail/config-v1.1.xml"
	for name, c := range map[string]struct {
		dns  map[string]time.Duration // when each service answers
		web  web
		want published
		took time.Duration
	}{
		"slow, and nobody waits for the file": {
			map[string]time.Duration{"imaps": 5 * time.Second, "submissions": 5 * time.Second}, nil,
			published{"imaps.a.example:2000", "submissions.a.example:2000", ""}, 5 * time.Second},
		"encrypted wins, although later": {
			map[string]time.Duration{"imaps": 3 * time.Second, "imap": 0, "submissions": 3 * time.Second, "submission": 0}, nil,
			published{"imaps.a.example:2000", "submissions.a.example:2000", ""}, 3 * time.Second},
		"encrypted never answers": {
			map[string]time.Duration{"imaps": never, "imap": 0, "submissions": never, "submission": 0}, nil,
			published{"starttls://imap.a.example:2000", "starttls://submission.a.example:2000", ""}, lookUpTime},
		"first file never answers": {
			nil, web{wellKnown: autoconfigFile},
			published{"in.a.example:993", "out.a.example:587", "me"}, lookUpTime},
		"second file never answers": {
			nil, web{url: autoconfigFile},
			published{"in.a.example:993", "out.a.example:587", "me"}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				f := finder{web: silentWeb{c.web}, srv: func(ctx context.Context, service, _, _ string) (string, []*net.SRV, error) {
					wait, ok := c.dns[service]
					if !ok {
						return "", nil, errors.New("no such entry")
					}
					select {
					case <-time.After(wait):
						return "", []*net.SRV{{Target: service + ".a.example.", Port: 2000}}, nil
					case <-ctx.Done():
						return "", nil, ctx.Err()
					}
				}}
				if got := f.find(t.Context(), "a.example", "me@a.example"); got != c.want {
					t.Errorf("got %+v, want %+v", got, c.want)
				}
				if took := time.Since(start); took != c.took {
					t.Errorf("took %v, want %v", took, c.took)
				}
			})
		})
	}
}

// silentWeb never answers for what it doesn't have.
type silentWeb struct{ web web }

func (w silentWeb) RoundTrip(r *http.Request) (*http.Response, error) {
	if _, ok := w.web[r.URL.String()]; ok {
		return w.web.RoundTrip(r)
	}
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func TestFormSaysWhatWasNotFound(t *testing.T) {
	const in, out = "imap.a.example:993", "smtp.a.example:465"
	for _, found := range []published{{}, {receiving: in}, {sending: out}, {receiving: in, sending: out}} {
		ask := missing(provider.Settings{"address": "me@a.example"}, "me@a.example", found)
		for i, value := range []string{found.receiving, found.sending} {
			if ask[i].Value != value || strings.Contains(ask[i].Hint, "not found") != (value == "") {
				t.Errorf("%+v: asks for %+v", found, ask[i])
			}
		}
	}
}

func TestFormSuggests(t *testing.T) {
	// Servers are given, so nothing is looked up.
	ask, err := Form(t.Context(), provider.Settings{"address": "me@a.example", "receiving": "i.a.example", "sending": "s.a.example"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ask) != 2 || ask[0].Name != "user" || ask[0].Value != "me@a.example" || ask[1].Name != "password" || !ask[1].Secret {
		t.Errorf("asks for %+v", ask)
	}
	if _, err := Form(t.Context(), provider.Settings{"address": "nonsense"}); !errors.Is(err, provider.ErrSettings) {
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

// indexOf returns an index that knows messages.
func indexOf(all ...provider.Stored) *index { return newIndex(all, nil) }

func storedAs(id, key string, uid int, thread uint64, references ...string) provider.Stored {
	at := spot{"INBOX", 1, imap.UID(uid)}
	return provider.Stored{ID: provider.MessageID(id), Global: id, Conversation: provider.ConversationKey(key), References: references,
		Places: []provider.Place{{Folder: "INBOX", Ref: at.ref(false, thread)}}}
}

// After the server has split what the headers join, a reply goes to the message
// it answers.
func TestReplyAfterSplit(t *testing.T) {
	for _, order := range [][]int{{0, 1}, {1, 0}} {
		both := []provider.Stored{storedAs("a", "A", 1, 1), storedAs("b", "B", 2, 2, "a")}
		x := indexOf(both[order[0]], both[order[1]])
		for i, c := range []struct {
			refers []string
			want   provider.ConversationKey
		}{{[]string{"a"}, "A"}, {[]string{"a", "b"}, "B"}, {[]string{"b"}, "B"}} {
			id := provider.MessageID(fmt.Sprint("c", i))
			x.found(spot{"INBOX", 1, imap.UID(10 + i)}, provider.Message{ID: id, Global: string(id), References: c.refers}, false)
			if got := x.messages[id].conversation; got != c.want {
				t.Errorf("a reply to %v is in %q, want %q", c.refers, got, c.want)
			}
		}
	}
}

// If headers join several threads, the largest keeps the conversation.
func TestLargestThreadKeepsTheConversation(t *testing.T) {
	for range 20 {
		var all []provider.Stored
		var s sorting
		found := map[spot]uint64{}
		for i := range 10 {
			all = append(all, storedAs(fmt.Sprint("m", i), "K", i+1, 0))
			found[spot{"INBOX", 1, imap.UID(i + 1)}] = 7
		}
		found[spot{"INBOX", 1, 1}] = 3
		x := indexOf(all...)
		s.answer(found)
		for _, a := range s.answers() {
			x.sorted(a.at, a.thread)
		}
		if first, last := x.messages["m0"].conversation, x.messages["m9"].conversation; first == "K" || last != "K" || len(x.groups["K"]) != 9 {
			t.Fatalf("one is in %q, the nine are in %q", first, last)
		}
	}
}
