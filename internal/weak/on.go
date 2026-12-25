// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package weak

import (
	"os"
	"sync/atomic"
)

// Variable switches a protection off for a whole program.
const Variable = "PIGEON_WITHOUT"

var off atomic.Pointer[Protection]

func init() {
	if p := Protection(os.Getenv(Variable)); p != "" {
		off.Store(&p)
	}
}

// Without says whether a protection is switched off.
func Without(p Protection) bool {
	o := off.Load()
	return o != nil && *o == p
}

// Switch turns one protection off, or all on again if it is empty.
func Switch(p Protection) { off.Store(&p) }
