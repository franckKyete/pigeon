// SPDX-License-Identifier: GPL-3.0-only

package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/protocol"
	"github.com/franckKyete/pigeon/internal/signal"
)

type echoFields struct {
	Word string `json:"word"`
}

func testRequests() []Request {
	return []Request{
		Define("echo", Command, func(_ context.Context, f echoFields) (any, error) { return f, nil }),
		Define("private", All, func(context.Context, NoFields) (any, error) { return nil, nil }),
		Define("huge", Command, func(context.Context, NoFields) (any, error) {
			return strings.Repeat("x", protocol.MaxReply), nil
		}),
		Define("risky", Command, func(ctx context.Context, f echoFields) (any, error) {
			for _, question := range []string{"Sure?", "Really?"} {
				if err := Confirm(ctx, question+f.Word, "Yes"); err != nil {
					return nil, err
				}
			}
			return "done", nil
		}),
		Define("broken", Command, func(context.Context, NoFields) (any, error) {
			return nil, errors.New("details that stay inside")
		}),
	}
}

// counter is something to watch in tests.
type counter struct {
	signal signal.Signal
	mu     sync.Mutex
	rows   []Row
}

func (c *counter) set(rows ...Row) {
	c.mu.Lock()
	c.rows = rows
	c.mu.Unlock()
	c.signal.Send()
}

func (c *counter) watch() Watch {
	return DefineWatch("counter", Command, func(context.Context, NoFields) (Live, error) {
		changed, stop := signal.Listen(&c.signal)
		return Live{Changed: changed, Stop: stop, Read: func(context.Context) (Rows, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			return Rows{List: c.rows}, nil
		}}, nil
	})
}

func row(id string, n int) Row {
	return Row{id, map[string]any{"id": id, "n": n}}
}

var testCounter counter

func testWatches() []Watch { return []Watch{testCounter.watch()} }

func start(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "pigeon-")
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "socket")
	s, err := Listen(socket, "test", nil, testRequests(), testWatches())
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- s.Serve(ctx) }()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(socket); err == nil {
			t.Error("the socket is still there after stopping")
		}
		os.RemoveAll(dir)
	})
	return socket
}

type raw struct {
	t *testing.T
	net.Conn
	lines *bufio.Reader
}

func open(t *testing.T, socket string) raw {
	t.Helper()
	c, err := net.Dial("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(10 * time.Second))
	return raw{t, c, bufio.NewReaderSize(c, 1<<16)}
}

func (r raw) say(line string) { r.Write([]byte(line + "\n")) }

func (r raw) hear() string {
	line, err := r.lines.ReadString('\n')
	if err != nil {
		return "closed"
	}
	return strings.TrimSpace(line)
}

func TestHello(t *testing.T) {
	socket := start(t)
	for _, c := range []struct{ say, want string }{
		{`{"hello":0,"version":"test"}`, `{"hello":0,"version":"test","access":"command"}`},
		{`{"hello":1,"version":"test"}`, `"kind":"not_supported"`},
		{`{"version":"test"}`, `"kind":"bad_request"`},
		{`{"hello":1,"version":"test","new":1}`, `"kind":"not_supported"`},
		{`{"hello":0,"version":"test","colour":"red"}`, `"kind":"bad_request"`},
		{`{"HELLO":0,"version":"test"}`, `"kind":"bad_request"`},
		{`{"hello":0,"version":"test","access":"panel"}`, `"kind":"bad_request"`},
		{`{"hello":0}`, `"kind":"bad_request"`},
		{`{"hello":0,"version":"test"} more`, `"kind":"bad_request"`},
		{`{"id":1,"do":"echo"}`, `"kind":"bad_request"`},
		{`hi`, `"kind":"bad_request"`},
	} {
		r := open(t, socket)
		r.say(c.say)
		got := r.hear()
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: got %s, want %s", c.say, got, c.want)
		}
		if strings.Contains(got, "error") {
			if after := r.hear(); after != "closed" {
				t.Errorf("%s: still open after the refusal, got %s", c.say, after)
			}
		}
	}
}

func TestRequests(t *testing.T) {
	r := open(t, start(t))
	r.say(`{"hello":0,"version":"test"}`)
	r.hear()
	for _, c := range []struct{ say, want string }{
		{`{"id":1,"do":"echo","word":"hi"}`, `{"id":1,"ok":{"word":"hi"}}`},
		{`{"id":2,"do":"nonsense"}`, `"kind":"unknown_request"`},
		{`{"id":3,"do":"echo","word":"hi","colour":"red"}`, `"kind":"bad_request"`},
		{`{"id":4,"do":"echo","word":7}`, `"kind":"bad_request"`},
		{`{"id":4,"do":"echo","WORD":"hi"}`, `"kind":"bad_request"`},
		{`{"id":4,"do":"echo","word":"hi","word":"ho"}`, `"kind":"bad_request"`},
		{`{"id":null,"do":"echo"}`, `"kind":"bad_request"`},
		{`{"id":5,"do":"private"}`, `"kind":"not_allowed"`},
		{`{"id":6,"do":"huge"}`, `"kind":"too_large"`},
		{`{"id":7,"do":"broken"}`, `"kind":"failed"`},
		{`{"do":"echo"}`, `"kind":"bad_request"`},
		{`{"id":"8","do":"echo"}`, `"kind":"bad_request"`},
		{`{"id":9,"do":"echo"} {}`, `"kind":"bad_request"`},
		{`null`, `"kind":"bad_request"`},
		{``, `"kind":"bad_request"`},
		{`{"id":10,"do":"echo","word":"still here"}`, `{"id":10,"ok":{"word":"still here"}}`},
	} {
		r.say(c.say)
		got := r.hear()
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: got %s, want %s", c.say, got, c.want)
		}
		if strings.Contains(got, "details") {
			t.Errorf("an inner error reached the client: %s", got)
		}
	}
}

func hello(t *testing.T) raw {
	r := open(t, start(t))
	r.say(`{"hello":0,"version":"test"}`)
	r.hear()
	return r
}

var keyPattern = regexp.MustCompile(`"key":"(\w+)"`)

func TestQuestions(t *testing.T) {
	r := hello(t)
	ask := func(request, want string) (key string) {
		t.Helper()
		r.say(request)
		got := r.hear()
		if !strings.Contains(got, want) {
			t.Fatalf("%s: got %s, want %s", request, got, want)
		}
		if m := keyPattern.FindStringSubmatch(got); m != nil {
			return m[1]
		}
		return ""
	}
	first := ask(`{"id":1,"do":"risky","word":"a"}`, "Sure?a")
	ask(`{"id":2,"do":"risky","word":"b","confirm":"`+first+`"}`, `"changed"`)
	second := ask(`{"id":3,"do":"risky","word":"a","confirm":"`+first+`"}`, "Really?a")
	ask(`{"id":4,"do":"risky","word":"a","confirm":"`+first+`"}`, `"changed"`)
	ask(`{"id":5,"do":"risky","word":"a","confirm":"`+second+`"}`, `"ok":"done"`)
	ask(`{"id":6,"do":"risky","word":"a","confirm":"`+second+`"}`, `"changed"`)
	ask(`{"id":7,"do":"risky","word":"a","confirm":"made up"}`, `"changed"`)
	ask(`{"id":8,"do":"risky","word":"a"}`, "Sure?a")
}

func TestWatching(t *testing.T) {
	testCounter.set(row("a", 1), row("b", 1))
	r := hello(t)
	expect := func(want string) {
		t.Helper()
		if got := r.hear(); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	r.say(`{"id":7,"watch":"nothing"}`)
	if got := r.hear(); !strings.Contains(got, `"unknown_request"`) {
		t.Error(got)
	}
	r.say(`{"id":8,"watch":"counter"}`)
	expect(`{"watch":8,"all":[{"id":"a","n":1},{"id":"b","n":1}]}`)
	testCounter.set(row("a", 1), row("b", 1)) // nothing to say about this one
	testCounter.set(row("c", 3), row("a", 2))
	expect(`{"watch":8,"set":[{"id":"c","n":3},{"id":"a","n":2}],"remove":["b"]}`)
	testCounter.set()
	expect(`{"watch":8,"remove":["c","a"]}`)
	r.say(`{"id":9,"watch":"counter"}`)
	expect(`{"watch":9,"all":[]}`)
}

func TestTooLongLine(t *testing.T) {
	r := open(t, start(t))
	r.say(`{"hello":0,"version":"test"}`)
	r.hear()
	go r.say(`{"id":1,"do":"echo","word":"` + strings.Repeat("x", protocol.MaxRequest) + `"}`)
	if got := r.hear(); !strings.Contains(got, `"kind":"too_large"`) {
		t.Errorf("got %s", got)
	}
	if got := r.hear(); got != "closed" {
		t.Errorf("still open, got %s", got)
	}
}

func TestLongestLineIsAccepted(t *testing.T) {
	r := open(t, start(t))
	r.say(`{"hello":0,"version":"test"}`)
	r.hear()
	line := `{"id":1,"do":"nonsense","word":""}`
	line = strings.Replace(line, `""`, `"`+strings.Repeat("x", protocol.MaxRequest-len(line))+`"`, 1)
	go r.say(line)
	if got := r.hear(); !strings.Contains(got, `"kind":"unknown_request"`) {
		t.Errorf("got %s", got)
	}
}

// A client that connects at the last moment must not keep the socket in place.
func TestStoppingRemovesTheSocket(t *testing.T) {
	for range 50 {
		socket := filepath.Join(t.TempDir(), "s")
		s, err := Listen(socket, "test", nil, testRequests(), testWatches())
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithCancel(context.Background())
		go func() {
			for ctx.Err() == nil {
				if c, err := net.Dial("unix", socket); err == nil {
					c.Close()
				}
			}
		}()
		time.AfterFunc(2*time.Millisecond, stop)
		if err := s.Serve(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(socket); err == nil {
			t.Fatal("the socket is still there after stopping")
		}
	}
}

func TestSocketIsPrivateAndReplaced(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "socket")
	// What a crash leaves behind.
	old, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	old.SetUnlinkOnClose(false)
	old.Close()

	s, err := Listen(socket, "test", nil, testRequests(), testWatches())
	if err != nil {
		t.Fatal(err)
	}
	defer s.listener.Close()
	info, err := os.Stat(socket)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("the socket has mode %o", info.Mode().Perm())
	}
}

func TestAccessLevelIsRequired(t *testing.T) {
	nothing := func(context.Context, NoFields) (any, error) { return nil, nil }
	if _, err := table([]Request{Define("forgotten", 0, nothing)}); err == nil {
		t.Error("a request without an access level was accepted")
	}
	if _, err := table([]Request{Define("a", Command, nothing), Define("a", All, nothing)}); err == nil {
		t.Error("two requests with one name were accepted")
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"id":1,"do":"echo","word":"hi"}`))
	f.Add([]byte(`{"id":1e3,"do":null}`))
	f.Fuzz(func(t *testing.T, line []byte) {
		e, err := parse(line)
		if err == nil && ((e.do == "") == (e.watch == "") || !json.Valid(e.fields)) {
			t.Errorf("accepted %q", line)
		}
	})
}

// A watch with the id of a running one replaces it, and the old one is gone.
func TestWatchReplaced(t *testing.T) {
	r := hello(t)
	testCounter.set(row("a", 1))
	for range maxWatches + 5 {
		r.say(`{"id":1,"watch":"counter"}`)
		if got := r.hear(); !strings.Contains(got, `"all"`) {
			t.Fatalf("got %s", got)
		}
	}
	testCounter.set(row("a", 2))
	r.say(`{"id":2,"do":"echo","word":"after"}`)
	got := []string{r.hear(), r.hear()}
	slices.Sort(got)
	if !strings.Contains(got[0], `"word":"after"`) && !strings.Contains(got[1], `"word":"after"`) {
		t.Errorf("got %q", got)
	}
	// One change is told once, not once for each watch that was asked for.
	r.SetDeadline(time.Now().Add(300 * time.Millisecond))
	if got := r.hear(); got != "closed" {
		t.Errorf("another line: %s", got)
	}
}

// Only the process that the daemon names gets the panel's access.
func TestPanelAccess(t *testing.T) {
	for _, is := range []bool{true, false} {
		socket := filepath.Join(t.TempDir(), "socket")
		s, err := Listen(socket, "test", func(pid int) bool { return is && pid == os.Getpid() },
			[]Request{Define("panel.only", Panel, func(context.Context, NoFields) (any, error) { return nil, nil })}, nil)
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan error)
		go func() { done <- s.Serve(ctx) }()
		r := open(t, socket)
		r.say(`{"hello":0,"version":"test"}`)
		level, answer := `"access":"command"`, `"kind":"not_allowed"`
		if is {
			level, answer = `"access":"panel"`, `"ok"`
		}
		if got := r.hear(); !strings.Contains(got, level) {
			t.Errorf("panel %v: %s", is, got)
		}
		r.say(`{"id":1,"do":"panel.only"}`)
		if got := r.hear(); !strings.Contains(got, answer) {
			t.Errorf("panel %v: %s", is, got)
		}
		stop()
		<-done
	}
}
