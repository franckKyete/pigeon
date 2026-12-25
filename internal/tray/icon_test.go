// SPDX-License-Identifier: GPL-3.0-only

package tray

import (
	"bytes"
	"testing"
)

func TestEveryIconIsDifferent(t *testing.T) {
	seen := map[string]int{}
	for _, dim := range []bool{false, true} {
		for mark := NoMark; mark < marks; mark++ {
			draw := func(n int) []byte { return Icon(State{Number: n, Dimmed: dim, Mark: mark}).Pix }
			for n := range 11 {
				pix := string(draw(n))
				if other, twice := seen[pix]; twice {
					t.Errorf("%d looks like %d (dimmed: %v, mark %d)", n, other, dim, mark)
				}
				seen[pix] = n
			}
			if !bytes.Equal(draw(10), draw(250)) {
				t.Error("10 and 250 don't both look like 9+")
			}
		}
	}
}
