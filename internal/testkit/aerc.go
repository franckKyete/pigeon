// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"text/template"
)

// AercEmail is one email that the pretend aerc lists.
type AercEmail struct{ Account, Folder, ID string }

// AercCopy is a file that the pretend aerc was given.
type AercCopy struct {
	Account, Path, Text string
	Mode                os.FileMode
}

// Aerc is a pretend aerc: it answers on aerc's socket, fills in templates like
// aerc does, and runs the few commands that pigeon sends. A test sets its
// fields before Start.
type Aerc struct {
	Accounts []string
	Mail     []AercEmail
	// Tabs are further tabs, such as an open email named after its subject, each
	// with the account that it belongs to.
	Tabs map[string]string
	// Slow is how many searches find nothing yet, as while aerc still loads.
	Slow int
	// Frozen never answers.
	Frozen bool
	// Refuses answers a command of this name with an error.
	Refuses string

	t      testing.TB
	socket string

	mu                        sync.Mutex
	account, folder, selected string
	viewing                   bool // a message is open, not the list
	commands, opened, ran     []string
	copies                    []AercCopy
}

// NewAerc listens in runtime, the folder where aerc.sock belongs. It doesn't
// run until Start.
func NewAerc(t testing.TB, runtime string) *Aerc {
	return &Aerc{t: t, socket: filepath.Join(runtime, "aerc.sock")}
}

// Start listens on the socket until the test ends.
func (a *Aerc) Start() {
	l, err := net.Listen("unix", a.socket)
	if err != nil {
		a.t.Error(err)
		return
	}
	var all sync.WaitGroup
	done := make(chan struct{})
	a.t.Cleanup(func() {
		close(done)
		l.Close()
		all.Wait()
	})
	if len(a.Accounts) > 0 {
		a.account, a.folder = a.Accounts[0], "INBOX"
		a.selected = a.newest()
	}
	all.Go(func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			all.Go(func() {
				defer c.Close()
				lines := bufio.NewScanner(c)
				for lines.Scan() {
					var request struct{ Arguments []string }
					if json.Unmarshal(lines.Bytes(), &request) != nil {
						return
					}
					if a.Frozen {
						<-done
						return
					}
					answer, _ := json.Marshal(map[string]string{"error": a.run(request.Arguments)})
					c.Write(append(answer, '\n'))
				}
			})
		}
	})
}

type aercData struct{ account, folder, id string }

func (d aercData) Account() string   { return d.account }
func (d aercData) Folder() string    { return d.folder }
func (d aercData) MessageId() string { return d.id }

// expand fills in a template, as aerc does with every command. A template that
// calls "exec" would run a program there, and is noted here.
func (a *Aerc) expand(s string) (string, error) {
	if !strings.Contains(s, "{{") || !strings.Contains(s, "}}") {
		return s, nil
	}
	t, err := template.New("").Funcs(template.FuncMap{"exec": func(args ...string) string {
		a.ran = append(a.ran, strings.Join(args, " "))
		return ""
	}}).Parse(s)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	err = t.Execute(&b, aercData{a.account, a.folder, a.selected})
	return b.String(), err
}

func (a *Aerc) run(args []string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(args) == 0 {
		return ""
	}
	a.commands = append(a.commands, strings.Join(args, " "))
	// One argument is a whole line, and several are arguments of their own.
	line, err := a.expand(strings.Join(args, " "))
	if err != nil {
		return err.Error()
	}
	if len(args) == 1 {
		args = strings.Fields(line)
	} else {
		for i := range args {
			args[i], _ = a.expand(args[i])
		}
	}
	if args[0] == a.Refuses {
		return "refused"
	}
	switch args[0] {
	case ":ct":
		if account, ok := a.Tabs[args[1]]; ok {
			a.account, a.viewing = account, true
			return ""
		}
		if !slices.Contains(a.Accounts, args[1]) {
			return "No tab with that name"
		}
		if a.account != args[1] {
			a.account, a.folder = args[1], "INBOX"
			a.selected = a.newest()
		}
		a.viewing = false
	case ":cf":
		if a.viewing {
			return "Unknown command cf"
		}
		a.account, a.folder = args[2], args[3]
		a.selected = a.newest()
	case ":search":
		if a.Slow > 0 {
			a.Slow--
			return ""
		}
		// Without a match the selection stays, and there is no error.
		want := strings.Trim(strings.TrimPrefix(args[2], "Message-ID:"), "<>")
		for _, m := range a.Mail {
			if m.Account == a.account && m.Folder == a.folder && strings.Contains(m.ID, want) {
				a.selected = m.ID
				break
			}
		}
	case ":view":
		a.opened = append(a.opened, a.selected)
		a.viewing = true
	case ":eml":
		info, err := os.Stat(args[1])
		if err != nil {
			return err.Error()
		}
		text, err := os.ReadFile(args[1])
		if err != nil {
			return err.Error()
		}
		a.copies = append(a.copies, AercCopy{a.account, args[1], string(text), info.Mode().Perm()})
		a.viewing = true
	case ":exec":
		if len(args) != 3 || args[1] != "touch" {
			return "the pretend aerc only runs touch"
		}
		if err := os.WriteFile(args[2], nil, 0o600); err != nil {
			return err.Error()
		}
	default:
		return "Unknown command " + args[0]
	}
	return ""
}

// newest is what aerc selects in a folder that was just opened.
func (a *Aerc) newest() (id string) {
	for _, m := range a.Mail {
		if m.Account == a.account && m.Folder == a.folder {
			id = m.ID
		}
	}
	return id
}

// Commands are all that was sent, one line each.
func (a *Aerc) Commands() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.commands)
}

// Opened are the IDs that ":view" has opened.
func (a *Aerc) Opened() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.opened)
}

// Ran are the programs that a template would have run.
func (a *Aerc) Ran() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.ran)
}

// Copies are the files that ":eml" was given.
func (a *Aerc) Copies() []AercCopy {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.copies)
}
