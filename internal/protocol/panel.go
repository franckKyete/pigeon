// SPDX-License-Identifier: GPL-3.0-only

package protocol

// PanelRow is the one row of the watch "panel", which only the panel can see.
type PanelRow struct {
	ID     string `json:"id"` // always "panel"
	Open   bool   `json:"open"`
	Serial int64  `json:"serial"` // grows each time the panel is asked to open or close
	Client string `json:"client"` // what the full client is called, only to show
}

// PanelSerial are the fields of the requests "panel.opened" and "panel.closed":
// the serial of the row that they answer.
type PanelSerial struct {
	Serial int64 `json:"serial"`
}

// PanelToggled answers the request "panel.toggle".
type PanelToggled struct {
	Open bool `json:"open"`
}

// PanelStatus is what is known about the programs that draw the panel.
type PanelStatus struct {
	Quickshell string `json:"quickshell,omitempty"`
	Qt         string `json:"qt,omitempty"`       // that Quickshell runs with
	QtBuilt    string `json:"qt_built,omitempty"` // that Quickshell was built for
}
