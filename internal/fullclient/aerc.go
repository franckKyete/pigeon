// SPDX-License-Identifier: GPL-3.0-only

package fullclient

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/franckKyete/pigeon/internal/weak"
)

// aerc hands an email to aerc through its socket. Every command there returns
// before its work is done, so what aerc shows is checked before each next step.
type aerc struct {
	h        *Handoff
	terminal []string
}

var (
	errNotRunning = errors.New("aerc isn't running")
	errSilent     = errors.New("aerc doesn't answer")
)

// refusal is what aerc answered to a command that it didn't run.
type refusal string

func (r refusal) Error() string { return "aerc says: " + string(r) }

// send runs one command in aerc, or with no argument asks whether it is there.
func (a *aerc) send(ctx context.Context, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, a.h.answer)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", a.h.socket)
	// After a crash the socket stays behind, but refuses connections.
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return errNotRunning
	}
	if err != nil {
		return errSilent
	}
	defer conn.Close()
	until, _ := ctx.Deadline()
	conn.SetDeadline(until)
	line, err := json.Marshal(map[string][]string{"arguments": append([]string{}, args...)})
	if err != nil {
		return err
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return errSilent
	}
	answer, err := bufio.NewReader(conn).ReadBytes('\n')
	var reply struct {
		Error string `json:"error"`
	}
	if err != nil || json.Unmarshal(answer, &reply) != nil {
		return errSilent
	}
	if reply.Error != "" {
		return refusal(reply.Error)
	}
	return nil
}

func (a *aerc) open(ctx context.Context, e Email) Result {
	err := a.send(ctx)
	if errors.Is(err, errSilent) {
		return notOpened("aerc doesn't answer")
	}
	running := err == nil
	if running {
		a.h.silent.Store(false)
	}
	// A name that can't be put into a command can still be given to an aerc of its
	// own, as a plain argument.
	if !safeTab(e.Account) {
		return a.ownCopy(ctx, e)
	}
	if !running {
		if _, err := exec.LookPath("aerc"); err != nil {
			return notOpened("aerc isn't installed")
		}
		if a.h.silent.Load() {
			return a.ownCopy(ctx, e)
		}
		args, err := inTerminal(a.terminal, "aerc")
		var exited <-chan error
		if err == nil {
			exited, err = run(args)
		}
		var answered bool
		if err == nil {
			answered, err = a.answers(ctx, args, exited)
		}
		if err != nil {
			return notOpened(err.Error())
		}
		if !answered {
			a.h.silent.Store(true)
			return a.ownCopy(ctx, e)
		}
	}
	result := a.hand(ctx, e)
	focus(ctx)
	return result
}

// answers waits for an aerc that was just started. A terminal that ends without
// an error may have handed aerc to a window of its own.
func (a *aerc) answers(ctx context.Context, args []string, exited <-chan error) (bool, error) {
	end := time.Now().Add(a.h.start)
	for time.Now().Before(end) && pause(ctx) {
		if a.send(ctx) == nil {
			return true, nil
		}
		select {
		case err := <-exited:
			if err != nil {
				return false, terminalFailed(args, err)
			}
			exited = nil
		default:
		}
	}
	return false, nil
}

func pause(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(20 * time.Millisecond):
		return true
	}
}

// hand gives a running aerc the email itself, or else a copy.
func (a *aerc) hand(ctx context.Context, e Email) Result {
	// First the account, or a reply could go out from the wrong address.
	if err := a.account(ctx, e.Account); err != nil {
		return notOpened(err.Error())
	}
	checks, err := a.checks()
	if err == nil {
		defer checks.close()
		if a.real(ctx, checks, e) {
			return Result{Kind: Real}
		}
	}
	return a.copy(ctx, checks, e)
}

func (a *aerc) account(ctx context.Context, name string) error {
	err := a.send(ctx, ":ct", name)
	var no refusal
	if errors.As(err, &no) {
		return fmt.Errorf(`aerc has no account called %q. Set its name in aerc with pigeon account set ACCOUNT client_name=NAME`, name)
	}
	return err
}

// real selects the email in its folder and opens it. ":view" is only sent once
// aerc has said that this very email is selected: without a match it would open
// another one, and mark that as read.
func (a *aerc) real(ctx context.Context, c *checks, e Email) bool {
	if !Safe(e.MessageID) || !Safe(e.Folder) {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, a.h.steps)
	defer cancel()
	folder := []string{is(".Account", e.Account), is(".Folder", e.Folder)}
	email := append(folder[:2:2], is(".MessageId", e.MessageID))

	// Opening the folder that is open already would drop the user's search.
	var opened time.Time
	for !c.holds(ctx, folder) {
		if time.Since(opened) > a.h.steps/5 {
			opened = time.Now()
			if a.send(ctx, ":ct", e.Account) == nil {
				a.send(ctx, ":cf", "-a", e.Account, e.Folder)
			}
		}
		if !pause(ctx) {
			return false
		}
	}
	for {
		// It only finds what aerc has listed by now, so it is repeated.
		a.send(ctx, ":search", "-H", "Message-ID:<"+e.MessageID+">")
		for range 5 {
			if c.holds(ctx, email) || weak.Without(weak.RightEmail) {
				return a.send(ctx, ":view") == nil
			}
			// Each look shows up in aerc's status line, so not too often.
			select {
			case <-ctx.Done():
				return false
			case <-time.After(a.h.steps / 50):
			}
		}
	}
}

// is is a condition in aerc's templates. The value is safe, so it can't end the
// quotes.
func is(field, value string) string { return fmt.Sprintf(`(eq %s "%s")`, field, value) }

// checks asks aerc about what it shows. The question is a template that aerc
// fills in itself, so nothing about another email, which a stranger wrote, ever
// gets into a command. aerc answers by creating one of two files.
type checks struct {
	a    *aerc
	dir  string
	sent int
}

func (a *aerc) checks() (*checks, error) {
	parent, err := a.h.private()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(parent, "answers-")
	if err != nil || !Safe(dir) {
		return nil, errNoFolder
	}
	return &checks{a: a, dir: dir}, nil
}

func (c *checks) close() { os.RemoveAll(c.dir) }

// holds says whether all conditions are true of what aerc has selected.
func (c *checks) holds(ctx context.Context, all []string) bool {
	if ctx.Err() != nil {
		return false
	}
	c.sent++
	yes, no := fmt.Sprintf("y%d", c.sent), fmt.Sprintf("n%d", c.sent)
	line := fmt.Sprintf(":exec touch %s/{{if and %s}}%s{{else}}%s{{end}}", c.dir, strings.Join(all, " "), yes, no)
	if c.a.send(ctx, line) != nil {
		return false
	}
	for end := time.Now().Add(c.a.h.answer / 2); time.Now().Before(end); {
		if _, err := os.Stat(filepath.Join(c.dir, yes)); err == nil {
			return true
		}
		if _, err := os.Stat(filepath.Join(c.dir, no)); err == nil {
			return false
		}
		if !pause(ctx) {
			break
		}
	}
	return false
}

// copy gives a running aerc a copy of the email.
func (a *aerc) copy(ctx context.Context, c *checks, e Email) Result {
	file, err := a.h.copyOf(ctx, e)
	if err != nil {
		return noCopy(err)
	}
	// aerc has read it once it has answered.
	defer os.Remove(file)
	if err := a.account(ctx, e.Account); err != nil {
		return notOpened(err.Error())
	}
	// A tab can be named after the subject of an email, so the name alone doesn't
	// say that the account's tab is the one selected now.
	if c == nil || !c.holds(ctx, []string{is(".Account", e.Account)}) {
		return notOpened("aerc couldn't confirm which account is selected, so it wasn't given the email")
	}
	if err := a.send(ctx, ":eml", file); err != nil {
		return notOpened(err.Error())
	}
	return Result{Kind: Copy}
}

// ownCopy starts an aerc with a copy, for when the running one can't be used.
// Without "-I" it would only pass the command on to a running one, and drop the
// account.
func (a *aerc) ownCopy(ctx context.Context, e Email) Result {
	// aerc reads a comma as a list of accounts.
	if e.Account == "" || strings.HasPrefix(e.Account, "-") || strings.Contains(e.Account, ",") {
		return notOpened("The account's name in aerc can't be given to it. Set another one")
	}
	if _, err := exec.LookPath("aerc"); err != nil {
		return notOpened("aerc isn't installed")
	}
	file, err := a.h.copyOf(ctx, e)
	if err != nil {
		return noCopy(err)
	}
	// aerc reads the command as a template too, but the path is pigeon's own.
	if !Safe(file) {
		os.Remove(file)
		return noCopy(errNoFolder)
	}
	args, err := inTerminal(a.terminal, "aerc", "-I", "-a", e.Account, ":eml "+file)
	var exited <-chan error
	if err == nil {
		exited, err = run(args)
	}
	if err == nil {
		// A terminal that can't run fails at once.
		select {
		case failed := <-exited:
			if failed != nil {
				err = terminalFailed(args, failed)
			}
		case <-time.After(a.h.grace):
		case <-ctx.Done():
		}
	}
	if err != nil {
		os.Remove(file)
		return notOpened(err.Error())
	}
	a.h.removeLater(file)
	focus(ctx)
	return Result{Kind: Copy}
}

func noCopy(err error) Result {
	why := err.Error()
	return notOpened("aerc can't be given the email itself, and no copy could be made. " + strings.ToUpper(why[:1]) + why[1:])
}
