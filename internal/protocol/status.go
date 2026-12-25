// SPDX-License-Identifier: GPL-3.0-only

package protocol

// Status answers the request "status".
type Status struct {
	Version  string         `json:"version"`
	Format   int            `json:"format"`
	Started  int64          `json:"started"`
	Problems []Problem      `json:"problems"`
	Accounts []AccountState `json:"accounts"`
	Silence  Silence        `json:"silence"`
	Panel    *PanelStatus   `json:"panel,omitempty"`
}

// AccountState is how one account is doing.
type AccountState struct {
	ID    string `json:"id"` // the number that the log uses
	Name  string `json:"name"`
	State string `json:"state"` // "connecting", "online", "offline", "sign_in" or "unsafe"
	Text  string `json:"text"`
	Since int64  `json:"since"`
	// Server holds the words of the mail server, which can say anything.
	Server string `json:"server,omitempty"`
	// NeedsYou is set when pigeon waits for the user.
	NeedsYou bool `json:"needs_you"`
}

// Problem is something the user may want to know or do.
type Problem struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	// NeedsYou is set when pigeon waits for the user.
	NeedsYou bool `json:"needs_you"`
}
