// SPDX-License-Identifier: GPL-3.0-only

// Package keyring keeps pigeon's secrets in the desktop's keyring, through the
// Secret Service that gnome-keyring, KWallet and KeePassXC offer on D-Bus.
//
// It never makes the keyring show a dialog, except in AskToUnlock. So pigeon can
// look again and again whether the keyring is open without bothering anyone.
package keyring

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
)

var (
	// ErrLocked means that the keyring has to be unlocked by the user.
	ErrLocked = errors.New("the keyring is locked")
	// ErrMissing means that no keyring answers.
	ErrMissing = errors.New("no keyring is running")
	// ErrNotFound means that the open keyring has no such entry.
	ErrNotFound = errors.New("not in the keyring")
)

const (
	busName        = "org.freedesktop.secrets"
	servicePath    = dbus.ObjectPath("/org/freedesktop/secrets")
	serviceIface   = "org.freedesktop.Secret.Service"
	collectionType = "org.freedesktop.Secret.Collection"
	itemIface      = "org.freedesktop.Secret.Item"
	promptIface    = "org.freedesktop.Secret.Prompt"
	noPath         = dbus.ObjectPath("/")

	// replyTime is how long the keyring may take for one operation.
	replyTime = 10 * time.Second
)

// Keyring is the user's keyring.
type Keyring struct{}

// secret is how the Secret Service passes a value.
type secret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

// Get returns the value of an entry.
func (Keyring) Get(ctx context.Context, name string) ([]byte, error) {
	var value []byte
	err := open(ctx, func(s *session) error {
		item, err := s.find(name)
		if err != nil {
			return err
		}
		var found secret
		if err := s.call(item, itemIface+".GetSecret", s.path).Store(&found); err != nil {
			return kind(err)
		}
		value = found.Value
		return nil
	})
	return value, err
}

// Set saves an entry, replacing an older one of the same name. The label is what
// keyring programs show.
func (Keyring) Set(ctx context.Context, name, label string, value []byte) error {
	return open(ctx, func(s *session) error {
		properties := map[string]dbus.Variant{
			itemIface + ".Label":      dbus.MakeVariant(label),
			itemIface + ".Attributes": dbus.MakeVariant(attributes(name)),
		}
		var item, prompt dbus.ObjectPath
		err := s.call(s.collection, collectionType+".CreateItem", properties,
			secret{Session: s.path, Value: value, ContentType: "text/plain"}, true).Store(&item, &prompt)
		return done(prompt, err)
	})
}

// Delete removes an entry. A missing one is fine.
func (Keyring) Delete(ctx context.Context, name string) error {
	return open(ctx, func(s *session) error {
		item, err := s.find(name)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		var prompt dbus.ObjectPath
		return done(prompt, s.call(item, itemIface+".Delete").Store(&prompt))
	})
}

// done checks an operation on an open keyring, which needs no dialog.
func done(prompt dbus.ObjectPath, err error) error {
	if err != nil {
		return kind(err)
	}
	if prompt != noPath && prompt != "" {
		return ErrLocked
	}
	return nil
}

func attributes(name string) map[string]string {
	return map[string]string{"xdg:schema": "io.github.franckkyete.pigeon", "application": "pigeon", "entry": name}
}

// session is one conversation with an open keyring.
type session struct {
	ctx        context.Context
	bus        *dbus.Conn
	path       dbus.ObjectPath
	collection dbus.ObjectPath
}

// open runs f with the keyring, unless it is locked or missing.
func open(ctx context.Context, f func(*session) error) error {
	ctx, cancel := context.WithTimeout(ctx, replyTime)
	defer cancel()
	s, err := connect(ctx)
	if err != nil {
		return err
	}
	defer s.bus.Close()
	if s.collection == noPath {
		return ErrLocked // there is none yet, and creating it needs a dialog
	}
	var locked dbus.Variant
	if err := s.call(s.collection, "org.freedesktop.DBus.Properties.Get", collectionType, "Locked").Store(&locked); err != nil {
		return kind(err)
	}
	if isLocked, ok := locked.Value().(bool); !ok || isLocked {
		return ErrLocked
	}
	var output dbus.Variant
	if err := s.call(servicePath, serviceIface+".OpenSession", "plain", dbus.MakeVariant("")).Store(&output, &s.path); err != nil {
		return kind(err)
	}
	// The session ends with the connection.
	return f(s)
}

func connect(ctx context.Context) (*session, error) {
	// The connection outlives no operation, so it needs no repair after the bus
	// or the keyring restarts.
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMissing, err)
	}
	s := &session{ctx: ctx, bus: bus}
	if err := s.call(servicePath, serviceIface+".ReadAlias", "default").Store(&s.collection); err != nil {
		bus.Close()
		return nil, kind(err)
	}
	return s, nil
}

func (s *session) call(path dbus.ObjectPath, method string, args ...any) *dbus.Call {
	return s.bus.Object(busName, path).CallWithContext(s.ctx, method, 0, args...)
}

func (s *session) find(name string) (dbus.ObjectPath, error) {
	var items []dbus.ObjectPath
	if err := s.call(s.collection, collectionType+".SearchItems", attributes(name)).Store(&items); err != nil {
		return "", kind(err)
	}
	if len(items) == 0 {
		return "", ErrNotFound
	}
	return items[0], nil
}

// kind translates the errors of D-Bus.
func kind(err error) error {
	var e dbus.Error
	if errors.As(err, &e) {
		switch e.Name {
		case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner",
			"org.freedesktop.DBus.Error.NoReply", "org.freedesktop.DBus.Error.Spawn.ChildExited",
			"org.freedesktop.DBus.Error.Spawn.ExecFailed", "org.freedesktop.DBus.Error.Spawn.ServiceNotFound":
			return ErrMissing
		case "org.freedesktop.Secret.Error.IsLocked":
			return ErrLocked
		}
	}
	if errors.Is(err, dbus.ErrClosed) {
		return ErrMissing
	}
	return err
}
