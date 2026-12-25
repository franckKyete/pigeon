// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"testing"

	"github.com/franckKyete/pigeon/internal/server"
)

// Everything else in the format hangs on this: a request without an access
// level would be open to everyone.
func TestEveryRequestHasAnAccessLevel(t *testing.T) {
	names := map[string]bool{}
	for _, r := range (&Daemon{}).requests() {
		if r.Access < server.Command || r.Access > server.Panel {
			t.Errorf("request %q has no access level", r.Name)
		}
		if names[r.Name] {
			t.Errorf("request %q exists twice", r.Name)
		}
		names[r.Name] = true
	}
	for _, w := range (&Daemon{}).watches() {
		if w.Access < server.Command || w.Access > server.Panel {
			t.Errorf("watch %q has no access level", w.Name)
		}
	}
}
