// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"net"
	"testing"
)

// Tests run side by side, so a port can be taken between choosing and using it.
func TestDovecotTakesOtherPortsIfOneIsTaken(t *testing.T) {
	Full(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	taken, chosen := l.Addr().(*net.TCPAddr).Port, 0
	freePort = func(t testing.TB) int {
		if chosen++; chosen == 1 {
			return taken
		}
		return FreePort(t)
	}
	defer func() { freePort = FreePort }()
	d := StartDovecot(t, DovecotOptions{})
	if d.Plain == local(taken) || chosen != 4 {
		t.Errorf("serves on %s after choosing %d ports", d.Plain, chosen)
	}
}
