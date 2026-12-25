// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"strings"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
)

const (
	watcherName = "org.kde.StatusNotifierWatcher"
	itemIface   = "org.kde.StatusNotifierItem"
	menuIface   = "com.canonical.dbusmenu"
)

// Tray is a pretend tray. It does what the one of Waybar does: programs register
// with it, and it reads their icon and passes on clicks.
type Tray struct {
	t   testing.TB
	bus *dbus.Conn

	mu    sync.Mutex
	items []dbus.BusObject
}

// Picture is an icon as it travels over D-Bus: four bytes for each point.
type Picture struct {
	Width, Height int32
	Points        []byte
}

// StartTray runs one on a D-Bus.
func StartTray(t testing.TB, busAddress string) *Tray {
	t.Helper()
	bus, err := dbus.Connect(busAddress)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { bus.Close() })
	r := &Tray{t: t, bus: bus}
	if err := bus.Export(trayWatcher{r}, "/StatusNotifierWatcher", watcherName); err != nil {
		t.Fatal(err)
	}
	r.Appear()
	return r
}

// Appear starts the tray again after Vanish. It doesn't remember any program.
func (r *Tray) Appear() {
	r.t.Helper()
	if a, err := r.bus.RequestName(watcherName, 0); err != nil || a != dbus.RequestNameReplyPrimaryOwner {
		r.t.Fatalf("pretend tray: %v %v", a, err)
	}
}

// Vanish ends the tray.
func (r *Tray) Vanish() {
	r.bus.ReleaseName(watcherName)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = nil
}

type trayWatcher struct{ r *Tray }

// RegisterStatusNotifierItem is called by programs with an icon, with the name or
// the path where it is.
func (w trayWatcher) RegisterStatusNotifierItem(service string, sender dbus.Sender) *dbus.Error {
	name, path := string(sender), dbus.ObjectPath(service)
	if !strings.HasPrefix(service, "/") {
		name, path = service, "/StatusNotifierItem"
	}
	w.r.mu.Lock()
	defer w.r.mu.Unlock()
	w.r.items = append(w.r.items, w.r.bus.Object(name, path))
	return nil
}

// Item is the newest program that registered, or nil.
func (r *Tray) Item() dbus.BusObject {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.items) == 0 {
		return nil
	}
	return r.items[len(r.items)-1]
}

// read gets a property of the icon. It says no if there is no icon.
func (r *Tray) read(name string, into any) bool {
	item := r.Item()
	if item == nil {
		return false
	}
	v, err := item.GetProperty(itemIface + "." + name)
	if err != nil {
		return false
	}
	if err := v.Store(into); err != nil {
		r.t.Fatalf("the icon's %s: %v", name, err)
	}
	return true
}

// Icon is what the tray shows. It is empty if there is nothing.
func (r *Tray) Icon() Picture {
	r.t.Helper()
	var all []Picture
	if !r.read("IconPixmap", &all) || len(all) == 0 {
		return Picture{}
	}
	return all[0]
}

// Tooltip is the text beside the pointer.
func (r *Tray) Tooltip() string {
	r.t.Helper()
	var tip struct {
		Icon        string
		Pictures    []Picture
		Title, Text string
	}
	r.read("ToolTip", &tip)
	if HasMarker([]byte(tip.Title + tip.Text)) {
		r.t.Errorf("a marker word is in the tooltip %q", tip.Title+tip.Text)
	}
	return tip.Title + tip.Text
}

// Click is a left click. A tray opens the menu instead if the program has asked
// for that.
func (r *Tray) Click() {
	r.t.Helper()
	menu := true
	if r.read("ItemIsMenu", &menu); menu {
		r.t.Fatal("a left click opens the menu")
	}
	if err := r.Item().Call(itemIface+".Activate", 0, int32(0), int32(0)).Err; err != nil {
		r.t.Fatal(err)
	}
}

// Menu returns the menu's object.
func (r *Tray) Menu() dbus.BusObject {
	r.t.Helper()
	var path dbus.ObjectPath
	if !r.read("Menu", &path) {
		r.t.Fatal("there is no menu")
	}
	return r.bus.Object(r.Item().Destination(), path)
}

// Choose clicks on a line of the menu.
func (r *Tray) Choose(label string) {
	r.t.Helper()
	menu := r.Menu()
	var revision uint32
	var root struct {
		ID         int32
		Properties map[string]dbus.Variant
		Lines      []dbus.Variant
	}
	if err := menu.Call(menuIface+".GetLayout", 0, int32(0), int32(-1), []string{}).Store(&revision, &root); err != nil {
		r.t.Fatal(err)
	}
	for _, v := range root.Lines {
		line := v.Value().([]any)
		if line[1].(map[string]dbus.Variant)["label"].Value() == label {
			if err := menu.Call(menuIface+".Event", 0, line[0], "clicked", dbus.MakeVariant(""), uint32(0)).Err; err != nil {
				r.t.Fatal(err)
			}
			return
		}
	}
	r.t.Fatalf("%q isn't in the menu", label)
}
