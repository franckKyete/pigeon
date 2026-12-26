// SPDX-License-Identifier: GPL-3.0-only

package prefs

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The views that have keys of their own. They are the names of the sections
// below "keys".
const (
	ListView  = "list"
	EmailView = "email" // an open conversation
)

// action is one thing a key can do in a view. Its keys can be changed. Some
// actions also have a key that can't, which the panel knows.
type action struct {
	view, name string
	keys       []string // the defaults
}

// actions is the table of the panel's keys, in the order of the example. It has
// to say the same as the panel's own table, views/Keys.js, which also names each
// action for the user. A test compares them. A ticket that gives the panel a key
// adds it to both.
var actions = []action{
	{ListView, "next", []string{"j"}},
	{ListView, "previous", []string{"k"}},
	{ListView, "half_down", []string{"Ctrl+d"}},
	{ListView, "half_up", []string{"Ctrl+u"}},
	{ListView, "page_down", []string{"PgDn"}},
	{ListView, "page_up", []string{"PgUp"}},
	{ListView, "first", []string{"g"}},
	{ListView, "last", []string{"G"}},
	{ListView, "open", nil},
	{ListView, "back", []string{"q"}},
	{ListView, "search", []string{"/"}},
	{ListView, "next_result", []string{"n"}},
	{ListView, "previous_result", []string{"N"}},
	{ListView, "folders", []string{"c"}},
	{ListView, "full_client", []string{"x"}},
	{ListView, "help", nil},
	{EmailView, "down", []string{"j"}},
	{EmailView, "up", []string{"k"}},
	{EmailView, "half_down", []string{"Ctrl+d"}},
	{EmailView, "half_up", []string{"Ctrl+u"}},
	{EmailView, "page_down", []string{"PgDn"}},
	{EmailView, "page_up", []string{"PgUp"}},
	{EmailView, "next_conversation", []string{"J"}},
	{EmailView, "previous_conversation", []string{"K"}},
	{EmailView, "next_unread", []string{"n"}},
	{EmailView, "next_link", []string{"Tab"}},
	{EmailView, "previous_link", []string{"Shift+Tab"}},
	{EmailView, "open_link", []string{"Ctrl+l"}},
	{EmailView, "copy_link", []string{"Ctrl+y"}},
	{EmailView, "open_file", []string{"o"}},
	{EmailView, "save_file", []string{"S"}},
	{EmailView, "back", []string{"q"}},
	{EmailView, "search", []string{"/"}},
	{EmailView, "folders", []string{"c"}},
	{EmailView, "full_client", []string{"x"}},
	{EmailView, "help", nil},
}

// named are the keys that are written as a word.
var named = []string{"PgUp", "PgDn", "Home", "End", "Space", "Tab", "Shift+Tab", "Backspace", "Delete"}

// fixed are the keys that always do the same.
var fixed = []string{"Esc", "Enter", "Up", "Down", "Left", "Right", "?"}

// Keys are the keys of every action that can have some, by view and action.
type Keys map[string]map[string][]string

// isKey says whether a text names one key: a character, a word for a key, or
// Ctrl with a letter.
func isKey(text string) bool {
	if letter, ok := strings.CutPrefix(text, "Ctrl+"); ok {
		return len(letter) == 1 && letter[0] >= 'a' && letter[0] <= 'z'
	}
	r, n := utf8.DecodeRuneInString(text)
	return n == len(text) && r != utf8.RuneError && unicode.IsPrint(r) && !unicode.IsSpace(r) || slices.Contains(named, text)
}

func keySettings() []setting {
	var all []setting
	for _, a := range actions {
		quoted := make([]string, len(a.keys))
		for i, k := range a.keys {
			quoted[i] = `"` + k + `"`
		}
		s := setting{
			name:    "keys." + a.view + "." + a.name,
			initial: "[" + strings.Join(quoted, ", ") + "]",
			read:    keyList(a.view, a.name),
		}
		switch {
		case a.view == ListView && a.name == "next":
			s.about = "The keys of the list. A list replaces the default keys of an action, and []\nremoves them. Esc, Enter, the arrows and ? always do what they do."
		case a.view == EmailView && a.name == "down":
			s.about = "The keys of an open email."
		}
		all = append(all, s)
	}
	return all
}

func keyList(view, name string) func(*Prefs, any) string {
	return func(p *Prefs, value any) string {
		const wrong = `must be a list of keys, such as ["j", "Ctrl+n"]`
		values, ok := value.([]any)
		if !ok {
			return wrong
		}
		keys := []string{}
		for _, v := range values {
			text, ok := v.(string)
			switch {
			case !ok:
				return wrong
			case slices.Contains(fixed, text):
				return "has " + text + ", which can't be changed"
			case !isKey(text):
				return "has " + strconv.Quote(text) + `, which isn't one key, such as "j", "G", "Ctrl+n" or "PgDn"`
			case !slices.Contains(keys, text):
				keys = append(keys, text)
			}
		}
		if p.Keys == nil {
			p.Keys = Keys{}
		}
		if p.Keys[view] == nil {
			p.Keys[view] = map[string][]string{}
		}
		p.Keys[view][name] = keys
		return ""
	}
}

// keysTwice refuses a key that does two things in one view. It names the action
// that the file gave the key to. An action whose value is wrong in itself says
// nothing about its keys, so it is left out.
func (r *reader) keysTwice(file map[string]any) {
	keys, _ := file["keys"].(map[string]any)
	for view, byName := range r.prefs.Keys {
		written, _ := keys[view].(map[string]any)
		first := map[string]string{} // the action of each key
		// Those of the file come last, so that they are the ones named.
		for _, ofFile := range []bool{false, true} {
			for _, a := range actions {
				_, ok := written[a.name]
				if a.view != view || ok != ofFile || r.wrong["keys."+view+"."+a.name] {
					continue
				}
				for _, k := range byName[a.name] {
					if other, taken := first[k]; taken {
						name := "keys." + view + "." + a.name
						r.mistake(name, `"`+name+`" has `+strconv.Quote(k)+`, which "keys.`+view+"."+other+`" has too`)
						continue
					}
					first[k] = a.name
				}
			}
		}
	}
}
