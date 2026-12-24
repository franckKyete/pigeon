// SPDX-License-Identifier: GPL-3.0-only

package protocol

// Status answers the request "status".
type Status struct {
	Version  string    `json:"version"`
	Format   int       `json:"format"`
	Started  int64     `json:"started"`
	Problems []Problem `json:"problems"`
}

// Problem is something the user may want to know or do.
type Problem struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	// NeedsYou is set when pigeon waits for the user.
	NeedsYou bool `json:"needs_you"`
}
