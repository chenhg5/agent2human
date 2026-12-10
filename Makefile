BIN     ?= bin/a2h
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null)
LDFLAGS := -X github.com/chenhg5/agent2human/internal/cli.Version=$(VERSION) \
           -X github.com/chenhg5/agent2human/internal/cli.Commit=$(COMMIT)

.PHONY: build vet test all
all: vet test build

build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/a2h

# vet fails when any file is not gofmt-formatted.
vet:
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	go vet ./...

test:
	go test ./...
