# SPDX-License-Identifier: GPL-3.0-only

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/franckKyete/pigeon/internal/version.stamped=$(VERSION)

TIME ?= 5m

.PHONY: build check test test-all chaos

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/ ./cmd/...

check:
	@test -z "$$(gofmt -l cmd internal)" || { echo "Not formatted:"; gofmt -l cmd internal; exit 1; }
	go vet ./...
	go vet -tags pigeontest ./...

# The quick tests: nothing outside the program.
test: check
	go test -tags pigeontest -short ./...

# Everything automatic. Needs dbus-daemon and dovecot, and a C compiler for the
# race detector. Nothing is cached, because Go doesn't see that some tests build
# the programs themselves.
test-all: check
	go test -tags pigeontest -race -count=1 -timeout 20m ./...

# A long random run with faults and crashes: make chaos TIME=1h
chaos:
	PIGEON_CHAOS=$(TIME) go test -tags pigeontest -race -count=1 -timeout 0 -v -run TestChaos ./internal/e2e

probe:
	go test -c -race -tags pigeontest -o /tmp/g.test ./internal/provider/gmail
	cd internal/provider/gmail && for i in 1 2 3 4 5 6; do MANY=60 /tmp/g.test -test.run 'Contract/Faults/mail_comes' -test.v >/tmp/out 2>&1; grep 'caught up' /tmp/out; if grep -A1 'caught up' /tmp/out | head -1 | grep -q false; then awk '/^PUT 0/{n++} n<2' /tmp/out | tail -60; fi; done
