// SPDX-License-Identifier: GPL-3.0-only

// Command fakequickshell stands in for Quickshell in the daemon's tests. It does
// on the socket what the panel does, and writes down what happens. The folder in
// FAKE_PANEL steers it and takes its notes.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/franckKyete/pigeon/internal/protocol"
)

var folder = os.Getenv("FAKE_PANEL")

func read(name, otherwise string) string {
	b, err := os.ReadFile(filepath.Join(folder, name))
	if err != nil {
		return otherwise
	}
	return strings.TrimSpace(string(b))
}

func note(format string, a ...any) {
	f, err := os.OpenFile(filepath.Join(folder, "notes"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", a...)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Printf("===== Version Information =====\nQuickshell: %s (revision none, distributed by tests)\nQt: %s\n",
			read("version", "0.3.0"), read("qt", "6.10.2 (built against 6.10.2)"))
		return
	}
	note("start %d %s", os.Getpid(), strings.Join(os.Args[1:], " "))
	switch read("mode", "") {
	case "crash":
		os.Exit(1)
	case "silent":
		select {}
	}
	if err := run(); err != nil {
		note("error %v", err)
		os.Exit(1)
	}
}

// readFirst opens the first conversation of the inbox as the panel does, and
// notes its texts.
func readFirst(asking *protocol.Client) error {
	dial := func() (*protocol.Client, error) {
		return protocol.Dial(os.Getenv("PIGEON_SOCKET"), os.Getenv("PIGEON_VERSION"))
	}
	listing, err := dial()
	if err != nil {
		return err
	}
	defer listing.Close()
	var list []protocol.ListRow
	if _, err := listing.Look("list", protocol.ListFields{Folder: "inbox", Limit: 10}, &list); err != nil || len(list) == 0 {
		return err
	}
	watching, err := dial()
	if err != nil {
		return err
	}
	defer watching.Close()
	var rows []protocol.MessageRow
	if _, err := watching.Look("conversation", protocol.ConversationFields{Conversation: list[0].ID}, &rows); err != nil {
		return err
	}
	for _, row := range rows {
		if !strings.HasPrefix(row.ID, "m") {
			continue
		}
		var text protocol.Text
		if err := asking.Ask("message.text", protocol.TextFields{Message: row.ID}, &text); err != nil {
			return err
		}
		var words []string
		for _, b := range text.Blocks {
			for _, s := range b.Spans {
				words = append(words, s.Text)
			}
		}
		note("text unread=%v %s", row.Unread, strings.Join(words, " "))
	}
	note("read")
	return nil
}

// seen ends a watch once what was waited for is there.
var seen = errors.New("seen")

// follow watches on a connection of its own until each says that it has seen
// enough.
func follow(watch string, fields any, each func(rows map[string]map[string]any) bool) error {
	c, err := protocol.Dial(os.Getenv("PIGEON_SOCKET"), os.Getenv("PIGEON_VERSION"))
	if err != nil {
		return err
	}
	defer c.Close()
	rows := map[string]map[string]any{}
	err = c.Follow(watch, fields, func(raw protocol.Raw) error {
		var row map[string]any
		if err := json.Unmarshal(raw, &row); err != nil {
			return err
		}
		rows[row["id"].(string)] = row
		if each(rows) {
			return seen
		}
		return nil
	})
	if errors.Is(err, seen) {
		return nil
	}
	return err
}

// browse opens a folder as the panel does, and then the conversation with the
// subject that is wanted, and notes what it is given. "folder" holds the
// folder's name, and "want" how many rows and messages to wait for.
func browse() error {
	name, subject := read("folder", ""), read("subject", "")
	var folder protocol.FolderRow
	err := follow("folders", nil, func(rows map[string]map[string]any) bool {
		for _, r := range rows {
			if r["name"] == name {
				folder.Account, folder.Folder = r["account"].(string), r["folder"].(string)
				return true
			}
		}
		return false
	})
	if err != nil {
		return err
	}
	var rows, messages int
	if _, err := fmt.Sscan(read("want", ""), &rows, &messages); err != nil {
		return err
	}
	var open, last string
	err = follow("list", protocol.ListFields{Folder: folder.Folder, Account: folder.Account, Limit: 200}, func(all map[string]map[string]any) bool {
		n, missing := 0, ""
		for id, r := range all {
			if id == "folder" {
				missing, _ = r["note"].(string)
				continue
			}
			n++
			if s, _ := r["subject"].(string); strings.HasSuffix(s, subject) {
				open = id
			}
		}
		if missing != "" && missing != last {
			note("folder note %s", missing)
			last = missing
		}
		if n < rows || open == "" && messages > 0 {
			return false
		}
		note("rows %d", n)
		return true
	})
	if err != nil || messages == 0 {
		return err
	}
	return follow("conversation", protocol.ConversationFields{Conversation: open, Folder: folder.Folder}, func(all map[string]map[string]any) bool {
		// A row without a note says nothing is missing, but it was sent before the
		// search began, so the number of messages is what is waited for.
		if len(all)-1 < messages {
			return false
		}
		note("messages %d", len(all)-1)
		return true
	})
}

// handOver asks for the newest conversation of the inbox in the full client, as
// the key "x" does, and notes the answer.
func handOver(asking *protocol.Client) error {
	listing, err := protocol.Dial(os.Getenv("PIGEON_SOCKET"), os.Getenv("PIGEON_VERSION"))
	if err != nil {
		return err
	}
	defer listing.Close()
	var list []protocol.ListRow
	if _, err := listing.Look("list", protocol.ListFields{Folder: "inbox", Limit: 10}, &list); err != nil || len(list) == 0 {
		return err
	}
	var answer protocol.HandOff
	if err := asking.Ask("conversation.open_full_client", protocol.FullClientFields{Conversation: list[0].ID}, &answer); err != nil {
		return err
	}
	note("handed %s %s", answer.Result, answer.Reason)
	return nil
}

// followState notes the rows of the watch "state" but the keys, each time they
// are different.
func followState() {
	last := ""
	for ; ; time.Sleep(100 * time.Millisecond) {
		c, err := protocol.Dial(os.Getenv("PIGEON_SOCKET"), os.Getenv("PIGEON_VERSION"))
		if err != nil {
			return
		}
		var rows []map[string]any
		_, err = c.Look("state", nil, &rows)
		c.Close()
		if err != nil {
			note("state error %v", err)
			return
		}
		rows = slices.DeleteFunc(rows, func(row map[string]any) bool { return row["id"] == "keys" })
		now, err := json.Marshal(rows)
		if err == nil && string(now) != last {
			last = string(now)
			note("state %s", last)
		}
	}
}

func run() error {
	// SIGUSR2 is the user pressing "x".
	hand := make(chan os.Signal, 1)
	signal.Notify(hand, syscall.SIGUSR2)
	// SIGUSR1 is the user closing the panel.
	close := make(chan os.Signal, 1)
	signal.Notify(close, syscall.SIGUSR1)

	watching, err := protocol.Dial(os.Getenv("PIGEON_SOCKET"), os.Getenv("PIGEON_VERSION"))
	if err != nil {
		return err
	}
	asking, err := protocol.Dial(os.Getenv("PIGEON_SOCKET"), os.Getenv("PIGEON_VERSION"))
	if err != nil {
		return err
	}
	note("access %s", watching.Daemon.Access)
	if read("mode", "") == "state" {
		go followState()
	}
	rows := make(chan protocol.PanelRow)
	ended := make(chan error)
	go func() {
		ended <- watching.Follow("panel", nil, func(raw protocol.Raw) error {
			var row protocol.PanelRow
			if err := json.Unmarshal(raw, &row); err != nil {
				return err
			}
			rows <- row
			return nil
		})
	}()
	var last protocol.PanelRow
	for {
		select {
		case err := <-ended:
			return err
		case last = <-rows:
			note("row open=%v", last.Open)
			if last.At != nil {
				at, err := json.Marshal(last.At)
				if err != nil {
					return err
				}
				note("at %s", at)
			}
			if last.Open {
				if err := asking.Ask("panel.opened", protocol.PanelSerial{Serial: last.Serial}, nil); err != nil {
					return err
				}
				note("opened")
				// "place" holds where the user goes then.
				if place := read("place", ""); place != "" {
					said := protocol.PanelPlace{Serial: last.Serial, Number: 1}
					if err := json.Unmarshal([]byte(place), &said.Place); err != nil {
						return err
					}
					if err := asking.Ask("panel.place", said, nil); err != nil {
						return err
					}
					note("placed")
				}
				if read("mode", "") == "read" {
					if err := readFirst(asking); err != nil {
						return err
					}
				}
				if read("mode", "") == "browse" {
					if err := browse(); err != nil {
						return err
					}
					note("browsed")
				}
			}
		case <-hand:
			if err := handOver(asking); err != nil {
				return err
			}
		case <-close:
			if err := asking.Ask("panel.closed", protocol.PanelSerial{Serial: last.Serial}, nil); err != nil {
				return err
			}
			note("closed")
		}
	}
}
