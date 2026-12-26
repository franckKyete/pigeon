// SPDX-License-Identifier: GPL-3.0-only

package files

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/weak"
)

var (
	// ErrNotMemory means that the folder for opened files is on a disk.
	ErrNotMemory = errors.New("the runtime folder isn't kept in memory")
	// ErrProgram means that a file would run as a program.
	ErrProgram = errors.New("the file would run as a program")
)

// Store holds the files that the user opens, in a folder that is only kept in
// memory, and so is gone at logout.
type Store struct {
	runtime, folder string
	// memory is replaced in tests.
	memory func(string) bool
}

// NewStore uses pigeon's private folder, and removes what an earlier run left
// there.
func NewStore(runtime string) *Store {
	s := &Store{runtime: runtime, folder: filepath.Join(runtime, "files"), memory: paths.MemoryBacked}
	s.Clear()
	return s
}

// Clear removes every file.
func (s *Store) Clear() { os.RemoveAll(s.folder) }

// Put writes a file under a name that Name has made, in a folder of its own, for
// opening. It can only be read, so that no program takes it for the user's own
// copy. A file that isn't written whole, or would run, is removed again.
func (s *Store) Put(name string, fill func(io.Writer) error) (path string, err error) {
	if !Opens(name) {
		return "", ErrProgram
	}
	for _, dir := range []string{s.runtime, s.folder} {
		if err := paths.Private(dir); err != nil {
			return "", err
		}
	}
	if !s.memory(s.folder) && !weak.Without(weak.OnlyInMemory) {
		return "", ErrNotMemory
	}
	dir, err := os.MkdirTemp(s.folder, "*")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil && !weak.Without(weak.OnlyWhole) {
			os.RemoveAll(dir)
		}
	}()
	path = filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400)
	if err != nil {
		return "", err
	}
	err = fill(f)
	if err = errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	ok, err := harmless(path)
	if err == nil && !ok {
		err = ErrProgram
	}
	if err != nil {
		return "", err
	}
	return path, nil
}
