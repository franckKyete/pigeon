// SPDX-License-Identifier: GPL-3.0-only

// Package paths knows where pigeon keeps its files.
package paths

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// ErrNoRuntimeDir means there is no private folder for the socket.
var ErrNoRuntimeDir = errors.New("XDG_RUNTIME_DIR is not set, so there is no private folder for pigeon's socket")

// ErrNotPrivate means that something else is in the place of one of pigeon's
// folders.
var ErrNotPrivate = errors.New("a folder that pigeon needs belongs to someone else, or isn't a folder")

// Paths holds pigeon's own folder in each of the usual places.
type Paths struct {
	Runtime string // socket and lock, gone at logout
	Config  string // the preferences file, written only by the user
	State   string // data that exists only here, encrypted
	Cache   string // mail that can be downloaded again, encrypted
}

// FromEnv follows the XDG variables. Relative values are ignored, as the XDG
// rules demand.
func FromEnv() (Paths, error) {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(runtime) {
		return Paths{}, ErrNoRuntimeDir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}
	return Paths{
		Runtime: filepath.Join(runtime, "pigeon"),
		Config:  folder(home, "XDG_CONFIG_HOME", ".config"),
		State:   folder(home, "XDG_STATE_HOME", ".local/state"),
		Cache:   folder(home, "XDG_CACHE_HOME", ".cache"),
	}, nil
}

func folder(home, variable, fallback string) string {
	if v := os.Getenv(variable); filepath.IsAbs(v) {
		return filepath.Join(v, "pigeon")
	}
	return filepath.Join(home, fallback, "pigeon")
}

// PreferencesFromEnv is where the preferences file is. Unlike FromEnv it also
// works without a graphical session.
func PreferencesFromEnv() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return Paths{Config: folder(home, "XDG_CONFIG_HOME", ".config")}.Preferences(), nil
}

// Socket is where the daemon listens.
func (p Paths) Socket() string { return filepath.Join(p.Runtime, "socket") }

// Preferences is the file that only the user edits.
func (p Paths) Preferences() string { return filepath.Join(p.Config, "config.toml") }

// Lock is held by the running daemon.
func (p Paths) Lock() string { return filepath.Join(p.Runtime, "lock") }

// Private creates a folder only this user can open, or makes an existing one so.
func Private(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(st.Uid) != os.Getuid() {
		return ErrNotPrivate
	}
	if info.Mode().Perm() == 0o700 {
		return nil
	}
	return os.Chmod(dir, 0o700)
}
