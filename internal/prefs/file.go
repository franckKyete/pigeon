// SPDX-License-Identifier: GPL-3.0-only

package prefs

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// maxSize is far more than anyone writes by hand.
const maxSize = 64 << 10

// File is what was found in the place of the preferences.
type File struct {
	Found    bool
	Text     string
	Prefs    Prefs // the defaults if there is no file, or one with mistakes
	Mistakes []Mistake
}

// Load reads the file. If there is none, that is no mistake.
func Load(path string) File {
	text, err := read(path)
	if errors.Is(err, os.ErrNotExist) {
		if !behindBrokenLink(path) {
			return File{Prefs: Default()}
		}
		err = errNowhere
	}
	if err != nil {
		return File{Found: true, Prefs: Default(), Mistakes: []Mistake{{Text: "the file can't be read: " + reason(err)}}}
	}
	p, mistakes := Parse(text)
	return File{Found: true, Text: string(text), Prefs: p, Mistakes: mistakes}
}

// behindBrokenLink tells a file that is gone from one that can't be reached at
// the moment, because it or a folder above it is a link that leads nowhere.
func behindBrokenLink(path string) bool {
	for ; path != filepath.Dir(path); path = filepath.Dir(path) {
		if _, err := os.Lstat(path); err == nil {
			_, err = os.Stat(path)
			return errors.Is(err, os.ErrNotExist)
		}
	}
	return false
}

var (
	errNowhere = errors.New("the link leads nowhere")
	errNoFile  = errors.New("it is a folder or a device")
	errTooLong = errors.New("it is longer than 64 KB")
)

// reason leaves out the path, which Go's own errors repeat.
func reason(err error) string {
	var number syscall.Errno
	if errors.As(err, &number) {
		return number.Error()
	}
	return err.Error()
}

func read(path string) ([]byte, error) {
	// Without O_NONBLOCK, opening a pipe would wait for its other end.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNoFile
	}
	text, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if len(text) > maxSize {
		return nil, errTooLong
	}
	return text, err
}
