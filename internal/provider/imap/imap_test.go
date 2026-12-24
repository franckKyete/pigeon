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

func TestContract(t *testing.T) {
	authority := testkit.NewAuthority(t)
	t.Setenv("SSL_CERT_FILE", authority.File)
	cert := authority.Issue()
	dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
	smtp := testkit.StartSendingServer(t, &cert)

	t.Run("TLS", func(t *testing.T) {
		contracttest.Run(t, contracttest.Service{Provider: imap.Provider{}, Settings: settings(dovecot.TLS, smtp.TLS), Sending: smtp})
	})
	upgraded := settings("starttls://"+dovecot.Plain, "starttls://"+smtp.Plain)
	t.Run("STARTTLS", func(t *testing.T) {
		contracttest.Run(t, contracttest.Service{Provider: imap.Provider{}, Settings: upgraded, Sending: smtp})
	})

	good := settings(dovecot.TLS, smtp.TLS)("unsafe")
	self := testkit.SelfSigned(t)
	selfDovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: self})
	selfSMTP := testkit.StartSendingServer(t, &self)
	t.Run("self-signed", func(t *testing.T) {
		contracttest.Unsafe(t, imap.Provider{}, good, settings(selfDovecot.TLS, selfSMTP.TLS)("unsafe"), "certificate", "fingerprint")
	})
	t.Run("self-signed STARTTLS", func(t *testing.T) {
		contracttest.Unsafe(t, imap.Provider{}, good, settings("starttls://"+selfDovecot.Plain, "starttls://"+selfSMTP.Plain)("unsafe"), "certificate")
	})
	plainDovecot := testkit.StartDovecot(t, testkit.DovecotOptions{NoTLS: true})
	plainSMTP := testkit.StartSendingServer(t, nil)
	t.Run("no encryption", func(t *testing.T) {
		contracttest.Unsafe(t, imap.Provider{}, good, settings("starttls://"+plainDovecot.Plain, "starttls://"+plainSMTP.Plain)("unsafe"), "doesn't encrypt")
	})

	// A certificate accepted for one server says nothing about another one.
	t.Run("another certificate", func(t *testing.T) {
		bad := settings(selfDovecot.TLS, selfSMTP.TLS)("unsafe")
		_, err := imap.Provider{}.Check(t.Context(), bad)
		var q *provider.NeedsYes
		if !errors.As(err, &q) {
			t.Fatal(err)
		}
		bad["receiving_accepted"], bad["sending_accepted"] = q.Accept["sending_accepted"], q.Accept["receiving_accepted"]
		if _, err := (imap.Provider{}).Check(t.Context(), bad); !errors.As(err, &q) {
			t.Errorf("got %v", err)
		}
	})
}
