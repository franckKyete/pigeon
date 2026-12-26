// SPDX-License-Identifier: GPL-3.0-only

// Package cache keeps the mail that can be downloaded again. It is the core's
// side of the provider contract: messages and the position they belong to are
// stored together.
package cache

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/signal"
)

// ErrGone means that the account was removed.
var ErrGone = logs.Known(errors.New("account isn't cached"))

// Cache is the stored mail of all accounts.
type Cache struct {
	// Changed is sent after every change.
	Changed signal.Signal
	// Texts is sent after texts were stored or removed, which changes what a
	// search finds. It is apart from Changed, as texts come one by one.
	Texts signal.Signal

	db *sql.DB
	// merged is when the search index was last merged. Only Upkeep uses it.
	merged time.Time
}

// New uses an open database.
func New(db *sql.DB) *Cache { return &Cache{db: db} }

// Begin makes room for an account, unless it has some, and returns the position
// to continue from.
func (c *Cache) Begin(ctx context.Context, account int64) (provider.Position, error) {
	if _, err := c.db.ExecContext(ctx, `INSERT INTO accounts (id, position) VALUES (?, x'') ON CONFLICT DO NOTHING`, account); err != nil {
		return nil, err
	}
	var p provider.Position
	err := c.db.QueryRowContext(ctx, `SELECT position FROM accounts WHERE id = ?`, account).Scan((*[]byte)(&p))
	return p, err
}

// Forget deletes everything about an account.
func (c *Cache) Forget(ctx context.Context, account int64) error {
	defer c.Changed.Send()
	// A few conversations at a time, and their messages with them: see
	// removedAtOnce. If this is interrupted, it is done again at the next start.
	for {
		result, err := c.db.ExecContext(ctx, `DELETE FROM conversations WHERE id IN
			(SELECT id FROM conversations WHERE account = ? LIMIT ?)`, account, removedAtOnce)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n < removedAtOnce {
			break
		}
	}
	// The account's row goes last, with the words of its mail: see startOver.
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, account)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if err := startOver(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Accounts lists the accounts that something is stored for.
func (c *Cache) Accounts(ctx context.Context) ([]int64, error) {
	return collect(ctx, c.db, func(rows *sql.Rows) (id int64, err error) {
		return id, rows.Scan(&id)
	}, `SELECT id FROM accounts`)
}

// Folders returns the folders of an account. There are none before the first
// sync.
func (c *Cache) Folders(ctx context.Context, account int64) ([]provider.Folder, error) {
	return collect(ctx, c.db, func(rows *sql.Rows) (f provider.Folder, err error) {
		return f, rows.Scan(&f.ID, &f.Name, &f.Role)
	}, `SELECT id, name, role FROM folders WHERE account = ? ORDER BY name`, account)
}

// details are the parts of a message that nothing is searched or sorted by.
type details struct {
	To         []provider.Person `json:"to,omitempty"`
	Cc         []provider.Person `json:"cc,omitempty"`
	Bcc        []provider.Person `json:"bcc,omitempty"`
	ReplyTo    []provider.Person `json:"reply_to,omitempty"`
	ReceivedAs string            `json:"received_as,omitempty"`
	Bulk       bool              `json:"bulk,omitempty"`
	CanLeave   bool              `json:"can_leave,omitempty"`
	References []string          `json:"references,omitempty"`
	DraftKey   string            `json:"draft_key,omitempty"`
}

// Stored returns what a provider needs to know about its messages.
func (c *Cache) Stored(ctx context.Context, account int64) ([]provider.Stored, error) {
	places := map[int64][]provider.Place{}
	type place struct {
		message int64
		provider.Place
	}
	all, err := collect(ctx, c.db, func(rows *sql.Rows) (p place, err error) {
		return p, rows.Scan(&p.message, &p.Folder, &p.Ref)
	}, `SELECT p.message, p.folder, p.ref FROM places p JOIN messages m ON m.number = p.message WHERE m.account = ?`, account)
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		places[p.message] = append(places[p.message], p.Place)
	}
	return collect(ctx, c.db, func(rows *sql.Rows) (s provider.Stored, err error) {
		var number int64
		var text []byte
		if err := rows.Scan(&number, &s.ID, &s.Global, &s.Conversation, &text); err != nil {
			return s, err
		}
		var d details
		err = json.Unmarshal(text, &d)
		s.Places, s.References = places[number], d.References
		return s, err
	}, `SELECT m.number, m.id, m.global, c.key, m.details FROM messages m JOIN conversations c ON c.id = m.conversation WHERE m.account = ?`, account)
}

// Filter chooses conversations of the inbox, or of one folder.
type Filter struct {
	Account int64 // 0 means all
	// Folder is a folder of the account. Empty means the inbox of all of them.
	Folder provider.FolderID
	Unread bool
	Skip   int // conversations before the first one that is listed
	Limit  int
	// New are messages that haven't been looked at. Their conversations come
	// first and say so.
	New []Ref
}

// Conversation is one line of the inbox list.
type Conversation struct {
	ID      int64
	Account int64
	Senders []Sender // the oldest first, each once
	Subject string   // of the newest message
	Newest  int64    // milliseconds since 1970
	Unread  bool
	New     bool
}

// Sender is one person in a conversation.
type Sender struct {
	Name string // or the address, if there is no name
	Own  bool
}

// shownIn is true for the messages that a view counts: all but drafts and those
// that are only in Trash, Spam or Drafts, and everything in the folder that is
// viewed. It takes the message as m and the viewed folder as ?.
func shownIn(folder string) string {
	return `(m.draft = 0 AND (NOT EXISTS (SELECT 1 FROM places p WHERE p.message = m.number)
			OR EXISTS (SELECT 1 FROM places p LEFT JOIN folders f ON f.account = m.account AND f.id = p.folder
				WHERE p.message = m.number AND coalesce(f.role, '') NOT IN ('` + string(provider.Trash) + `', '` + string(provider.Spam) + `', '` + string(provider.Drafts) + `')))
		OR EXISTS (SELECT 1 FROM places p WHERE p.message = m.number AND p.folder = ` + folder + `))`
}

// List returns the inbox or a folder, newest first. more says that the limit cut
// it short.
func (c *Cache) List(ctx context.Context, f Filter) (list []Conversation, more bool, err error) {
	// The conversations to list, each with the time and the state to show.
	source, args := `SELECT id, account, newest, unread FROM conversations WHERE inbox > 0`, []any{}
	if f.Account != 0 {
		source, args = source+` AND account = ?`, append(args, f.Account)
	}
	if f.Folder != "" {
		source = `SELECT c.id, c.account, max(c.newest, max(m.sent)) AS newest,
				c.unread + sum(m.own = 0 AND m.read = 0) AS unread
			FROM places p JOIN messages m ON m.number = p.message JOIN conversations c ON c.id = m.conversation
			WHERE p.folder = ? AND m.account = ? GROUP BY c.id`
		args = []any{f.Folder, f.Account}
	}
	where := `true`
	if f.Unread {
		where = `unread > 0`
	}
	// In one transaction, so that the lines and their messages fit together.
	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	fresh := "0"
	if len(f.New) > 0 {
		refs, err := refs(f.New)
		if err != nil {
			return nil, false, err
		}
		fresh = `id IN (SELECT m.conversation FROM json_each(?) j JOIN messages m ON m.account = j.value ->> 0 AND m.id = j.value ->> 1)`
		args = append([]any{refs}, args...)
	}
	list, err = collect(ctx, tx, func(rows *sql.Rows) (v Conversation, err error) {
		return v, rows.Scan(&v.ID, &v.Account, &v.Newest, &v.Unread, &v.New)
	}, `SELECT id, account, newest, unread > 0, `+fresh+` AS fresh FROM (`+source+`) WHERE `+where+` ORDER BY fresh DESC, newest DESC, id DESC LIMIT ? OFFSET ?`, append(args, f.Limit+1, f.Skip)...)
	if err != nil {
		return nil, false, err
	}
	if len(list) > f.Limit {
		list, more = list[:f.Limit], true
	}
	for i := range list {
		if err := describe(ctx, tx, &list[i], f.Folder); err != nil {
			return nil, false, err
		}
	}
	return list, more, nil
}

func describe(ctx context.Context, tx *sql.Tx, v *Conversation, folder provider.FolderID) error {
	type line struct {
		Sender
		address, subject string
	}
	lines, err := collect(ctx, tx, func(rows *sql.Rows) (l line, err error) {
		return l, rows.Scan(&l.Name, &l.address, &l.Own, &l.subject)
	}, `SELECT sender_name, sender_address, own, subject FROM messages m WHERE conversation = ? AND `+shownIn("?")+` ORDER BY sent, number`, v.ID, folder)
	seen := map[string]bool{}
	for _, l := range lines {
		v.Subject = l.subject
		who := strings.ToLower(l.address)
		if l.Own {
			who = "own"
		} else if who == "" {
			who = l.Name
		}
		if seen[who] {
			continue
		}
		seen[who] = true
		if l.Name == "" {
			l.Name = l.address
		}
		v.Senders = append(v.Senders, l.Sender)
	}
	return err
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// collect runs a query and reads every row.
func collect[T any](ctx context.Context, q querier, read func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []T
	for rows.Next() {
		v, err := read(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, v)
	}
	return all, rows.Err()
}
