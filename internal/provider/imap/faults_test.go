// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package imap_test

import (
	"testing"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/provider/contracttest"
	"github.com/franckKyete/pigeon/internal/provider/imap"
	"github.com/franckKyete/pigeon/internal/testkit"
)

func init() { faults, polls = testFaults, testPolls }

func testFaults(t *testing.T, cert testkit.Certificate, dovecot *testkit.Dovecot) {
	contracttest.Faults(t, troubled(t, cert, dovecot))
}

func testPolls(t *testing.T, cert testkit.Certificate, dovecot *testkit.Dovecot) {
	contracttest.Polls(t, troubled(t, cert, dovecot))
}

func troubled(t *testing.T, cert testkit.Certificate, dovecot *testkit.Dovecot) contracttest.Service {
	return contracttest.Service{Provider: imap.Provider{}, Dovecot: dovecot,
		Troubled: func(user string) (*testkit.Faults, provider.Settings) {
			f := testkit.StartFaults(t, cert, dovecot.Plain)
			return f, settings(f.Address, "127.0.0.1:1")(user)
		}}
}
