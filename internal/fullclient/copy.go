// SPDX-License-Identifier: GPL-3.0-only

package fullclient

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"golang.org/x/sys/unix"

	"github.com/franckKyete/pigeon/internal/paths"
)

var (
	errNotMemory = errors.New("the runtime folder isn't kept in memory")
	errNoFolder  = errors.New("pigeon's private folder can't be written")
)

// private returns the folder for copies and answers, which only the user can
// read.
func (h *Handoff) private() (string, error) {
	if err := paths.Private(h.folder()); err != nil {
		return "", errNoFolder
	}
	return h.folder(), nil
}

// copyOf writes the complete email into a file with a random name, in a folder
// that is only kept in memory.
func (h *Handoff) copyOf(ctx context.Context, e Email) (string, error) {
	dir, err := h.private()
	if err != nil {
		return "", err
	}
	if !h.memoryBacked(dir) {
		return "", errNotMemory
	}
	original, err := e.Original(ctx)
	if err != nil {
		return "", err
	}
	defer original.Close()
	f, err := os.CreateTemp(dir, "*.eml")
	if err != nil {
		return "", errNoFolder
	}
	_, err = io.Copy(f, original)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
		return "", errNoFolder
	}
	return f.Name(), nil
}

// removeLater deletes a copy once the client has had time to read it.
func (h *Handoff) removeLater(path string) {
	time.AfterFunc(h.delete, func() { os.Remove(path) })
}

func memoryBacked(path string) bool {
	var s unix.Statfs_t
	if unix.Statfs(path, &s) != nil {
		return false
	}
	return int64(s.Type) == unix.TMPFS_MAGIC || int64(s.Type) == unix.RAMFS_MAGIC
}
