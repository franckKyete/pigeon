// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package gmail_test

import (
	"testing"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/provider/contracttest"
	"github.com/franckKyete/pigeon/internal/provider/gmail"
	"github.com/franckKyete/pigeon/internal/testkit"
)

func init() { faults = testFaults }

func testFaults(t *testing.T, cert testkit.Certificate, g *testkit.Gmail) {
	contracttest.Faults(t, contracttest.Service{Provider: gmail.Provider{}, Dovecot: g.Dovecot, OwnThreads: true,
		Troubled: func(user string) (*testkit.Faults, provider.Settings) {
			f := testkit.StartFaults(t, cert, g.Plain)
			return f, settings(f.Address, "127.0.0.1:1")(user)
		}})
}
