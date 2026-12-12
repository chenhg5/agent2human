# AGENTS.md — working on a2h

Read this before changing code. Scope for the current milestone is the M0 plan (a2h-m0-plan in the sense-570x project); do not add features outside it.

## Build and test

```sh
make vet     # gofmt check + go vet; fails on unformatted files
make test    # go test ./...
make build   # bin/a2h
make smoke   # builds a2h and runs it for real (background workbench start, reuse, sign-in, stop)
```

Golden files (e.g. `internal/resolve/testdata/golden/*.json`) are regenerated with `go test ./internal/resolve -update`; review the diff before committing.

CI (`.github/workflows/ci.yml`) runs the same three targets on Linux for every push to main.

Tests must not touch the real home directory: construct `cli.App` with an injected `Getenv` that sets `A2H_HOME` to `t.TempDir()` and `Stores: sqlite.Factory{}` (see `internal/cli/cli_test.go`).

## Layout

| Path | Layer | What |
|---|---|---|
| `cmd/a2h` | composition root | `main`: picks the adapters (`sqlite.Factory{}`) and calls `cli.Main`. The only place that wires implementations |
| `internal/cli` | cli | command table, parsing, help, output, errors, exit codes; maps `app.Error` kinds to exit codes |
| `internal/app` | app | use cases (`Init`, `ValidatePack`, `ApplyPack`, `ExportPolicy`, ...); orchestrates core + ports |
| `internal/domain` | domain | entities, identity normalization, validation; imports nothing from a2h |
| `internal/port` | port | interfaces: `Store`/`StoreFactory`, `Checker`, `Fetcher`, `Judge` (later `Channel`, `Renderer`, `DirectorySource`) |
| `internal/port/<x>test` | contract | contract tests every implementation runs: `storetest.Run`, `checktest.Run`, `fetchtest.Run`, `judgetest.Run` |
| `internal/policy` | core | YAML policy packs: parse with located errors, marshal, merge, diff; the embedded default pack |
| `internal/resolve` | core (pure) | merges policy layers into a brief (`a2h brief get`) |
| `internal/check` | core (pure) | draft checkers, one file each, registered in `check.Checkers` |
| `internal/registry` | core | generic name → implementation registry |
| `internal/setup` | core (pure) | guided setup: merges candidates across platforms, matches existing contacts, ranks, guesses with evidence, plans questions, builds the policy changes |
| `internal/i18n` | core (pure) | message catalog (zh, en); renders `domain.Message` in the brief's language |
| `internal/judge` | core (pure) | the judge prompt, checking answers and the verdict; the `judge.Types` registry |
| `internal/adapter/<kind>/<name>` | adapter | implementations of ports: `adapter/sqlite` (modernc.org/sqlite, numbered migrations in `migrations/NNNN_name.sql`), `adapter/fetch/httpsfetch` (avatar downloads, only on `--fetch-avatars`), `adapter/judge/{llm,decision,command,typesafe}` (judge types; tests use mock servers and a fake command, never a real model), `adapter/uictl` (starts, finds and stops the background workbench, `port.UIControl`; OS-specific detach in `detach_unix.go` / `detach_windows.go`), `adapter/update/github` (release lookup and downloads, `port.Releases`; tests use a fake server, never GitHub), `adapter/update/selfbin` (replaces the running executable, `port.SelfBinary`; the Windows rename-aside in `replace_windows.go`) |
| `internal/adapter/remote` | adapter | encrypted client/server transport, pairing and revocation; CLI sees `port.Remote` |
| `internal/update` | core (pure) | self-update logic without I/O: version order, package names, checksums, reading packages, release-note highlights |
| `internal/web` | assets | embedded frontend built from `web/` |
| `skills` | assets | the agent skills, embedded for `a2h skills install` (`embed.go`; left out of release packages) |
| `internal/archtest` | test | the architecture test |
| `evals/harness` | tool | `a2h-eval`, the A/B eval (`evals/README.md`); drives the a2h binary, imports no a2h package; never in CI |

## Architecture rules

These are enforced by `internal/archtest` (it parses every import; `go test ./...` fails on a violation).

1. **Dependencies point inward.** `cmd` → `cli` → `app` → `core` + `port` → `domain`. Adapters depend only on `port`, `domain` and core packages.
   - `domain` imports nothing from a2h.
   - `port` imports only `domain`.
   - Adapters never import `cli`. The HTTP adapter calls `app` as an input adapter and may directly import only `app`, `domain`, and `i18n` from this project.
   - Only `cmd/a2h` imports adapters; `cli` and `app` see interfaces only. (Tests of `cli` may use `adapter/sqlite` to run end to end.)
   - A new package must be added to the layer table in `internal/archtest` and here.
2. **Definitions apart from implementations.** Interfaces live in `internal/port`; implementations in `internal/adapter/<kind>/<name>`. No core package names a concrete adapter type. Extract interface methods from what callers use today; do not add speculative ones.
3. **Pluggable through registries.** Every pluggable kind (checkers and judges now; channels, renderers, directory sources later) has a `registry.Registry[T]`. Implementations register themselves by name (`init()`), configuration selects them by name, and an unknown name is an error that lists the available names. Registries are the only allowed global mutable state.
4. **Pure core, effects at the edge.** `domain`, `resolve`, `check` and `setup` take data and return data: no files, network, database or clock reads (the test bans `os`, `net`, `database/sql`, ... imports). Test them table-driven, with golden files where output is large.
5. **Contract tests.** Each port has a shared test suite in `internal/port/<x>test`; every implementation calls it (`storetest.Run(t, sqlite.Factory{})`, `checktest.Run(t, checker, check.Lookup)`).
6. **Small units.** One checker per file with its own test; one responsibility per package; no import cycles.
7. **Versioned external formats.** Policy packs carry `version`; schema changes are new migrations; CLI JSON output and plugin protocols only ever add fields, never remove or rename them.

## Adding a command

1. Put the use case in `internal/app` (returning `*app.Error` with a kind: invalid, not found, conflict, internal). Then write a `func xxxCommand() *Command` in `internal/cli/cmd_<noun>.go` that parses flags, calls the use case and returns its result and add it to `commandTable` in `commands.go`. The declaration is the only source: help text and `a2h schema` are generated from it.
2. Name it noun-verb (`contact find`). The lifecycle and introspection commands `init`, `ui`, `version`, and `schema` are top-level.
3. Give at least two examples; they print first in `--help`. Help must stay within 50 lines (a test enforces it).
4. If it writes anything, set `Mutates: true`. It then gets `--dry-run`; when `ctx.DryRun` is true, return `*DryRun` with the changes and write nothing. The CLI exits 10.
5. Return errors as `*app.Error` from use cases, or `*cli.Error` for CLI-only problems, always with a concrete `suggestion`.
6. Add tests for the success path, each error exit code, and dry-run.

## Adding a checker

1. Add the type and its params to `domain.CheckTypes` (policy validation) and docs/cli.md.
2. Create `internal/check/<type>.go` implementing `port.Checker` and registering itself in `init()` with `Checkers.Register`. Keep it pure.
3. Create `internal/check/<type>_test.go` using `runCases`, which also runs `checktest.Run`: passing, failing and boundary cases, with the expected evidence snippets. `TestRegistryMatchesPolicyFormat` fails until steps 1 and 2 agree.
4. Evidence offsets are rune offsets into the rendered text; never put a credential in a snippet or suggestion unmasked.
5. Return suggestions and notes as `domain.Msg(key, args...)` and add the key to both languages in `internal/i18n/catalog.go`; `TestCatalogsMatch` and `TestCheckerMessagesRenderInBothLanguages` enforce it. Never hard-code user-facing text.

## CLI rules (checklist)

- [ ] Long flags only, except `-h`; positional arguments only where declared (`Arg`). `a2h help <command>` mirrors `--help`.
- [ ] Flags carrying secrets set `Sensitive: true`; flags carrying `kind:value` identities set `Identity: true`. Error output (message, details, `input.argv`) never contains a raw phone number or email (tested by `TestErrorsNeverEchoPhoneNumbers`).
- [ ] stdout carries data only. JSON when stdout is not a terminal; `--format text` for humans; no ANSI colour.
- [ ] Errors go to stderr as `{error, message, suggestion, retryable, input}`, always JSON.
- [ ] Exit codes come from `internal/cli/exitcode.go` only: 0 ok, 1 error, 2 usage, 3 not found, 5 conflict, 10 dry run, 11 pending (approval wait), 20 revise, 21 unjudged, 22 blocked, 30-33 remote transport errors.
- [ ] Never prompt, never wait on stdin; missing required input is exit 2.
- [ ] Every write supports `--dry-run`.
- [ ] Schema changes are new migration files; never edit an applied migration.
- [ ] Policy format changes update docs/policy.md and keep `export` → `apply --prune` an empty diff (tested).

## Languages

User-facing output (check suggestions, notes, `next`) is rendered by `internal/i18n` in the brief's `knobs.language` (`en` or `zh`). Default packs exist for both (`internal/policy/default.yaml`, `default.en.yaml`; `a2h init --lang`), with examples in `examples/` and `examples/en/`. `README.md` is the source for the README translations. Keep `README.zh-CN.md` fully in sync; update `README.zh-TW.md`, `README.ja.md`, `README.es.md` and `README.pt-BR.md` when English changes. Those four may lag briefly, but must not contradict the English source. Other docs are monolingual: English files have no CJK, `*.zh-CN.md` files have no English prose; the README language switcher is an exception (`internal/archtest/docs_test.go`).

## Data rules

The repository is public. Use made-up people (张总, 李工, `example.com`, `+86138000000xx`) in examples and tests. Never commit real contacts, company rules or chat logs.
