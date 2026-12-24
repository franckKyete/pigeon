// SPDX-License-Identifier: GPL-3.0-only

// Package e2e tests the real programs from the outside.
package e2e

import (
	"flag"
	"os"
	"testing"

	"github.com/franckKyete/pigeon/internal/testkit"
)

func TestMain(m *testing.M) {
	flag.Parse()
	code := m.Run()
	if !testing.Short() {
		testkit.Clean()
	}
	os.Exit(code)
}
