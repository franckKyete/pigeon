// SPDX-License-Identifier: GPL-3.0-only

package protocol

// TraceFields are the fields of the request "trace".
type TraceFields struct {
	Minutes int `json:"minutes"`
}

// Trace says until when every step is logged.
type Trace struct {
	Until int64 `json:"until"`
}
