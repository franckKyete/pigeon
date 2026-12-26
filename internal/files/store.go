// SPDX-License-Identifier: GPL-3.0-only

package files

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"golang.org/x/sys/unix"

	"github.com/franckKyete/pigeon/internal/paths"
	"github.com/franckKyete/pigeon/internal/weak"
)

var (
	// ErrNotMemory means that the folder for opened files is on a disk.
	ErrNotMemory = errors.New("the runtime folder isn't kept in memory")
	// ErrProgram means that a file would run as a program.
	ErrProgram = errors.New("the file would run as a program")
	// ErrDropped means that Drop was called for the file while it was written.
	ErrDropped = errors.New("the file was removed while it was written")
)

// Store holds the files that the user opens, in a folder that is only kept in
// memory, and so is gone at logout.
type Store struct {
	runtime, folder string
	// memory is replaced in tests.
	memory func(string) bool

	mu sync.Mutex
	// copies are the files that are there, the one opened longest ago first.
	copies []fileCopy
	// dropped are the names given to Drop, for copies that were being written
	// meanwhile.
	dropped []string
	// most is how much they may take together. Tests set it.
	most int64
}

type fileCopy struct {
	of, path string
	size     int64
}

// maxStored is how much opened files may take of the runtime folder, which every
// program of the user shares and which is small: at most a quarter of it.
const maxStored = 256 << 20

// NewStore uses pigeon's private folder, and removes what an earlier run left
// there.
func NewStore(runtime string) *Store {
	s := &Store{runtime: runtime, folder: filepath.Join(runtime, "files"), memory: paths.MemoryBacked}
	s.Clear()
	return s
}

// Clear removes every file.
func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.copies = nil
	os.RemoveAll(s.folder)
}

// Drop removes the copies of the attachments whose names start with of, also of
// those that are being written.
func (s *Store) Drop(of string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropped = append(s.dropped, of)
	s.copies = slices.DeleteFunc(s.copies, func(c fileCopy) bool {
		if !strings.HasPrefix(c.of, of) {
			return false
		}
		os.RemoveAll(filepath.Dir(c.path))
		return true
	})
}

// limit is how much the opened files may take together.
func (s *Store) limit() int64 {
	if s.most != 0 {
		return s.most
	}
	var f unix.Statfs_t
	if unix.Statfs(s.folder, &f) != nil {
		return maxStored
	}
	return min(maxStored, int64(f.Blocks)*f.Bsize/4)
}

// room removes the files opened longest ago until those that are left, and more
// bytes beside them, are within the limit. The newest keep of them stay. s is
// locked.
func (s *Store) room(more int64, keep int) {
	total := more
	for _, c := range s.copies {
		total += c.size
	}
	for limit := s.limit(); total > limit && len(s.copies) > keep; s.copies = s.copies[1:] {
		total -= s.copies[0].size
		os.RemoveAll(filepath.Dir(s.copies[0].path))
	}
}

// again returns the copy that an earlier opening left, if it is still there.
func (s *Store) again(of, name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range s.copies {
		if c.of != of {
			continue
		}
		s.copies = slices.Delete(s.copies, i, i+1)
		if _, err := os.Stat(c.path); err != nil || filepath.Base(c.path) != name {
			os.RemoveAll(filepath.Dir(c.path))
			return "", false
		}
		s.copies = append(s.copies, c)
		return c.path, true
	}
	return "", false
}

// Put writes a file under a name that Name has made, in a folder of its own, for
// opening. It can only be read, so that no program takes it for the user's own
// copy. A file that isn't written whole, or would run, is removed again.
//
// of names the attachment: one that is here already isn't written again. size is
// about how large it is, so that room is made first.
func (s *Store) Put(of, name string, size int64, fill func(io.Writer) error) (path string, err error) {
	if !Opens(name) {
		return "", ErrProgram
	}
	if path, ok := s.again(of, name); ok {
		return path, nil
	}
	for _, dir := range []string{s.runtime, s.folder} {
		if err := paths.Private(dir); err != nil {
			return "", err
		}
	}
	if !s.memory(s.folder) && !weak.Without(weak.OnlyInMemory) {
		return "", ErrNotMemory
	}
	s.mu.Lock()
	before := len(s.dropped)
	s.room(size, 0)
	s.mu.Unlock()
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
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.ContainsFunc(s.dropped[before:], func(gone string) bool { return strings.HasPrefix(of, gone) }) {
		os.RemoveAll(dir)
		return "", ErrDropped
	}
	s.copies = append(s.copies, fileCopy{of, path, info.Size()})
	// The one that is about to be opened stays, however large it is.
	s.room(0, 1)
	return path, nil
}
