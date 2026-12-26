// SPDX-License-Identifier: GPL-3.0-only

package cache

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/franckKyete/pigeon/internal/provider"
)

// ErrNoMessage means that a conversation or a message isn't stored (any more).
var ErrNoMessage = errors.New("not stored")

// Reading is a conversation that someone reads. Shown are the messages that they
// have been given so far.
type Reading struct {
	Conversation int64
	Account      int64 // 0 until the first look
	// Folder is the one that is viewed. In Trash, Spam and Drafts, their messages
	// are read too.
	Folder provider.FolderID
	Shown  []provider.MessageID
}

// Message is one message of a conversation.
type Message struct {
	Number  int64
	ID      provider.MessageID
	Own     bool
	Read    bool
	Sent    int64 // milliseconds since 1970
	From    provider.Person
	To      []provider.Person // and Cc
	Subject string
	Start   string // the beginning of the stored text
	// Files are those of the stored text.
	Files []provider.Attachment
}

// Thread is what a conversation holds now.
type Thread struct {
	Reading
	Messages []Message // the newest first
}

// previewText is how much of a text is read for a preview.
const previewText = 400

// readMessages finds the messages in two ways, each by an index of its own, so
// that the time doesn't grow with the rest of the mail.
var readMessages = `SELECT m.number, m.id, m.own, m.read, m.sent, m.sender_name, m.sender_address, m.subject, m.details,
		coalesce(substr(t.plain, 1, ?1), ''), json_extract(t.body, '$.Attachments')
	FROM messages m LEFT JOIN texts t ON t.message = m.number
	WHERE m.number IN (
		SELECT number FROM messages WHERE account = ?2 AND draft = 0 AND id IN (SELECT value FROM json_each(?4))
		UNION
		SELECT number FROM messages m WHERE conversation = ?3 AND ` + shownIn("?5") + `)
	ORDER BY m.sent DESC, m.number DESC`

// Read returns the messages of a conversation, without drafts and without those
// that are only in Trash or Spam, unless that folder is viewed. Messages shown before stay, also when the
// provider has moved them elsewhere, so that nothing disappears while it is
// read. If the conversation was joined with another one, that one is returned.
func (c *Cache) Read(ctx context.Context, r Reading) (t Thread, err error) {
	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return t, err
	}
	defer tx.Rollback()
	shown, err := json.Marshal(r.Shown)
	if err != nil {
		return t, err
	}
	var account int64
	err = tx.QueryRowContext(ctx, `SELECT account FROM conversations WHERE id = ?`, r.Conversation).Scan(&account)
	// A number of another account can't be a later one of this conversation.
	if errors.Is(err, sql.ErrNoRows) || err == nil && r.Account != 0 && account != r.Account {
		err = tx.QueryRowContext(ctx, `SELECT account, conversation FROM messages
			WHERE account = ? AND id IN (SELECT value FROM json_each(?)) ORDER BY sent DESC, number DESC LIMIT 1`,
			r.Account, string(shown)).Scan(&account, &r.Conversation)
		if errors.Is(err, sql.ErrNoRows) {
			return t, ErrNoMessage
		}
	}
	if err != nil {
		return t, err
	}
	r.Account = account
	t.Messages, err = collect(ctx, tx, func(rows *sql.Rows) (m Message, err error) {
		var rest, files []byte
		if err := rows.Scan(&m.Number, &m.ID, &m.Own, &m.Read, &m.Sent, &m.From.Name, &m.From.Address, &m.Subject, &rest, &m.Start, &files); err != nil {
			return m, err
		}
		var d details
		if err := json.Unmarshal(rest, &d); err != nil {
			return m, err
		}
		m.To = append(d.To, d.Cc...)
		if files != nil {
			err = json.Unmarshal(files, &m.Files)
		}
		return m, err
	}, readMessages, previewText, account, r.Conversation, string(shown), r.Folder)
	if err != nil {
		return t, err
	}
	r.Shown = make([]provider.MessageID, len(t.Messages))
	for i, m := range t.Messages {
		r.Shown[i] = m.ID
	}
	t.Reading = r
	return t, nil
}

// Key returns the provider's key of a conversation.
func (c *Cache) Key(ctx context.Context, conversation int64) (account int64, key provider.ConversationKey, err error) {
	err = c.db.QueryRowContext(ctx, `SELECT account, key FROM conversations WHERE id = ?`, conversation).Scan(&account, &key)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoMessage
	}
	return account, key, err
}

// MessageAt returns which message a number stands for.
func (c *Cache) MessageAt(ctx context.Context, number int64) (account int64, id provider.MessageID, err error) {
	err = c.db.QueryRowContext(ctx, `SELECT account, id FROM messages WHERE number = ?`, number).Scan(&account, &id)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoMessage
	}
	return account, id, err
}

// InboxConversation returns the conversation of a message, if that is still in
// the inbox.
func (c *Cache) InboxConversation(ctx context.Context, r Ref) (conversation int64, err error) {
	err = c.db.QueryRowContext(ctx, `SELECT c.id FROM messages m JOIN conversations c ON c.id = m.conversation
		WHERE m.account = ? AND m.id = ? AND c.inbox > 0`, r.Account, r.Message).Scan(&conversation)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoMessage
	}
	return conversation, err
}
