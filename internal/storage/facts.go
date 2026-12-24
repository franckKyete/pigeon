// SPDX-License-Identifier: GPL-3.0-only

package storage

import (
	"context"
	"database/sql"
	"errors"
)

const factDataLost = "data lost"

func (s *Storage) noteLoss(ctx context.Context) error {
	return s.setFact(ctx, factDataLost, "yes")
}

// DataLost says that older data was set aside, and the user hasn't started again
// since.
func (s *Storage) DataLost(ctx context.Context) (bool, error) {
	v, err := s.fact(ctx, factDataLost)
	return v != "", err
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
