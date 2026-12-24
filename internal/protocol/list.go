// SPDX-License-Identifier: GPL-3.0-only

package protocol

// ListFields are the fields of the watch "list".
type ListFields struct {
	Folder  string `json:"folder"`            // only "inbox" so far
	Account string `json:"account,omitempty"` // all without it
	Unread  bool   `json:"unread,omitempty"`  // only unread ones
	Limit   int    `json:"limit"`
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
}

// Sender is one person who wrote in a conversation.
type Sender struct {
	Name string `json:"name"`
	Own  bool   `json:"own,omitempty"` // the user
}
