// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/franckKyete/pigeon/internal/logs"
	"github.com/franckKyete/pigeon/internal/provider"
)

// signInReceiving signs in over IMAP. The client is ready to use. This is the only
// place that makes one, so the guard is below all of them.
// sending is called just before the password goes out, and can still stop that.
func signInReceiving(conn net.Conn, a account, options *imapclient.Options, sending func() error) (*imapclient.Client, error) {
	c := imapclient.New(&guard{Conn: &bounded{Conn: conn}}, options)
	if err := c.WaitGreeting(); err != nil {
		return nil, imapProblem(a, err)
	}
	caps := c.Caps()
	if caps == nil {
		return nil, unreachable(a.receiving, errNoCaps)
	}
	// A server that turns out to be another kind isn't given the password yet.
	if kind := kindOf(caps); kind != Ordinary && kind != a.kind.Name {
		return nil, &otherKind{kind}
	}
	if sending != nil {
		if err := sending(); err != nil {
			return nil, err
		}
	}
	var err error
	switch {
	case caps.Has(imap.AuthCap(sasl.Plain)):
		err = c.Authenticate(sasl.NewPlainClient("", a.user, a.password))
	case caps.Has(imap.CapLoginDisabled):
		return nil, noPasswords(a.receiving)
	default:
		err = c.Login(a.user, a.password).Wait()
	}
	if err != nil {
		return nil, imapProblem(a, err)
	}
	return c, nil
}

// errNoCaps means that a server doesn't say what it can do, so nobody knows
// whether it may get the password.
var errNoCaps = logs.Known(errors.New("the server didn't say what it can do"))

// passing lists the answers that say nothing about the password.
var passing = map[imap.ResponseCode]bool{
	imap.ResponseCodeUnavailable: true,
	imap.ResponseCodeInUse:       true,
	imap.ResponseCodeLimit:       true,
	imap.ResponseCodeServerBug:   true,

	imap.ResponseCodeContactAdmin:    true,
	imap.ResponseCodePrivacyRequired: true,
}

func noPasswords(s Server) error {
	return &provider.Failure{Err: provider.ErrSettings, Text: fmt.Sprintf("%s doesn't offer to sign in with a password", s.Host)}
}

func imapProblem(a account, err error) error {
	s := a.receiving
	var answer *imap.Error
	if !errors.As(err, &answer) || answer.Type != imap.StatusResponseTypeNo || passing[answer.Code] ||
		a.kind.Passing != nil && a.kind.Passing(answer.Text) {
		f := unreachable(s, err).(*provider.Failure)
		if answer != nil {
			f.Text, f.Server = fmt.Sprintf("%s has a problem", s.Host), answer.Text
		}
		return f
	}
	return refused(a, s, answer.Text)
}

func refused(a account, s Server, words string) error {
	return &provider.Failure{
		Err:    provider.ErrSignIn,
		Text:   a.kind.explain(fmt.Sprintf("%s refused the user name or the password", s.Host)),
		Server: words,
	}
}

// signInSending signs in over SMTP and leaves again. Nothing is sent.
func signInSending(conn net.Conn, a account) error {
	s := a.sending
	c := smtp.NewClient(conn)
	defer c.Close()
	if err := c.Hello("localhost"); err != nil {
		return smtpProblem(s, err)
	}
	var way sasl.Client
	switch {
	case c.SupportsAuth(sasl.Plain):
		way = sasl.NewPlainClient("", a.user, a.password)
	case c.SupportsAuth(sasl.Login):
		way = sasl.NewLoginClient(a.user, a.password)
	default:
		return noPasswords(s)
	}
	if err := c.Auth(way); err != nil {
		var answer *smtp.SMTPError
		if errors.As(err, &answer) && (answer.Code == 535 || answer.Code == 534) {
			return refused(a, s, answer.Message)
		}
		return smtpProblem(s, err)
	}
	c.Quit()
	return nil
}

func smtpProblem(s Server, err error) error {
	var answer *smtp.SMTPError
	if !errors.As(err, &answer) {
		return unreachable(s, err)
	}
	f := unreachable(s, err).(*provider.Failure)
	f.Text, f.Server = fmt.Sprintf("%s has a problem", s.Host), answer.Message
	return f
}

// checkTime is how long testing an account may take in all.
const checkTime = 40 * time.Second

// otherKind means that a server belongs to another provider.
type otherKind struct{ name string }

func (e *otherKind) Error() string { return "the server belongs to " + e.name }

// Check signs in on both servers and returns the name of the provider that fits.
// Everything that isn't safe is asked about in one question.
func Check(ctx context.Context, set provider.Settings, kind Kind) (string, error) {
	err := check(ctx, set, kind, func(c *imapclient.Client) error {
		if name := kindOf(c.Caps()); name != kind.Name {
			return &otherKind{name}
		}
		return nil
	})
	var other *otherKind
	switch {
	case errors.As(err, &other):
		return other.name, nil
	case err != nil:
		return "", err
	}
	return kind.Name, nil
}

// check hands the receiving server to look before it leaves.
func check(ctx context.Context, set provider.Settings, kind Kind, look func(*imapclient.Client) error) error {
	ctx, cancel := context.WithTimeout(ctx, checkTime)
	defer cancel()
	a, err := readAccount(set, kind)
	if err != nil {
		return err
	}
	in, inErr := receiving.connect(ctx, a.receiving, a.receivingAccepted)
	if inErr == nil {
		defer in.Close()
		defer context.AfterFunc(ctx, func() { in.Close() })()
	}
	out, outErr := sending.connect(ctx, a.sending, a.sendingAccepted)
	if outErr == nil {
		defer out.Close()
		defer context.AfterFunc(ctx, func() { out.Close() })()
	}
	if err := question(kind, inErr, outErr); err != nil {
		return err
	}
	c, err := signInReceiving(in, a, nil, nil)
	if err != nil {
		return err
	}
	if err := look(c); err != nil {
		return err
	}
	c.Logout()
	return signInSending(out, a)
}

// question joins what the user has to accept about both servers. Another
// problem comes first, as accepting wouldn't help then.
func question(kind Kind, in, out error) error {
	q := provider.NeedsYes{Yes: "Use it anyway", Accept: provider.Settings{}}
	for _, side := range []struct {
		err error
		key string
	}{{in, settingReceivingAccepted}, {out, settingSendingAccepted}} {
		var u *unsafe
		if side.err == nil {
			continue
		}
		if !errors.As(side.err, &u) {
			return side.err
		}
		if q.Question != "" {
			q.Question += "\n"
		}
		q.Question += u.question
		q.Accept[side.key] = u.accept
	}
	if q.Question == "" {
		return nil
	}
	if kind.AlwaysEncrypted {
		return &provider.Failure{Err: provider.ErrOffline, Text: q.Question + " This can't be allowed for this service."}
	}
	return &q
}
