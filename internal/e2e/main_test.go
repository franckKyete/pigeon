// SPDX-License-Identifier: GPL-3.0-only

// Package e2e tests the real programs from the outside.
package e2e

import (
	"os"
	"testing"

	"github.com/franckKyete/pigeon/internal/testkit"
)

func TestMain(m *testing.M) {
	code := m.Run()
	testkit.Clean()
	os.Exit(code)
}
