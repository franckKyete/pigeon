// SPDX-License-Identifier: GPL-3.0-only

// Package keyring keeps pigeon's secrets in the desktop's keyring, through the
// Secret Service that gnome-keyring, KWallet and KeePassXC offer on D-Bus.
//
// Reading never makes the keyring show a dialog, so pigeon can look again and
// again whether it is open without bothering anyone. AskToUnlock and Set can.
package keyring

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/sessionbus"
)

var (
	// ErrLocked means that the keyring has to be unlocked by the user.
	ErrLocked = logs.Known(errors.New("keyring locked"))
	// ErrDismissed comes with ErrLocked if the user has closed the keyring's
	// dialog, or didn't answer it.
	ErrDismissed = logs.Known(errors.New("keyring dialog dismissed"))
	// ErrMissing means that no keyring answers.
	ErrMissing = logs.Known(errors.New("no keyring running"))
	// ErrBroken means that the keyring answers in a way that doesn't help.
	ErrBroken = logs.Known(errors.New("keyring doesn't work"))
	// ErrNotFound means that no open part of the keyring has such an entry.
	ErrNotFound = logs.Known(errors.New("not in the keyring"))
	// ErrPartLocked comes with ErrNotFound if a part of the keyring is locked, so
	// that the entry could still be there.
	ErrPartLocked = logs.Known(errors.New("a part of the keyring is locked"))
)

const (
	busName         = "org.freedesktop.secrets"
	servicePath     = dbus.ObjectPath("/org/freedesktop/secrets")
	serviceIface    = "org.freedesktop.Secret.Service"
	collectionIface = "org.freedesktop.Secret.Collection"
	itemIface       = "org.freedesktop.Secret.Item"
	promptIface     = "org.freedesktop.Secret.Prompt"
	getProperty     = "org.freedesktop.DBus.Properties.Get"
	none            = dbus.ObjectPath("/")

	// replyTime is how long the keyring may take for one operation.
	replyTime = 10 * time.Second
	// dialogTime is how long the user may take, if saving needs a dialog.
	dialogTime = 3 * time.Minute
)

// Keyring is the user's keyring. The zero value is ready to use.
type Keyring struct {
	mu sync.Mutex
	// bus stays open, because KeePassXC gives its permissions to a connection.
	bus *dbus.Conn
}

// secret is how the Secret Service passes a value.
type secret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

// Get returns the value of an entry.
func (k *Keyring) Get(ctx context.Context, name string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, replyTime)
	defer cancel()
	s, err := k.open(ctx)
	if err != nil {
		return nil, err
	}
	item, err := s.find(name)
	if err != nil {
		return nil, err
	}
	return s.read(item)
}

// Set saves an entry, replacing an older one of the same name, and makes sure
// that it can be read again. The label is what keyring programs show.
func (k *Keyring) Set(ctx context.Context, name, label string, value []byte) error {
	ctx, cancel := context.WithTimeout(ctx, dialogTime)
	defer cancel()
	s, err := k.open(ctx)
	if err != nil {
		return err
	}
	properties := map[string]dbus.Variant{
		itemIface + ".Label":      dbus.MakeVariant(label),
		itemIface + ".Attributes": dbus.MakeVariant(attributes(name)),
	}
	var item, prompt dbus.ObjectPath
	err = s.call(s.collection, collectionIface+".CreateItem", properties,
		secret{Session: s.path, Parameters: []byte{}, Value: value, ContentType: "text/plain"}, true).Store(&item, &prompt)
	if err != nil {
		return kind(err)
	}
	if err := s.answer(prompt); err != nil {
		return err
	}
	if item, err = s.find(name); errors.Is(err, ErrLocked) {
		if err := s.unlockOwn(); err != nil {
			return err
		}
		item, err = s.find(name)
	}
	if err != nil {
		return err
	}
	back, err := s.read(item)
	if errors.Is(err, ErrLocked) {
		if err := s.unlockOwn(); err != nil {
			return err
		}
		back, err = s.read(item)
	}
	if err == nil && string(back) != string(value) {
		err = ErrBroken
	}
	return err
}

// Delete removes an entry. A missing one is fine.
func (k *Keyring) Delete(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, dialogTime)
	defer cancel()
	s, err := k.open(ctx)
	if err != nil {
		return err
	}
	item, err := s.find(name)
	if errors.Is(err, ErrPartLocked) {
		return ErrLocked // it could be in there
	}
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var prompt dbus.ObjectPath
	if err := s.call(item, itemIface+".Delete").Store(&prompt); err != nil {
		return kind(err)
	}
	return s.answer(prompt)
}

// own are the attributes of all entries of pigeon.
func own() map[string]string {
	return map[string]string{"xdg:schema": "io.github.franckkyete.pigeon", "application": "pigeon"}
}

func attributes(name string) map[string]string {
	a := own()
	a["entry"] = name
	return a
}

// session is one operation on the keyring.
type session struct {
	ctx        context.Context
	bus        *dbus.Conn
	path       dbus.ObjectPath
	collection dbus.ObjectPath // where new entries go
}

// connect returns a session that hasn't looked yet whether the keyring is open.
func (k *Keyring) connect(ctx context.Context) (*session, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.bus == nil || !k.bus.Connected() {
		if err := sessionbus.Check(); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrMissing, err)
		}
		// The library ends a connection together with its context, so ctx may only
		// limit the connecting.
		life, end := context.WithCancel(context.Background())
		stop := context.AfterFunc(ctx, end)
		bus, err := dbus.ConnectSessionBus(dbus.WithContext(life))
		if !stop() && err == nil {
			err = ctx.Err()
		}
		if err != nil {
			end()
			return nil, fmt.Errorf("%w: %w", ErrMissing, err)
		}
		k.bus = bus
	}
	s := &session{ctx: ctx, bus: k.bus}
	if err := s.call(servicePath, serviceIface+".ReadAlias", "default").Store(&s.collection); err != nil {
		return nil, kind(err)
	}
	return s, nil
}

// open returns a session with an open keyring.
func (k *Keyring) open(ctx context.Context) (*session, error) {
	s, err := k.connect(ctx)
	if err != nil {
		return nil, err
	}
	if s.collection == none {
		return nil, ErrLocked // there is none yet, and creating it needs a dialog
	}
	// Before anything else, because a search in a locked KeePassXC shows a dialog.
	if locked, err := s.isLocked(s.collection); err != nil {
		return nil, err
	} else if locked {
		return nil, ErrLocked
	}
	var output dbus.Variant
	if err := s.call(servicePath, serviceIface+".OpenSession", "plain", dbus.MakeVariant("")).Store(&output, &s.path); err != nil {
		return nil, kind(err)
	}
	return s, nil
}

func (s *session) call(path dbus.ObjectPath, method string, args ...any) *dbus.Call {
	return s.bus.Object(busName, path).CallWithContext(s.ctx, method, 0, args...)
}

func (s *session) isLocked(collection dbus.ObjectPath) (bool, error) {
	var v dbus.Variant
	if err := s.call(collection, getProperty, collectionIface, "Locked").Store(&v); err != nil {
		return true, kind(err)
	}
	locked, ok := v.Value().(bool)
	return locked || !ok, nil
}

// search looks in every part of the keyring, because the user can change which
// one is the default.
func (s *session) search(attributes map[string]string) (open, locked []dbus.ObjectPath, err error) {
	err = s.call(servicePath, serviceIface+".SearchItems", attributes).Store(&open, &locked)
	return open, locked, kind(err)
}

func (s *session) find(name string) (dbus.ObjectPath, error) {
	open, locked, err := s.search(attributes(name))
	switch {
	case err != nil:
		return "", err
	case len(open) > 0:
		return open[0], nil
	case len(locked) > 0:
		return "", ErrLocked
	}
	var v dbus.Variant
	if err := s.call(servicePath, getProperty, serviceIface, "Collections").Store(&v); err != nil {
		return "", kind(err)
	}
	all, _ := v.Value().([]dbus.ObjectPath)
	for _, c := range all {
		if locked, err := s.isLocked(c); err != nil || locked {
			return "", errors.Join(ErrNotFound, ErrPartLocked)
		}
	}
	return "", ErrNotFound
}

func (s *session) read(item dbus.ObjectPath) ([]byte, error) {
	var found secret
	if err := s.call(item, itemIface+".GetSecret", s.path).Store(&found); err != nil {
		return nil, kind(err)
	}
	return found.Value, nil
}

// kind translates the errors of D-Bus.
func kind(err error) error {
	var e dbus.Error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, dbus.ErrClosed):
		return ErrMissing
	case !errors.As(err, &e):
		return fmt.Errorf("%w: %w", ErrBroken, err)
	}
	switch e.Name {
	case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner",
		"org.freedesktop.DBus.Error.NoReply", "org.freedesktop.DBus.Error.Spawn.ChildExited",
		"org.freedesktop.DBus.Error.Spawn.ExecFailed", "org.freedesktop.DBus.Error.Spawn.ServiceNotFound":
		return ErrMissing
	case "org.freedesktop.Secret.Error.IsLocked":
		return ErrLocked
	}
	return ErrBroken
}
