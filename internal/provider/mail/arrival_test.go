// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package mail

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/provider"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// eager is a sink that asks for each new text as soon as it is handed the
// message, as the core may as soon as it has stored it.
type eager struct {
	a     *Account
	mu    sync.Mutex
	texts []string
	errs  []error
}

func (e *eager) Apply(ctx context.Context, b provider.Batch) error {
	for _, m := range b.Messages {
		body, err := e.a.Body(ctx, m.ID)
		e.mu.Lock()
		e.texts, e.errs = append(e.texts, body.Text), append(e.errs, err)
		e.mu.Unlock()
	}
	return nil
}
func (*eager) Status(provider.Status, error)                     {}
func (*eager) Since() time.Time                                  { return time.Time{} }
func (*eager) Stored(context.Context) ([]provider.Stored, error) { return nil, nil }

func (e *eager) asked() ([]string, []error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.texts, e.errs
}

// The text of a message can be fetched as soon as the core has the message, also
// while the call that hands it over hasn't returned.
func TestTextOfAMessageThatIsBeingStored(t *testing.T) {
	cert := testkit.NewAuthority(t).Issue()
	dovecot := testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert})
	smtp := testkit.StartSendingServer(t, &cert)
	box := dovecot.Mailbox(t, "arrival")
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
	sink := &eager{a: a}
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
	testkit.Eventually(t, "the message is handed over", func() bool { texts, _ := sink.asked(); return len(texts) > 0 })
	texts, errs := sink.asked()
	if errs[0] != nil || texts[0] != "the words" {
		t.Errorf("got %q, %v", texts[0], errs[0])
	}
}
