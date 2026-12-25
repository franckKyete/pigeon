// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"testing"

	"github.com/franckKyete/pigeon/internal/testkit"
)

func TestGmail(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	authority := testkit.NewAuthority(t)
	c.Setenv("SSL_CERT_FILE", authority.File)
	cert := authority.Issue()
	g := testkit.StartGmail(t, cert)
	box := g.Dovecot.Mailbox(t, "gmail")
	first := box.Put("INBOX", testkit.Mail{Subject: subject("first")})
	d := c.Start()
	ready(t, c)
	// The user never says that this is Gmail.
	mailServers{&testkit.Dovecot{TLS: g.TLS}, testkit.StartSendingServer(t, &cert), cert}.add(t, c, "gmail")
	want(t, c.Pigeon("account", "list", "--json"), 0, `"provider": "gmail"`)
	eventuallyListed(t, c, subject("first"))

	// By its headers alone, this would be a conversation of its own.
	second := testkit.Marker("second") + "@mail.example"
	g.SameThread(second, first)
	box.Put("INBOX", testkit.Mail{ID: second, Subject: subject("second")})
	eventuallyListed(t, c, subject("second"))
	if _, asked := g.Second(); asked == 0 {
		t.Error("the thread wasn't asked for")
	}
	d.Stop()
}
