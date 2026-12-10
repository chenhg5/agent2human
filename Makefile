BIN     ?= bin/a2h
DIST    ?= dist
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null)
DATE    ?= $(shell git log -1 --format=%cI 2>/dev/null)
PKG     := github.com/chenhg5/agent2human/internal/cli
LDFLAGS := -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)

# Release targets: GOOS/GOARCH pairs built by `make cross`.
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

.PHONY: build vet test all cross dist clean
all: vet test build

build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/a2h

# vet fails when any file is not gofmt-formatted.
vet:
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	go vet ./...

test:
	go test ./...

# cross builds static binaries (no cgo: modernc.org/sqlite is pure Go) for
# every platform into $(DIST)/bin/a2h_<os>_<arch>/.
cross:
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; [ "$$os" = windows ] && ext=.exe; \
		echo "build $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w $(LDFLAGS)" \
			-o $(DIST)/bin/a2h_$${os}_$${arch}/a2h$$ext ./cmd/a2h || exit 1; \
	done

# dist packages the cross builds as a2h_<version>_<os>_<arch>.tar.gz (.zip on
# Windows) with LICENSE, READMEs, CHANGELOG, skills/ and examples/, plus checksums.txt.
dist: cross
	scripts/dist.sh "$(VERSION)" "$(DIST)"

clean:
	rm -rf bin $(DIST)
