# SPDX-License-Identifier: GPL-3.0-only

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/franckKyete/pigeon/internal/version.stamped=$(VERSION)

TIME ?= 5m

.PHONY: build check test test-all chaos shots-approve

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/ ./cmd/...

check:
	@test -z "$$(gofmt -l cmd internal)" || { echo "Not formatted:"; gofmt -l cmd internal; exit 1; }
	go vet ./...
	go vet -tags pigeontest ./...

# The quick tests: nothing outside the program.
test: check
	go test -tags pigeontest -short ./...

# Everything automatic. Needs dbus-daemon, dovecot, Quickshell, qmltestrunner,
# Inter, sway, wtype, wl-clipboard, grim and pgrep, and a C compiler for the race detector. With aerc installed, it is tried too. Nothing is cached, because Go doesn't see that some tests build
# the programs themselves.
test-all: check
	go test -tags pigeontest -race -count=1 -timeout 20m ./...

# A long random run with faults and crashes: make chaos TIME=1h
chaos:
	PIGEON_CHAOS=$(TIME) go test -tags pigeontest -race -count=1 -timeout 0 -v -run TestChaos ./internal/e2e

# Accepts the panel's new pictures. FROM is a folder that GitHub drew, downloaded
# as internal/panel/test/README.md says. Without it, they are drawn here.
SHOTS := internal/panel/test/shots
shots-approve:
ifdef FROM
	test -f "$(FROM)/new/versions.txt"
	rm -f $(SHOTS)/*.png
	cp "$(FROM)"/new/*.png "$(FROM)"/new/versions.txt $(SHOTS)/
else
	PIGEON_SHOTS_APPROVE=1 go test -count=1 -run TestViews -v ./internal/panel
endif
