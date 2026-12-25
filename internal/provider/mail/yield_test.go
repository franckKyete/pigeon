// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package mail

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// kept is a sink that remembers the first message.
type kept struct {
	mu    sync.Mutex
	first provider.MessageID
}

func (k *kept) Apply(_ context.Context, b provider.Batch) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.first == "" && len(b.Messages) > 0 {
		k.first = b.Messages[0].ID
	}
	return nil
}
func (*kept) Status(provider.Status, error)                     {}
func (*kept) Since() time.Time                                  { return time.Time{} }
func (*kept) Stored(context.Context) ([]provider.Stored, error) { return nil, nil }

func (k *kept) message() provider.MessageID {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.first
}

// A text that is asked for while connections that sync sign in, such as Gmail's
// second one, waits for that and isn't called unavailable.
func TestTextWaitsForTheSignInsOfSyncing(t *testing.T) {
	cert := testkit.NewAuthority(t).Issue()
	dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
	smtp := testkit.StartSendingServer(t, &cert)
	box := dovecot.Mailbox(t, "yield")
	box.Put("INBOX", testkit.Mail{Body: "the words"})
	receiver, err := receiving.parse(dovecot.TLS)
	if err != nil {
		t.Fatal(err)
	}
	sender, err := sending.parse(smtp.TLS)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Open(provider.Settings{
		provider.SettingAddress: box.Address, settingPassword: testkit.Password,
		settingReceiving: dovecot.TLS, settingReceivingAccepted: noEncryption(receiver),
		settingSending: smtp.TLS, settingSendingAccepted: noEncryption(sender),
	}, Kind{Name: "imap"})
	if err != nil {
		t.Fatal(err)
	}
	sink := &kept{}
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		a.Sync(ctx, nil, sink)
	}()
	defer func() {
		stop()
		<-ended
	}()
	testkit.Eventually(t, "the message is stored", func() bool { return sink.message() != "" })

	// One of them signs in, the text's own connection waits for its turn, and
	// another one of them queues up behind it.
	signing, done := make(chan struct{}), make(chan struct{})
	go a.gate.signIn(ctx, func() error {
		close(signing)
		<-done
		return nil
	})
	<-signing
	time.AfterFunc(300*time.Millisecond, func() {
		go a.gate.signIn(ctx, func() error { return nil })
		time.AfterFunc(100*time.Millisecond, func() { close(done) })
	})
	body, err := a.Body(t.Context(), sink.message())
	if err != nil || body.Text != "the words" {
		t.Errorf("got %q, %v", body.Text, err)
	}
}

// Its own sign-in that was stopped for one of those counts as making way, and
// one that is done isn't stopped afterwards.
func TestSignInThatMakesWay(t *testing.T) {
	for _, sent := range []bool{false, true} {
		g := newGate()
		started, stopped, answer := make(chan struct{}), make(chan struct{}), make(chan struct{})
		result := make(chan error)
		var stops sync.Once
		go func() {
			result <- g.signInBehind(context.Background(), func() { stops.Do(func() { close(stopped) }) }, func(sending func() error) error {
				if sent {
					sending()
				}
				close(started)
				select {
				case <-stopped:
					return context.Canceled
				case <-answer:
					return nil
				}
			})
		}()
		<-started
		if sent {
			time.AfterFunc(100*time.Millisecond, func() { close(answer) })
		}
		if err := g.signIn(t.Context(), func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		err := <-result
		if !sent && !errors.Is(err, errYield) {
			t.Errorf("a stopped sign-in gives %v", err)
		}
		if sent {
			select {
			case <-stopped:
				t.Error("a sign-in that was done is stopped, which ends its connection")
			default:
			}
			if err != nil {
				t.Error(err)
			}
		}
	}
}
