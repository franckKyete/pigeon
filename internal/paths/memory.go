// SPDX-License-Identifier: GPL-3.0-only

package paths

import "golang.org/x/sys/unix"

// MemoryBacked says whether a folder is only kept in memory, so that nothing in
// it reaches the disk.
func MemoryBacked(dir string) bool {
	var s unix.Statfs_t
	if unix.Statfs(dir, &s) != nil {
		return false
	}
	return int64(s.Type) == unix.TMPFS_MAGIC || int64(s.Type) == unix.RAMFS_MAGIC
}
