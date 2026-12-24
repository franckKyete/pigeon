// SPDX-License-Identifier: GPL-3.0-only

package protocol

// Account is one account, without its secrets.
type Account struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Address  string            `json:"address"`
	Provider string            `json:"provider"` // only to show
	Main     bool              `json:"main"`
	Settings map[string]string `json:"settings"`
}

// AccountSettings are the fields of account.form, account.check and account.add.
type AccountSettings struct {
	Settings map[string]string `json:"settings"`
}

// AccountForm says what still has to be asked.
type AccountForm struct {
	Settings map[string]string `json:"settings"`
	Ask      []FormField       `json:"ask"`
}

// FormField is one setting to ask for.
type FormField struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Hint   string `json:"hint,omitempty"`
	Value  string `json:"value,omitempty"` // a suggestion
	Secret bool   `json:"secret,omitempty"`
}

// AccountChange are the fields of account.set.
type AccountChange struct {
	Account  string            `json:"account"`
	Settings map[string]string `json:"settings"`
}

// AccountChoice are the fields of account.main and account.remove.
type AccountChoice struct {
	Account string `json:"account"`
}
