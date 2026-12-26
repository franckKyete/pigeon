// SPDX-License-Identifier: GPL-3.0-only

package protocol

// Where a picture comes from.
const (
	PictureInEmail = "email"
	PictureOnWeb   = "web"
)

// PicturesFields are the fields of the request "message.show_pictures". The
// message's conversation has to be watched, because the pictures are removed
// when it no longer is.
type PicturesFields struct {
	Message string `json:"message"`
	// From is PictureInEmail or PictureOnWeb. Loading from the web is asked
	// about first, every time.
	From string `json:"from"`
	// Picture loads this one of the email's pictures, however large. Without it
	// come those that appear by themselves.
	Picture int `json:"picture,omitempty"`
}

// Pictures answers it.
type Pictures struct {
	Pictures []Picture `json:"pictures"`
}

// The states of a picture that has no file.
const (
	PictureLarge  = "large"  // loaded only when asked for by its number
	PictureFailed = "failed" // not available
)

// Picture is one picture of a text.
type Picture struct {
	Picture int `json:"picture"` // as in Block
	// Path is pigeon's own copy of it, decoded and saved anew. It is removed
	// when the conversation is no longer watched.
	Path   string `json:"path,omitempty"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	State  string `json:"state,omitempty"`
}
