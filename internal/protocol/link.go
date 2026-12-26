// SPDX-License-Identifier: GPL-3.0-only

package protocol

// LinkFields are the fields of the requests "link.open" and "link.address". A
// link is only ever named by its message and its number, never by an address.
type LinkFields struct {
	Message string `json:"message"`
	Link    int    `json:"link"` // as in Span and Block
}

// LinkAddress answers "link.address". The address was written by a stranger.
type LinkAddress struct {
	Address string `json:"address"`
	// Site is who a web link would ask, or the domain that a mailto writes to,
	// in its technical form. It is shown first, as a long address can hide it.
	Site string `json:"site,omitempty"`
	// Opens says that "link.open" opens it: it leads to a web page.
	Opens bool `json:"opens,omitempty"`
}

// LinkWarning is why some links of a text are suspicious, in pigeon's words,
// which hold names that the sender wrote.
type LinkWarning struct {
	Text  string `json:"text"`
	Links []int  `json:"links"`
}
