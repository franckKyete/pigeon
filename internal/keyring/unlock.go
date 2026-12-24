// SPDX-License-Identifier: GPL-3.0-only

package keyring

import (
	"context"
	"errors"
	"slices"

	"github.com/godbus/dbus/v5"
)

// AskToUnlock makes the keyring show its own dialog and waits until the user has
// answered it. If there is no keyring to store in yet, the dialog creates one.
func (k *Keyring) AskToUnlock(ctx context.Context) error {
	s, err := k.connect(ctx)
	if err != nil {
		return err
	}
	if s.collection == none {
		label := map[string]dbus.Variant{collectionIface + ".Label": dbus.MakeVariant("Login")}
		var created, prompt dbus.ObjectPath
		if err := s.call(servicePath, serviceIface+".CreateCollection", label, "default").Store(&created, &prompt); err != nil {
			return kind(err)
		}
		return s.answer(prompt)
	}
	if err := s.unlock(s.collection); err != nil {
		return err
	}
	return s.unlockOwn()
}

// unlockOwn unlocks pigeon's own entries. KeePassXC asks for each program which
// entries it may read, even while the keyring is open.
func (s *session) unlockOwn() error {
	open, locked, err := s.search(own())
	if err != nil {
		return err
	}
	all := slices.Concat(open, locked)
	if len(all) == 0 {
		return nil
	}
	return s.unlock(all...)
}

func (s *session) unlock(what ...dbus.ObjectPath) error {
	var done []dbus.ObjectPath
	var prompt dbus.ObjectPath
	if err := s.call(servicePath, serviceIface+".Unlock", what).Store(&done, &prompt); err != nil {
		return kind(err)
	}
	return s.answer(prompt)
}

// answer shows a dialog of the keyring and waits for the user. No prompt means
// that none was needed.
func (s *session) answer(prompt dbus.ObjectPath) error {
	if prompt == none || prompt == "" {
		return nil
	}
	match := []dbus.MatchOption{dbus.WithMatchObjectPath(prompt), dbus.WithMatchInterface(promptIface)}
	if err := s.bus.AddMatchSignalContext(s.ctx, match...); err != nil {
		return kind(err)
	}
	defer s.bus.RemoveMatchSignal(match...)
	signals := make(chan *dbus.Signal, 8)
	s.bus.Signal(signals)
	defer s.bus.RemoveSignal(signals)
	if err := s.call(prompt, promptIface+".Prompt", "").Err; err != nil {
		return kind(err)
	}
	for {
		select {
		case <-s.ctx.Done():
			if errors.Is(s.ctx.Err(), context.Canceled) {
				return s.ctx.Err()
			}
			return errors.Join(ErrLocked, ErrDismissed)
		case signal, ok := <-signals:
			if !ok {
				return ErrMissing
			}
			if signal.Name != promptIface+".Completed" || signal.Path != prompt {
				continue
			}
			if len(signal.Body) == 0 || signal.Body[0] != false {
				return errors.Join(ErrLocked, ErrDismissed)
			}
			return nil
		}
	}
}
