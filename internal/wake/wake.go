// SPDX-License-Identifier: GPL-3.0-only

// Package wake notices when connections have probably died: after the computer
// slept, and when it changes to another network.
package wake

import (
	"context"
	"net"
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
	// settle is how long a changing network gets.
	settle = 500 * time.Millisecond
)

// Watch calls woke after each sleep and network change, until ctx ends. Every
// source is only a hint, and none has to exist.
func Watch(ctx context.Context, woke func()) {
	hints := make(chan struct{}, 1)
	hint := func() {
		select {
		case hints <- struct{}{}:
		default:
		}
	}
	logs.Go(func() { followClock(ctx, hint) })
	logs.Go(func() { followDesktop(ctx, hint) })
	logs.Go(func() { followNetwork(ctx, hint) })
	for {
		select {
		case <-ctx.Done():
			return
		case <-hints:
			woke()
		}
	}
}

func followClock(ctx context.Context, hint func()) {
	slept := clock.Slept()
	for clock.Sleep(ctx, lookEvery) == nil {
		if now := clock.Slept(); now-slept >= shortest {
			logs.Info("the computer slept", logs.Took(now-slept))
			slept = now
			hint()
		}
	}
}

// followDesktop listens to logind, which knows about sleep first, and to
// NetworkManager.
func followDesktop(ctx context.Context, hint func()) {
	bus, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		logs.Info("no system bus, so sleep is found by comparing clocks", logs.Err(err))
		return
	}
	defer bus.Close()
	const (
		sleeping = "org.freedesktop.login1.Manager"
		network  = "org.freedesktop.NetworkManager"
	)
	signals := make(chan *dbus.Signal, 16)
	bus.Signal(signals)
	for _, match := range [][]dbus.MatchOption{
		{dbus.WithMatchInterface(sleeping), dbus.WithMatchMember("PrepareForSleep")},
		{dbus.WithMatchInterface(network), dbus.WithMatchMember("StateChanged")},
	} {
		if err := bus.AddMatchSignalContext(ctx, match...); err != nil {
			logs.Warn("can't listen to the desktop", logs.Err(err))
		}
	}
	for s := range signals {
		switch {
		case s.Name == sleeping+".PrepareForSleep" && len(s.Body) == 1 && s.Body[0] == false:
			logs.Info("the computer is awake again")
			hint()
		case s.Name == network+".StateChanged":
			logs.Info("the network has changed")
			hint()
		}
	}
}

// followNetwork notices that connections would leave this computer from another
// address than before.
func followNetwork(ctx context.Context, hint func()) {
	events, err := routeEvents(ctx)
	if err != nil {
		logs.Info("network changes can't be followed", logs.Err(err))
		return
	}
	before := ownAddresses()
	for range events {
		if clock.Sleep(ctx, settle) != nil {
			return
		}
		select {
		case <-events:
		default:
		}
		if now := ownAddresses(); now != before {
			before = now
			logs.Info("the computer's address has changed")
			hint()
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
	unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Sec: 1})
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
