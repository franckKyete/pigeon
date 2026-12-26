// SPDX-License-Identifier: GPL-3.0-only

package storage

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"

	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"       // the search index
	_ "github.com/ncruces/go-sqlite3/vfs/adiantum" // registers the encryption

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/logs"
)

var (
	// ErrNewer means that a newer version of pigeon wrote the file.
	ErrNewer = logs.Known(errors.New("data of a newer version"))
	// errUnreadable means that the key doesn't open the file.
	errUnreadable = errors.New("the key doesn't open the file")
)

// schema describes one kind of database file.
type schema struct {
	// steps bring an empty file to the newest version, one after the other. A
	// file's version is the number of steps it has taken, so steps are only ever
	// added at the end.
	steps []string
}

// openFile opens an encrypted database and brings it to the newest version. A
// file from a newer version is left as it is.
func openFile(ctx context.Context, path string, key []byte, s schema) (*sql.DB, error) {
	if err := makeEmpty(path); err != nil {
		return nil, err
	}
	// The key goes in by a statement, not in the address, which SQLite and
	// errors would repeat.
	db, err := driver.Open("file:"+escapePath(path)+"?vfs=adiantum&_txlock=immediate", func(c *sqlite3.Conn) error {
		// Closing must not touch a file that isn't ours to change: SQLite would
		// delete a log that it can't read.
		if _, err := c.Config(sqlite3.DBCONFIG_NO_CKPT_ON_CLOSE, true); err != nil {
			return err
		}
		if err := setKey(c, key); err != nil {
			return err
		}
		if err := fts5.Register(c); err != nil {
			return err
		}
		return c.Exec(`
			PRAGMA temp_store=memory;
			PRAGMA cache_size=-16000;
			PRAGMA busy_timeout=10000;
			PRAGMA synchronous=full;
			PRAGMA foreign_keys=on;
			PRAGMA secure_delete=on`)
	})
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if err := upgrade(ctx, db, s); err != nil {
		db.Close()
		if errors.Is(err, sqlite3.NOTADB) {
			return nil, errUnreadable
		}
		return nil, err
	}
	return db, nil
}

// setKey makes sure that the encryption took the key. Without the encryption,
// SQLite would ignore the statement and write everything readable.
func setKey(c *sqlite3.Conn, key []byte) error {
	stmt, _, err := c.Prepare(`PRAGMA hexkey='` + hex.EncodeToString(key) + `'`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	if !stmt.Step() || stmt.ColumnText(0) != "ok" {
		return errors.Join(errors.New("the database isn't encrypted"), stmt.Err())
	}
	return stmt.Err()
}

// makeEmpty creates the file itself, so that it is private from the start.
func makeEmpty(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	crashstep.At(crashstep.FileMade)
	return f.Close()
}

// closeFile puts the log back into the file, as closing alone doesn't.
func closeFile(db *sql.DB) error {
	_, err := db.Exec(`PRAGMA wal_checkpoint(truncate)`)
	return errors.Join(err, db.Close())
}

func upgrade(ctx context.Context, db *sql.DB, s schema) error {
	var version int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version > len(s.steps) {
		return ErrNewer
	}
	// Only now is the file known to be ours to change.
	if _, err := db.ExecContext(ctx, `PRAGMA journal_mode=wal`); err != nil {
		return err
	}
	if version == len(s.steps) {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, step := range s.steps[version:] {
		if _, err := tx.ExecContext(ctx, step); err != nil {
			return err
		}
	}
	// The version changes together with the tables.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version=%d`, len(s.steps))); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	crashstep.At(crashstep.SchemaMade)
	return nil
}
