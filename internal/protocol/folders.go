// SPDX-License-Identifier: GPL-3.0-only

package protocol

// FolderRow is one folder of an account, of the watch "folders".
type FolderRow struct {
	ID      string `json:"id"`
	Order   string `json:"order"` // sorts the rows, the smallest first
	Account string `json:"account"`
	Folder  string `json:"folder"` // what to ask the watch "list" for
	Name    string `json:"name"`
	Role    string `json:"role,omitempty"` // "inbox", "sent", "trash" and so on
}

// FolderNote is the row "folder" of the watch "list" of a folder: what is
// missing from it, or is still on its way.
type FolderNote struct {
	ID   string `json:"id"` // always "folder"
	Note string `json:"note"`
}
