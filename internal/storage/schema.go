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

	// A mark is a message that arrived and hasn't been dealt with since. They are
	// made from the cache's arrivals, up to the number in marked. As a new cache
	// counts from the start again, marked also says which cache it means.
	`CREATE TABLE marks (
		account INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,
		message TEXT NOT NULL,
		PRIMARY KEY (account, message)
	) STRICT, WITHOUT ROWID;
	CREATE TABLE marked (
		only   INTEGER PRIMARY KEY CHECK (only = 1),
		cache  TEXT NOT NULL,
		number INTEGER NOT NULL
	) STRICT`,

	// told says that a popup has shown the message.
	`ALTER TABLE marks ADD COLUMN told INTEGER NOT NULL DEFAULT 0;
	UPDATE marks SET told = 1`,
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

	// Arrivals get a number, which is never used again, and note when a message is
	// over: read, or no longer in the inbox. It stays over if it comes back or is
	// marked unread. new is also 0 for what arrived read, own messages and drafts.
	//
	// An account is settled once its first sync is complete. Until
	// then a missing message may just not be downloaded yet.
	`CREATE TABLE numbered (
		number  INTEGER PRIMARY KEY AUTOINCREMENT,
		account INTEGER NOT NULL REFERENCES accounts ON DELETE CASCADE,
		id      TEXT NOT NULL,
		new     INTEGER NOT NULL,
		over    INTEGER NOT NULL DEFAULT 0,
		UNIQUE (account, id)
	) STRICT;
	INSERT INTO numbered (account, id, new, over) SELECT account, id, new, 1 FROM arrivals;
	DROP TABLE arrivals;
	ALTER TABLE numbered RENAME TO arrivals;
	ALTER TABLE accounts ADD COLUMN settled INTEGER NOT NULL DEFAULT 0;
	INSERT INTO facts VALUES ('this cache', lower(hex(randomblob(16))))`,

	// Message numbers now sort by date, so the mail is downloaded again, and its
	// texts with it. What has arrived stays, so that nothing old counts as new.
	//
	// A text that pigeon was asked for stays until the next start, however old it
	// is. size is before the texts, so that adding up doesn't read them.
	`DELETE FROM messages;
	DELETE FROM conversations;
	DELETE FROM folders;
	UPDATE accounts SET position = x'', settled = 0;
	CREATE TABLE texts (
		message   INTEGER PRIMARY KEY REFERENCES messages ON DELETE CASCADE,
		converter INTEGER NOT NULL, -- the version that made it, 0 if nothing did
		size      INTEGER NOT NULL,
		asked     INTEGER NOT NULL,
		plain     TEXT NOT NULL, -- for search
		body      TEXT NOT NULL  -- the rest, as JSON
	) STRICT;
	CREATE INDEX text_sizes ON texts (size)`,

	`CREATE INDEX places_in_folder ON places (folder, message)`,

	// The search index. It keeps no copy of what it indexes, and its rows have
	// the numbers of the messages, which sort by date. Triggers keep it equal to
	// messages and texts, also where rows go by a cascade. The prefix index is
	// for searching while typing.
	`CREATE VIEW searched AS
		SELECT m.number, m.subject, m.sender_name || ' ' || m.sender_address AS sender,
			coalesce((SELECT group_concat(concat_ws(' ', p.value ->> 'Name', p.value ->> 'Address'), ' ')
				FROM json_each(json_array(m.details -> 'to', m.details -> 'cc', m.details -> 'bcc')) f, json_each(f.value) p), '') AS recipients,
			coalesce(t.plain, '') AS body
		FROM messages m LEFT JOIN texts t ON t.message = m.number;
	CREATE VIRTUAL TABLE search USING fts5 (subject, sender, recipients, body,
		content='', contentless_delete=1, prefix='2 3', tokenize='unicode61 remove_diacritics 2');
	-- Removing text isn't a reason to merge the index early. That made removing
	-- an account with 500 MB of mail take 6 minutes instead of 40 seconds.
	-- What was removed isn't found, and is merged away afterwards, in steps.
	INSERT INTO search (search, rank) VALUES ('deletemerge', 0);
	CREATE TRIGGER search_added AFTER INSERT ON messages BEGIN
		INSERT INTO search (rowid, subject, sender, recipients, body) SELECT * FROM searched WHERE number = new.number;
	END;
	CREATE TRIGGER search_changed AFTER UPDATE OF subject, sender_name, sender_address, details ON messages
	WHEN old.subject IS NOT new.subject OR old.sender_name IS NOT new.sender_name
		OR old.sender_address IS NOT new.sender_address OR old.details IS NOT new.details BEGIN
		DELETE FROM search WHERE rowid = old.number;
		INSERT INTO search (rowid, subject, sender, recipients, body) SELECT * FROM searched WHERE number = new.number;
	END;
	CREATE TRIGGER search_removed AFTER DELETE ON messages BEGIN
		DELETE FROM search WHERE rowid = old.number;
		INSERT OR REPLACE INTO facts VALUES ('search removed', '1');
	END;
	CREATE TRIGGER search_text_added AFTER INSERT ON texts BEGIN
		DELETE FROM search WHERE rowid = new.message;
		INSERT INTO search (rowid, subject, sender, recipients, body) SELECT * FROM searched WHERE number = new.message;
	END;
	CREATE TRIGGER search_text_changed AFTER UPDATE OF plain ON texts WHEN old.plain IS NOT new.plain BEGIN
		DELETE FROM search WHERE rowid = new.message;
		INSERT INTO search (rowid, subject, sender, recipients, body) SELECT * FROM searched WHERE number = new.message;
	END;
	CREATE TRIGGER search_text_removed AFTER DELETE ON texts BEGIN
		DELETE FROM search WHERE rowid = old.message;
		INSERT INTO search (rowid, subject, sender, recipients, body) SELECT * FROM searched WHERE number = old.message;
		INSERT OR REPLACE INTO facts VALUES ('search removed', '1');
	END;
	-- What is stored already gets into the index afterwards, a little at a time.
	INSERT INTO facts SELECT 'search unfilled', max(number) + 1 FROM messages HAVING count(*) > 0;
	CREATE INDEX unread_messages ON messages (number) WHERE read = 0 AND own = 0 AND draft = 0`,
}}
