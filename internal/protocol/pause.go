// SPDX-License-Identifier: GPL-3.0-only

package protocol

// MaxPause is the longest pause in minutes. Without a time, one never ends.
const MaxPause = 366 * 24 * 60

// PauseFields are the fields of the request "pause". Without either, the pause
// lasts until it is ended.
type PauseFields struct {
	Minutes int    `json:"minutes,omitempty"`
	Until   string `json:"until,omitempty"` // the next time that clocks show this, such as "08:00"
}

// Silence says whether popups wait. Its text is empty if they don't.
type Silence struct {
	Paused bool   `json:"paused"`
	Until  int64  `json:"until,omitempty"`
	Text   string `json:"text"`
}
