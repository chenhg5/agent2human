# Install a2h for an agent

[Chinese version](INSTALL.zh-CN.md)

Run these commands in a POSIX shell (Linux, macOS, or WSL) on the machine where the agent runs. Commands are non-interactive. Keep the same shell for the steps below so the exported variables stay available.

## 1. Check prerequisites

```sh
go version
git --version
if command -v make >/dev/null 2>&1; then make --version; fi
```

Expect Go 1.26 or newer. Git fetches the skill and examples. Make is required for the source-build option. Its version command should succeed before you choose that option. The local CLI needs no API token.

## 2. Install the CLI

Choose one option.

### Install with Go

```sh
export GOBIN="${GOBIN:-$(go env GOPATH | cut -d: -f1)/bin}"
go install github.com/chenhg5/agent2human/cmd/a2h@latest
export PATH="$GOBIN:$PATH"
command -v a2h
test -x "$GOBIN/a2h"
```

Expect `command -v` to point to the installed executable in `$GOBIN`. A Go-installed binary may report `dev` as its a2h version because this build skips the Makefile's version flags.

### Build from a checkout

```sh
A2H_SRC_ROOT=$(mktemp -d)
export A2H_SRC="$A2H_SRC_ROOT/agent2human"
git clone https://github.com/chenhg5/agent2human.git "$A2H_SRC"
(cd "$A2H_SRC" && make build)
export PATH="$A2H_SRC/bin:$PATH"
command -v a2h
test -x "$A2H_SRC/bin/a2h"
```

Expect `command -v` to point to `$A2H_SRC/bin/a2h`. If Make used the repository defaults, `a2h version` includes the short commit hash.

## 3. Verify the interface and initialize SQLite

```sh
a2h version --format json
a2h schema
a2h schema draft check
```

Expect exit `0` from all three. `version` reports the CLI, Go, SQLite schema, and policy format versions. `schema` prints the command tree as JSON, and `schema draft check` prints that command's interface.

Use an isolated data directory to try the synthetic examples. Keep this `A2H_HOME` for the rest of the walkthrough.

```sh
export A2H_HOME="$(mktemp -d)"
a2h init --lang en --format json
test -f "$A2H_HOME/a2h.db"
ls -ld "$A2H_HOME" "$A2H_HOME/a2h.db"
```

Expect exit `0` and the database path in the result. `--lang en` loads the English default policy, so check results and suggestions are in English; leave it out for the Chinese policy. The directory should show `drwx------` (0700) and the database `-rw-------` (0600) on POSIX filesystems.

## 4. Install the skill

If you used `go install`, fetch the repository for the skill and examples. The source-build option already set `A2H_SRC`.

```sh
if [ -z "${A2H_SRC:-}" ]; then
  A2H_SRC_ROOT=$(mktemp -d)
  export A2H_SRC="$A2H_SRC_ROOT/agent2human"
  git clone https://github.com/chenhg5/agent2human.git "$A2H_SRC"
fi
test -f "$A2H_SRC/skills/a2h-communicate/SKILL.md"
```

Expect exit `0` and the bundled skill manifest. Run the block for your agent. These commands install the full skill folder in the local user's skill directory.

**Claude Code**

```sh
mkdir -p "$HOME/.claude/skills/a2h-communicate"
cp -R "$A2H_SRC/skills/a2h-communicate/." "$HOME/.claude/skills/a2h-communicate/"
cmp "$A2H_SRC/skills/a2h-communicate/SKILL.md" "$HOME/.claude/skills/a2h-communicate/SKILL.md"
```

Expect `cmp` to exit `0` with no output. In a new local Claude Code session, the skill is available as `/a2h-communicate`. For a repository-scoped install, use `.claude/skills/a2h-communicate/` under the target repository root. [Claude Code skill locations](https://code.claude.com/docs/en/skills#choose-where-skills-load)

**Codex**

```sh
mkdir -p "$HOME/.agents/skills/a2h-communicate"
cp -R "$A2H_SRC/skills/a2h-communicate/." "$HOME/.agents/skills/a2h-communicate/"
cmp "$A2H_SRC/skills/a2h-communicate/SKILL.md" "$HOME/.agents/skills/a2h-communicate/SKILL.md"
```

Expect `cmp` to exit `0` with no output. In a new local Codex session, invoke `$a2h-communicate`. For a repository-scoped install, use `.agents/skills/a2h-communicate/` under the target repository root. [Official OpenAI documentation](https://learn.chatgpt.com/docs/build-skills#where-codex-loads-local-skills)

## 5. Import and verify the bundled examples

The address book contains synthetic people only. Use the scratch database from step 3.

```sh
a2h policy validate --file "$A2H_SRC/examples/en/people.yaml" --format json
a2h policy apply --file "$A2H_SRC/examples/en/people.yaml" --format json
a2h contact find --query Dana --format json
a2h brief get --to c_dana --scenario bad_news --format json
```

Expect exit `0` from each command, `"valid": true` from validation, `c_dana` in the contact results, and a brief with a three-line limit and required approval.

```sh
check_example() {
  expected=$1
  contact=$2
  scenario=$3
  example=$4
  rc=0
  a2h draft check --to "$contact" --scenario "$scenario" \
    --file "$A2H_SRC/examples/en/drafts/$example.json" --format json || rc=$?
  printf '%s: exit %s (expected %s)\n' "$example" "$rc" "$expected"
  test "$rc" -eq "$expected"
}
check_example 0 c_alex ask_info pass &&
  check_example 20 c_dana status_update revise &&
  check_example 22 c_dana bad_news blocked
```

The JSON verdicts should be `pass` (0), `revise` (20), and `blocked` (22). The function captures expected nonzero statuses so it works in scripts with `set -e`. CLI errors such as invalid arguments use separate exit codes and JSON on stderr. [Complete exit code reference](docs/cli.md#exit-codes)

## Troubleshooting

- **`a2h: command not found`.** Run `command -v a2h`. Reapply the `PATH` export from step 2 in the agent's shell and run `a2h version`.
- **Where is the database?** Run `printf '%s\n' "${A2H_HOME:-$HOME/.a2h}/a2h.db"`. Unset `A2H_HOME` to use `~/.a2h`, or set it to a stable, writable directory for the agent.
- **Permissions.** Run `ls -l "${A2H_HOME:-$HOME/.a2h}/a2h.db"`. a2h creates and opens the database with owner-only mode 0600. The agent's OS user needs access to the directory and database.
- **Already initialized.** `a2h init` reports `already_initialized` (exit 5). To start fresh while keeping the existing database, run the block below. `a2h init --force` deletes the current database and its data. Use it only when you intend to discard that database.

```sh
export A2H_HOME="$(mktemp -d)"
a2h init --lang en --format json
test -f "$A2H_HOME/a2h.db"
```

Expect exit `0` and a new database seeded with the English default policy.
