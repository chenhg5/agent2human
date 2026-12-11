# Install a2h for an agent

[Chinese version](INSTALL.zh-CN.md)

Run these commands in a POSIX shell (Linux, macOS, or WSL) on the machine where the agent runs. Commands are non-interactive. Keep the same shell for the steps below so the exported variables stay available.

## 1. Check prerequisites

```sh
go version
git --version
if command -v make >/dev/null 2>&1; then make --version; fi
```

For the prebuilt binary you only need `curl`, `tar` and `sha256sum` (or `shasum` on macOS). For the other options, expect Go 1.26 or newer; Git fetches the skill and examples, and Make is required for the source build. The local CLI needs no API token.

## 2. Install the CLI

Choose one option.

### Download a prebuilt binary

Prebuilt binaries for Linux, macOS and Windows (amd64 and arm64) are attached to each [GitHub release](https://github.com/chenhg5/agent2human/releases), with a `checksums.txt` file. The function below picks the package for this machine, verifies its SHA-256 checksum, and installs `a2h` into `~/.local/bin`. The package also contains `skills/` and `examples/`, so it sets `A2H_SRC` for steps 4 and 5. On Windows, download the `.zip` from the release page instead.

```sh
a2h_install() {
  version=${A2H_VERSION:-v0.5.0}
  base=${A2H_BASE_URL:-https://github.com/chenhg5/agent2human/releases/download/$version}
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case "$os" in linux|darwin) ;; *) echo "unsupported OS $os: download the .zip from the release page" >&2; return 1 ;; esac
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) echo "unsupported architecture $(uname -m)" >&2; return 1 ;;
  esac
  name="a2h_${version#v}_${os}_${arch}"
  dir=$(mktemp -d)
  curl -fsSL -o "$dir/$name.tar.gz" "$base/$name.tar.gz" || return 1
  curl -fsSL -o "$dir/checksums.txt" "$base/checksums.txt" || return 1
  grep " $name.tar.gz\$" "$dir/checksums.txt" > "$dir/sum.txt" || { echo "no checksum for $name.tar.gz" >&2; return 1; }
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$dir" && sha256sum -c sum.txt) || return 1
  else
    (cd "$dir" && shasum -a 256 -c sum.txt) || return 1
  fi
  tar -xzf "$dir/$name.tar.gz" -C "$dir" || return 1
  mkdir -p "$HOME/.local/bin"
  cp "$dir/$name/a2h" "$HOME/.local/bin/a2h" && chmod 0755 "$HOME/.local/bin/a2h" || return 1
  export PATH="$HOME/.local/bin:$PATH"
  export A2H_SRC="$dir/$name"
}
a2h_install && command -v a2h && a2h version --format json
```

Expect the checksum line to end in `OK`, `command -v` to point to `~/.local/bin/a2h`, and `a2h version` to report the release version. Set `A2H_VERSION` to install another release. If `~/.local/bin` is not on your `PATH` in new shells, add it to your shell profile.

### Install with Go

```sh
export GOBIN="${GOBIN:-$(go env GOPATH | cut -d: -f1)/bin}"
go install github.com/chenhg5/agent2human/cmd/a2h@latest
export PATH="$GOBIN:$PATH"
command -v a2h
test -x "$GOBIN/a2h"
```

Expect `command -v` to point to the installed executable in `$GOBIN`. `a2h version` reports the module version (for example `v0.5.0`) when you install a tagged release this way.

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

If you used `go install`, fetch the repository for the skill and examples. The binary download and the source build already set `A2H_SRC`.

```sh
if [ -z "${A2H_SRC:-}" ]; then
  A2H_SRC_ROOT=$(mktemp -d)
  export A2H_SRC="$A2H_SRC_ROOT/agent2human"
  git clone https://github.com/chenhg5/agent2human.git "$A2H_SRC"
fi
test -f "$A2H_SRC/skills/a2h-communicate/SKILL.md" && test -f "$A2H_SRC/skills/a2h-setup/SKILL.md"
```

Expect exit `0`: both skills are there. `a2h-communicate` is for writing to people; `a2h-setup` fills the address book from the user's chats (section 6). Run the block for your agent. These commands install the full skill folders in the local user's skill directory.

**Claude Code**

```sh
for s in a2h-communicate a2h-setup; do
  mkdir -p "$HOME/.claude/skills/$s"
  cp -R "$A2H_SRC/skills/$s/." "$HOME/.claude/skills/$s/"
  cmp "$A2H_SRC/skills/$s/SKILL.md" "$HOME/.claude/skills/$s/SKILL.md"
done
```

Expect `cmp` to exit `0` with no output. In a new local Claude Code session, the skills are available as `/a2h-communicate` and `/a2h-setup`. For a repository-scoped install, use `.claude/skills/a2h-communicate/` under the target repository root. [Claude Code skill locations](https://code.claude.com/docs/en/skills#choose-where-skills-load)

**Codex**

```sh
for s in a2h-communicate a2h-setup; do
  mkdir -p "$HOME/.agents/skills/$s"
  cp -R "$A2H_SRC/skills/$s/." "$HOME/.agents/skills/$s/"
  cmp "$A2H_SRC/skills/$s/SKILL.md" "$HOME/.agents/skills/$s/SKILL.md"
done
```

Expect `cmp` to exit `0` with no output. In a new local Codex session, invoke `$a2h-communicate` or `$a2h-setup`. For a repository-scoped install, use `.agents/skills/a2h-communicate/` under the target repository root. [Official OpenAI documentation](https://learn.chatgpt.com/docs/build-skills#where-codex-loads-local-skills)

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

## 6. First use: setup

The examples above live in a scratch database. For real use, start from an empty `~/.a2h` (unset `A2H_HOME`, then
`a2h init`) and let the agent fill the address book from the user's own chats. Ask your agent:

> Set up a2h from my Lark and Slack chats.

The agent follows the `a2h-setup` skill: it asks for consent first (what it reads, what is stored: never message
text), reads with the connections it already has, runs `a2h setup import`, asks only what a2h cannot guess (at most
two or three rounds), writes with `a2h setup apply` and opens the review page, where the user corrects guesses and
clicks "confirm all". To try the flow without real data:

```sh
a2h setup import --file "$A2H_SRC/examples/setup/candidates.json" --dry-run --format json
```

Expect exit `10` (dry run), `"people": 22`, `"merged": 2` and `"guessed": 16` in the output, and five questions.
Details: [docs/setup.md](docs/setup.md).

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
