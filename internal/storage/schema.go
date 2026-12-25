// SPDX-License-Identifier: GPL-3.0-only

package storage

// stateSchema is the data that exists only here.
var stateSchema = schema{steps: []string{
	`CREATE TABLE facts (
		name  TEXT PRIMARY KEY,
		value TEXT NOT NULL
	) STRICT, WITHOUT ROWID`,

	// An account that isn't ready is being added or removed. If that was
	// interrupted, the next start removes what is left of it.
	`CREATE TABLE accounts (
		id       INTEGER PRIMARY KEY,
		added    INTEGER NOT NULL UNIQUE,
		provider TEXT NOT NULL,
		settings TEXT NOT NULL,
		ready    INTEGER NOT NULL,
		main     INTEGER NOT NULL
	) STRICT`,
}}

// cacheSchema is what can be downloaded again.
var cacheSchema = schema{steps: []string{
	`CREATE TABLE facts (
		name  TEXT PRIMARY KEY,
		value TEXT NOT NULL
	) STRICT, WITHOUT ROWID`,

	// The state of a conversation is stored with it, worked out from its messages
	// at each change, so that the inbox list is one read of an index.
	`CREATE TABLE accounts (
		id       INTEGER PRIMARY KEY,
		position BLOB NOT NULL
	) STRICT;
	CREATE TABLE folders (
		account INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,
		id      TEXT NOT NULL,
		name    TEXT NOT NULL,
		role    TEXT NOT NULL,
		PRIMARY KEY (account, id)
	) STRICT, WITHOUT ROWID;
	CREATE TABLE conversations (
		id      INTEGER PRIMARY KEY AUTOINCREMENT,
		account INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,
		key     TEXT NOT NULL, -- chosen by the provider, can change
		newest  INTEGER NOT NULL DEFAULT 0,
		inbox   INTEGER NOT NULL DEFAULT 0, -- how many of its messages are there
		unread  INTEGER NOT NULL DEFAULT 0, -- how many received ones
		UNIQUE (account, key)
	) STRICT;
	CREATE INDEX inbox_list ON conversations (newest DESC, id DESC) WHERE inbox > 0;
	CREATE TABLE messages (
		number         INTEGER PRIMARY KEY,
		account        INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,
		id             TEXT NOT NULL,
		global         TEXT NOT NULL,
		conversation   INTEGER NOT NULL REFERENCES conversations ON DELETE CASCADE,
		inbox          INTEGER NOT NULL,
		own            INTEGER NOT NULL,
		read           INTEGER NOT NULL,
		draft          INTEGER NOT NULL,
		sent           INTEGER NOT NULL,
		sender_name    TEXT NOT NULL,
		sender_address TEXT NOT NULL,
		subject        TEXT NOT NULL,
		details        TEXT NOT NULL, -- the rest, as JSON
		UNIQUE (account, id)
	) STRICT;
	CREATE INDEX messages_of_conversation ON messages (conversation, sent);
	CREATE TABLE places (
		message INTEGER NOT NULL REFERENCES messages ON DELETE CASCADE,
		folder  TEXT NOT NULL,
		ref     TEXT NOT NULL,
		PRIMARY KEY (message, folder, ref)
	) STRICT, WITHOUT ROWID`,

	// Every message that was ever in an inbox, so that one that comes back isn't
	// taken for a new one. new is 0 for those of the first sync.
	`CREATE TABLE arrivals (
		account INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,
		id      TEXT NOT NULL,
		new     INTEGER NOT NULL,
		PRIMARY KEY (account, id)
	) STRICT, WITHOUT ROWID;
	INSERT INTO arrivals SELECT account, id, 0 FROM messages WHERE inbox`,
}}
