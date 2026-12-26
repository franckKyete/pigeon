// SPDX-License-Identifier: GPL-3.0-only

package prefs

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// Mistake is one reason why a file isn't used. Its text may quote names from the
// file, so it is for the user's screen and never for the log.
type Mistake struct {
	Line int // 0 if it isn't about one line
	Text string
}

func (m Mistake) String() string {
	if m.Line == 0 {
		return m.Text
	}
	return fmt.Sprintf("line %d: %s", m.Line, m.Text)
}

// Parse reads the text of a file. Whatever the text leaves out has its default.
// With any mistake the whole text is refused, and the settings are the defaults.
func Parse(text []byte) (Prefs, []Mistake) {
	p := Default()
	if mistakes := p.read(text); len(mistakes) > 0 {
		return Default(), mistakes
	}
	return p, nil
}

// read takes over what the text says, and returns all mistakes by line. After a
// mistake in the grammar the rest can't be read, so that one comes alone.
func (p *Prefs) read(text []byte) []Mistake {
	text = bytes.TrimPrefix(text, []byte("\ufeff")) // some editors put this mark first
	var file map[string]any
	if err := toml.Unmarshal(text, &file); err != nil {
		return []Mistake{grammarMistake(err)}
	}
	r := reader{prefs: p, lines: linesOfNames(text)}
	r.section("", file)
	r.keysTwice(file)
	slices.SortFunc(r.mistakes, func(a, b Mistake) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Text, b.Text))
	})
	return r.mistakes
}

func grammarMistake(err error) Mistake {
	line := 1
	var at *toml.DecodeError
	if errors.As(err, &at) {
		line, _ = at.Position()
	}
	// The library may quote anything from the file, also what a terminal obeys.
	text := strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '?'
		}
		return r
	}, strings.TrimPrefix(err.Error(), "toml: "))
	return Mistake{line, "this isn't valid TOML: " + text}
}

// reader compares a file with the table of settings.
type reader struct {
	prefs    *Prefs
	lines    map[string]int
	mistakes []Mistake
	wrong    map[string]bool // the names that have one
}

func (r *reader) mistake(name, text string) {
	if r.wrong == nil {
		r.wrong = map[string]bool{}
	}
	r.wrong[name] = true
	r.mistakes = append(r.mistakes, Mistake{r.lines[name], text})
}

// section reads what stands below a name, or the whole file if it is empty.
func (r *reader) section(above string, values map[string]any) {
	for key, value := range values {
		name := join(above, key)
		if i := slices.IndexFunc(settings, func(s setting) bool { return s.name == name }); i >= 0 {
			if wrong := settings[i].read(r.prefs, value); wrong != "" {
				r.mistake(name, `"`+name+`" `+wrong)
			}
			continue
		}
		if !isSection(name) {
			r.mistake(name, `pigeon has no setting "`+name+`"`)
			continue
		}
		if below, ok := value.(map[string]any); ok {
			r.section(name, below)
		} else {
			r.mistake(name, `"`+name+`" is a section, written as [`+name+`]`)
		}
	}
}

func isSection(name string) bool {
	return slices.ContainsFunc(settings, func(s setting) bool { return strings.HasPrefix(s.name, name+".") })
}

// linesOfNames finds where each name is first mentioned, sections included. What
// stands below an unknown name or a setting is left out, as no mistake names it.
func linesOfNames(text []byte) map[string]int {
	lines := map[string]int{}
	var p unstable.Parser
	p.Reset(text)

	var values func(above string, list unstable.Iterator)
	name := func(above string, n *unstable.Node) string {
		for keys := n.Key(); keys.Next(); {
			above = join(above, string(keys.Node().Data))
			if _, known := lines[above]; !known {
				lines[above] = p.Shape(keys.Node().Raw).Start.Line
			}
			if !isSection(above) {
				return above
			}
		}
		if n.Kind == unstable.KeyValue && n.Value().Kind == unstable.InlineTable {
			values(above, n.Value().Children())
		}
		return above
	}
	values = func(above string, list unstable.Iterator) {
		for list.Next() {
			if list.Node().Kind == unstable.KeyValue {
				name(above, list.Node())
			}
		}
	}

	section := ""
	for p.NextExpression() {
		switch n := p.Expression(); n.Kind {
		case unstable.Table, unstable.ArrayTable:
			section = name("", n)
		case unstable.KeyValue:
			name(section, n)
		}
	}
	return lines
}

var plain = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// join adds a key to a name. A key with unusual characters is quoted, so that a
// dot in it doesn't look like a section.
func join(above, key string) string {
	if !plain.MatchString(key) {
		key = strconv.Quote(key)
	}
	if above == "" {
		return key
	}
	return above + "." + key
}
