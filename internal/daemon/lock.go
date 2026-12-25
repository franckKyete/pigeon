// SPDX-License-Identifier: GPL-3.0-only

package daemon

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// ErrRunning means another copy of the daemon holds the lock.
var ErrRunning = errors.New("pigeon is already running")

// takeLock makes this the only daemon. The system drops the lock when the
// process ends in any way, so a crash can't leave it behind.
func takeLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrRunning
		}
		return nil, err
	}
	return f, nil
}
