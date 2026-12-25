// SPDX-License-Identifier: GPL-3.0-only

package tray

import (
	"bytes"
	"sync"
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

func TestIconsAtOnce(t *testing.T) {
	var all sync.WaitGroup
	for n := range 8 {
		all.Go(func() {
			for i := range 20 {
				Icon(State{Number: (n+i)%11 + 1})
			}
		})
	}
	all.Wait()
}
