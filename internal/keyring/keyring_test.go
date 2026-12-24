// SPDX-License-Identifier: GPL-3.0-only

package keyring_test

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/testkit"
)

func TestKeyring(t *testing.T) {
	testkit.Full(t)
	address := testkit.StartBus(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)
	pretend := testkit.NewKeyring(t, address)
	k := new(keyring.Keyring)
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
	pretend.SetPartLocked(true)
	if got, err := k.Get(ctx, "a"); err != nil || string(got) != "second" {
		t.Errorf("another part is locked: %q, %v", got, err)
	}
	if _, err := k.Get(ctx, "b"); !errors.Is(err, keyring.ErrNotFound) || !errors.Is(err, keyring.ErrPartLocked) {
		t.Errorf("another part is locked: %v", err)
	}
	pretend.SetPartLocked(false)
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

func TestDialogs(t *testing.T) {
	testkit.Full(t)
	address := testkit.StartBus(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)
	pretend := testkit.NewKeyring(t, address)
	pretend.AnswerDialogs()
	ctx := t.Context()

	pretend.SetLocked(true)
	k := new(keyring.Keyring)
	if err := k.AskToUnlock(ctx); err != nil {
		t.Fatal(err)
	}
	if err := k.Set(ctx, "a", "Pigeon: test", []byte("value")); err != nil {
		t.Fatal(err)
	}

	// From here on like KeePassXC: a new connection may not read yet.
	pretend.ActLikeKeePassXC()
	k = new(keyring.Keyring)
	before := pretend.Prompts()
	if _, err := k.Get(ctx, "a"); !errors.Is(err, keyring.ErrLocked) {
		t.Errorf("reading without permission: %v", err)
	}
	if pretend.Prompts() != before {
		t.Error("reading showed a dialog")
	}
	if err := k.AskToUnlock(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Get(ctx, "a"); err != nil || string(got) != "value" {
		t.Errorf("got %q, %v", got, err)
	}
	k = new(keyring.Keyring)
	if err := k.Set(ctx, "a", "Pigeon: test", []byte("newer")); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Get(ctx, "a"); err != nil || string(got) != "newer" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestSilentBus(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "s")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+socket)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := new(keyring.Keyring).Get(ctx, "a"); !errors.Is(err, keyring.ErrMissing) {
		t.Errorf("got %v", err)
	}
}
