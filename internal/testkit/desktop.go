// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"syscall"

	"github.com/godbus/dbus/v5"

	"github.com/franckKyete/pigeon/internal/clock"
)

// WakeUp is the signal that logind sends after the computer slept.
func (c *Computer) WakeUp() {
	c.t.Helper()
	bus, err := dbus.Connect(c.BusAddr)
	if err != nil {
		c.t.Fatal(err)
	}
	defer bus.Close()
	if _, err := bus.RequestName("org.freedesktop.login1", 0); err != nil {
		c.t.Fatal(err)
	}
	if err := bus.Emit("/org/freedesktop/login1", "org.freedesktop.login1.Manager.PrepareForSleep", false); err != nil {
		c.t.Fatal(err)
	}
	// Once this is answered, the bus has passed the signal on.
	bus.BusObject().Call("org.freedesktop.DBus.GetId", 0)
}

// Speed makes pigeond's clock run faster. Each Sleep then lets a time pass
// without any of its timers noticing.
func (c *Computer) Speed(times, sleep string) {
	c.Setenv(clock.SpeedVariable, times)
	c.Setenv(clock.SleepVariable, sleep)
}

// Sleep lets the computer seem to have slept, on a desktop that doesn't say so.
func (d *Daemon) Sleep() { d.cmd.Process.Signal(syscall.SIGUSR1) }
