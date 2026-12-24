// SPDX-License-Identifier: GPL-3.0-only

package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/text"
)

var listCommand = command{
	name:  "list",
	usage: "[--account ACCOUNT] [--unread] [--json]",
	about: "Prints the conversations in the inbox",
	run:   runList,
}

// listLimit is how many conversations are printed.
const listLimit = 500

func runList(e *env, args []string) error {
	fields := protocol.ListFields{Folder: "inbox", Limit: listLimit}
	var account string
	var asJSON bool
	rest, err := e.parseFlags("list", args, func(f *flag.FlagSet) {
		f.StringVar(&account, "account", "", "only this account: a name, an address or a number")
		f.BoolVar(&fields.Unread, "unread", false, "only conversations with something unread")
		f.BoolVar(&asJSON, "json", false, "print JSON for scripts")
	})
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return wrongUse("pigeon list takes no arguments")
	}
	all, err := listAccounts()
	if err != nil {
		return err
	}
	if account != "" {
		a, err := findAccount(account)
		if err != nil {
			return err
		}
		fields.Account = a.ID
	}
	c, err := connect()
	if err != nil {
		return err
	}
	defer c.Close()
	rows := []protocol.ListRow{}
	more, err := c.Look("list", fields, &rows)
	if err != nil {
		return err
	}
	if asJSON {
		b, err := json.MarshalIndent(rows, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(e.out, string(b))
	} else if err := e.printList(rows, all); err != nil {
		return err
	}
	if more {
		e.problem("There are more. These are the newest %d", len(rows))
	}
	return nil
}

func (e *env) printList(rows []protocol.ListRow, all []protocol.Account) error {
	if len(all) == 0 {
		fmt.Fprintln(e.out, "No account yet. Add one with pigeon account add")
		return nil
	}
	names := map[string]string{}
	for _, a := range all {
		names[a.ID] = a.Name
	}
	w := tabwriter.NewWriter(e.out, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		mark := " "
		if r.Unread {
			mark = "*"
		}
		fmt.Fprintf(w, "%s %s\t%s\t%s\t%s\n", mark, shortTime(time.UnixMilli(r.Time), time.Now()),
			cut(names[r.Account], 16), cut(senders(r.Senders), 30), text.Line(r.Subject))
	}
	return w.Flush()
}

func senders(all []protocol.Sender) string {
	var names []string
	for _, s := range all {
		if s.Own {
			names = append(names, "me")
		} else {
			names = append(names, s.Name)
		}
	}
	return strings.Join(names, ", ")
}

// cut makes a text fit into a column.
func cut(s string, width int) string {
	r := []rune(text.Line(s))
	if len(r) <= width {
		return string(r)
	}
	return string(r[:width-1]) + "…"
}

// shortTime shows as much of a time as is needed to tell it from now.
func shortTime(t, now time.Time) string {
	y, m, d := t.Date()
	switch ny, nm, nd := now.Date(); {
	case y == ny && m == nm && d == nd:
		return t.Format("15:04")
	case y == ny:
		return t.Format("2 Jan")
	}
	return t.Format("2 Jan 2006")
}
