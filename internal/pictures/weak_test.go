// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package pictures

import (
	"testing"

	"github.com/franckKyete/pigeon/internal/weak"
)

// TestFetchRefusesPrivateAddresses fails without the protection.
func TestWithoutPublicOnly(t *testing.T) {
	weak.Switch(weak.PublicOnly)
	defer weak.Switch("")
	if privateRefused(t) == nil {
		t.Errorf("the test passes although %q is switched off", weak.PublicOnly)
	}
}
