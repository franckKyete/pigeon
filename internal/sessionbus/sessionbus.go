// SPDX-License-Identifier: GPL-3.0-only

// Package sessionbus knows whether the desktop has a D-Bus.
package sessionbus

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/franckKyete/pigeon/internal/logs"
)

// ErrNone means that this desktop has no bus yet.
var ErrNone = logs.Known(errors.New("no session bus"))

// Check returns ErrNone if there is no bus. Ask it before connecting, because the
// library would start a private bus instead, and the desktop's own would never be
// found.
func Check() error {
	if address := os.Getenv("DBUS_SESSION_BUS_ADDRESS"); address != "" && address != "autolaunch:" {
		return nil
	}
	folder := os.Getenv("XDG_RUNTIME_DIR")
	for _, name := range []string{"bus", "dbus-session"} { // where the library looks
		if _, err := os.Stat(filepath.Join(folder, name)); folder != "" && err == nil {
			return nil
		}
	}
	return ErrNone
}
