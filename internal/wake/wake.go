// SPDX-License-Identifier: GPL-3.0-only

// Package wake notices when connections have probably died: after the computer
// slept, and when it changes to another network.
package wake

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"

	"github.com/franckKyete/pigeon/internal/clock"
	"github.com/franckKyete/pigeon/internal/logs"
)

const (
	// lookEvery is how often the clocks are compared. That finds a sleep on
	// desktops that don't announce it.
	lookEvery = 5 * time.Second
	// shortest is a sleep that counts. The two clocks are never read at quite the
	// same moment.
	shortest = 2 * time.Second
	// settle is how long a changing network gets. Several things change at once
	// then, and they shall cause one new connection.
	settle = time.Second
	// again is how long two reports of a sleep belong to the same one.
	again = 10 * time.Second
	// busAgain is how long to wait before trying a lost system bus again.
	busAgain = 30 * time.Second
)

// Watch calls woke after each sleep and network change, until ctx ends. Every
// source is only a hint, and none has to exist.
func Watch(ctx context.Context, woke func()) {
	s := &sleeps{mark: clock.Slept(), hints: make(chan struct{}, 1)}
	network := make(chan struct{}, 1)
	logs.Go(func() { s.followClock(ctx) })
	logs.Go(func() { followDesktop(ctx, s, network) })
	logs.Go(func() { followNetwork(ctx, network) })
	var settled <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.hints:
			woke()
		case <-network:
			settled = clock.After(settle)
		case <-settled:
			settled = nil
			woke()
		}
	}
}

func hint(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default: // one is waiting already
	}
}

// sleeps brings together the two ways to find out about a sleep, so that each
// counts once.
type sleeps struct {
	hints chan struct{}

	mu   sync.Mutex
	mark time.Duration // how long the computer had slept in all when last told
	last time.Time     // when that was
}

func (s *sleeps) followClock(ctx context.Context) {
	for clock.Sleep(ctx, lookEvery) == nil {
		s.look(false)
	}
}

// look reports a sleep that shows in the clocks. announced is set if logind has
// said that there was one.
func (s *sleeps) look(announced bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := clock.Slept()
	took := now - s.mark
	if took < shortest && (!announced || clock.Now().Sub(s.last) < again) {
		return
	}
	s.mark, s.last = now, clock.Now()
	logs.Info("the computer slept", logs.Took(took))
	hint(s.hints)
}

// followDesktop listens to logind, which knows about sleep first, and to
// NetworkManager. The system bus can be missing or restart.
func followDesktop(ctx context.Context, s *sleeps, network chan struct{}) {
	for told := false; ; {
		err := listenToDesktop(ctx, s, network)
		if ctx.Err() != nil {
			return
		}
		if !told || err == nil {
			logs.Info("no system bus, so sleep is found by comparing clocks", logs.Err(err))
			told = true
		}
		if clock.Sleep(ctx, busAgain) != nil {
			return
		}
	}
}

// listenToDesktop returns an error if there is no bus, and nil once it is gone.
func listenToDesktop(ctx context.Context, s *sleeps, network chan struct{}) error {
	bus, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return err
	}
	defer bus.Close()
	const (
		sleeping = "org.freedesktop.login1"
		networks = "org.freedesktop.NetworkManager"
		// connectedLocal is NetworkManager's lowest state with a connection. Its
		// higher ones don't come on every network.
		connectedLocal = 50
	)
	signals := make(chan *dbus.Signal, 16)
	bus.Signal(signals)
	// The sender matters, because every program may send signals.
	for _, match := range [][]dbus.MatchOption{
		{dbus.WithMatchSender(sleeping), dbus.WithMatchInterface(sleeping + ".Manager"), dbus.WithMatchMember("PrepareForSleep")},
		{dbus.WithMatchSender(networks), dbus.WithMatchInterface(networks), dbus.WithMatchMember("StateChanged")},
	} {
		if err := bus.AddMatchSignalContext(ctx, match...); err != nil {
			return err
		}
	}
	connected := true
	for signal := range signals {
		if len(signal.Body) != 1 {
			continue
		}
		switch signal.Name {
		case sleeping + ".Manager.PrepareForSleep":
			if signal.Body[0] == false {
				s.look(true)
			}
		case networks + ".StateChanged":
			state, ok := signal.Body[0].(uint32)
			if now := state >= connectedLocal; ok && now != connected {
				if connected = now; now {
					logs.Info("the network is back")
					hint(network)
				}
			}
		}
	}
	return nil
}

// followNetwork notices that connections would leave this computer from another
// address than before.
func followNetwork(ctx context.Context, network chan struct{}) {
	events, err := routeEvents(ctx)
	if err != nil {
		logs.Info("network changes can't be followed", logs.Err(err))
		return
	}
	before := ownAddresses()
	for range events {
		if now := ownAddresses(); now != before {
			before = now
			logs.Info("the computer's address has changed")
			hint(network)
		}
	}
}

// ownAddresses are the addresses that connections to the internet start from.
// Nothing is sent to find out.
func ownAddresses() (own [2]string) {
	for i, target := range []string{"192.0.2.1:9", "[2001:db8::1]:9"} { // set aside for documentation
		if c, err := net.Dial("udp", target); err == nil {
			own[i] = c.LocalAddr().(*net.UDPAddr).IP.String()
			c.Close()
		}
	}
	return own
}

// routeEvents reports every change of addresses and routes, until ctx ends.
func routeEvents(ctx context.Context) (<-chan struct{}, error) {
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.NETLINK_ROUTE)
	if err != nil {
		return nil, err
	}
	groups := unix.RTMGRP_IPV4_IFADDR | unix.RTMGRP_IPV6_IFADDR | unix.RTMGRP_IPV4_ROUTE | unix.RTMGRP_IPV6_ROUTE
	if err := unix.Bind(fd, &unix.SockaddrNetlink{Family: unix.AF_NETLINK, Groups: uint32(groups)}); err != nil {
		unix.Close(fd)
		return nil, err
	}
	// So that reading ends together with ctx.
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Sec: 1}); err != nil {
		unix.Close(fd)
		return nil, err
	}
	events := make(chan struct{}, 1)
	logs.Go(func() {
		defer close(events)
		defer unix.Close(fd)
		b := make([]byte, 64<<10)
		for ctx.Err() == nil {
			_, _, err := unix.Recvfrom(fd, b, 0)
			if err == unix.EAGAIN || err == unix.EINTR {
				continue
			}
			if err != nil && err != unix.ENOBUFS { // which means that some were missed
				return
			}
			select {
			case events <- struct{}{}:
			default:
			}
		}
	})
	return events, nil
}
