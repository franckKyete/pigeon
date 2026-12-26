// SPDX-License-Identifier: GPL-3.0-only

package paths

import "testing"

func TestMemoryBacked(t *testing.T) {
	if !MemoryBacked("/dev/shm") {
		t.Error("/dev/shm counts as a disk")
	}
	if MemoryBacked("/proc") {
		t.Error("/proc counts as memory")
	}
}
