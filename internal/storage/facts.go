// SPDX-License-Identifier: GPL-3.0-only

package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Facts are single values that exist only here.
const (
	factLossSeen    = "loss seen"
	factPreferences = "last good preferences"
	factSilence     = "silence"
)

// DataLost says that older data was set aside, and that the user hasn't started
// again since. The files themselves tell, so no crash can hide a loss.
func (s *Storage) DataLost(ctx context.Context) (bool, error) {
	newest, err := s.newestAside()
	if err != nil || newest == "" {
		return false, err
	}
	seen, err := s.fact(ctx, factLossSeen)
	return newest > seen, err
}

// ForgetLoss is called once the user has started again.
func (s *Storage) ForgetLoss(ctx context.Context) error {
	newest, err := s.newestAside()
	if err != nil || newest == "" {
		return err
	}
	return s.setFact(ctx, factLossSeen, newest)
}

// newestAside is the name of the last state file that was set aside.
func (s *Storage) newestAside() (string, error) {
	files, err := os.ReadDir(filepath.Dir(s.stateFile))
	newest := ""
	for _, f := range files {
		if name := f.Name(); strings.HasPrefix(name, filepath.Base(s.stateFile)+unreadable) &&
			!strings.HasSuffix(name, "-wal") && !strings.HasSuffix(name, "-shm") {
			newest = max(newest, name)
		}
	}
	return newest, err
}

// LastPreferences is the text of the last preferences file without a mistake. It
// is empty if there was none.
func (s *Storage) LastPreferences(ctx context.Context) (string, error) {
	return s.fact(ctx, factPreferences)
}

// SetLastPreferences remembers such a text.
func (s *Storage) SetLastPreferences(ctx context.Context, text string) error {
	return s.setFact(ctx, factPreferences, text)
}

// Silence is what package silence keeps.
func (s *Storage) Silence(ctx context.Context) (string, error) { return s.fact(ctx, factSilence) }

// SetSilence replaces it.
func (s *Storage) SetSilence(ctx context.Context, text string) error {
	return s.setFact(ctx, factSilence, text)
}

func (s *Storage) setFact(ctx context.Context, name, value string) error {
	_, err := s.State.ExecContext(ctx, `INSERT INTO facts VALUES (?, ?) ON CONFLICT DO UPDATE SET value = excluded.value`, name, value)
	return err
}

// fact returns an empty text if the fact was never set.
func (s *Storage) fact(ctx context.Context, name string) (string, error) {
	var v string
	err := s.State.QueryRowContext(ctx, `SELECT value FROM facts WHERE name = ?`, name).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}
