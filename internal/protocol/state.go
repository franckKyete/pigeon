// SPDX-License-Identifier: GPL-3.0-only

package protocol

// The watch "state" has up to three rows: "keys" always, "card" while there is
// nothing to show but it, and "line" while something is wrong or paused.

// KeysRow is the row "keys": the keys in use, by view and action.
type KeysRow struct {
	ID    string              `json:"id"` // always "keys"
	List  map[string][]string `json:"list"`
	Email map[string][]string `json:"email"`
}

// CardRow is the row "card": what fills the whole card.
type CardRow struct {
	ID    string `json:"id"` // always "card"
	Title string `json:"title"`
	Text  string `json:"text"` // names what to do
}

// LineRow is the row "line": the one line above the list.
type LineRow struct {
	ID   string `json:"id"`   // always "line"
	Kind string `json:"kind"` // "problem" or "pause"
	Text string `json:"text"`
	// Server is what a server said, if it is about one. It is a stranger's text.
	Server string `json:"server,omitempty"`
	// Button is the word on its button, or empty. Do is the request it makes.
	Button string `json:"button,omitempty"`
	Do     string `json:"do,omitempty"`
}
