// SPDX-License-Identifier: GPL-3.0-only

package prefs

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// The panel has its own table of the keys, so that they work before pigeond has
// said anything. Both have to say the same.
func TestSameKeysAsThePanel(t *testing.T) {
	file, err := os.ReadFile("../panel/qml/views/Keys.js")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(file), "var table = ")
	table, _, _ := strings.Cut(rest, ";\n")
	var theirs []struct {
		View, Name  string
		Keys, Fixed []string
	}
	if err := json.Unmarshal([]byte(table), &theirs); err != nil {
		t.Fatal(err)
	}
	if len(theirs) != len(actions) {
		t.Fatalf("the panel has %d actions, the file knows %d", len(theirs), len(actions))
	}
	for i, a := range actions {
		p := theirs[i]
		if p.View != a.view || p.Name != a.name || !slices.Equal(p.Keys, a.keys) {
			t.Errorf("the panel has %s.%s %v, the file %s.%s %v", p.View, p.Name, p.Keys, a.view, a.name, a.keys)
		}
		for _, k := range p.Fixed {
			if !slices.Contains(fixed, k) {
				t.Errorf("%s can be given away in the file", k)
			}
		}
	}
}

func TestOwnKeys(t *testing.T) {
	p, mistakes := Parse([]byte("[keys.list]\nnext = [\"o\", \"Ctrl+n\", \"o\"]\nback = []\n[keys.email]\nnext_unread = [\"N\"]\ndown = [\"n\", \"Space\"]"))
	if len(mistakes) > 0 {
		t.Fatal(mistakes)
	}
	for _, c := range []struct {
		view, name string
		want       []string
	}{
		{ListView, "next", []string{"o", "Ctrl+n"}},
		{ListView, "back", []string{}},
		{ListView, "previous", []string{"k"}},
		{EmailView, "down", []string{"n", "Space"}},
		{EmailView, "next_unread", []string{"N"}},
		{EmailView, "back", []string{"q"}},
	} {
		if got := p.Keys[c.view][c.name]; !slices.Equal(got, c.want) {
			t.Errorf("%s.%s is %v, not %v", c.view, c.name, got, c.want)
		}
	}
}

func TestKeyMistakes(t *testing.T) {
	for text, want := range map[string]string{
		"[keys.list]\nnext = \"n\"":                 `line 2: "keys.list.next" must be a list of keys`,
		"[keys.list]\nnext = [1]":                   `line 2: "keys.list.next" must be a list of keys`,
		"[keys.list]\nnext = [\"rr\"]":              `has "rr", which isn't one key`,
		"[keys.list]\nnext = [\"\"]":                `which isn't one key`,
		"[keys.list]\nnext = [\" \"]":               `which isn't one key`,
		"[keys.list]\nnext = [\"Ctrl+D\"]":          `which isn't one key`,
		"[keys.list]\nnext = [\"\\u001b\"]":         `which isn't one key`,
		"[keys.list]\nnext = [\"Esc\"]":             `has Esc, which can't be changed`,
		"[keys.email]\nback = [\"Enter\"]":          `has Enter, which can't be changed`,
		"[keys.email]\nup = [\"Up\"]":               `has Up, which can't be changed`,
		"[keys.list]\n\nnext = [\"c\"]":             `line 3: "keys.list.next" has "c", which "keys.list.folders" has too`,
		"[keys.list]\nfolders = [\"j\"]":            `line 2: "keys.list.folders" has "j", which "keys.list.next" has too`,
		"[keys.list]\nnext = [\"o\"]\nlast=[\"o\"]": `line 3: "keys.list.last" has "o", which "keys.list.next" has too`,
		"[keys.list]\narchive = [\"e\"]":            `pigeon has no setting "keys.list.archive"`,
		"[keys.writing]\nsend = [\"e\"]":            `pigeon has no setting "keys.writing"`,
		"[keys.list]\nhelp = [\"?\"]":               `has ?, which can't be changed`,
		"[keys.email]\nup = [\"?\"]":                `has ?, which can't be changed`,
	} {
		p, mistakes := Parse([]byte(text))
		if len(mistakes) != 1 || !strings.Contains(mistakes[0].String(), want) {
			t.Errorf("%q gives %v, not %s", text, mistakes, want)
		}
		if !slices.Equal(p.Keys[ListView]["next"], []string{"j"}) {
			t.Errorf("%q: a file with a mistake changed the keys", text)
		}
	}
}

// "config check" names every mistake, also a key given twice beside another one.
func TestEveryKeyMistake(t *testing.T) {
	_, mistakes := Parse([]byte("[storage]\nmax_age = 5\n[keys.list]\nfirst = [\"c\"]\nnext = \"j\"\nlast = [\"j\"]"))
	var got []int
	for _, m := range mistakes {
		got = append(got, m.Line)
	}
	// The wrong value of next says nothing about which keys it has.
	if !slices.Equal(got, []int{2, 4, 5}) {
		t.Errorf("mistakes: %v", mistakes)
	}
}
