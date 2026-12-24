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

var accountCommand = command{
	name:  "account",
	usage: "add | list | set | main | remove",
	about: "Manages accounts",
	run:   runAccount,
}

// checkPatience covers a test of slow servers.
const checkPatience = 90 * time.Second

const accountUsage = `Usage:
  pigeon account add [setting=value ...] [--yes]          Asks for what is missing
  pigeon account list [--json]
  pigeon account set ACCOUNT setting=value ... [--yes]    A setting without "=" is asked for, such as password
  pigeon account main ACCOUNT                             New emails come from this one
  pigeon account remove ACCOUNT [--yes]

ACCOUNT is a name, an address or a number from the list.
Passwords are typed without being shown, or read from standard input, one per line.
--yes answers pigeon's question with yes.`

func runAccount(e *env, args []string) error {
	parts := map[string]func(*env, []string) error{
		"add": accountAdd, "list": accountList, "set": accountSet, "main": accountMain, "remove": accountRemove,
	}
	if len(args) > 0 {
		if args[0] == "--help" || args[0] == "-h" {
			fmt.Fprintln(e.out, accountUsage)
			return nil
		}
		if run, ok := parts[args[0]]; ok {
			return run(e, args[1:])
		}
	}
	return &coded{exitWrongUse, accountUsage}
}

// withYes reads the arguments of a command that can lead to a question.
func (e *env) withYes(name string, args []string) (rest []string, answer func(protocol.Confirm) bool, err error) {
	var yes bool
	rest, err = e.parseFlags("account "+name, args, func(f *flag.FlagSet) {
		f.BoolVar(&yes, "yes", false, "answer pigeon's question with yes")
	})
	return rest, func(q protocol.Confirm) bool { return e.ask(q, yes) }, err
}

// readSettings reads "name=value" arguments. A name alone has to be asked for.
func readSettings(args []string) (known map[string]string, ask []string, err error) {
	known = map[string]string{}
	for _, a := range args {
		name, value, given := strings.Cut(a, "=")
		switch {
		case name == "":
			return nil, nil, wrongUse("%q isn't a setting. Write setting=value", a)
		case !given:
			ask = append(ask, name)
		case isPassword(name):
			return nil, nil, wrongUse("Other programs can see arguments, so a password can't be one. It is asked for, or read from standard input")
		default:
			known[name] = value
		}
	}
	return known, ask, nil
}

// isPassword catches passwords before they are sent anywhere. The daemon knows
// better which settings are secret, but the harm would be done by then.
func isPassword(name string) bool { return strings.Contains(strings.ToLower(name), "password") }

func accountAdd(e *env, args []string) error {
	args, answer, err := e.withYes("add", args)
	if err != nil {
		return err
	}
	known, extra, err := readSettings(args)
	if err != nil {
		return err
	}
	if len(extra) > 0 {
		return wrongUse("%q isn't a setting. Write setting=value", extra[0])
	}
	c, err := connect()
	if err != nil {
		return err
	}
	defer c.Close()
	c.Patience = checkPatience
	for {
		var form protocol.AccountForm
		if err := c.Ask("account.form", protocol.AccountSettings{Settings: known}, &form); err != nil {
			return err
		}
		if len(form.Ask) == 0 {
			break
		}
		for _, f := range form.Ask {
			if known[f.Name], err = e.askFor(f); err != nil {
				return err
			}
		}
	}
	e.problem("Signing in, nothing is sent ...")
	var a protocol.Account
	if err := c.AskUser("account.add", protocol.AccountSettings{Settings: known}, &a, answer); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "Added %s\n", text.Line(a.Name))
	if a.Main {
		fmt.Fprintln(e.out, "It is the main account: new emails come from it")
	}
	return nil
}

func accountList(e *env, args []string) error {
	var asJSON bool
	rest, err := e.parseFlags("account list", args, func(f *flag.FlagSet) {
		f.BoolVar(&asJSON, "json", false, "print JSON for scripts")
	})
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return wrongUse("pigeon account list takes no arguments")
	}
	list, err := listAccounts()
	if err != nil {
		return err
	}
	if asJSON {
		b, err := json.MarshalIndent(list, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(e.out, string(b))
		return nil
	}
	if len(list) == 0 {
		fmt.Fprintln(e.out, "No account yet. Add one with pigeon account add")
		return nil
	}
	w := tabwriter.NewWriter(e.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NUMBER\tNAME\tADDRESS\tTYPE\t")
	for _, a := range list {
		main := ""
		if a.Main {
			main = "main"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", a.ID, text.Line(a.Name), text.Line(a.Address), a.Provider, main)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	for _, a := range list {
		fmt.Fprintf(e.out, "\n%s: %s\n", text.Line(a.Name), foldersInUse(a))
	}
	return nil
}

// foldersInUse shows the folders that pigeon found. Missing ones are created
// only once something has to go there.
func foldersInUse(a protocol.Account) string {
	if a.Folders == nil {
		return "folders not looked for yet"
	}
	var all []string
	for _, f := range []struct{ role, label string }{{"archive", "Archive"}, {"trash", "Trash"}, {"sent", "Sent"}} {
		name, found := a.Folders[f.role]
		if !found {
			name = "none on the server"
		}
		all = append(all, f.label+" = "+text.Line(name))
	}
	return strings.Join(all, ", ")
}

func listAccounts() ([]protocol.Account, error) {
	c, err := connect()
	if err != nil {
		return nil, err
	}
	defer c.Close()
	list := []protocol.Account{}
	_, err = c.Look("accounts", nil, &list)
	return list, err
}

// findAccount turns a name, an address or a number into an account.
func findAccount(text string) (protocol.Account, error) {
	list, err := listAccounts()
	if err != nil {
		return protocol.Account{}, err
	}
	for _, same := range []func(protocol.Account) bool{
		func(a protocol.Account) bool { return a.ID == text },
		func(a protocol.Account) bool { return strings.EqualFold(a.Name, text) },
		func(a protocol.Account) bool { return strings.EqualFold(a.Address, text) },
	} {
		for _, a := range list {
			if same(a) {
				return a, nil
			}
		}
	}
	return protocol.Account{}, &coded{exitFailed, "There is no such account. See pigeon account list"}
}

func accountSet(e *env, args []string) error {
	args, answer, err := e.withYes("set", args)
	if err != nil {
		return err
	}
	if len(args) < 2 {
		return &coded{exitWrongUse, accountUsage}
	}
	change, ask, err := readSettings(args[1:])
	if err != nil {
		return err
	}
	a, err := findAccount(args[0])
	if err != nil {
		return err
	}
	for _, name := range ask {
		f := protocol.FormField{Name: name, Label: "New " + name, Secret: isPassword(name)}
		if change[name], err = e.askFor(f); err != nil {
			return err
		}
	}
	c, err := connect()
	if err != nil {
		return err
	}
	defer c.Close()
	c.Patience = checkPatience
	if err := c.AskUser("account.set", protocol.AccountChange{Account: a.ID, Settings: change}, &a, answer); err != nil {
		return err
	}
	fmt.Fprintf(e.out, "Changed %s\n", text.Line(a.Name))
	return nil
}

func accountMain(e *env, args []string) error {
	if len(args) != 1 {
		return &coded{exitWrongUse, accountUsage}
	}
	return chooseAccount(args[0], "account.main", nil)
}

func accountRemove(e *env, args []string) error {
	args, answer, err := e.withYes("remove", args)
	if err != nil {
		return err
	}
	if len(args) != 1 {
		return &coded{exitWrongUse, accountUsage}
	}
	return chooseAccount(args[0], "account.remove", answer)
}

func chooseAccount(text, do string, answer func(protocol.Confirm) bool) error {
	a, err := findAccount(text)
	if err != nil {
		return err
	}
	c, err := connect()
	if err != nil {
		return err
	}
	defer c.Close()
	return c.AskUser(do, protocol.AccountChoice{Account: a.ID}, nil, answer)
}
