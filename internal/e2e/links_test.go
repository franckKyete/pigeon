// SPDX-License-Identifier: GPL-3.0-only

package e2e

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"maps"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/franckKyete/pigeon/internal/testkit"
	"github.com/franckKyete/pigeon/internal/weak"
)

// green is a colour that nothing else on the screen has.
var green = color.RGBA{0x12, 0x99, 0x55, 0xff}

func madePicture(w, h int) []byte {
	var b bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(green), image.Point{}, draw.Src)
	png.Encode(&b, img)
	return b.Bytes()
}

// largePicture is one of more than 1 MB, because noise can't be packed.
func largePicture() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 600, 600))
	random := rand.NewChaCha8([32]byte{1})
	random.Read(img.Pix)
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// inside is one part of an email that its HTML shows as "cid:id".
func inside(id string, picture []byte) string {
	encoded := base64.StdEncoding.EncodeToString(picture)
	var lines strings.Builder
	for len(encoded) > 76 {
		lines.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	return "--part\r\nContent-Type: image/png\r\nContent-ID: <" + id + ">\r\n" +
		"Content-Disposition: inline\r\nContent-Transfer-Encoding: base64\r\n\r\n" + lines.String() + encoded + "\r\n"
}

// linked is an email with a suspicious link, an email link, a picture inside it
// and one on the web.
func linked(web string) testkit.Mail {
	html := `<p><a href="https://login-check.example/x?who=4711">harbourbooks.example</a></p>` +
		`<p><a href="mailto:ada@fernmail.example">write to us</a></p>` +
		`<img src="cid:logo@mail.example" alt="logo"><img src="` + web + `" alt="shelf">`
	return testkit.Mail{
		Subject: subject("links"),
		Header:  "MIME-Version: 1.0\r\nContent-Type: multipart/related; boundary=part\r\n",
		Body: "--part\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + html + "\r\n" +
			inside("logo@mail.example", madePicture(40, 30)) + "--part--",
	}
}

// The daemon opens links and loads pictures for the panel: with the real
// message, over the real socket, against a pretend web server on this computer.
// With a rule switched off, the run goes differently: the picture comes from a
// private address, or the suspicious link opens without a question.
func TestLinksAndPictures(t *testing.T) {
	for name, without := range map[string]weak.Protection{"as it is": "", "without the address rule": weak.PublicOnly, "without the question": weak.AskFirst} {
		t.Run(name, func(t *testing.T) {
			c := testkit.NewComputer(t)
			c.RuntimeInMemory()
			m := servers(t, c)
			var asked atomic.Int32
			web := httptest.NewUnstartedServer(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
				asked.Add(1)
				out.Write(madePicture(64, 48))
			}))
			web.TLS = &tls.Config{Certificates: []tls.Certificate{m.cert.Load(t)}}
			web.StartTLS()
			t.Cleanup(web.Close)
			c.Setenv("PIGEON_WITHOUT", string(without))
			box := m.dovecot.Mailbox(t, "links")
			p := c.FakePanel()
			p.Set("mode", "links")
			opened := filepath.Join(c.Dir, "opened")
			programs := filepath.Join(c.Dir, "programs")
			writeProgram(t, programs, "xdg-open", `printf '%s\n' "$#" "$@" >> `+opened)
			c.Setenv("PATH", programs+":"+os.Getenv("PATH"))
			// The fake panel has to be found before a real one.
			p.Install(programs)
			mail := linked(web.URL + "/shelf.png")
			// A second one inside, too large to appear by itself.
			mail.Body = strings.Replace(mail.Body, `alt="shelf">`, `alt="shelf"><img src="cid:photo@mail.example" alt="photo">`, 1)
			mail.Body = strings.Replace(mail.Body, "--part--", inside("photo@mail.example", largePicture())+"--part--", 1)
			box.Put("INBOX", mail)
			before := box.State("INBOX")
			d := c.Start()
			ready(t, c)
			m.add(t, c, "links")
			firstSync(t, c)
			want(t, c.Pigeon("toggle"), 0)
			p.Wait("used", 1)

			picture := "picture web 2 0x0 state=failed there=false"
			if without == weak.PublicOnly {
				picture = "picture web 2 64x48 state= there=true"
			}
			notes := p.Notes()
			question := `question "Goes to login-check.example, not harbourbooks.example\n\nhttps://login-check.example/x?who=4711" Open anyway`
			if got := slices.Contains(notes, question); got == (without == weak.AskFirst) {
				t.Errorf("the suspicious link was asked about: %v, in %q", got, notes)
			}
			for _, line := range []string{
				`warning "Goes to login-check.example, not harbourbooks.example" [1]`,
				"address https://login-check.example/x?who=4711 site=login-check.example opens=true",
				"address mailto:ada@fernmail.example site=fernmail.example opens=false",
				"refused Pigeon can't write emails yet, so it doesn't open email links",
				"picture email 1 40x30 state= there=true",
				"picture email 3 large",
				"picture email 3 600x600 state= there=true",
				`question "` + "Show pictures from the internet? The sender learns that you opened this email, when, and your network address." + `" Show pictures`,
				picture,
				"closed: Open the conversation to see its pictures",
			} {
				if !slices.Contains(notes, line) {
					t.Errorf("%q isn't in %q", line, notes)
				}
			}
			if n := p.Count("left "); n != 0 {
				t.Errorf("%d pictures are left", n)
			}
			if b, _ := os.ReadFile(opened); string(b) != "1\nhttps://login-check.example/x?who=4711\n" {
				t.Errorf("the browser got %q", b)
			}
			if got := asked.Load(); (got == 0) != (without != weak.PublicOnly) {
				t.Error("the web server was asked", got, "times")
			}
			log := d.Log()
			for _, never := range []string{"login-check", "fernmail", "shelf.png", web.Listener.Addr().String()} {
				if strings.Contains(log, never) {
					t.Errorf("the log has %q", never)
				}
			}
			if state := box.State("INBOX"); !maps.Equal(state, before) {
				t.Errorf("the mailbox changed: %v", state)
			}
		})
	}
}

// In the real window, with the real Quickshell: the picture inside the email is
// drawn, a link is selected and copied with the keys, and opening one closes the
// panel.
func TestLinksOnScreen(t *testing.T) {
	c := testkit.NewComputer(t)
	c.RuntimeInMemory()
	screen := c.StartScreen()
	m := servers(t, c)
	box := m.dovecot.Mailbox(t, "window")
	programs := filepath.Join(c.Dir, "programs")
	opened := filepath.Join(c.Dir, "opened")
	writeProgram(t, programs, "xdg-open", `printf '%s\n' "$1" > `+opened)
	c.Setenv("PATH", programs+":"+os.Getenv("PATH"))
	mail := linked("https://pictures.example/shelf.png")
	// A link that isn't suspicious comes first, and opens without a question.
	mail.Body = strings.Replace(mail.Body, "<p>", `<p><a href="https://harbourbooks.example/hours">opening hours</a></p><p>`, 1)
	box.Put("INBOX", mail)
	c.Start()
	ready(t, c)
	m.add(t, c, "window")
	firstSync(t, c)

	plain := color.RGBA{0x17, 0x17, 0x17, 0xff}
	red := color.RGBA{0x3a, 0x0d, 0x14, 0xff}
	testkit.Eventually(t, "the panel opens", func() bool {
		if screen.Where(red).Empty() {
			c.Pigeon("toggle")
			time.Sleep(time.Second)
		}
		return !screen.Where(red).Empty()
	})
	// The card is there before its list is, and Enter does nothing without a row,
	// nor in a conversation that is open.
	testkit.Eventually(t, "the picture inside the email is drawn", func() bool {
		at := screen.Where(green)
		if at.Empty() {
			screen.Key("Return")
			time.Sleep(time.Second)
		}
		return at.Dx() == 40 && at.Dy() == 30
	})
	if picture := os.Getenv("PIGEON_SCREEN_PICTURE"); picture != "" {
		screen.Picture(picture)
	}
	screen.Key("Tab")
	// The address is asked for first, and copied once it is there.
	screen.Ctrl("y")
	testkit.Eventually(t, "the address is in the clipboard", func() bool {
		screen.Ctrl("y")
		return screen.Clipboard() == "https://harbourbooks.example/hours"
	})
	screen.Ctrl("l")
	testkit.Eventually(t, "the browser is asked and the panel closes", func() bool {
		b, _ := os.ReadFile(opened)
		return string(b) == "https://harbourbooks.example/hours\n" && screen.Where(plain).Empty()
	})
}
