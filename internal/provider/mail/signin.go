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

	"github.com/franckKyete/pigeon/internal/provider"
)

// signInReceiving signs in over IMAP. The client is ready to use. This is the only
// place that makes one, so the guard is below all of them.
func signInReceiving(conn net.Conn, s Server, user, password string, options *imapclient.Options) (*imapclient.Client, error) {
	c := imapclient.New(&guard{Conn: conn}, options)
	if err := c.WaitGreeting(); err != nil {
		return nil, imapProblem(s, err)
	}
	caps := c.Caps()
	var err error
	switch {
	case caps.Has(imap.AuthCap(sasl.Plain)):
		err = c.Authenticate(sasl.NewPlainClient("", user, password))
	case caps.Has(imap.CapLoginDisabled):
		return nil, noPasswords(s)
	default:
		err = c.Login(user, password).Wait()
	}
	if err != nil {
		return nil, imapProblem(s, err)
	}
	return c, nil
}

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

func imapProblem(s Server, err error) error {
	var answer *imap.Error
	if !errors.As(err, &answer) || answer.Type != imap.StatusResponseTypeNo || passing[answer.Code] {
		f := unreachable(s, err).(*provider.Failure)
		if answer != nil {
			f.Text, f.Server = fmt.Sprintf("%s has a problem", s.Host), answer.Text
		}
		return f
	}
	return refused(s, answer.Text)
}

func refused(s Server, words string) error {
	return &provider.Failure{
		Err:    provider.ErrSignIn,
		Text:   fmt.Sprintf("%s refused the user name or the password", s.Host),
		Server: words,
	}
}

// signInSending signs in over SMTP and leaves again. Nothing is sent.
func signInSending(conn net.Conn, s Server, user, password string) error {
	c := smtp.NewClient(conn)
	defer c.Close()
	if err := c.Hello("localhost"); err != nil {
		return smtpProblem(s, err)
	}
	var way sasl.Client
	switch {
	case c.SupportsAuth(sasl.Plain):
		way = sasl.NewPlainClient("", user, password)
	case c.SupportsAuth(sasl.Login):
		way = sasl.NewLoginClient(user, password)
	default:
		return noPasswords(s)
	}
	if err := c.Auth(way); err != nil {
		var answer *smtp.SMTPError
		if errors.As(err, &answer) && (answer.Code == 535 || answer.Code == 534) {
			return refused(s, answer.Message)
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

// Check signs in on both servers, and hands the receiving one to look before it
// leaves. Everything that isn't safe is asked about in one question.
func Check(ctx context.Context, set provider.Settings, look func(*imapclient.Client) error) error {
	ctx, cancel := context.WithTimeout(ctx, checkTime)
	defer cancel()
	a, err := readAccount(set)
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
	if err := question(inErr, outErr); err != nil {
		return err
	}
	c, err := signInReceiving(in, a.receiving, a.user, a.password, nil)
	if err != nil {
		return err
	}
	if err := look(c); err != nil {
		return err
	}
	c.Logout()
	return signInSending(out, a.sending, a.user, a.password)
}

// question joins what the user has to accept about both servers. Another
// problem comes first, as accepting wouldn't help then.
func question(in, out error) error {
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
	return &q
}
