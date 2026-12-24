// SPDX-License-Identifier: GPL-3.0-only

package keyring

import (
	"context"

	"github.com/godbus/dbus/v5"
)

// AskToUnlock makes the keyring show its own dialog and waits until the user has
// answered it. If there is no keyring to store in yet, the dialog creates one.
func (Keyring) AskToUnlock(ctx context.Context) error {
	s, err := connect(ctx)
	if err != nil {
		return err
	}
	defer s.bus.Close()

	var prompt dbus.ObjectPath
	if s.collection == noPath {
		label := map[string]dbus.Variant{collectionType + ".Label": dbus.MakeVariant("Login")}
		var created dbus.ObjectPath
		err = s.call(servicePath, serviceIface+".CreateCollection", label, "default").Store(&created, &prompt)
	} else {
		var unlocked []dbus.ObjectPath
		err = s.call(servicePath, serviceIface+".Unlock", []dbus.ObjectPath{s.collection}).Store(&unlocked, &prompt)
	}
	if err != nil {
		return kind(err)
	}
	if prompt == noPath {
		return nil
	}
	return s.answer(prompt)
}

func (s *session) answer(prompt dbus.ObjectPath) error {
	if err := s.bus.AddMatchSignalContext(s.ctx, dbus.WithMatchObjectPath(prompt), dbus.WithMatchInterface(promptIface)); err != nil {
		return err
	}
	signals := make(chan *dbus.Signal, 8)
	s.bus.Signal(signals)
	if err := s.call(prompt, promptIface+".Prompt", "").Err; err != nil {
		return kind(err)
	}
	for {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case signal, ok := <-signals:
			if !ok {
				return ErrMissing
			}
			if signal.Name != promptIface+".Completed" || signal.Path != prompt {
				continue
			}
			if dismissed, ok := signal.Body[0].(bool); !ok || dismissed {
				return ErrLocked
			}
			return nil
		}
	}
}
