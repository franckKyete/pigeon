# SPDX-License-Identifier: GPL-3.0-only

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/franckKyete/pigeon/internal/version.stamped=$(VERSION)

.PHONY: build check test test-all

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/ ./cmd/...

check:
	@test -z "$$(gofmt -l cmd internal)" || { echo "Not formatted:"; gofmt -l cmd internal; exit 1; }
	go vet ./...
	go vet -tags pigeontest ./...

# The quick tests: nothing outside the program.
test: check
	go test -short ./...

# Everything automatic. Needs dbus-daemon and dovecot, and a C compiler for the
# race detector. Nothing is cached, because Go doesn't see that some tests build
# the programs themselves.
test-all: check
	go test -race -count=1 -timeout 20m ./...
