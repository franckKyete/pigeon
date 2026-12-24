// SPDX-License-Identifier: GPL-3.0-only

package storage

// stateSchema is the data that exists only here.
var stateSchema = schema{steps: []string{
	`CREATE TABLE facts (
		name  TEXT PRIMARY KEY,
		value TEXT NOT NULL
	) STRICT, WITHOUT ROWID`,
}}

// cacheSchema is what can be downloaded again.
var cacheSchema = schema{steps: []string{
	`CREATE TABLE facts (
		name  TEXT PRIMARY KEY,
		value TEXT NOT NULL
	) STRICT, WITHOUT ROWID`,
}}
