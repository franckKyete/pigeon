// SPDX-License-Identifier: GPL-3.0-only

package gmail_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/provider/contracttest"
	"github.com/franckKyete/pigeon/internal/provider/gmail"
	"github.com/franckKyete/pigeon/internal/provider/imap"
	"github.com/franckKyete/pigeon/internal/testkit"
)

func settings(receiving, sending string) func(string) provider.Settings {
	return func(user string) provider.Settings {
		address := testkit.Marker(user) + "@mail.example"
		return provider.Settings{
			"address": address, "user": address, "password": testkit.Password,
			"receiving": receiving, "sending": sending,
		}
	}
}

// faults needs the test build. It runs within TestContract, because Go reads the
// file with the authority only once.
var faults func(*testing.T, testkit.Certificate, *testkit.Gmail)

func TestContract(t *testing.T) {
	authority := testkit.NewAuthority(t)
	t.Setenv("SSL_CERT_FILE", authority.File)
	cert := authority.Issue()
	g := testkit.StartGmail(t, cert)
	smtp := testkit.StartSendingServer(t, &cert)
	s := contracttest.Service{
		Provider: gmail.Provider{}, Settings: settings(g.TLS, smtp.TLS), Sending: smtp, Dovecot: g.Dovecot,
		SentFolder: testkit.GmailSent, OwnThreads: true,
		Marked: map[provider.Role]string{
			provider.Archive: testkit.GmailAll, provider.Drafts: testkit.GmailDrafts, provider.Sent: testkit.GmailSent,
			provider.Spam: testkit.GmailSpam, provider.Trash: testkit.GmailTrash,
		},
	}
	contracttest.Run(t, s)
	t.Run("Threads", func(t *testing.T) { contracttest.Threads(t, s, g) })
	t.Run("StopsOnEither", func(t *testing.T) { contracttest.StopsOnEither(t, s, g) })
	t.Run("a refused password is sent once", func(t *testing.T) {
		defer g.Refuse("")
		before := g.Refused()
		contracttest.RefusedOnce(t, s, "once", s.Settings("once"),
			func() {
				// Only once both connections that sync are signed in.
				testkit.Eventually(t, "its thread is asked for", func() bool { open, _ := g.Second(); return open == 1 })
				g.Refuse("[AUTHENTICATIONFAILED] Invalid credentials (Failure)")
			},
			func() int { return g.Refused() - before })
	})
	t.Run("search without the second connection", func(t *testing.T) { contracttest.SearchWithoutSecond(t, s, g) })
	t.Run("too many connections", func(t *testing.T) { contracttest.TooMany(t, s, g) })
	if faults != nil {
		t.Run("Faults", func(t *testing.T) { faults(t, cert, g) })
	}

	t.Run("noticed by what it announces", func(t *testing.T) {
		g.Refuse(testkit.GmailNoAppPassword)
		defer g.Refuse("")
		tries := smtp.SignIns()
		// Before anything secret is sent, the other provider hands over.
		if name, err := (imap.Provider{}).Check(t.Context(), s.Settings("a")); err != nil || name != "gmail" {
			t.Errorf("got %q, %v", name, err)
		}
		_, err := gmail.Provider{}.Check(t.Context(), s.Settings("a"))
		var f *provider.Failure
		if !errors.Is(err, provider.ErrSignIn) || !errors.As(err, &f) || !strings.Contains(f.Text, "app password") || !strings.Contains(f.Server, "Application-specific") {
			t.Errorf("a refused password: %v", err)
		}
		if smtp.SignIns() != tries {
			t.Error("the sending server was tried as well")
		}
		ordinary := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
		if name, err := (gmail.Provider{}).Check(t.Context(), settings(ordinary.TLS, smtp.TLS)("a")); err != nil || name != "imap" {
			t.Errorf("an ordinary server gave %q, %v", name, err)
		}
	})

	t.Run("never without encryption", func(t *testing.T) {
		self := testkit.SelfSigned(t)
		unsafe := testkit.StartGmail(t, self)
		set := settings(unsafe.TLS, smtp.TLS)("b")
		_, err := imap.Provider{}.Check(t.Context(), set)
		var yes *provider.NeedsYes
		if !errors.As(err, &yes) {
			t.Fatalf("got %v", err)
		}
		for name, value := range yes.Accept {
			set[name] = value
		}
		if name, err := (imap.Provider{}).Check(t.Context(), set); err != nil || name != "gmail" {
			t.Fatalf("got %q, %v", name, err)
		}
		_, err = gmail.Provider{}.Check(t.Context(), set)
		var f *provider.Failure
		if errors.As(err, &yes) || !errors.As(err, &f) || !strings.Contains(f.Text, "can't be allowed") {
			t.Errorf("got %v", err)
		}
		set["receiving"] = "starttls://" + unsafe.Plain
		if _, err := (gmail.Provider{}).Check(t.Context(), set); !errors.As(err, &f) || !strings.Contains(f.Text, "doesn't encrypt") {
			t.Errorf("got %v", err)
		}
		if n := unsafe.Dovecot.SignInTries(); n != 0 {
			t.Errorf("the password was sent %d times", n)
		}
	})
}
