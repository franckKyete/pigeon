// SPDX-License-Identifier: GPL-3.0-only

package imap_test

import (
	"errors"
	"testing"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/provider/contracttest"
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
var faults, polls func(*testing.T, testkit.Certificate, *testkit.Dovecot)

func TestContract(t *testing.T) {
	authority := testkit.NewAuthority(t)
	t.Setenv("SSL_CERT_FILE", authority.File)
	cert := authority.Issue()
	dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
	smtp := testkit.StartSendingServer(t, &cert)

	t.Run("TLS", func(t *testing.T) {
		contracttest.Run(t, contracttest.Service{Provider: imap.Provider{}, Settings: settings(dovecot.TLS, smtp.TLS), Sending: smtp, Dovecot: dovecot})
	})
	upgraded := settings("starttls://"+dovecot.Plain, "starttls://"+smtp.Plain)
	t.Run("STARTTLS", func(t *testing.T) {
		contracttest.Run(t, contracttest.Service{Provider: imap.Provider{}, Settings: upgraded, Sending: smtp, Dovecot: dovecot})
	})

	t.Run("few features", func(t *testing.T) {
		few := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert, Hide: []string{"MOVE", "UIDPLUS", "CONDSTORE", "QRESYNC", "ESEARCH", "SPECIAL-USE"}})
		contracttest.Run(t, contracttest.Service{Provider: imap.Provider{}, Settings: settings(few.TLS, smtp.TLS), Sending: smtp, Dovecot: few})
	})

	t.Run("a refused password is sent once", func(t *testing.T) {
		front := testkit.StartSwitch(t, dovecot.TLS)
		changed := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert, Password: testkit.Marker("changed")})
		s := contracttest.Service{Provider: imap.Provider{}, Dovecot: dovecot}
		contracttest.RefusedOnce(t, s, "once", settings(front.Address, smtp.TLS)("once"),
			func() { front.To(changed.TLS) }, changed.SignInTries)
	})

	if faults != nil {
		t.Run("Faults", func(t *testing.T) { faults(t, cert, dovecot) })
	}

	// A server that can't report anything is asked every 30 seconds.
	t.Run("without IDLE", func(t *testing.T) {
		mute := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert, Hide: []string{"IDLE"}})
		contracttest.Run(t, contracttest.Service{Provider: imap.Provider{}, Settings: settings(mute.TLS, smtp.TLS), Sending: smtp, Dovecot: mute})
		if polls != nil {
			polls(t, cert, mute)
		}
	})

	asks := func(t *testing.T, s provider.Settings, words ...string) provider.Settings {
		t.Helper()
		return contracttest.Unsafe(t, imap.Provider{}, s, words...)
	}
	self, another := testkit.SelfSigned(t), testkit.SelfSigned(t)
	selfDovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: self})
	selfSMTP := testkit.StartSendingServer(t, &self)
	asks(t, settings(selfDovecot.TLS, selfSMTP.TLS)("unsafe"), "certificate", "fingerprint", "authority")
	asks(t, settings("starttls://"+selfDovecot.Plain, "starttls://"+selfSMTP.Plain)("unsafe"), "certificate")
	plainDovecot := testkit.StartDovecot(t, testkit.DovecotOptions{NoTLS: true})
	plainSMTP := testkit.StartSendingServer(t, nil)
	asks(t, settings("starttls://"+plainDovecot.Plain, "starttls://"+plainSMTP.Plain)("unsafe"), "doesn't encrypt")

	expired, otherName := authority.IssueExpired(), authority.IssueFor("other.example")
	asks(t, settings(dovecot.TLS, testkit.StartSendingServer(t, &expired).TLS)("unsafe"), "expired")
	asks(t, settings(dovecot.TLS, testkit.StartSendingServer(t, &otherName).TLS)("unsafe"), "another name")

	// Both servers keep their addresses while what the user accepted changes.
	t.Run("a yes covers nothing else", func(t *testing.T) {
		front := testkit.StartSwitch(t, selfSMTP.TLS)
		accepted := asks(t, settings(dovecot.TLS, front.Address)("unsafe"))
		signIns := smtp.SignIns()
		front.To(testkit.StartSendingServer(t, &another).TLS)
		asks(t, accepted, "certificate")

		front.To(smtp.Plain)
		upgrading := settings(dovecot.TLS, "starttls://"+front.Address)("unsafe")
		if _, err := (imap.Provider{}).Check(t.Context(), upgrading); err != nil {
			t.Fatal(err)
		}
		front.To(plainSMTP.Plain)
		before := plainSMTP.SignIns()
		var q *provider.NeedsYes
		if _, err := (imap.Provider{}).Check(t.Context(), upgrading); !errors.As(err, &q) {
			t.Errorf("a server that no longer encrypts: %v", err)
		}
		// The same while an account is running.
		receiving := testkit.StartSwitch(t, dovecot.TLS)
		running := settings(receiving.Address, smtp.TLS)("unsafe")
		receiving.To(selfDovecot.TLS)
		tries := selfDovecot.SignInTries()
		contracttest.StopsWhenUnsafe(t, imap.Provider{}, running)
		if selfDovecot.SignInTries() != tries {
			t.Error("a running account sent its password without a yes")
		}
		if plainSMTP.SignIns() != before || smtp.SignIns() != signIns+1 {
			t.Error("the password was sent without a yes")
		}
	})
}
