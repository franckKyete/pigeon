// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"maps"
	"net"
	netmail "net/mail"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Gmail pretends to be Gmail: a layer in front of Dovecot. It only does what we
// believe that Gmail does, and this is the complete list. Every rule is assumed
// until the check with the real Gmail confirms it (docs/spec/testing.md). If one
// turns out wrong, correct it here first, and see which tests break.
//
//  1. Assumed: Gmail announces X-GM-EXT-1 before and after the sign-in.
//  2. Assumed: before the sign-in it offers AUTH=PLAIN, and afterwards CONDSTORE,
//     ESEARCH, IDLE, LIST-EXTENDED, MOVE, SPECIAL-USE and UIDPLUS, but not QRESYNC.
//  3. Assumed: a wrong password is refused with [AUTHENTICATIONFAILED].
//  4. Assumed: too many connections are refused with [ALERT], as is a password
//     that isn't an app password. Only the words differ.
//  5. Assumed: every label is a folder. All Mail is marked \All, and no folder is
//     marked \Archive.
//  6. Assumed: a message has one thread ID in all folders, and it never changes.
//     Threads are never joined (a Google engineer said so on the imapext list in
//     2013).
//  7. Assumed: a reply gets the thread of a message it refers to, but a changed
//     subject or a thread of 100 messages starts a new one
//     (https://support.google.com/mail/answer/5900).
//  8. Assumed: UID FETCH (X-GM-THRID) answers with a decimal number and the UID.
//  9. Assumed: the greeting doesn't say what the server can do.
//  10. Assumed: All Mail contains every message of the other folders, except Spam
//     and Trash, once, and it is read there if it is read in them.
//  11. Assumed: a message in Trash or Spam isn't in All Mail.
//  12. Assumed: a message that loses a label, such as the inbox's, stays in All
//     Mail.
//  13. Assumed: UID SEARCH X-GM-RAW takes a quoted string in Gmail's search
//     syntax, searches the open folder, and answers like any search. It takes
//     bare and quoted words, from:, to:, cc:, bcc:, subject:, after: and before:
//     with yyyy/mm/dd, is:unread, is:starred, a minus to leave out, OR between
//     two, and braces around any of several (https://support.google.com/mail/answer/7190).
//  14. Assumed: a word also matches in the middle of another, and in the names of
//     files, which filename: looks in. has:attachment finds attached files.
//  15. Assumed: a search that it doesn't understand is refused with BAD.
type Gmail struct {
	// Dovecot holds the mail. Its mailboxes are the other devices.
	Dovecot *Dovecot
	// TLS is what pigeon connects to. Plain is for Faults, which encrypts itself.
	TLS, Plain string

	t testing.TB

	gathering sync.Mutex

	mu       sync.Mutex
	threads  map[string]uint64 // by Message-ID
	subjects map[uint64]string // of each thread
	sizes    map[uint64]int
	last     uint64
	refusal  string
	refused  int
	noSecond bool
	second   map[net.Conn]bool
	asked    int
	searched int
}

// The folders of the pretend Gmail.
const (
	GmailAll    = "[Gmail]/All Mail"
	GmailDrafts = "[Gmail]/Drafts"
	GmailSent   = "[Gmail]/Sent Mail"
	GmailSpam   = "[Gmail]/Spam"
	GmailTrash  = "[Gmail]/Trash"
)

const (
	gmailBefore = "IMAP4rev1 UNSELECT IDLE NAMESPACE QUOTA ID XLIST CHILDREN X-GM-EXT-1 XYZZY SASL-IR AUTH=XOAUTH2 AUTH=PLAIN AUTH=PLAIN-CLIENTTOKEN AUTH=OAUTHBEARER"
	gmailAfter  = "IMAP4rev1 UNSELECT IDLE NAMESPACE QUOTA ID XLIST CHILDREN X-GM-EXT-1 UIDPLUS ENABLE MOVE CONDSTORE ESEARCH LIST-EXTENDED LIST-STATUS SPECIAL-USE APPENDLIMIT=35651584"

	// Words of refusals.
	GmailTooMany       = "[ALERT] Too many simultaneous connections. (Failure)"
	GmailNoAppPassword = "[ALERT] Application-specific password required: https://support.google.com/accounts/answer/185833 (Failure)"
)

// StartGmail runs it with a server behind it.
func StartGmail(t testing.TB, c Certificate) *Gmail {
	t.Helper()
	g := &Gmail{
		Dovecot: StartDovecot(t, DovecotOptions{Certificate: c, Gmail: true, Hide: []string{"QRESYNC"}}),
		t:       t, threads: map[string]uint64{}, subjects: map[uint64]string{}, sizes: map[uint64]int{}, last: 1_700_000_000_000_000_000, second: map[net.Conn]bool{},
	}
	g.TLS = g.listen(&tls.Config{Certificates: []tls.Certificate{c.Load(t)}})
	g.Plain = g.listen(nil)
	return g
}

func (g *Gmail) listen(secure *tls.Config) (address string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		g.t.Fatal(err)
	}
	g.t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			if secure != nil {
				conn = tls.Server(conn, secure)
			}
			go g.serve(conn)
		}
	}()
	return l.Addr().String()
}

// Refuse answers every sign-in with NO and these words, or normally again if they
// are empty.
func (g *Gmail) Refuse(words string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refusal = words
}

// Refused is how many sign-ins Refuse has answered.
func (g *Gmail) Refused() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.refused
}

// NoSecond ends every connection that asks for thread IDs or searches, while it
// is on.
func (g *Gmail) NoSecond(on bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.noSecond = on
	if on {
		for c := range g.second {
			c.Close()
		}
	}
}

// Second is how many connections that asked for thread IDs are open, and Asked
// how often any did.
func (g *Gmail) Second() (open, asked int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.second), g.asked
}

// SameThread decides before it arrives that a message belongs to the thread of
// another, whatever its headers say. Without another, it starts a thread.
func (g *Gmail) SameThread(id, other string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if other == "" {
		g.last++
		g.threads[id] = g.last
		return
	}
	if g.threads[other] == 0 {
		g.last++
		g.threads[other] = g.last
	}
	g.threads[id] = g.threads[other]
}

var (
	openAll      = regexp.MustCompile(`(?i)^\S+ (EXAMINE|SELECT) "?\[Gmail\]/All Mail"?[ \r]`)
	askThreads   = regexp.MustCompile(`^(\S+) UID FETCH (\S+) \(X-GM-THRID\)\r\n$`)
	threadAnswer = regexp.MustCompile(`(?s)^\* (\d+) FETCH \(UID (\d+) BODY\[HEADER\.FIELDS \(MESSAGE-ID\)\] \{\d+\}\r\n(.*)\)\r\n$`)
	answerPrefix = regexp.MustCompile(`(?i)^((re|fwd?): *)*`)
	capabilities = regexp.MustCompile(`CAPABILITY [^\]\r]*`)
)

func (g *Gmail) serve(client net.Conn) {
	defer client.Close()
	server, err := net.Dial("tcp", g.Dovecot.Plain)
	if err != nil {
		return
	}
	defer server.Close()
	defer func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		delete(g.second, client)
	}()
	go func() {
		defer client.Close()
		g.answers(server, client)
	}()

	r := bufio.NewReader(client)
	user, signingIn := "", ""
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		words := strings.Fields(line)
		secret := ""
		switch {
		case signingIn != "":
			secret = strings.TrimSpace(line)
		case len(words) > 2 && strings.EqualFold(words[1], "AUTHENTICATE"):
			signingIn = words[0]
			if len(words) > 3 {
				secret = words[3]
			}
		}
		if secret != "" {
			g.mu.Lock()
			refusal := g.refusal
			if refusal != "" {
				g.refused++
			}
			g.mu.Unlock()
			if refusal != "" {
				fmt.Fprintf(client, "%s NO %s\r\n", signingIn, refusal)
				signingIn = ""
				continue
			}
			signingIn = ""
			if plain, err := base64.StdEncoding.DecodeString(secret); err == nil {
				if parts := strings.Split(string(plain), "\x00"); len(parts) == 3 {
					user = parts[1]
				}
			}
		}
		if m := openAll.FindStringSubmatch(line); m != nil {
			g.gather(user)
		}
		if m := askThreads.FindStringSubmatch(line); m != nil {
			g.mu.Lock()
			g.asked++
			end := g.noSecond
			g.second[client] = true
			g.mu.Unlock()
			if end {
				return
			}
			g.sort(user)
			line = fmt.Sprintf("%s UID FETCH %s (UID BODY.PEEK[HEADER.FIELDS (MESSAGE-ID)])\r\n", m[1], m[2])
		}
		if m := askSearch.FindStringSubmatch(line); m != nil {
			g.mu.Lock()
			g.searched++
			end := g.noSecond
			g.second[client] = true
			g.mu.Unlock()
			if end {
				return
			}
			keys, ok := searchKeys(unquote(m[2]))
			if !ok {
				fmt.Fprintf(client, "%s BAD Could not parse command\r\n", m[1])
				continue
			}
			line = fmt.Sprintf("%s UID SEARCH %s\r\n", m[1], keys)
		}
		if _, err := io.WriteString(server, line); err != nil {
			return
		}
	}
}

// Searched is how often Gmail's own search was asked.
func (g *Gmail) Searched() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.searched
}

// answers passes on what Dovecot says, in Gmail's words.
func (g *Gmail) answers(server, client net.Conn) {
	r := bufio.NewReader(server)
	if _, err := r.ReadString('\n'); err != nil {
		return
	}
	io.WriteString(client, "* OK Gimap ready for requests from 127.0.0.1\r\n")
	for {
		answer, err := readWithLiterals(r)
		if err != nil {
			return
		}
		if m := threadAnswer.FindSubmatch(answer); m != nil {
			id := ""
			if h, err := netmail.ReadMessage(bytes.NewReader(m[3])); err == nil {
				id = strings.Trim(h.Header.Get("Message-ID"), "<> ")
			}
			g.mu.Lock()
			thread := g.threads[id]
			g.mu.Unlock()
			answer = fmt.Appendf(nil, "* %s FETCH (X-GM-THRID %d UID %s)\r\n", m[1], thread, m[2])
		} else if line := string(answer); strings.Contains(line, "CAPABILITY ") && !strings.Contains(line, " FETCH ") {
			announced := gmailBefore
			if !strings.Contains(line, "AUTH=") { // signed in
				announced = gmailAfter
			}
			answer = capabilities.ReplaceAllLiteral(answer, []byte("CAPABILITY "+announced))
		} else if strings.Contains(line, " NO [AUTHENTICATIONFAILED]") {
			tag, _, _ := strings.Cut(line, " ")
			answer = []byte(tag + " NO [AUTHENTICATIONFAILED] Invalid credentials (Failure)\r\n")
		}
		if _, err := client.Write(answer); err != nil {
			return
		}
	}
}

func readWithLiterals(r *bufio.Reader) (all []byte, err error) {
	for {
		line, err := r.ReadBytes('\n')
		all = append(all, line...)
		if err != nil {
			return nil, err
		}
		i := bytes.LastIndexByte(line, '{')
		if i < 0 || !bytes.HasSuffix(line, []byte("}\r\n")) {
			return all, nil
		}
		n, err := strconv.Atoi(string(line[i+1 : len(line)-3]))
		if err != nil {
			return all, nil
		}
		text := make([]byte, n)
		if _, err := io.ReadFull(r, text); err != nil {
			return nil, err
		}
		all = append(all, text...)
	}
}

// sort gives every new message of a user a thread, in the order they came.
func (g *Gmail) sort(user string) {
	files := map[string]string{}
	for _, pattern := range []string{"cur/*", "new/*", ".*/cur/*", ".*/new/*"} {
		found, _ := filepath.Glob(filepath.Join(g.Dovecot.dir, "mail", strings.ToLower(user), pattern))
		for _, f := range found {
			files[filepath.Base(f)] = f
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, name := range slices.SortedFunc(maps.Keys(files), byArrival) {
		b, err := os.ReadFile(files[name])
		if err != nil {
			continue // moved meanwhile
		}
		m, err := netmail.ReadMessage(bytes.NewReader(b))
		if err != nil {
			continue
		}
		id := strings.Trim(m.Header.Get("Message-ID"), "<> ")
		if g.threads[id] != 0 {
			continue
		}
		subject := answerPrefix.ReplaceAllString(m.Header.Get("Subject"), "")
		for _, other := range strings.Fields(m.Header.Get("References")) {
			thread := g.threads[strings.Trim(other, "<>")]
			if thread != 0 && g.threads[id] == 0 && g.subjects[thread] == subject && g.sizes[thread] < 100 {
				g.threads[id] = thread
			}
		}
		if g.threads[id] == 0 {
			g.last++
			g.threads[id], g.subjects[g.last] = g.last, subject
		}
		g.sizes[g.threads[id]]++
	}
}

var arrival = regexp.MustCompile(`^(\d+)\.M(\d+)P`)

// byArrival compares the names that Dovecot gives to files. They start with the
// seconds and microseconds, which have no leading zeros.
func byArrival(a, b string) int {
	when := func(name string) (seconds, micros int) {
		if m := arrival.FindStringSubmatch(name); m != nil {
			seconds, _ = strconv.Atoi(m[1])
			micros, _ = strconv.Atoi(m[2])
		}
		return seconds, micros
	}
	aSeconds, aMicros := when(a)
	bSeconds, bMicros := when(b)
	return cmp.Or(cmp.Compare(aSeconds, bSeconds), cmp.Compare(aMicros, bMicros), strings.Compare(a, b))
}
