// SPDX-License-Identifier: GPL-3.0-only

package protocol

// FullClientFields are the fields of the request
// "conversation.open_full_client".
type FullClientFields struct {
	Conversation string `json:"conversation"`
	// Message is the one to hand over. Without it, the newest one is.
	Message string `json:"message,omitempty"`
}

// HandOff answers it.
type HandOff struct {
	Result string `json:"result"`           // "real", "copy", "unknown" or "not_opened"
	Reason string `json:"reason,omitempty"` // why it wasn't opened
}
