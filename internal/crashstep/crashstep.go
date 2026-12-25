// SPDX-License-Identifier: GPL-3.0-only

// Package crashstep names the moments at which a crash would be worst. The test
// build can stop itself at any of them, without cleaning up. In a normal build
// nothing happens.
package crashstep

// Step is one such moment.
type Step string

// Variable names the step to stop at, and CountVariable how often to pass it
// before. Only the test build reads them.
const (
	Variable      = "PIGEON_CRASH_AT"
	CountVariable = "PIGEON_CRASH_AFTER"
)

const (
	KeyMade      Step = "the database key exists only in memory"
	KeySaved     Step = "the database key is in the keyring"
	FileMade     Step = "a database file is empty"
	SchemaMade   Step = "a database has its tables"
	StateOpened  Step = "local-only data is ready, the cache isn't"
	StorageReady Step = "both databases are ready"
	LogSetAside  Step = "the log of an unreadable database is set aside, the database isn't"

	BatchFetched Step = "new messages are fetched, not stored"
	BatchHalf    Step = "new messages are written, their transaction isn't complete"
	BatchStored  Step = "new messages are stored"
	MarksHalf    Step = "new messages are stored, their marks aren't"

	TextFetched Step = "a text is fetched, not stored"
	TextHalf    Step = "a text is written, its transaction isn't complete"
	TextStored  Step = "a text is stored"

	PopupShown Step = "a popup was shown, that isn't noted"

	AccountNoted    Step = "a new account is noted, its password isn't saved"
	AccountSecret   Step = "a new account's password is saved, the account isn't ready"
	AccountPassword Step = "an account's new password is saved, its settings aren't"
	AccountLeaving  Step = "an account is marked for removal"
	AccountUnlocked Step = "a removed account's password is gone, the account isn't"
)

// FirstStart lists the steps of the first start in their order.
var FirstStart = []Step{KeyMade, KeySaved, FileMade, SchemaMade, StateOpened, StorageReady}

// LostKey lists the steps of a start after the key was lost.
var LostKey = []Step{KeyMade, KeySaved, LogSetAside, FileMade, SchemaMade, StateOpened, StorageReady}

// Sync lists the steps of storing new messages.
var Sync = []Step{BatchFetched, BatchHalf, BatchStored, MarksHalf}

// Texts lists the steps of storing the text of a message.
var Texts = []Step{TextFetched, TextHalf, TextStored}

// AddAccount and RemoveAccount list the steps of managing accounts.
var (
	AddAccount    = []Step{AccountNoted, AccountSecret}
	RemoveAccount = []Step{AccountLeaving, AccountUnlocked}
)
