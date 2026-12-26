// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/franckKyete/pigeon/internal/provider"
)

// noted is a sink that keeps the batches.
type noted struct {
	provider.Sink
	batches []provider.Batch
}

func (n *noted) Apply(_ context.Context, b provider.Batch) error {
	n.batches = append(n.batches, b)
	return nil
}
func (*noted) Status(provider.Status, error) {}
func (*noted) Since() time.Time              { return time.Now().Add(-time.Hour) }

// Some messages really have no header. They are stored, but one that comes later
// has to be there twice, because a message that has just gone looks the same.
func TestMessagesWithoutHeader(t *testing.T) {
	for _, header := range []string{`""`, "NIL"} {
		ours, theirs := net.Pipe()
		defer ours.Close()
		messages := make(chan int, 1)
		messages <- 1
		go func() {
			fmt.Fprint(theirs, "* PREAUTH [CAPABILITY IMAP4rev1] hello\r\n")
			for lines := bufio.NewScanner(theirs); lines.Scan(); {
				tag, command, _ := strings.Cut(lines.Text(), " ")
				n := <-messages
				messages <- n
				switch {
				case strings.HasPrefix(command, "LIST"):
					fmt.Fprint(theirs, "* LIST () \"/\" INBOX\r\n")
				case strings.HasPrefix(command, "EXAMINE"):
					fmt.Fprintf(theirs, "* %d EXISTS\r\n* OK [UIDVALIDITY 1] x\r\n* OK [UIDNEXT %d] x\r\n", n, n+1)
				case strings.HasPrefix(command, "UID SEARCH"):
					fmt.Fprint(theirs, "* SEARCH")
					for uid := range n {
						fmt.Fprintf(theirs, " %d", uid+1)
					}
					fmt.Fprint(theirs, "\r\n")
				case strings.Contains(command, "BODY.PEEK"):
					for uid := 1; uid <= n; uid++ {
						if strings.HasPrefix(command, fmt.Sprintf("UID FETCH %d ", uid)) {
							fmt.Fprintf(theirs, "* %d FETCH (UID %d FLAGS () RFC822.SIZE %d INTERNALDATE \"25-Dec-2026 05:45:10 +0000\" BODY[HEADER.FIELDS (FROM)] %s)\r\n", uid, uid, 100+uid, header)
						}
					}
				}
				fmt.Fprintf(theirs, "%s OK done\r\n", tag)
			}
		}()
		client := imapclient.New(ours, nil)
		if err := client.WaitGreeting(); err != nil {
			t.Fatal(err)
		}
		sink := &noted{}
		y := &syncer{places: &places{},
			session: &session{client: client, conn: &patient{Conn: ours}, caps: client.Caps()}, sink: sink,
			index: newIndex(nil, nil), pos: readPosition(nil), empty: map[spot]bool{},
		}
		// check returns how many messages came, and whether they are to be announced.
		check := func() (n int, fresh bool) {
			t.Helper()
			sink.batches = nil
			if err := y.check(t.Context(), true); err != nil {
				t.Fatal(err)
			}
			for _, b := range sink.batches {
				n += len(b.Messages)
				fresh = fresh || len(b.Messages) > 0 && !b.Initial
			}
			return n, fresh
		}
		if n, fresh := check(); n != 1 || fresh || !y.pos.Synced {
			t.Errorf("%s: the first sync stores %d, announced: %v", header, n, fresh)
		}
		if n, _ := check(); n != 0 {
			t.Errorf("%s: %d came again", header, n)
		}
		<-messages
		messages <- 2
		if n, _ := check(); n != 0 || !y.more {
			t.Errorf("%s: a later one is stored at once, or never looked at again", header)
		}
		if n, fresh := check(); n != 1 || !fresh || len(y.empty) != 0 {
			t.Errorf("%s: a later one that stays gives %d, announced: %v", header, n, fresh)
		}
	}
}
