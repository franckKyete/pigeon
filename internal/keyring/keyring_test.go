// SPDX-License-Identifier: GPL-3.0-only

package keyring_test

import (
	"errors"
	"testing"

	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/testkit"
)

func TestKeyring(t *testing.T) {
	testkit.Full(t)
	address := testkit.StartBus(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)
	pretend := testkit.NewKeyring(t, address)
	var k keyring.Keyring
	ctx := t.Context()

	if _, err := k.Get(ctx, "a"); !errors.Is(err, keyring.ErrNotFound) {
		t.Errorf("empty: %v", err)
	}
	for _, value := range []string{"first", "second"} {
		if err := k.Set(ctx, "a", "Pigeon: test", []byte(value)); err != nil {
			t.Fatal(err)
		}
		if got, err := k.Get(ctx, "a"); err != nil || string(got) != value {
			t.Errorf("got %q, %v", got, err)
		}
	}
	if n := len(pretend.Labels()); n != 1 {
		t.Errorf("%d entries after replacing one", n)
	}

	pretend.SetLocked(true)
	if _, err := k.Get(ctx, "a"); !errors.Is(err, keyring.ErrLocked) {
		t.Errorf("locked: %v", err)
	}
	if err := k.Set(ctx, "a", "", nil); !errors.Is(err, keyring.ErrLocked) {
		t.Errorf("locked: %v", err)
	}
	pretend.SetLocked(false)
	pretend.Vanish()
	if _, err := k.Get(ctx, "a"); !errors.Is(err, keyring.ErrMissing) {
		t.Errorf("missing: %v", err)
	}
	pretend.Appear()

	for range 2 { // the second time there is nothing left to delete
		if err := k.Delete(ctx, "a"); err != nil {
			t.Error(err)
		}
	}
	if _, err := k.Get(ctx, "a"); !errors.Is(err, keyring.ErrNotFound) {
		t.Errorf("deleted: %v", err)
	}
	if n := pretend.Prompts(); n != 0 {
		t.Errorf("%d dialogs were shown", n)
	}
}
