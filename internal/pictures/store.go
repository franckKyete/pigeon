// SPDX-License-Identifier: GPL-3.0-only

// Package pictures loads the pictures of emails, saves each anew so that the
// panel never opens a sender's file, and removes them when nobody looks at their
// conversation any more. Everything it reads is written by strangers.
package pictures

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/franckKyete/pigeon/internal/paths"
)

var (
	// ErrClosed means that nobody has the conversation of the message open.
	ErrClosed    = errors.New("the conversation isn't open")
	errNotMemory = errors.New("the runtime folder isn't kept in memory")
)

// Picture is a picture as it was saved.
type Picture struct {
	Path          string
	Width, Height int
}

// Store holds the saved pictures in a folder that is only kept in memory.
type Store struct {
	runtime, folder string
	// memory is replaced in tests.
	memory func(string) bool

	mu   sync.Mutex
	held map[int64]*Held // by the number of the message
	// decoding lets one picture be decoded at a time, so that several large ones
	// don't fill the memory.
	decoding sync.Mutex
}

// Held are the pictures of one message, for as long as someone looks at it.
type Held struct {
	store  *Store
	views  int
	folder string
	saved  map[int]Picture
	ctx    context.Context
	end    context.CancelFunc
}

// NewStore uses pigeon's private folder, and removes what an earlier run left
// there.
func NewStore(runtime string) *Store {
	s := &Store{runtime: runtime, folder: filepath.Join(runtime, "pictures"), memory: paths.MemoryBacked,
		held: map[int64]*Held{}}
	s.Clear()
	return s
}

// Clear removes every picture.
func (s *Store) Clear() { os.RemoveAll(s.folder) }

// View is one open conversation.
type View struct {
	store    *Store
	messages map[int64]bool
}

// View starts looking at a conversation.
func (s *Store) View() *View { return &View{store: s, messages: map[int64]bool{}} }

// Show says which messages the conversation has now.
func (v *View) Show(messages []int64) {
	s := v.store
	s.mu.Lock()
	defer s.mu.Unlock()
	now := make(map[int64]bool, len(messages))
	for _, m := range messages {
		now[m] = true
		if v.messages[m] {
			continue
		}
		h := s.held[m]
		if h == nil {
			h = &Held{store: s, saved: map[int]Picture{}}
			h.ctx, h.end = context.WithCancel(context.Background())
			s.held[m] = h
		}
		h.views++
	}
	for m := range v.messages {
		if !now[m] {
			s.release(m)
		}
	}
	v.messages = now
}

// Close ends the look. Pictures that nobody else looks at are removed.
func (v *View) Close() { v.Show(nil) }

// release lets go of a message's pictures. s is locked.
func (s *Store) release(message int64) {
	h := s.held[message]
	if h.views--; h.views > 0 {
		return
	}
	h.end()
	if h.folder != "" {
		os.RemoveAll(h.folder)
	}
	delete(s.held, message)
}

// Of returns the pictures of a message in an open conversation.
func (s *Store) Of(message int64) (*Held, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h := s.held[message]; h != nil {
		return h, nil
	}
	return nil, ErrClosed
}

// While returns a context that also ends when the conversation is closed.
func (h *Held) While(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(h.ctx, cancel)
	return ctx, func() { stop(); cancel() }
}

// Saved returns the picture with this number, if it is there already.
func (h *Held) Saved(number int) (Picture, bool) {
	h.store.mu.Lock()
	defer h.store.mu.Unlock()
	p, ok := h.saved[number]
	return p, ok
}

// Save decodes a picture and writes it anew, as picture number of the message.
func (h *Held) Save(number int, data []byte) (Picture, error) {
	s := h.store
	s.decoding.Lock()
	// The conversation may have been closed while others were decoded.
	if h.ctx.Err() != nil {
		s.decoding.Unlock()
		return Picture{}, ErrClosed
	}
	made, err := remake(data)
	s.decoding.Unlock()
	if err != nil {
		return Picture{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if h.ctx.Err() != nil {
		return Picture{}, ErrClosed
	}
	if h.folder == "" {
		if h.folder, err = s.newFolder(); err != nil {
			return Picture{}, err
		}
	}
	f, err := os.CreateTemp(h.folder, "*"+made.ending)
	if err != nil {
		return Picture{}, err
	}
	_, err = f.Write(made.data)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
		return Picture{}, err
	}
	p := Picture{Path: f.Name(), Width: made.width, Height: made.height}
	h.saved[number] = p
	return p, nil
}

func (s *Store) newFolder() (string, error) {
	for _, dir := range []string{s.runtime, s.folder} {
		if err := paths.Private(dir); err != nil {
			return "", err
		}
	}
	if !s.memory(s.folder) {
		return "", errNotMemory
	}
	return os.MkdirTemp(s.folder, "*")
}
