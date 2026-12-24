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
}}
