// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package fullclient

import (
	"testing"

	"github.com/franckKyete/pigeon/internal/weak"
)

func TestWrongEmailSelected(t *testing.T) {
	if wrongEmail(t) {
		t.Error("an email that wasn't asked for was opened")
	}
	weak.Switch(weak.RightEmail)
	defer weak.Switch("")
	if !wrongEmail(t) {
		t.Errorf("the test passes although %q is switched off", weak.RightEmail)
	}
}

func TestUnsafeID(t *testing.T) {
	for _, id := range hostile {
		if crafted(t, id) {
			t.Errorf("%q didn't go as a copy, or was put into a command", id)
		}
	}
	weak.Switch(weak.PlainValues)
	defer weak.Switch("")
	if !crafted(t, hostile[0]) {
		t.Errorf("the test passes although %q is switched off", weak.PlainValues)
	}
}
