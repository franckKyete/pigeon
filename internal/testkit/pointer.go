// SPDX-License-Identifier: GPL-3.0-only

package testkit

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

// pointer is a mouse for a desktop without devices, through the Wayland protocol
// wlr-virtual-pointer. Nothing packaged everywhere does this, and it takes only a
// few messages.
type pointer struct {
	t    testing.TB
	conn net.Conn
	next uint32 // the newest object
	id   uint32 // the pointer itself
}

const (
	display  = 1
	registry = 2
	manager  = "zwlr_virtual_pointer_manager_v1"
	btnLeft  = 0x110
)

var order = binary.NativeEndian

// startPointer connects to the desktop. The mouse is there until the test ends.
func startPointer(t testing.TB, socket string) *pointer {
	t.Helper()
	conn, err := net.Dial("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	p := &pointer{t: t, conn: conn, next: registry}
	p.send(display, 1, word(registry)) // get_registry
	var name, id uint32
	p.roundtrip(func(object uint32, event uint16, body []byte) {
		if object == registry && event == 0 { // global
			n := order.Uint32(body[4:])
			if string(body[8:8+n-1]) == manager {
				name = order.Uint32(body)
			}
		}
	})
	if name == 0 {
		t.Fatal("the desktop has no virtual pointers")
	}
	p.next++
	id = p.next
	p.send(registry, 0, word(name), text(manager), word(1), word(id)) // bind
	p.next++
	p.id = p.next
	p.send(id, 0, word(0), word(p.id)) // create_virtual_pointer, on the usual seat
	p.roundtrip(nil)
	return p
}

// click moves to a point of a screen of this size and presses the left button.
func (p *pointer) click(x, y, width, height int) {
	p.t.Helper()
	now := func() []byte { return word(uint32(time.Now().UnixMilli())) }
	p.send(p.id, 1, now(), word(uint32(x)), word(uint32(y)), word(uint32(width)), word(uint32(height))) // motion_absolute
	p.send(p.id, 4)                                                                                     // frame
	p.roundtrip(nil)
	for _, pressed := range []uint32{1, 0} {
		p.send(p.id, 2, now(), word(btnLeft), word(pressed)) // button
		p.send(p.id, 4)
		p.roundtrip(nil)
	}
}

func word(v uint32) []byte { return order.AppendUint32(nil, v) }

// text is a string as Wayland writes it: its length with the zero at the end,
// then the bytes, filled up to whole words.
func text(s string) []byte {
	b := append(word(uint32(len(s)+1)), s...)
	return append(b, make([]byte, 4-len(s)%4)...)
}

func (p *pointer) send(object uint32, request uint16, args ...[]byte) {
	p.t.Helper()
	var body []byte
	for _, a := range args {
		body = append(body, a...)
	}
	message := append(word(object), word(uint32(8+len(body))<<16|uint32(request))...)
	if _, err := p.conn.Write(append(message, body...)); err != nil {
		p.t.Fatal(err)
	}
}

// roundtrip waits until the desktop has handled everything sent so far.
func (p *pointer) roundtrip(each func(object uint32, event uint16, body []byte)) {
	p.t.Helper()
	p.next++
	done := p.next
	p.send(display, 0, word(done)) // sync
	p.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		var head [8]byte
		if _, err := io.ReadFull(p.conn, head[:]); err != nil {
			p.t.Fatal(err)
		}
		object, size := order.Uint32(head[:]), order.Uint32(head[4:])
		body := make([]byte, size>>16-8)
		if _, err := io.ReadFull(p.conn, body); err != nil {
			p.t.Fatal(err)
		}
		switch {
		case object == done:
			return
		case object == display && size&0xffff == 0:
			p.t.Fatalf("the desktop refused a message about the pointer: %q", body)
		case each != nil:
			each(object, uint16(size), body)
		}
	}
}
