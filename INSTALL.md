# Install a2h for an agent

[Chinese version](INSTALL.zh-CN.md)

For an agent-assisted install, give your agent this file and ask it to follow the steps from the beginning.

Run these commands in a POSIX shell (Linux, macOS, or WSL) on the machine where the agent runs; for native Windows, step 2 has a PowerShell function. Commands are non-interactive. Keep the same shell for the steps below so the exported variables stay available.

## 1. Check prerequisites

```sh
if command -v go >/dev/null 2>&1; then go version; else echo "Go is optional for the prebuilt binary"; fi
if command -v git >/dev/null 2>&1; then git --version; else echo "Git is optional for the prebuilt binary"; fi
if command -v make >/dev/null 2>&1; then make --version; fi
```

For the prebuilt binary you only need `curl`, `tar` and `sha256sum` (or `shasum` on macOS). For the other options, expect Go 1.26 or newer; Git fetches the skill and examples, and Make is required for the source build. The local CLI needs no API token.

## 2. Install the CLI

Choose one option.

### Download a prebuilt binary

Prebuilt binaries for Linux, macOS and Windows (amd64 and arm64) are attached to each [GitHub release](https://github.com/chenhg5/agent2human/releases), with a `checksums.txt` file. The function below picks the package for this machine, verifies its SHA-256 checksum, and installs `a2h` into `~/.local/bin`. The package also contains `skills/` and `examples/`, so it sets `A2H_SRC` for step 5. On Windows, use the PowerShell function below.

```sh
a2h_install() {
  version=${A2H_VERSION:-v0.12.1}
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

### Windows (PowerShell)

The same steps in PowerShell 5.1 or newer: pick the package for this machine's architecture, verify its SHA-256 checksum, and install `a2h.exe` into `%LOCALAPPDATA%\Programs\a2h`.

```powershell
function a2h_install {
  $version = if ($env:A2H_VERSION) { $env:A2H_VERSION } else { "v0.12.1" }
  $base = if ($env:A2H_BASE_URL) { $env:A2H_BASE_URL } else { "https://github.com/chenhg5/agent2human/releases/download/$version" }
  $arch = switch ($env:PROCESSOR_ARCHITECTURE) { "AMD64" { "amd64" } "ARM64" { "arm64" } default { throw "unsupported architecture $env:PROCESSOR_ARCHITECTURE" } }
  $name = "a2h_$($version.TrimStart('v'))_windows_$arch"
  $dir = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
  New-Item -ItemType Directory -Path $dir | Out-Null
  Invoke-WebRequest -UseBasicParsing -Uri "$base/$name.zip" -OutFile "$dir\$name.zip"
  Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile "$dir\checksums.txt"
  $line = Select-String -Path "$dir\checksums.txt" -Pattern " $name.zip$" | Select-Object -First 1
  if (-not $line) { throw "no checksum for $name.zip" }
  $want = ($line.Line -split '\s+')[0]
  $got = (Get-FileHash -Algorithm SHA256 "$dir\$name.zip").Hash
  if ($got -ne $want) { throw "checksum mismatch for $name.zip" }
  "$name.zip: OK"
  Expand-Archive -Path "$dir\$name.zip" -DestinationPath $dir
  $bin = Join-Path $env:LOCALAPPDATA "Programs\a2h"
  New-Item -ItemType Directory -Force -Path $bin | Out-Null
  Copy-Item "$dir\$name\a2h.exe" "$bin\a2h.exe" -Force
  $env:Path = "$bin;$env:Path"
  $env:A2H_SRC = "$dir\$name"
  if (-not ([Environment]::GetEnvironmentVariable("Path", "User") -split ';' -contains $bin)) {
    "Add $bin to your user PATH for new shells:"
    "  [Environment]::SetEnvironmentVariable('Path', [Environment]::GetEnvironmentVariable('Path', 'User') + ';$bin', 'User')"
  }
}
a2h_install; Get-Command a2h; a2h version --format json
```

Expect `OK` after the checksum, `Get-Command` to point to `%LOCALAPPDATA%\Programs\a2h\a2h.exe`, and `a2h version` to report the release version. The function prints the command that adds the directory to your user `PATH` if it is not there yet. The later steps use POSIX shell syntax; in PowerShell, `a2h skills install` (step 4) and the `a2h` commands work as shown.

### Install with Go

```sh
export GOBIN="${GOBIN:-$(go env GOPATH | cut -d: -f1)/bin}"
go install github.com/chenhg5/agent2human/cmd/a2h@v0.12.1
export PATH="$GOBIN:$PATH"
command -v a2h
test -x "$GOBIN/a2h"
```

Expect `command -v` to point to the installed executable in `$GOBIN`. `a2h version` reports the module version (for example `v0.12.1`) when you install a tagged release this way.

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

To use one a2h hub from several machines after installation, see [remote mode setup](docs/remote.md).

## 4. Install the skill

The skills are built into `a2h`. `a2h-communicate` is for writing to people; `a2h-setup` fills the address book from the user's chats (section 6). `a2h skills install` copies both skill folders into the agent's skill directory and remembers it, so `a2h self-update` (section 7) refreshes them with the binary. It replaces only the `a2h-communicate` and `a2h-setup` folders there. Run the line for your agent.

You can also install the skills first with [npx skills](https://github.com/vercel-labs/skills) (requires Node.js 22.20+):

```sh
npx skills add chenhg5/agent2human
```

By default, npx installs into the current project (for example, `.agents/skills` for Codex); `-g` installs for your user. This does not install the `a2h` executable. Once the executable is installed, run `a2h skills install --target <same skill directory>` (for example, `--target .agents/skills` from that project, or `--target claude` / `--target codex` for a user-level install). It replaces the two npx-installed a2h skills with the versions embedded in the binary and records the directory, so later `a2h self-update` refreshes them too.

**Claude Code**

```sh
a2h skills install --target claude --format json
```

Expect `"dir"` to be `~/.claude/skills` and `"recorded": true`. In a new local Claude Code session, the skills are available as `/a2h-communicate` and `/a2h-setup`. For a repository-scoped install, run `a2h skills install --target .claude/skills` in the target repository root. [Claude Code skill locations](https://code.claude.com/docs/en/skills#choose-where-skills-load)

**Codex**

```sh
a2h skills install --target codex --format json
```

Expect `"dir"` to be `~/.agents/skills`. In a new local Codex session, invoke `$a2h-communicate` or `$a2h-setup`. For a repository-scoped install, use `--target .agents/skills` in the target repository root. [Official OpenAI documentation](https://learn.chatgpt.com/docs/build-skills#where-codex-loads-local-skills)

Then check:

```sh
a2h skills list --format json
```

Expect each directory with `"installed": true` and `"up_to_date": true`.

Step 5 uses the bundled examples. If you used `go install`, fetch the repository for them; the binary download and the source build already set `A2H_SRC`.

```sh
if [ -z "${A2H_SRC:-}" ]; then
  A2H_SRC_ROOT=$(mktemp -d)
  export A2H_SRC="$A2H_SRC_ROOT/agent2human"
  git clone https://github.com/chenhg5/agent2human.git "$A2H_SRC"
fi
test -f "$A2H_SRC/examples/en/people.yaml"
```

## 5. Import and verify the bundled examples

The address book contains synthetic people only. Use the scratch database from step 3.

```sh
a2h policy validate --file "$A2H_SRC/examples/en/people.yaml" --format json
a2h policy apply --file "$A2H_SRC/examples/en/people.yaml" --format json
a2h contact find --query Dana --format json
a2h brief get --to c_dana --format json
```

Expect exit `0` from each command, `"valid": true` from validation, `c_dana` in the contact results, and a brief with a three-line limit and required approval.

```sh
check_example() {
  expected=$1
  contact=$2
  example=$3
  rc=0
  a2h draft check --to "$contact" \
    --file "$A2H_SRC/examples/en/drafts/$example.json" --format json || rc=$?
  printf '%s: exit %s (expected %s)\n' "$example" "$rc" "$expected"
  test "$rc" -eq "$expected"
}
check_example 0 c_alex pass &&
  check_example 20 c_dana revise &&
  check_example 22 c_dana blocked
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

## 7. Update

`a2h self-update` arrived after v0.7.0. If `a2h self-update --help` fails (v0.7.0 or older), install once more with step 2, setting `A2H_VERSION` to the new release; from then on a2h updates itself. Skill folders you copied by hand before are not recorded: run `a2h skills install --target …` for each once, so self-update refreshes them too.

```sh
a2h self-update --check --format json
a2h self-update --format json
```

`--check` looks up the latest release (never a pre-release) and downloads nothing. `a2h self-update` downloads this platform's package from that release, verifies its SHA-256 against the release's `checksums.txt`, replaces the `a2h` executable in place, and refreshes the skill directories `a2h skills install` recorded. Expect `"verified": true`, `"replaced": true` and those directories in `skills_updated`. If any step fails, the old `a2h` stays as it was and the error says whether a retry may help (`retryable`). Already on the latest release, it exits `0` and says so. `--version vX.Y.Z` installs a given release; an older one also needs `--yes`. `--dry-run` lists what it would do.

The checksum only protects against a damaged download; it does not prove who published the release. Signed releases come later.

a2h also checks for a new release on its own, at most once a day, in the background and with a short timeout, so no command waits for it; without a network it stays quiet. When one is out, `a2h version` shows `latest` and `update_available`, and `brief get`, `draft check` and `setup status` add `notices: [{code: "update_available", current, latest, message}]` once a day. The skills tell the agent to ask the user before updating. Set `A2H_NO_UPDATE_CHECK=1` to turn the check off entirely.

On Windows the running `a2h.exe` cannot be overwritten, so it is renamed to `a2h.exe.old` and removed the next time `a2h` starts.

## 8. Backup and moving to another computer

One file holds everything a2h knows: contacts and chats, rules, message formats, the message log, checks, approvals, voice samples and corrections, the judge setting (the name of its key's environment variable only, never the key) and avatars.

```sh
a2h backup create --output ~/a2h-backup.tar.gz --format json
```

The file is owner-only (`0600`). It has a consistent snapshot of the database, taken while a2h may be in use, the `avatars` folder and a `manifest.json` with the a2h version, schema, policy format, time and how many records of each kind it holds. It leaves out the web page's sign-in state and log, the update cache and the list of installed skills, which belong to this machine. **It contains messages and voice samples: keep it private, never send or upload it anywhere.**

On the new computer, install a2h (step 2) and restore into an empty home (no `a2h init` needed):

```sh
a2h backup restore --file ~/a2h-backup.tar.gz --dry-run --format json   # check it, compare; exit 10
a2h backup restore --file ~/a2h-backup.tar.gz --yes --format json
```

The restore checks the file first: only the entries a2h writes, every file matching the manifest's checksum, sizes within limits, and a database that passes SQLite's integrity check. A backup from a newer a2h is refused (`backup_too_new`: run `a2h self-update` first); an older one is restored and upgraded. A restore replaces all data, so it needs `--yes`; over existing data it first backs that up to `backups/` in the a2h home (`auto_backup` in the output; `a2h backup list` shows them). The swap happens all at once. If the web page is open it keeps working and shows the restored data on its next request. The restore is a policy version of its own (`a2h policy history`).

To copy only the rules and people (as text you can read and edit), use `a2h policy export > policy.yaml` and `a2h policy apply --file policy.yaml`. The web page has the same operations through its API (docs/api.md, "Backups and policy files").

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
