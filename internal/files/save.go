// SPDX-License-Identifier: GPL-3.0-only

package files

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/franckKyete/pigeon/internal/weak"
)

// Downloads is the folder for saved files: the one the desktop names in
// user-dirs.dirs, or else "Downloads".
func Downloads(home string) string {
	fallback := filepath.Join(home, "Downloads")
	config := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) {
		config = filepath.Join(home, ".config")
	}
	f, err := os.Open(filepath.Join(config, "user-dirs.dirs"))
	if err != nil {
		return fallback
	}
	defer f.Close()
	dir := fallback
	for lines := bufio.NewScanner(f); lines.Scan(); {
		value, ok := strings.CutPrefix(strings.TrimSpace(lines.Text()), "XDG_DOWNLOAD_DIR=")
		if !ok {
			continue
		}
		if quoted, err := strconv.Unquote(value); err == nil {
			value = quoted
		}
		if rest, ok := strings.CutPrefix(value, "$HOME"); ok {
			value = home + rest
		}
		// The home folder itself means that the desktop has none.
		if filepath.IsAbs(value) && filepath.Clean(value) != filepath.Clean(home) {
			dir = filepath.Clean(value)
		}
	}
	return dir
}

// maxSame is how many files of one name there can be.
const maxSame = 1000

// Saver writes files into a folder. The zero value is ready to use.
type Saver struct {
	// named is set where the folder can't hold a file without a name. Tests set
	// it, to go that way.
	named bool
}

// Save writes a new file into dir under a name that Name has made, or a free one
// like it, and returns the name it got. No file is ever replaced. The file
// appears only once it is whole.
func (s Saver) Save(dir, name string, fill func(io.Writer) error) (saved string, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	// A file without a name is gone by itself, whatever happens to pigeon.
	var f *os.File
	temporary := ""
	fd, err := -1, error(unix.EOPNOTSUPP)
	if !s.named {
		fd, err = unix.Open(dir, unix.O_WRONLY|unix.O_TMPFILE|unix.O_CLOEXEC, 0o666)
	}
	switch {
	case err == nil:
		f = os.NewFile(uintptr(fd), name)
	case errors.Is(err, unix.EOPNOTSUPP), errors.Is(err, unix.EISDIR), errors.Is(err, unix.EINVAL):
		if f, err = os.CreateTemp(dir, ".pigeon-*.part"); err != nil {
			return "", err
		}
		temporary = f.Name()
		defer func() {
			if !weak.Without(weak.OnlyWhole) {
				os.Remove(temporary)
			}
		}()
	default:
		return "", &fs.PathError{Op: "open", Path: dir, Err: err}
	}
	defer f.Close()

	err = fill(f)
	if err == nil {
		err = f.Sync() // a full disk may only show here
	}
	if err != nil && !weak.Without(weak.OnlyWhole) {
		return "", err
	}

	ending := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ending)
	if strings.HasSuffix(strings.ToLower(stem), ".tar") {
		ending, stem = stem[len(stem)-4:]+ending, stem[:len(stem)-4]
	}
	for n := 1; n <= maxSame; n++ {
		try := name
		if n > 1 {
			try = fmt.Sprintf("%s (%d)%s", stem, n, ending)
		}
		err := give(f, temporary, filepath.Join(dir, try))
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		return try, nil
	}
	return "", errors.New("too many files have this name")
}

// give names the written file, unless something has the name already.
func give(f *os.File, temporary, path string) error {
	if weak.Without(weak.KeepOthers) {
		os.Remove(path)
	}
	if temporary == "" {
		return unix.Linkat(unix.AT_FDCWD, "/proc/self/fd/"+strconv.Itoa(int(f.Fd())), unix.AT_FDCWD, path, unix.AT_SYMLINK_FOLLOW)
	}
	err := os.Link(temporary, path)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return err
	}
	// Some file systems have no second names for a file.
	return unix.Renameat2(unix.AT_FDCWD, temporary, unix.AT_FDCWD, path, unix.RENAME_NOREPLACE)
}
