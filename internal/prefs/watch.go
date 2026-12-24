// SPDX-License-Identifier: GPL-3.0-only

package prefs

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/franckKyete/pigeon/internal/logs"
)

const (
	// settle is how long nothing may happen before the file counts as finished.
	// In a folder that is never quiet, pigeon looks after settleAtMost.
	settle       = 100 * time.Millisecond
	settleAtMost = 2 * time.Second
	// lookAnyway is for changes that the system doesn't report, such as on a
	// network folder, or when a folder further up is renamed.
	lookAnyway = time.Minute
)

// Watch calls look now, and again whenever the file may have changed, until ctx
// ends. The file and its folder don't have to exist.
func Watch(ctx context.Context, path string, look func()) {
	changed := make(chan struct{}, 1)
	w, err := newWatcher()
	if err == nil {
		defer w.events.Close()
		logs.Go(func() { w.report(changed) })
	} else {
		logs.Warn("can't watch the settings file, so it is read every minute", logs.Err(err))
	}
	keepLooking(ctx, w, path, changed, look)
}

// keepLooking works without a watcher too, only slower.
func keepLooking(ctx context.Context, w *watcher, path string, changed <-chan struct{}, look func()) {
	var before error
	for {
		// Watching starts before reading, so that no change falls in between.
		if w != nil {
			err := w.follow(path)
			if err != nil && before == nil {
				logs.Warn("can't watch a folder of the settings file, so it is read every minute", logs.Err(err))
			}
			before = err
		}
		look()
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-time.After(lookAnyway):
		}
		longest := time.After(settleAtMost)
		for quiet := false; !quiet; {
			select {
			case <-ctx.Done():
				return
			case <-changed:
			case <-longest:
				quiet = true
			case <-time.After(settle):
				quiet = true
			}
		}
	}
}

// watcher watches folders, not the file itself, because editors replace files.
type watcher struct {
	fd      int
	events  *os.File // the same as fd, but Close ends a read that waits
	watched []int    // the system's numbers of the folders
}

func newWatcher() (*watcher, error) {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	return &watcher{fd: fd, events: os.NewFile(uintptr(fd), "inotify")}, nil
}

// report passes on that something happened, not what. Reading a small file once
// too often costs less than understanding every event.
func (w *watcher) report(changed chan<- struct{}) {
	b := make([]byte, 64<<10)
	for {
		if _, err := w.events.Read(b); err != nil {
			return // closed
		}
		select {
		case changed <- struct{}{}:
		default:
		}
	}
}

// A file that is written in place counts once it is closed, not while it is
// still incomplete.
const happenings = unix.IN_CLOSE_WRITE | unix.IN_CREATE | unix.IN_DELETE | unix.IN_ATTRIB |
	unix.IN_MOVED_FROM | unix.IN_MOVED_TO | unix.IN_MOVE_SELF | unix.IN_DELETE_SELF | unix.IN_ONLYDIR

// follow watches the folders that matter now, and only those.
func (w *watcher) follow(path string) error {
	// A folder may appear just before its parent is watched, so look again until
	// nothing changes.
	for range 10 {
		var now []int
		var failed error
		for _, dir := range folders(path) {
			// A folder that is watched already keeps its number.
			number, err := unix.InotifyAddWatch(w.fd, dir, happenings)
			if err != nil {
				failed = err
			} else {
				now = append(now, number)
			}
		}
		same := slices.Equal(now, w.watched)
		for _, number := range w.watched {
			if !slices.Contains(now, number) {
				unix.InotifyRmWatch(w.fd, uint32(number)) // fails if the folder is gone
			}
		}
		w.watched = now
		if same {
			return failed
		}
	}
	return nil // it changes all the time, so there will be an event
}

// folders lists the folders in which a change can lead path to another file:
// the one of the file, and the one of every link on the way. For a folder that
// doesn't exist, it is the nearest one above.
func folders(path string) []string {
	var list []string
	add := func(dir string) {
		if !slices.Contains(list, dir) {
			list = append(list, dir)
		}
	}
	at, rest := "/", names(path)
	for links := 0; len(rest) > 0; {
		next := filepath.Join(at, rest[0])
		info, err := os.Lstat(next)
		if err != nil {
			break
		}
		rest = rest[1:]
		if info.Mode()&os.ModeSymlink == 0 {
			if len(rest) == 0 || !info.IsDir() {
				break
			}
			at = next
			continue
		}
		add(at)
		target, err := os.Readlink(next)
		if links++; err != nil || links > 40 { // links can lead in a circle
			break
		}
		if filepath.IsAbs(target) {
			at = "/"
		}
		rest = append(names(target), rest...)
	}
	add(at)
	return list
}

// names splits a path, and keeps "..", which only means the folder above once
// the links before it are followed.
func names(path string) []string {
	return slices.DeleteFunc(strings.Split(path, "/"), func(name string) bool { return name == "" || name == "." })
}
