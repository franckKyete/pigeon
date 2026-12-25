// SPDX-License-Identifier: GPL-3.0-only

package mail

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
)

// sorting is where the connection that syncs leaves messages whose thread isn't
// known, and the second one leaves the answers. Neither waits for the other. Its
// zero value is ready to use.
type sorting struct {
	mu       sync.Mutex
	wanted   map[spot]bool
	found    map[spot]uint64
	asked    chan struct{}
	answered chan struct{}
}

// channels makes them with the first use. s.mu is held.
func (s *sorting) channels() {
	if s.asked == nil {
		s.asked, s.answered = make(chan struct{}, 1), make(chan struct{}, 1)
	}
}

func note(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default: // one is waiting already
	}
}

// ask replaces what is wanted. The channel gets a value once there are answers.
func (s *sorting) ask(wanted map[spot]bool) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.channels()
	if s.wanted = wanted; len(wanted) > 0 {
		note(s.asked)
	}
	return s.answered
}

// answers takes all answers out.
func (s *sorting) answers() map[spot]uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.found
	s.found = nil
	return all
}

func (s *sorting) answer(some map[spot]uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.found == nil {
		s.found = map[spot]uint64{}
	}
	maps.Copy(s.found, some)
	if len(some) > 0 {
		note(s.answered)
	}
}

// next returns what is wanted in one folder, except what was asked before. more
// gets a value once something else is wanted.
func (s *sorting) next(before map[spot]bool) (part []spot, more <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.channels()
	for at := range s.wanted {
		if !before[at] && (len(part) == 0 || at.folder == part[0].folder && at.validity == part[0].validity) {
			part = append(part, at)
		}
	}
	// The newest first, as those are at the top of the list.
	slices.SortFunc(part, func(a, b spot) int { return int(int64(b.uid) - int64(a.uid)) })
	return part[:min(len(part), chunk)], s.asked
}

// sort signs in on the second connection and answers questions until something
// goes wrong.
func (a *Account) sort(ctx context.Context, s *sorting, signedIn *time.Time) error {
	c, err := openThreads(ctx, a.settings)
	if err != nil {
		return err
	}
	defer c.close()
	*signedIn = clock.Now()
	before := map[spot]bool{}
	check := clock.After(checkEvery)
	for {
		part, more := s.next(before)
		if len(part) == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-more:
			case <-check:
				if err := c.conn.await(replyTime, c.threads.Alive); err != nil {
					return err
				}
				check = clock.After(checkEvery)
				clear(before) // the server may know more now
			}
			continue
		}
		uids := make([]imap.UID, len(part))
		for i, at := range part {
			uids[i], before[at] = at.uid, true
		}
		at := part[0]
		var threads map[imap.UID]uint64
		err := c.conn.await(longTime, func() (err error) {
			threads, err = c.threads.Of(string(at.folder), at.validity, uids)
			return err
		})
		if err != nil {
			return err
		}
		logs.Step(ctx, "conversations found", logs.Count("messages", len(threads)))
		found := map[spot]uint64{}
		for uid, thread := range threads {
			found[spot{at.folder, at.validity, uid}] = thread
		}
		s.answer(found)
	}
}
