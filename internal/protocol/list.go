// SPDX-License-Identifier: GPL-3.0-only

package protocol

// ListFields are the fields of the watch "list".
type ListFields struct {
	// Folder is "inbox", the inboxes of all accounts together, or the folder of
	// an account as the watch "folders" names it.
	Folder  string `json:"folder"`
	Account string `json:"account,omitempty"` // all without it, needed for a folder
	Unread  bool   `json:"unread,omitempty"`  // only unread ones
	Limit   int    `json:"limit"`
	// Skip leaves out this many rows before the first one, to go further back
	// than one limit reaches.
	Skip int `json:"skip,omitempty"`
	// New puts the conversations with new mail first and marks them.
	New bool `json:"new,omitempty"`
}

// ListRow is one conversation in a list.
type ListRow struct {
	ID      string   `json:"id"`
	Order   string   `json:"order"` // sorts the rows, the largest first
	Account string   `json:"account"`
	Senders []Sender `json:"senders"` // the oldest first
	Subject string   `json:"subject"`
	Time    int64    `json:"time"` // of the newest message
	Unread  bool     `json:"unread"`
	New     bool     `json:"new,omitempty"` // only if asked for
}

// Sender is one person who wrote in a conversation.
type Sender struct {
	Name string `json:"name"`
	Own  bool   `json:"own,omitempty"` // the user
}
