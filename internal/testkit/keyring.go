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
	otherPath      = dbus.ObjectPath("/org/freedesktop/secrets/collection/other")
	promptPath     = dbus.ObjectPath("/org/freedesktop/secrets/prompt/1")
	secretPrefix   = "org.freedesktop.Secret."
)

// Keyring is a pretend keyring. It can be locked, lose its entries, and count
// how often it was asked to show a dialog.
type Keyring struct {
	t   testing.TB
	bus *dbus.Conn

	mu       sync.Mutex
	friendly bool
	careful  bool
	locked   bool
	next     int
	items    map[dbus.ObjectPath]*keyringItem
	allowed  map[dbus.Sender]bool // if careful
	prompts  int
	yes      func() // what a yes to the open dialog does
	props    *prop.Properties
	other    *prop.Properties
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
	k := &Keyring{t: t, bus: bus, items: map[dbus.ObjectPath]*keyringItem{}, allowed: map[dbus.Sender]bool{}}
	export := func(path dbus.ObjectPath, iface, name string, value any) *prop.Properties {
		p, err := prop.Export(bus, path, prop.Map{secretPrefix + iface: {name: {Value: value, Emit: prop.EmitTrue}}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	k.props = export(collectionPath, "Collection", "Locked", false)
	k.other = export(otherPath, "Collection", "Locked", false)
	export(secretsPath, "Service", "Collections", []dbus.ObjectPath{collectionPath, otherPath})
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

// SetPartLocked locks or unlocks a second part of the keyring, which has no
// entry of pigeon.
func (k *Keyring) SetPartLocked(locked bool) {
	k.other.SetMust(secretPrefix+"Collection", "Locked", locked)
}

// AnswerDialogs makes every dialog end with a yes at once. Without it nobody ever
// answers one.
func (k *Keyring) AnswerDialogs() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.friendly = true
}

// ActLikeKeePassXC makes saving need a dialog, and each connection need one
// before it may read entries.
func (k *Keyring) ActLikeKeePassXC() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.careful = true
}

// Forget removes every entry.
func (k *Keyring) Forget() {
	k.mu.Lock()
	defer k.mu.Unlock()
	clear(k.items)
}

// Prompts is how often a dialog was shown.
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

func (s keyringService) SearchItems(want map[string]string) (open, locked []dbus.ObjectPath, _ *dbus.Error) {
	s.k.mu.Lock()
	defer s.k.mu.Unlock()
	found := []dbus.ObjectPath{}
	for path, i := range s.k.items {
		matches := true
		for name, value := range want {
			matches = matches && i.Attributes[name] == value
		}
		if matches {
			found = append(found, path)
		}
	}
	if s.k.locked {
		return []dbus.ObjectPath{}, found, nil
	}
	return found, []dbus.ObjectPath{}, nil
}

func (s keyringService) Unlock(_ []dbus.ObjectPath, sender dbus.Sender) ([]dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	s.k.mu.Lock()
	defer s.k.mu.Unlock()
	if !s.k.locked && (!s.k.careful || s.k.allowed[sender]) {
		return nil, "/", nil
	}
	s.k.yes = func() {
		s.k.locked = false
		s.k.allowed[sender] = true
		s.k.props.SetMust(secretPrefix+"Collection", "Locked", false)
	}
	return nil, promptPath, nil
}

type keyringPrompt struct{ k *Keyring }

func (p keyringPrompt) Prompt(string) *dbus.Error {
	p.k.mu.Lock()
	defer p.k.mu.Unlock()
	p.k.prompts++
	if p.k.friendly {
		p.k.yes()
		p.k.bus.Emit(promptPath, secretPrefix+"Prompt.Completed", false, dbus.MakeVariant(""))
	}
	return nil
}

type keyringCollection struct{ k *Keyring }

func (c keyringCollection) CreateItem(p map[string]dbus.Variant, s keyringSecret, replace bool) (dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	c.k.mu.Lock()
	defer c.k.mu.Unlock()
	if c.k.locked {
		return "/", "/", errIsLocked
	}
	i := &keyringItem{Value: s.Value}
	i.Label, _ = p[secretPrefix+"Item.Label"].Value().(string)
	i.Attributes, _ = p[secretPrefix+"Item.Attributes"].Value().(map[string]string)
	if c.k.careful {
		c.k.yes = func() { c.k.save(i, replace) }
		return "/", promptPath, nil
	}
	return c.k.save(i, replace), "/", nil
}

func (k *Keyring) save(i *keyringItem, replace bool) dbus.ObjectPath {
	for path, old := range k.items {
		if replace && maps.Equal(old.Attributes, i.Attributes) {
			k.items[path] = i
			return path
		}
	}
	k.next++
	path := collectionPath + dbus.ObjectPath(fmt.Sprintf("/%d", k.next))
	k.items[path] = i
	k.bus.Export(keyringEntry{k, path}, path, secretPrefix+"Item")
	return path
}

type keyringEntry struct {
	k    *Keyring
	path dbus.ObjectPath
}

func (e keyringEntry) GetSecret(session dbus.ObjectPath, sender dbus.Sender) (keyringSecret, *dbus.Error) {
	e.k.mu.Lock()
	defer e.k.mu.Unlock()
	i := e.k.items[e.path]
	if e.k.locked || i == nil || e.k.careful && !e.k.allowed[sender] {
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
