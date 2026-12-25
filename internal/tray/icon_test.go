// SPDX-License-Identifier: GPL-3.0-only

package tray

import (
	"bytes"
	"testing"
)

func TestEveryIconIsDifferent(t *testing.T) {
	seen := map[string]int{}
	for _, dim := range []bool{false, true} {
		for n := range 11 {
			pix := string(Icon(n, dim).Pix)
			if other, twice := seen[pix]; twice {
				t.Errorf("%d looks like %d (dimmed: %v)", n, other, dim)
			}
			seen[pix] = n
		}
		if !bytes.Equal(Icon(10, dim).Pix, Icon(250, dim).Pix) {
			t.Error("10 and 250 don't both look like 9+")
		}
	}
}
