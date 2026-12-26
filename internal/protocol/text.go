// SPDX-License-Identifier: GPL-3.0-only

package protocol

// TextFields are the fields of the request "message.text".
type TextFields struct {
	Message string `json:"message"`
	Part    int    `json:"part"` // the first is 0
}

// Text answers it: one part of the text of a message, as blocks. Every string
// in it was written by a stranger and is only ever plain text.
type Text struct {
	Part   int     `json:"part"`
	Parts  int     `json:"parts"` // 0 means that there is no text
	Blocks []Block `json:"blocks"`
	// Quoted is how many lines of the whole text are folded at its end.
	Quoted int `json:"quoted,omitempty"`
	// Unreadable means that there is a text, but none of it can be shown.
	Unreadable bool `json:"unreadable,omitempty"`
	// Warnings are about the suspicious links of this part.
	Warnings []LinkWarning `json:"warnings,omitempty"`
	// Web is how many pictures of the whole text would come from the internet.
	Web int `json:"web,omitempty"`
}

// Block is one paragraph, heading, list item, table, picture or dividing line.
type Block struct {
	Kind   string     `json:"kind"` // "paragraph", "heading", "item", "table", "picture" or "rule"
	Level  int        `json:"level,omitempty"`
	Number int        `json:"number,omitempty"` // of a list item; 0 means a bullet
	Quote  int        `json:"quote,omitempty"`
	Folded bool       `json:"folded,omitempty"`
	Spans  []Span     `json:"spans,omitempty"`
	Rows   [][][]Span `json:"rows,omitempty"`   // rows of cells of spans
	Header bool       `json:"header,omitempty"` // the first row is one
	Alt    string     `json:"alt,omitempty"`    // describes a picture
	Link   int        `json:"link,omitempty"`   // of a picture
	// Picture numbers the pictures of the whole text from 1, for
	// "message.show_pictures". Source is PictureInEmail or PictureOnWeb, and
	// empty for a picture that can't be loaded.
	Picture int    `json:"picture,omitempty"`
	Source  string `json:"source,omitempty"`
	// Width and Height are what the sender says the picture's size is, if at all.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}

// Span is a piece of text in one style.
type Span struct {
	Text   string `json:"text"`
	Bold   bool   `json:"bold,omitempty"`
	Italic bool   `json:"italic,omitempty"`
	Link   int    `json:"link,omitempty"`   // the number of a link, from 1
	Colour uint32 `json:"colour,omitempty"` // 0xRRGGBB; 0 means the normal colour
}
