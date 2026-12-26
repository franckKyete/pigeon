// SPDX-License-Identifier: GPL-3.0-only

package protocol

// PanelRow is the one row of the watch "panel", which only the panel can see.
type PanelRow struct {
	ID     string `json:"id"` // always "panel"
	Open   bool   `json:"open"`
	Serial int64  `json:"serial"` // grows each time the panel is asked to open or close
	Client string `json:"client"` // what the full client is called, only to show
	// At is where to open, if not at the inbox: the conversation of a popup, or
	// where the panel was when it crashed.
	At *Place `json:"at,omitempty"`
}

// Place is where the user is in the panel. An empty field means the usual: the
// inbox, of all accounts, without an open conversation.
type Place struct {
	Folder       string `json:"folder,omitempty"`
	Account      string `json:"account,omitempty"` // of the folder
	Name         string `json:"name,omitempty"`    // of the folder
	Filter       string `json:"filter,omitempty"`  // the account that is shown alone
	Conversation string `json:"conversation,omitempty"`
}

// PanelPlace are the fields of the request "panel.place", by which the panel
// says where the user is, to come back there after a crash. Number grows with
// each one, so that an older one never replaces a newer one.
type PanelPlace struct {
	Serial int64 `json:"serial"`
	Number int64 `json:"number"`
	Place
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
