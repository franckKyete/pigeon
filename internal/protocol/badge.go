// SPDX-License-Identifier: GPL-3.0-only

package protocol

// Badge is the one row of the watch "badge". It never contains anything from a
// message.
type Badge struct {
	ID      string   `json:"id"` // always "badge"
	Number  int      `json:"number"`
	States  []string `json:"states"` // "offline", "silent" and "needs_you"
	Tooltip string   `json:"tooltip"`
}
