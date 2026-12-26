// SPDX-License-Identifier: GPL-3.0-only

package protocol

// ConversationFields are the fields of the watch "conversation". Without a
// conversation the watch is empty, which is how a client ends the one before.
type ConversationFields struct {
	Conversation string `json:"conversation"`
	// Folder is the one it is opened from. The messages of Trash and Spam are
	// only shown when that is where it is.
	Folder string `json:"folder,omitempty"`
}

// ConversationRow is the row "conversation" of that watch: what is known of the
// conversation as a whole. The other rows are its messages.
type ConversationRow struct {
	ID    string `json:"id"` // always "conversation"
	Asked string `json:"asked"`
	// Conversation is where the messages are now. It is another one than asked
	// for once that one was joined with it.
	Conversation string `json:"conversation"`
	Account      string `json:"account"`
	Subject      string `json:"subject"` // of the newest message
	// Online says that texts that aren't stored can be fetched.
	Online bool `json:"online"`
	// Missing says that older messages are still on their way, or can't be had.
	Missing string `json:"missing,omitempty"`
}

// MessageRow is one message of a conversation, without its text, which the
// request "message.text" gives.
type MessageRow struct {
	ID      string   `json:"id"`
	Order   string   `json:"order"` // sorts the rows, the largest last
	From    string   `json:"from"`  // the name, or the address if there is none
	Address string   `json:"address,omitempty"`
	Own     bool     `json:"own,omitempty"`
	To      []string `json:"to,omitempty"` // names or addresses, also those in Cc
	Time    int64    `json:"time"`
	Unread  bool     `json:"unread,omitempty"`
	Preview string   `json:"preview,omitempty"` // the start of the stored text
	// Files are its attachments, known once its text is stored.
	Files []File `json:"files,omitempty"`
}
