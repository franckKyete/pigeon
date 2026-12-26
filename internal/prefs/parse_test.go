// SPDX-License-Identifier: GPL-3.0-only

package prefs

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestExampleHasTheDefaults(t *testing.T) {
	text := Example()
	p, mistakes := Parse([]byte(text))
	if len(mistakes) > 0 {
		t.Fatalf("the example has mistakes: %v", mistakes)
	}
	if !reflect.DeepEqual(p, Default()) {
		t.Errorf("the example gives %+v, the defaults are %+v", p, Default())
	}
	if empty, _ := Parse(nil); !reflect.DeepEqual(empty, Default()) {
		t.Errorf("an empty file gives %+v", empty)
	}
	// keys_test.go holds the keys against the panel's.
	if want := (Prefs{MaxAge: 90 * 24 * time.Hour, MaxSize: 500_000_000, Keys: p.Keys}); !reflect.DeepEqual(p, want) || p.Terminal != nil || p.Command != nil {
		t.Errorf("the defaults are %+v, the spec says %+v", p, want)
	}
	for _, s := range settings {
		dot := strings.LastIndex(s.name, ".")
		_, section, _ := strings.Cut(text, "\n["+s.name[:dot]+"]\n")
		section, _, _ = strings.Cut(section, "\n[")
		if strings.Count("\n"+section, "\n"+s.name[dot+1:]+" = ") != 1 {
			t.Errorf("%s isn't in the example once:\n%s", s.name, text)
		}
	}
}

func TestParse(t *testing.T) {
	day := 24 * time.Hour
	for text, change := range map[string]func(*Prefs){
		"[storage]\nmax_age = \"7d\"":                  func(p *Prefs) { p.MaxAge = 7 * day },
		"storage.max_age = '3650d' # a comment\r\n":    func(p *Prefs) { p.MaxAge = 3650 * day },
		"storage = { max_age = \"30d\" }":              func(p *Prefs) { p.MaxAge = 30 * day },
		"\ufeffstorage.max_age = \"30d\"":              func(p *Prefs) { p.MaxAge = 30 * day },
		"[storage]\nmax_size = \"2GB\"":                func(p *Prefs) { p.MaxSize = 2_000_000_000 },
		"[storage]\nmax_size = \"50MB\"":               func(p *Prefs) { p.MaxSize = 50_000_000 },
		"[storage]\n[quiet_hours]":                     func(p *Prefs) {},
		"[full_client]\nterminal = [\"foot\", \"-e\"]": func(p *Prefs) { p.Terminal = []string{"foot", "-e"} },
		"[full_client]\nterminal = []\ncommand = []":   func(p *Prefs) {},
		"[full_client]\ncommand = [\"mail\", \"--id={message-id}\", \"{file}\", \"{account}\", \"{folder}\", \"{}\"]": func(p *Prefs) {
			p.Command = []string{"mail", "--id={message-id}", "{file}", "{account}", "{folder}", "{}"}
		},
		"[quiet_hours]\nmonday = \"22:00-07:00\"":      func(p *Prefs) { p.QuietHours[time.Monday] = Span{22 * 60, 7 * 60} },
		"[quiet_hours]\nsunday = \"00:00-24:00\"":      func(p *Prefs) { p.QuietHours[time.Sunday] = Span{0, 24 * 60} },
		"[quiet_hours]\nfriday = \"12:30-13:45\"":      func(p *Prefs) { p.QuietHours[time.Friday] = Span{750, 825} },
		"[quiet_hours]\nsaturday = \"\"":               func(p *Prefs) {},
		"quiet_hours.\"tuesday\" = \"23:59-00:00\"\n#": func(p *Prefs) { p.QuietHours[time.Tuesday] = Span{23*60 + 59, 0} },
	} {
		want := Default()
		change(&want)
		if got, mistakes := Parse([]byte(text)); !reflect.DeepEqual(got, want) || len(mistakes) > 0 {
			t.Errorf("%q gives %+v, %v", text, got, mistakes)
		}
	}
}

func TestMistakes(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		// Grammar. The library explains it, so only the line is ours.
		{"[storage]\nmax_age = ", "line 2: this isn't valid TOML: "},
		{"[storage]\n\nmax_age = \"90d\"\nmax_age = \"80d\"", "line 4: this isn't valid TOML: "},
		{"[storage]\nmax_age = \"90d\"\n[storage]", "line 3: this isn't valid TOML: "},
		{"a = 1\n\x1b[2J", "line 2: this isn't valid TOML: "},
		// Names.
		{"\n[undo]\nsend = \"10s\"", `line 2: pigeon has no setting "undo"`},
		{"[storage]\nmax_ages = \"90d\"", `line 2: pigeon has no setting "storage.max_ages"`},
		{"password = \"x\"", `line 1: pigeon has no setting "password"`},
		{"\"storage.max_age\" = \"90d\"", `line 1: pigeon has no setting ""storage.max_age""`},
		{"\"\\u001b\" = 1", `line 1: pigeon has no setting ""\x1b""`},
		{"storage = {\n  other = 1 }", `line 2: pigeon has no setting "storage.other"`},
		{"# a\n[storage.max_age]\nx = 1", `line 2: "storage.max_age" must be a number of days, such as "90d"`},
		{"storage = 1", `line 1: "storage" is a section, written as [storage]`},
		{"\n[[storage]]\nmax_age = \"90d\"", `line 2: "storage" is a section, written as [storage]`},
		// Types.
		{"[storage]\nmax_age = 90", `line 2: "storage.max_age" must be a number of days, such as "90d"`},
		{"[storage]\nmax_age = \"-9d\"", `line 2: "storage.max_age" must be a number of days, such as "90d"`},
		{"[storage]\nmax_age = \"d\"", `line 2: "storage.max_age" must be a number of days, such as "90d"`},
		{"[quiet_hours]\nmonday = [\"22:00-07:00\"]", `line 2: "quiet_hours.monday" must be a start and an end, such as "22:00-07:00"`},
		{"[quiet_hours]\nmonday = \"22-7\"", `line 2: "quiet_hours.monday" must be a start and an end, such as "22:00-07:00"`},
		{"[quiet_hours]\nmonday = \"24:00-07:00\"", `line 2: "quiet_hours.monday" must be a start and an end, such as "22:00-07:00"`},
		{"[quiet_hours]\nmonday = \"22:60-24:00\"", `line 2: "quiet_hours.monday" must be a start and an end, such as "22:00-07:00"`},
		// Commands.
		{"[full_client]\nterminal = \"foot\"", `line 2: "full_client.terminal" must be a list of texts, such as ["foot"]`},
		{"[full_client]\n\ncommand = [\"mail\", 1]", `line 3: "full_client.command" must be a list of texts, such as ["foot"]`},
		{"[full_client]\ncommand = [\"\"]", `line 2: "full_client.command" must start with a program`},
		{"[full_client]\ncommand = [\"mail\", \"{subject}\"]", `line 2: "full_client.command" has {subject}, which pigeon can't fill in there`},
		{"[full_client]\ncommand = [\"mail\", \"{messageId}\"]", `line 2: "full_client.command" has {messageId}, which pigeon can't fill in there`},
		{"[full_client]\n\ncommand = [\"mail\", \"--id={Message-ID}\"]", `line 3: "full_client.command" has {Message-ID}, which pigeon can't fill in there`},
		{"[full_client]\ncommand = [\"{file}\"]", `line 2: "full_client.command" has {file}, which pigeon can't fill in there`},
		{"[full_client]\nterminal = [\"foot\", \"{account}\"]", `line 2: "full_client.terminal" has {account}, which pigeon can't fill in there`},
		{"[full_client]\nwindow = \"x\"", `line 2: pigeon has no setting "full_client.window"`},
		// Range.
		{"[storage]\nmax_age = \"6d\"", `line 2: "storage.max_age" must be between 7d and 3650d`},
		{"[storage]\nmax_age = \"3651d\"", `line 2: "storage.max_age" must be between 7d and 3650d`},
		{"[storage]\nmax_age = \"99999999999999999999d\"", `line 2: "storage.max_age" must be between 7d and 3650d`},
		{"[quiet_hours]\nmonday = \"22:00-22:00\"", `line 2: "quiet_hours.monday" starts and ends at the same time. A whole day is "00:00-24:00"`},
		// All of them, in order.
		{"x = 1\n[quiet_hours]\nmonday = 5\n[storage]\nmax_age = \"1d\"\ny = 2", `line 1: pigeon has no setting "x"
line 3: "quiet_hours.monday" must be a start and an end, such as "22:00-07:00"
line 5: "storage.max_age" must be between 7d and 3650d
line 6: pigeon has no setting "storage.y"`},
	} {
		p, mistakes := Parse([]byte(c.text))
		var lines []string
		for _, m := range mistakes {
			lines = append(lines, m.String())
		}
		got := strings.Join(lines, "\n")
		if strings.HasSuffix(c.want, "TOML: ") {
			got = got[:min(len(got), len(c.want))]
		}
		if got != c.want {
			t.Errorf("%q gives\n%s\nwant\n%s", c.text, got, c.want)
		}
		if !reflect.DeepEqual(p, Default()) {
			t.Errorf("%q is refused, but gives %+v", c.text, p)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, text := range []string{
		Example(), "[storage]\nmax_age = 1", "a.\"b.c\".d = {e = [{f = 1}], g.h = 2}", "[[a]]\n[a.b]\n[[a]]",
		"x = \"\"\"\n\n\"\"\"\ny = 1979-05-27T07:32:00Z", "a = [", "\"\\u001b\" = 'é'", "\ufeffa = 1", "a = \"\xff\"",
	} {
		f.Add([]byte(text))
	}
	f.Fuzz(func(t *testing.T, text []byte) {
		p, mistakes := Parse(text)
		if len(mistakes) > 0 && !reflect.DeepEqual(p, Default()) {
			t.Errorf("refused, but gives %+v", p)
		}
		for _, m := range mistakes {
			if m.Line < 1 || m.Line > strings.Count(string(text), "\n")+1 {
				t.Errorf("there is no line %d", m.Line)
			}
			for _, r := range m.Text {
				if r < ' ' || r == 0x7f {
					t.Errorf("%q could control a terminal", m.Text)
				}
			}
		}
	})
}
