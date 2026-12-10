# AGENTS.md — working on a2h

Read this before changing code. Scope for the current milestone is the M0 plan (a2h-m0-plan in the sense-570x project); do not add features outside it.

## Build and test

```sh
make vet     # gofmt check + go vet; fails on unformatted files
make test    # go test ./...
make build   # bin/a2h
```

CI (`.github/workflows/ci.yml`) runs the same three targets on Linux for every push to main.

Tests must not touch the real home directory: construct `cli.App` with an injected `Getenv` that sets `A2H_HOME` to `t.TempDir()` (see `internal/cli/cli_test.go`).

## Layout

| Path | What |
|---|---|
| `cmd/a2h` | `main`; only calls `cli.Main` |
| `internal/domain` | entities, identity normalization, validation; imports nothing else from a2h |
| `internal/store` | SQLite (`modernc.org/sqlite`, no cgo); numbered migrations in `migrations/NNNN_name.sql` |
| `internal/policy` | YAML policy packs: parse with located errors, marshal, merge, diff; the embedded default pack (`default.yaml`) |
| `internal/resolve` | merges policy layers into a brief (`a2h brief get`) |
| `internal/check` | draft checkers (`a2h draft check`) |
| `internal/cli` | command table, parsing, output, errors, exit codes |

## Adding a command

1. Write a `func xxxCommand() *Command` in `internal/cli/cmd_<noun>.go` and add it to `commandTable` in `commands.go`. The declaration is the only source: help text and `a2h schema` are generated from it.
2. Name it noun-verb (`contact find`). Only `init`, `version` and `schema` are top-level.
3. Give at least two examples; they print first in `--help`. Help must stay within 50 lines (a test enforces it).
4. If it writes anything, set `Mutates: true`. It then gets `--dry-run`; when `ctx.DryRun` is true, return `*DryRun` with the changes and write nothing. The CLI exits 10.
5. Return errors as `*cli.Error` (helpers: `NotFound`, `Conflict`, `Internal`, `usageError`) with a concrete `suggestion`.
6. Add tests for the success path, each error exit code, and dry-run.

## CLI rules (checklist)

- [ ] Long flags only, except `-h`; positional arguments only where declared (`Arg`). `a2h help <command>` mirrors `--help`.
- [ ] Flags carrying secrets or private data (tokens, `--reveal` values) set `Sensitive: true` so error output masks them.
- [ ] stdout carries data only. JSON when stdout is not a terminal; `--format text` for humans; no ANSI colour.
- [ ] Errors go to stderr as `{error, message, suggestion, retryable, input}`, always JSON.
- [ ] Exit codes come from `internal/cli/exitcode.go` only: 0 ok, 1 error, 2 usage, 3 not found, 5 conflict, 10 dry run, 20 revise, 22 blocked.
- [ ] Never prompt, never wait on stdin; missing required input is exit 2.
- [ ] Every write supports `--dry-run`.
- [ ] Schema changes are new migration files; never edit an applied migration.
- [ ] Policy format changes update docs/policy.md and keep `export` → `apply --prune` an empty diff (tested).

## Data rules

The repository is public. Use made-up people (张总, 李工, `example.com`, `+86138000000xx`) in examples and tests. Never commit real contacts, company rules or chat logs.
