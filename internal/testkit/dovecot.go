// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"bytes"
	"cmp"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"text/template"
	"time"
)

// Password opens every mailbox on the test servers.
const Password = stem + "password"

// Dovecot is a real mail server for one test. Every user name exists, and gets a
// mailbox of its own.
type Dovecot struct {
	// TLS starts encrypted, Plain doesn't and offers to upgrade.
	TLS, Plain string // host:port

	dir string
}

// DovecotOptions change how the server behaves.
type DovecotOptions struct {
	// Certificate is needed unless NoTLS is set.
	Certificate Certificate
	NoTLS       bool
	// Hide keeps the server from announcing features, like one that doesn't have
	// them.
	Hide []string
	// Gmail gives the folders Gmail's names and marks.
	Gmail bool
	// Password opens the mailboxes instead of the usual one.
	Password string
}

var dovecotConfig = template.Must(template.New("").Parse(`
dovecot_config_version = 2.4.0
dovecot_storage_version = 2.4.0
base_dir = {{.Dir}}/run
state_dir = {{.Dir}}/state
log_path = {{.Dir}}/log
protocols = imap
default_login_user = {{.User}}
default_internal_user = {{.User}}
default_internal_group = {{.Group}}
auth_allow_cleartext = yes
auth_failure_delay = 0
{{if .NoTLS}}
ssl = no
{{else}}
ssl = yes
ssl_server_cert_file = {{.Certificate.CertFile}}
ssl_server_key_file = {{.Certificate.KeyFile}}
{{end}}
mail_driver = maildir
mail_path = {{.Dir}}/mail/%{user}
namespace inbox {
  inbox = yes
{{if .Gmail}}
  separator = /
  mailbox "[Gmail]/All Mail" {
    special_use = \All
  }
  mailbox "[Gmail]/Drafts" {
    special_use = \Drafts
  }
  mailbox "[Gmail]/Sent Mail" {
    special_use = \Sent
  }
  mailbox "[Gmail]/Spam" {
    special_use = \Junk
  }
  mailbox "[Gmail]/Trash" {
    special_use = \Trash
  }
{{else}}
  mailbox Ablage {
    special_use = \Archive
  }
  mailbox Sent {
    special_use = \Sent
  }
{{end}}
}
# Without a cache, a message that is gone while it is read comes out empty.
mail_cache_min_mail_count = 1000000
mail_max_userip_connections = 100
{{if .Hide}}
imap_capability {
{{range .Hide}}  {{.}} = no
{{end}}}
{{end}}
passdb static {
  password = {{.Password}}
}
userdb static {
  fields {
    uid = {{.User}}
    gid = {{.Group}}
    home = {{.Dir}}/mail/%{user}
  }
}
service anvil {
  chroot =
}
service imap-login {
  chroot =
  inet_listener imap {
    listen = 127.0.0.1
    port = {{.PlainPort}}
  }
  inet_listener imaps {
    listen = 127.0.0.1
    port = {{.TLSPort}}
  }
}
`))

// StartDovecot runs a server as an ordinary user, on ports of its own.
func StartDovecot(t testing.TB, o DovecotOptions) *Dovecot {
	t.Helper()
	Full(t)
	if os.Getuid() == 0 {
		t.Fatal("Dovecot doesn't run as root. Run the tests as an ordinary user")
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	group, err := user.LookupGroupId(me.Gid)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("", "pigeon-dovecot-") // socket paths have to be short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for _, sub := range []string{"run", "state", "mail"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// A port that was free a moment ago can be taken by the time Dovecot binds it,
	// because tests run side by side. Dovecot then ends, and gets other ports.
	for attempt := 1; ; attempt++ {
		plain, encrypted := freePort(t), freePort(t)
		d := &Dovecot{TLS: local(encrypted), Plain: local(plain), dir: dir}
		var config bytes.Buffer
		err := dovecotConfig.Execute(&config, map[string]any{
			"Dir": dir, "User": me.Username, "Group": group.Name, "Password": cmp.Or(o.Password, Password),
			"NoTLS": o.NoTLS, "Gmail": o.Gmail, "Hide": o.Hide, "Certificate": o.Certificate, "PlainPort": plain, "TLSPort": encrypted,
		})
		if err != nil {
			t.Fatal(err)
		}
		said, ok := d.run(t, config.Bytes())
		if ok {
			return d
		}
		if attempt == 3 {
			t.Fatalf("Dovecot ended before it answered: %s", said)
		}
		t.Logf("Dovecot ended before it answered, trying other ports: %s", said)
	}
}

// run starts the server and waits until it answers. If it ends before that, run
// returns what it said.
func (d *Dovecot) run(t testing.TB, config []byte) (said string, ok bool) {
	t.Helper()
	file := filepath.Join(d.dir, "dovecot.conf")
	if err := os.WriteFile(file, config, 0o600); err != nil {
		t.Fatal(err)
	}
	var errors syncBuffer
	cmd := exec.Command("dovecot", "-F", "-c", file)
	cmd.Stdout, cmd.Stderr = &errors, &errors
	cmd.WaitDelay = time.Second // its children may hold the output open
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting Dovecot: %v", err)
	}
	var ended atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		cmd.Wait()
		ended.Store(true)
	}()
	t.Cleanup(func() {
		cmd.Process.Signal(syscall.SIGTERM)
		<-done
		if t.Failed() {
			// Its log has a line for everything, so only problems are shown.
			log, _ := os.ReadFile(filepath.Join(d.dir, "log"))
			for line := range strings.Lines(string(log)) {
				if !strings.Contains(line, ": Info: ") {
					t.Logf("log of Dovecot: %s", line)
				}
			}
		}
	})
	Eventually(t, "Dovecot answers", func() bool { return ended.Load() || answers(d.Plain) })
	// Another program may answer on the port that Dovecot failed to take.
	time.Sleep(20 * time.Millisecond)
	if ended.Load() {
		return errors.String(), false
	}
	return "", true
}

// SignInTries is how many clients have tried to sign in, with any result.
func (d *Dovecot) SignInTries() int {
	log, _ := os.ReadFile(filepath.Join(d.dir, "log"))
	return bytes.Count(log, []byte("method="))
}

// freePort is where a test makes Dovecot try a taken port.
var freePort = FreePort

func answers(address string) bool {
	c, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(time.Second))
	b := make([]byte, 4)
	n, _ := c.Read(b)
	return n == 4
}

func local(port int) string { return fmt.Sprintf("127.0.0.1:%d", port) }

// FreePort returns a port that nothing listens on.
func FreePort(t testing.TB) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// SilentServer accepts connections and never says anything.
func SilentServer(t testing.TB) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { c.Close() })
		}
	}()
	return l.Addr().String()
}
