// SPDX-License-Identifier: GPL-3.0-only

package protocol

// SearchFields are the fields of the watch "search". Without a query the watch
// is empty, which is how a client ends the search before.
type SearchFields struct {
	Query string `json:"query"` // as typed: words, "phrases" and filters
	Limit int    `json:"limit"`
	// Servers asks the servers too, not only the mail on this computer.
	Servers bool `json:"servers,omitempty"`
	// Retry is higher each time that the same search is asked for again, so that
	// what failed is tried again and the rest is kept.
	Retry int `json:"retry,omitempty"`
}

// SearchRow is the row "search" of that watch: what is known of the search as a
// whole. The other rows are the results, each a ListRow, whose time is that of
// the newest message that fits.
type SearchRow struct {
	ID    string `json:"id"` // always "search"
	Asked string `json:"asked"`
	// Note says why something wasn't searched.
	Note string `json:"note,omitempty"`
	// Partial says why not all mail on this computer was searched, if so.
	Partial string `json:"partial,omitempty"`
	// Working says which servers are still being searched.
	Working string `json:"working,omitempty"`
	// Retry says that asking again may bring more.
	Retry bool `json:"retry,omitempty"`
	// Accounts are those whose servers were asked.
	Accounts []SearchedAccount `json:"accounts,omitempty"`
}

// SearchedAccount is how far the search of one account's server is.
type SearchedAccount struct {
	Account string `json:"account"`
	// State is "searching", "done", "offline", "failed" or "skipped".
	State string `json:"state"`
}
