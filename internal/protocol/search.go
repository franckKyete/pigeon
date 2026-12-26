// SPDX-License-Identifier: GPL-3.0-only

package protocol

// SearchFields are the fields of the watch "search". Without a query the watch
// is empty, which is how a client ends the search before.
type SearchFields struct {
	Query string `json:"query"` // as typed: words, "phrases" and filters
	Limit int    `json:"limit"`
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
}
