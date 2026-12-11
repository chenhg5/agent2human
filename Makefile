BIN     ?= bin/a2h
DIST    ?= dist
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null)
DATE    ?= $(shell git log -1 --format=%cI 2>/dev/null)
PKG     := github.com/chenhg5/agent2human/internal/cli
LDFLAGS := -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)

# Release targets: GOOS/GOARCH pairs built by `make cross`.
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

.PHONY: build vet test smoke all cross dist clean eval-build eval eval-pilot
all: vet test build

build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/a2h

# vet fails when any file is not gofmt-formatted.
vet:
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	go vet ./...

test:
	go test ./...

# smoke builds a2h and runs it for real: the background workbench is
# started detached, reused, signed into and stopped (scripts/smoke.sh).
smoke: build
	scripts/smoke.sh $(BIN)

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

# The A/B eval (evals/README.md). It spends tokens through the agent CLI, so it
# never runs in CI. EVAL_ARGS passes flags to `a2h-eval run`, e.g.
# EVAL_ARGS="--only zh-01,en-01 --model opus". The full run does every task twice
# per group (EVAL_REPS) and judges each message 3 times (score's default).
EVAL_REPS ?= 2
ifndef EVAL_RUN
EVAL_RUN := evals/runs/$(shell date +%Y%m%d-%H%M%S)
endif

eval-build:
	go build -o bin/a2h-eval ./evals/harness

eval: build eval-build
	bin/a2h-eval validate
	bin/a2h-eval run --out $(EVAL_RUN) --runs-per-arm $(EVAL_REPS) $(EVAL_ARGS)
	bin/a2h-eval score --run $(EVAL_RUN)
	bin/a2h-eval blind --run $(EVAL_RUN)

eval-pilot: EVAL_ARGS += --pilot
eval-pilot: EVAL_REPS = 1
eval-pilot: eval

.PHONY: web web-test
web:
	cd web && npm ci && npm run build

web-test: build
	cd web && npm test
