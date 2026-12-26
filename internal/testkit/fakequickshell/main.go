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
	"strconv"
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
	if query := read("searching", ""); query != "" {
		go searchAgainAndAgain(query)
	}
	if err := run(); err != nil {
		note("error %v", err)
		os.Exit(1)
	}
}

// useLinks opens the first conversation as the panel does, asks about the links
// of its newest message, opens the first one and loads the pictures, saying yes
// to every question. It notes what it was told, and whether the pictures are
// there, also once the conversation is closed.
func useLinks(asking *protocol.Client) error {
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
	message := rows[len(rows)-1].ID
	var text protocol.Text
	if err := asking.Ask("message.text", protocol.TextFields{Message: message}, &text); err != nil {
		return err
	}
	for _, w := range text.Warnings {
		note("warning %q %v", w.Text, w.Links)
	}
	yes := func(q protocol.Confirm) bool {
		note("question %q %s", q.Text, q.Yes)
		return true
	}
	for link := 1; link <= 2; link++ {
		fields := protocol.LinkFields{Message: message, Link: link}
		var address protocol.LinkAddress
		if err := asking.Ask("link.address", fields, &address); err != nil {
			return err
		}
		note("address %s site=%s opens=%v", address.Address, address.Site, address.Opens)
		if err := asking.AskUser("link.open", fields, nil, yes); err != nil {
			note("refused %v", err)
		}
	}
	var paths []string
	for _, from := range []string{protocol.PictureInEmail, protocol.PictureOnWeb} {
		var loaded protocol.Pictures
		if err := asking.AskUser("message.show_pictures", protocol.PicturesFields{Message: message, From: from}, &loaded, yes); err != nil {
			return err
		}
		for _, p := range loaded.Pictures {
			// A large one is asked for by its number, as a click does.
			if p.State == protocol.PictureLarge {
				note("picture %s %d large", from, p.Picture)
				var one protocol.Pictures
				if err := asking.Ask("message.show_pictures", protocol.PicturesFields{Message: message, From: from, Picture: p.Picture}, &one); err != nil {
					return err
				}
				p = one.Pictures[0]
			}
			_, err := os.Stat(p.Path)
			note("picture %s %d %dx%d state=%s there=%v", from, p.Picture, p.Width, p.Height, p.State, err == nil)
			if p.Path != "" {
				paths = append(paths, p.Path)
			}
		}
	}
	watching.Close()
	for range 500 {
		left := 0
		for _, path := range paths {
			if _, err := os.Stat(path); err == nil {
				left++
			}
		}
		if left == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			note("left %s", path)
		}
	}
	var loaded protocol.Pictures
	err = asking.Ask("message.show_pictures", protocol.PicturesFields{Message: message, From: protocol.PictureInEmail}, &loaded)
	note("closed: %v", err)
	note("used")
	return nil
}

// useFiles opens the first conversation as the panel does, notes the files of
// its newest message as they are listed, and then does what "do" says: "open 1",
// "save 1", "cancel 1" or "leave", which ends the watch of the conversation.
func useFiles() error {
	dial := func() (*protocol.Client, error) {
		c, err := protocol.Dial(os.Getenv("PIGEON_SOCKET"), os.Getenv("PIGEON_VERSION"))
		if err == nil {
			c.Patience = 2 * time.Minute
		}
		return c, err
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
	messages := make(chan string, 100)
	seen := make(chan string, 100)
	go watching.Follow("conversation", protocol.ConversationFields{Conversation: list[0].ID}, func(raw protocol.Raw) error {
		var row protocol.MessageRow
		if err := json.Unmarshal(raw, &row); err != nil {
			return err
		}
		if strings.HasPrefix(row.ID, "m") {
			select {
			case seen <- row.ID:
			default:
			}
		}
		if len(row.Files) > 0 {
			files, err := json.Marshal(row.Files)
			if err != nil {
				return err
			}
			note("files %s", files)
			messages <- row.ID
		}
		return nil
	})
	asked, err := dial()
	if err != nil {
		return err
	}
	defer asked.Close()
	var text protocol.Text
	if err := asked.Ask("message.text", protocol.TextFields{Message: <-seen}, &text); err != nil {
		return err
	}
	message := <-messages
	go func() {
		for range messages {
		}
	}()
	for ; ; time.Sleep(10 * time.Millisecond) {
		verb, number, _ := strings.Cut(read("do", ""), " ")
		if verb == "" {
			continue
		}
		os.Remove(filepath.Join(folder, "do"))
		if verb == "leave" {
			watching.Close()
			continue
		}
		file, err := strconv.Atoi(number)
		if err != nil {
			return err
		}
		asking, err := dial()
		if err != nil {
			return err
		}
		go func() {
			defer asking.Close()
			var done protocol.FileDone
			do := "message." + verb + "_file"
			if err := asking.Ask(do, protocol.FileFields{Message: message, File: file}, &done); err != nil {
				note("failed %s %d: %v", verb, file, err)
			} else if verb != "cancel" {
				note("done %s %d name=%q cancelled=%v", verb, file, done.Name, done.Cancelled)
			}
		}()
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

// search watches what the file "query" finds, as the panel does while someone
// searches, and notes each row.
func search() error {
	watching, err := protocol.Dial(os.Getenv("PIGEON_SOCKET"), os.Getenv("PIGEON_VERSION"))
	if err != nil {
		return err
	}
	go func() {
		defer watching.Close()
		opened := false
		fields := protocol.SearchFields{Query: read("query", ""), Limit: 50, Servers: read("servers", "") != ""}
		err := watching.Follow("search", fields, func(raw protocol.Raw) error {
			// Only IDs and notes, so that no mail is written down.
			var row struct {
				ID, Note, Working string
				Retry             bool
			}
			if err := json.Unmarshal(raw, &row); err != nil {
				return err
			}
			switch {
			case row.ID != "search":
				note("found %s", row.ID)
				if read("open", "") != "" && !opened {
					opened = true
					return openResult(row.ID)
				}
			case fields.Servers:
				note("servers working=%q retry=%t note=%s", row.Working, row.Retry, row.Note)
			default:
				note("searched %s", row.Note)
			}
			return nil
		})
		note("search ended %v", err)
	}()
	return nil
}

// openResult reads a conversation that a search found, and notes how long the
// text of its newest message is.
func openResult(conversation string) error {
	dial := func() (*protocol.Client, error) {
		return protocol.Dial(os.Getenv("PIGEON_SOCKET"), os.Getenv("PIGEON_VERSION"))
	}
	watching, err := dial()
	if err != nil {
		return err
	}
	defer watching.Close()
	var rows []protocol.MessageRow
	if _, err := watching.Look("conversation", protocol.ConversationFields{Conversation: conversation}, &rows); err != nil {
		return err
	}
	asking, err := dial()
	if err != nil {
		return err
	}
	defer asking.Close()
	var text protocol.Text
	if err := asking.Ask("message.text", protocol.TextFields{Message: rows[len(rows)-1].ID}, &text); err != nil {
		return err
	}
	note("read %d", text.Parts)
	return nil
}

// searchAgainAndAgain asks the servers for the same search until the panel is
// stopped, and notes how much each one that was complete has found.
func searchAgainAndAgain(query string) {
	for {
		time.Sleep(300 * time.Millisecond)
		fields := protocol.SearchFields{Query: query, Limit: 1000, Servers: true}
		err := searchToTheEnd(fields)
		if err != nil {
			time.Sleep(time.Second) // pigeond isn't there
		}
	}
}

func searchToTheEnd(fields protocol.SearchFields) error {
	err := follow("search", fields, func(rows map[string]map[string]any) bool {
		return rows["search"] != nil && rows["search"]["working"] == nil
	})
	if err != nil {
		return err
	}
	// The results, all at once: a higher retry goes on with the same search.
	c, err := protocol.Dial(os.Getenv("PIGEON_SOCKET"), os.Getenv("PIGEON_VERSION"))
	if err != nil {
		return err
	}
	defer c.Close()
	fields.Retry++
	var rows []map[string]any
	if _, err := c.Look("search", fields, &rows); err != nil {
		return err
	}
	for _, head := range rows {
		if head["id"] == "search" && head["working"] == nil && head["note"] == nil && head["partial"] == nil {
			note("complete %d", len(rows)-1)
		}
	}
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
				if read("mode", "") == "search" {
					if err := search(); err != nil {
						return err
					}
				}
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
				if read("mode", "") == "links" {
					if err := useLinks(asking); err != nil {
						return err
					}
				}
				if read("mode", "") == "files" {
					if err := useFiles(); err != nil {
						return err
					}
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
