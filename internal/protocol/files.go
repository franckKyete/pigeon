// SPDX-License-Identifier: GPL-3.0-only

package protocol

// File is one attachment of a message, as its row in the watch "conversation"
// lists it. The name was written by a stranger and then made safe for a file.
type File struct {
	File int    `json:"file"` // names it in the requests, from 1
	Name string `json:"name"`
	Size int64  `json:"size"` // about, in bytes
	// Opens says that "message.open_file" opens it. Every file can be saved.
	Opens bool `json:"opens,omitempty"`
	// Fetching is set while the file is being opened or saved, and Percent says
	// how much of it is here.
	Fetching bool `json:"fetching,omitempty"`
	Percent  int  `json:"percent,omitempty"`
}

// FileFields are the fields of the requests "message.open_file",
// "message.save_file" and "message.cancel_file". The first two are answered once
// the file is there, or isn't going to be. Ending the watch of the conversation
// stops an open, and not a save.
type FileFields struct {
	Message string `json:"message"`
	File    int    `json:"file"`
}

// FileDone answers "message.open_file" and "message.save_file".
type FileDone struct {
	// Name is what a saved file is called in the downloads folder.
	Name string `json:"name,omitempty"`
	// Cancelled means that nothing was opened or saved, as asked.
	Cancelled bool `json:"cancelled,omitempty"`
}
