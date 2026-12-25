// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/franckKyete/pigeon/internal/crashstep"
	"github.com/franckKyete/pigeon/internal/testkit"
)

// mailServers are a receiving and a sending server that the computer trusts.
type mailServers struct {
	dovecot *testkit.Dovecot
	smtp    *testkit.SendingServer
	cert    testkit.Certificate
}

func servers(t *testing.T, c *testkit.Computer) mailServers {
	t.Helper()
	authority := testkit.NewAuthority(t)
	c.Setenv("SSL_CERT_FILE", authority.File)
	cert := authority.Issue()
	return mailServers{testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: cert}), testkit.StartSendingServer(t, &cert), cert}
}

func address(user string) string { return testkit.Marker(user) + "@mail.example" }

// arguments are what pigeon account add needs besides the password.
func (m mailServers) arguments(user string) []string {
	return []string{
		"account", "add", "address=" + address(user), "receiving=" + m.dovecot.TLS, "sending=" + m.smtp.TLS,
		"user=" + address(user), "sender=" + testkit.Marker("sender"), "name=" + testkit.Marker(user),
	}
}

func (m mailServers) add(t *testing.T, c *testkit.Computer, user string) {
	t.Helper()
	want(t, c.PigeonWithInput(testkit.Password+"\n", m.arguments(user)...), 0, "Added "+testkit.Marker(user))
}

type listed struct {
	ID, Name, Address, Provider string
	Main                        bool
	Settings                    map[string]string
}

func listAccounts(t *testing.T, c *testkit.Computer) []listed {
	t.Helper()
	r := c.Pigeon("account", "list", "--json")
	var all []listed
	if err := json.Unmarshal([]byte(r.Out), &all); err != nil {
		t.Fatalf("%v:\n%s%s", err, r.Out, r.Err)
	}
	if strings.Contains(r.Out, testkit.Password) {
		t.Error("the list contains a password")
	}
	return all
}

func TestAccounts(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	m := servers(t, c)
	want(t, c.Pigeon("account", "list"), 3)
	d := c.Start()
	ready(t, c)
	want(t, c.Pigeon("account", "list"), 0, "No account yet")

	m.add(t, c, "first")
	m.add(t, c, "second")
	m.add(t, c, "third")
	if n := m.smtp.Mails(); n != 0 {
		t.Errorf("%d mails were sent", n)
	}
	list := listAccounts(t, c)
	if len(list) != 3 || !list[0].Main || list[1].Main || list[2].Main || list[1].Address != address("second") || list[0].Provider != "imap" {
		t.Fatalf("%+v", list)
	}
	labels := strings.Join(c.Keyring.Labels(), "\n")
	if testkit.HasMarker([]byte(labels)) || !strings.Contains(labels, "password of account "+list[0].ID) {
		t.Errorf("entries in the keyring:\n%s", labels)
	}

	t.Log("wrong use")
	want(t, c.Pigeon("account"), 2)
	want(t, c.Pigeon("account", "add", "password=x"), 2, "Other programs can see arguments")
	want(t, c.Pigeon("account", "set", "nobody", "password=x"), 2, "Other programs can see arguments")
	want(t, c.Pigeon("account", "add", "address=nonsense"), 1, "isn't an email address")
	want(t, c.Pigeon("account", "main", "nobody"), 1, "no such account")
	want(t, c.PigeonWithInput(testkit.Password, m.arguments("first")...), 1, "already has an account with this address")
	want(t, c.PigeonWithInput("wrong\n", m.arguments("fourth")...), 4, "refused the user name or the password")
	want(t, c.PigeonWithInput("", m.arguments("fourth")...), 1, "ended too early")
	if n := len(listAccounts(t, c)); n != 3 {
		t.Errorf("%d accounts", n)
	}

	t.Log("changes")
	want(t, c.Pigeon("account", "set", address("second"), "name="+testkit.Marker("work")), 0)
	want(t, c.Pigeon("account", "set", list[1].ID, "name="+testkit.Marker("first")), 1, "already has this name")
	want(t, c.Pigeon("account", "set", list[1].ID, "address="+address("other")), 1, "can't be changed")
	want(t, c.Pigeon("account", "set", list[1].ID, "colour=red"), 1, "no setting called")
	want(t, c.PigeonWithInput("wrong\n", "account", "set", list[1].ID, "password"), 4, "refused")
	want(t, c.PigeonWithInput(testkit.Password+"\n", "account", "set", list[1].ID, "password"), 0, "Changed")
	want(t, c.Pigeon("account", "main", testkit.Marker("WORK")), 0)
	list = listAccounts(t, c)
	if list[0].Main || !list[1].Main || list[1].Name != testkit.Marker("work") {
		t.Errorf("%+v", list)
	}

	t.Log("after a restart")
	d.Stop()
	c.Start()
	ready(t, c)
	if again := listAccounts(t, c); len(again) != 3 || !again[1].Main {
		t.Errorf("%+v", again)
	}

	t.Log("removing")
	want(t, c.Pigeon("account", "remove", list[1].ID), 4, "Remove "+testkit.Marker("work")+"?", "Nothing changes on the server")
	want(t, c.Pigeon("account", "remove", list[1].ID, "--yes"), 0)
	left := listAccounts(t, c)
	if len(left) != 2 || !left[0].Main || left[1].Main {
		t.Errorf("the next account isn't the main one: %+v", left)
	}
	if strings.Contains(strings.Join(c.Keyring.Labels(), "\n"), "account "+list[1].ID) {
		t.Error("the password of a removed account is still in the keyring")
	}
}

func TestAccountInTerminal(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	m := servers(t, c)
	c.Start()
	ready(t, c)
	screen, code := c.PigeonInTerminal([]testkit.Answer{
		{When: "User name", Type: ""}, // the address is suggested
		{When: "Password", Type: testkit.Password},
		{When: "Your name", Type: ""},
		{When: "Name of the account", Type: testkit.Marker("typed")},
	}, "account", "add", "address="+address("typed"), "receiving="+m.dovecot.TLS, "sending="+m.smtp.TLS)
	if code != 0 || strings.Contains(screen, testkit.Password) {
		t.Errorf("exit code %d, on the screen:\n%s", code, screen)
	}
	if list := listAccounts(t, c); len(list) != 1 || list[0].Settings["user"] != address("typed") {
		t.Errorf("%+v", list)
	}
	if _, code := c.PigeonInTerminal([]testkit.Answer{{When: "[y/N]", Type: ""}}, "account", "remove", testkit.Marker("typed")); code != 4 {
		t.Errorf("exit code %d after no", code)
	}
	if _, code := c.PigeonInTerminal([]testkit.Answer{{When: "[y/N]", Type: "y"}}, "account", "remove", testkit.Marker("typed")); code != 0 {
		t.Errorf("exit code %d after yes", code)
	}
	if list := listAccounts(t, c); len(list) != 0 {
		t.Errorf("%+v", list)
	}
}

func TestUnsafeServer(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	self := testkit.SelfSigned(t)
	m := mailServers{testkit.StartDovecot(t, testkit.DovecotOptions{Certificate: self}), testkit.StartSendingServer(t, &self), self}
	c.Start()
	ready(t, c)
	want(t, c.PigeonWithInput(testkit.Password, m.arguments("unsafe")...), 4, "can't be verified", "fingerprint", "--yes")
	if m.smtp.SignIns() != 0 || m.dovecot.SignInTries() != 0 {
		t.Error("the password was sent before the user agreed")
	}
	skipping := append(m.arguments("unsafe"), "accepted_receiving="+m.dovecot.TLS+" none", "accepted_sending="+m.smtp.TLS+" none")
	want(t, c.PigeonWithInput(testkit.Password, skipping...), 1, "Pigeon asks before")
	want(t, c.PigeonWithInput(testkit.Password, append(m.arguments("unsafe"), "--yes")...), 0)
	// The yes is remembered.
	want(t, c.PigeonWithInput(testkit.Password, "account", "set", address("unsafe"), "password"), 0)
}

func TestCrashWhileManagingAccounts(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	m := servers(t, c)
	d := c.Start()
	ready(t, c)
	m.add(t, c, "kept")
	d.Stop()

	try := func(step crashstep.Step, act func()) {
		t.Helper()
		d := c.LaunchCrashing(step, "0")
		ready(t, c)
		act()
		if code := d.Wait(); code != -1 {
			t.Fatalf("pigeond didn't crash at %q but ended with %d", step, code)
		}
		d = c.Start()
		ready(t, c)
		if list := listAccounts(t, c); len(list) != 1 || list[0].Address != address("kept") || !list[0].Main {
			t.Errorf("after %q: %+v", step, list)
		}
		if labels := c.Keyring.Labels(); len(labels) != 2 { // the database key and one password
			t.Errorf("after %q: entries in the keyring: %v", step, labels)
		}
		d.Stop()
	}
	for _, step := range crashstep.AddAccount {
		try(step, func() { c.PigeonWithInput(testkit.Password, m.arguments("lost")...) })
	}
	for _, step := range crashstep.RemoveAccount {
		d := c.Start()
		ready(t, c)
		m.add(t, c, "removed")
		d.Stop()
		try(step, func() { c.Pigeon("account", "remove", address("removed"), "--yes") })
	}
}

func TestLossIsForgottenWithANewAccount(t *testing.T) {
	t.Parallel()
	c := testkit.NewComputer(t)
	m := servers(t, c)
	d := c.Start()
	ready(t, c)
	d.Stop()
	c.Keyring.Forget()
	c.Start()
	testkit.Eventually(t, "pigeon notices the loss", func() bool { return contains(c.Pigeon("status").Out, "set aside") })
	m.add(t, c, "again")
	ready(t, c)
}
