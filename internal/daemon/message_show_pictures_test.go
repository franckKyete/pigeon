// SPDX-License-Identifier: GPL-3.0-only

package daemon

import "testing"

// Pictures inside an email appear by themselves up to 1 MB each and 10 MB for
// the email.
func TestByItself(t *testing.T) {
	const mb = 1 << 20
	for _, c := range []struct {
		size, used int64
		want       bool
	}{{mb, 0, true}, {mb + 1, 0, false}, {mb, 9 * mb, true}, {mb, 9*mb + 1, false}, {1, 10 * mb, false}} {
		if byItself(c.size, c.used) != c.want {
			t.Errorf("%d after %d: %v", c.size, c.used, !c.want)
		}
	}
}
