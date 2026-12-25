// SPDX-License-Identifier: GPL-3.0-only

//go:build pigeontest

package clock

import (
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func init() {
	if times, err := strconv.ParseFloat(os.Getenv(SpeedVariable), 64); err == nil {
		Speed(times)
	}
	if d, err := time.ParseDuration(os.Getenv(SleepVariable)); err == nil {
		c := make(chan os.Signal, 1)
		signal.Notify(c, syscall.SIGUSR1)
		go func() {
			for range c {
				PretendSleep(d)
			}
		}()
	}
}
