// SPDX-License-Identifier: GPL-3.0-only

// Package storage keeps pigeon's data on disk, always encrypted.
//
// There are two files: the cache with mail that can be downloaded again, and the
// data that exists only here. Their key is in the keyring.
package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/keyring"
	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/paths"
)

const (
	keyName  = "database-key"
	keyLabel = "Pigeon: key of the stored mail"
	keySize  = 32
)

// Secrets is where the key is kept.
type Secrets interface {
	Get(ctx context.Context, name string) ([]byte, error)
	Set(ctx context.Context, name, label string, value []byte) error
}

// Storage is pigeon's open data.
type Storage struct {
	State *sql.DB // exists only here
	Cache *sql.DB // can be downloaded again
}

func stateFile(p paths.Paths) string { return filepath.Join(p.State, "state.db") }
func cacheFile(p paths.Paths) string { return filepath.Join(p.Cache, "cache.db") }

// Open opens both files, creating what is missing. While the keyring is locked
// or missing it returns the keyring's error and touches nothing.
func Open(ctx context.Context, p paths.Paths, secrets Secrets) (*Storage, error) {
	key, lost, err := findKey(ctx, p, secrets)
	if err != nil {
		return nil, err
	}
	for _, dir := range []string{p.State, p.Cache} {
		if err := paths.Private(dir); err != nil {
			return nil, err
		}
	}
	if lost {
		if err := setAside(stateFile(p), cacheFile(p)); err != nil {
			return nil, err
		}
	}
	state, asideState, err := openOrSetAside(ctx, stateFile(p), key, stateSchema)
	if err != nil {
		return nil, err
	}
	crashstep.At(crashstep.StateOpened)
	cache, _, err := openOrSetAside(ctx, cacheFile(p), key, cacheSchema)
	if err != nil {
		state.Close()
		return nil, err
	}
	s := &Storage{State: state, Cache: cache}
	if lost || asideState {
		if err := s.noteLoss(ctx); err != nil {
			s.Close()
			return nil, err
		}
	}
	crashstep.At(crashstep.StorageReady)
	return s, nil
}

// Close closes both files.
func (s *Storage) Close() error { return errors.Join(s.State.Close(), s.Cache.Close()) }

// findKey returns the key, making one if there is none. lost says that data
// exists whose key is gone.
func findKey(ctx context.Context, p paths.Paths, secrets Secrets) (key []byte, lost bool, err error) {
	saved, err := secrets.Get(ctx, keyName)
	if err == nil {
		if key, err = hex.DecodeString(string(saved)); err == nil && len(key) == keySize {
			return key, false, nil
		}
		// Something else overwrote the entry, which is the same as losing it.
	} else if !errors.Is(err, keyring.ErrNotFound) {
		return nil, false, err
	}
	key = make([]byte, keySize)
	rand.Read(key)
	crashstep.At(crashstep.KeyMade)
	// The key has to be safe before anything is written with it.
	if err := secrets.Set(ctx, keyName, keyLabel, []byte(hex.EncodeToString(key))); err != nil {
		return nil, false, err
	}
	if back, err := secrets.Get(ctx, keyName); err != nil || string(back) != hex.EncodeToString(key) {
		return nil, false, errors.Join(errors.New("the keyring didn't keep the key"), err)
	}
	crashstep.At(crashstep.KeySaved)
	return key, hasData(stateFile(p)) || hasData(cacheFile(p)), nil
}

func hasData(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Size() > 0
}

// openOrSetAside opens a file. One that the key doesn't open is set aside, and a
// new one takes its place.
func openOrSetAside(ctx context.Context, path string, key []byte, s schema) (db *sql.DB, aside bool, err error) {
	db, err = openFile(ctx, path, key, s)
	if !errors.Is(err, errUnreadable) {
		return db, false, err
	}
	if err := setAside(path); err != nil {
		return nil, false, err
	}
	db, err = openFile(ctx, path, key, s)
	return db, true, err
}

// setAside renames databases that can't be read. They are never deleted, as the
// key may come back.
func setAside(files ...string) error {
	suffix := ".unreadable-" + time.Now().Format("20060102-150405")
	for _, path := range files {
		// The log goes first: without its database, nothing would read it.
		for _, part := range []string{"-wal", "-shm", ""} {
			err := os.Rename(path+part, path+suffix+part)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	logs.Warn("set unreadable data aside")
	return nil
}

// escapePath makes a path safe inside a file: address.
func escapePath(path string) string { return (&url.URL{Path: path}).EscapedPath() }
