// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"fmt"
	"maps"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

const (
	secretsPath    = dbus.ObjectPath("/org/freedesktop/secrets")
	collectionPath = dbus.ObjectPath("/org/freedesktop/secrets/collection/login")
	promptPath     = dbus.ObjectPath("/org/freedesktop/secrets/prompt/1")
	secretPrefix   = "org.freedesktop.Secret."
)

// Keyring is a pretend keyring. It can be locked, lose its entries, and count
// how often it was asked to show a dialog.
type Keyring struct {
	t   testing.TB
	bus *dbus.Conn

	mu      sync.Mutex
	locked  bool
	next    int
	items   map[dbus.ObjectPath]*keyringItem
	prompts int
	props   *prop.Properties
}

type keyringItem struct {
	Label      string
	Attributes map[string]string
	Value      []byte
}

type keyringSecret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

// NewKeyring starts an unlocked, empty keyring on a D-Bus.
func NewKeyring(t testing.TB, busAddress string) *Keyring {
	t.Helper()
	bus, err := dbus.Connect(busAddress)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { bus.Close() })
	k := &Keyring{t: t, bus: bus, items: map[dbus.ObjectPath]*keyringItem{}}
	k.props, err = prop.Export(bus, collectionPath, prop.Map{secretPrefix + "Collection": {
		"Locked": {Value: false, Emit: prop.EmitTrue},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for iface, export := range map[string]struct {
		object any
		path   dbus.ObjectPath
	}{
		secretPrefix + "Service":    {keyringService{k}, secretsPath},
		secretPrefix + "Collection": {keyringCollection{k}, collectionPath},
		secretPrefix + "Prompt":     {keyringPrompt{k}, promptPath},
	} {
		if err := bus.Export(export.object, export.path, iface); err != nil {
			t.Fatal(err)
		}
	}
	k.Appear()
	return k
}

// Appear puts the keyring on the bus, and Vanish takes it off, as if it wasn't
// running.
func (k *Keyring) Appear() {
	if r, err := k.bus.RequestName("org.freedesktop.secrets", 0); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		k.t.Fatalf("pretend keyring: %v %v", r, err)
	}
}

// Vanish takes the keyring off the bus.
func (k *Keyring) Vanish() { k.bus.ReleaseName("org.freedesktop.secrets") }

// SetLocked locks or unlocks the keyring.
func (k *Keyring) SetLocked(locked bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.locked = locked
	k.props.SetMust(secretPrefix+"Collection", "Locked", locked)
}

// Forget removes every entry.
func (k *Keyring) Forget() {
	k.mu.Lock()
	defer k.mu.Unlock()
	clear(k.items)
}

// Prompts is how often a dialog was shown. Nobody ever answers it.
func (k *Keyring) Prompts() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.prompts
}

// Labels returns what a keyring program would list.
func (k *Keyring) Labels() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	var all []string
	for _, i := range k.items {
		all = append(all, i.Label+" "+fmt.Sprint(i.Attributes))
	}
	return all
}

var errIsLocked = dbus.NewError("org.freedesktop.Secret.Error.IsLocked", nil)

type keyringService struct{ k *Keyring }

func (s keyringService) ReadAlias(string) (dbus.ObjectPath, *dbus.Error) { return collectionPath, nil }

func (s keyringService) OpenSession(string, dbus.Variant) (dbus.Variant, dbus.ObjectPath, *dbus.Error) {
	return dbus.MakeVariant(""), secretsPath + "/session/1", nil
}

func (s keyringService) Unlock([]dbus.ObjectPath) ([]dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	return nil, promptPath, nil
}

type keyringPrompt struct{ k *Keyring }

func (p keyringPrompt) Prompt(string) *dbus.Error {
	p.k.mu.Lock()
	defer p.k.mu.Unlock()
	p.k.prompts++
	return nil
}

type keyringCollection struct{ k *Keyring }

func (c keyringCollection) SearchItems(want map[string]string) ([]dbus.ObjectPath, *dbus.Error) {
	c.k.mu.Lock()
	defer c.k.mu.Unlock()
	found := []dbus.ObjectPath{}
	for path, i := range c.k.items {
		if maps.Equal(i.Attributes, want) {
			found = append(found, path)
		}
	}
	return found, nil
}

func (c keyringCollection) CreateItem(p map[string]dbus.Variant, s keyringSecret, replace bool) (dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	c.k.mu.Lock()
	defer c.k.mu.Unlock()
	if c.k.locked {
		return "/", "/", errIsLocked
	}
	i := &keyringItem{Value: s.Value}
	i.Label, _ = p[secretPrefix+"Item.Label"].Value().(string)
	i.Attributes, _ = p[secretPrefix+"Item.Attributes"].Value().(map[string]string)
	for path, old := range c.k.items {
		if replace && maps.Equal(old.Attributes, i.Attributes) {
			c.k.items[path] = i
			return path, "/", nil
		}
	}
	c.k.next++
	path := collectionPath + dbus.ObjectPath(fmt.Sprintf("/%d", c.k.next))
	c.k.items[path] = i
	if err := c.k.bus.Export(keyringEntry{c.k, path}, path, secretPrefix+"Item"); err != nil {
		return "/", "/", dbus.MakeFailedError(err)
	}
	return path, "/", nil
}

type keyringEntry struct {
	k    *Keyring
	path dbus.ObjectPath
}

func (e keyringEntry) GetSecret(session dbus.ObjectPath) (keyringSecret, *dbus.Error) {
	e.k.mu.Lock()
	defer e.k.mu.Unlock()
	i := e.k.items[e.path]
	if e.k.locked || i == nil {
		return keyringSecret{}, errIsLocked
	}
	return keyringSecret{Session: session, Parameters: []byte{}, Value: i.Value, ContentType: "text/plain"}, nil
}

func (e keyringEntry) Delete() (dbus.ObjectPath, *dbus.Error) {
	e.k.mu.Lock()
	defer e.k.mu.Unlock()
	delete(e.k.items, e.path)
	return "/", nil
}
