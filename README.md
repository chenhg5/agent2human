<h1 align="center">agent2human</h1>
<p align="center"><b>Give your agents rules for talking to real people.</b></p>
<p align="center">
  <a href="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml"><img src="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT license"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.26 or later"></a>
</p>
<p align="center"><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="INSTALL.md">Install</a></p>

Claude Code and Codex can each draft a message. Put several agents on the same team and one messages the wrong person, another asks the same question for the third time, and a third tells a customer “definitely Thursday.” Soon the boss is reading a wall of text and an internal schedule or API token has gone out. A prompt is a poor place to keep a shared address book, personal preferences, and rules you can actually check.

**a2h is a local CLI backed by a SQLite file.** Store your communication principles, relationship roles, scenarios, contact directory, and each person's preferences. Before the agent writes, `a2h brief get` tells it how to approach this person in this situation. After it writes, `a2h draft check` checks the draft against the same policy.

## A draft a2h blocks

The agent is updating 张总 (the boss) about a delay:

```text
张总好！🙂 支付接口联调延期了，我们一定周四搞定。
周五的演示要改成下周一吗？
要我通知李工吗？
需要我更新排期表吗？
```

**Exit 22 · blocked.** Here are the failed checks from a real run, with evidence and suggestions in the CLI's original language.

| Rule · Source | Evidence | Suggestion |
| --- | --- | --- |
| `no_commitment`<br>`global` | 「一定」 | 去掉承诺用语「一定」：未经本人确认的日期、价格和范围改成「预计」「计划」 (excerpt) |
| `boss_no_emoji`<br>`role:boss` | 「🙂」 | 去掉全部表情（现在 1 个） |
| `knob:length.max_lines`<br>`contact:c_zhang` | 「需要我更新排期表吗？」 | 压缩到 3 行：结论 + 影响 + 请求，现在 4 行 |
| `one_core_ask`<br>`global` | 「周五的演示要改成下周一吗？」<br>「要我通知李工吗？」<br>「需要我更新排期表吗？」 | 一条消息最多问 2 个问题（现在 3 个）：合并成一个核心请求 (excerpt) |

A revised draft keeps the impact and one request:

```text
张总，支付接口联调延期，周五演示可能受影响。
周四能否完成还在确认。
建议将演示改到下周一，您看可以吗？
```

**Exit 0 · pass.** The brief still says `approval: required` for 张总. Hand the draft to the person who can approve it. M0 reports that requirement for the caller.

## Why a2h

### 👥 Write for the person receiving it

Look up 张总 or 李工 by name or role. A delay update for the boss can require three lines and zero emoji, while a note to a peer can leave room for more questions. The agent gets those preferences from the brief each time it writes.

### 🔎 See where every check comes from

The brief gives the source of each rule or style setting. The checker returns rule IDs, evidence from the draft, and suggested changes. Numeric limits take the strictest applicable value. Plain text and structured JSON drafts use the same checks.

### 🤖 Give agents a CLI they can drive

a2h follows the [agent-cli-guide](https://github.com/Johnixr/agent-cli-guide): discover commands with `schema`, get JSON on stdout and errors on stderr, preview writes with `--dry-run`, and branch on the exit code. The CLI never prompts.

### 🔒 Keep policy local

One SQLite database lives at `$A2H_HOME/a2h.db` (default `~/.a2h/a2h.db`). The CLI and deterministic checks run locally with no account, API token, or model call. Use YAML to import and export policy packs.

## Quick start

Allow about five minutes. You need Go 1.26+, Git, and Make. This walkthrough uses a scratch database and synthetic contacts.

```sh
git clone https://github.com/chenhg5/agent2human.git
cd agent2human
make build
export PATH="$PWD/bin:$PATH"
export A2H_HOME="$(mktemp -d)"

a2h init
a2h policy apply --file examples/people.yaml
a2h contact find --query '张'
a2h brief get --to c_zhang --scenario bad_news
```

The lookup returns `c_zhang`. The brief shows the effective policy, including the three-line limit, no emoji, and the approval requirement. Reproduce the two drafts above with the same contact and scenario:

```sh
cat > "$A2H_HOME/before.json" <<'JSON'
{"text":"张总好！🙂 支付接口联调延期了，我们一定周四搞定。\n周五的演示要改成下周一吗？\n要我通知李工吗？\n需要我更新排期表吗？"}
JSON
cat > "$A2H_HOME/after.json" <<'JSON'
{"text":"张总，支付接口联调延期，周五演示可能受影响。\n周四能否完成还在确认。\n建议将演示改到下周一，您看可以吗？"}
JSON

rc=0
a2h draft check --to c_zhang --scenario bad_news --file "$A2H_HOME/before.json" --format json || rc=$?
test "$rc" -eq 22
a2h draft check --to c_zhang --scenario bad_news --file "$A2H_HOME/after.json" --format json
```

**Installing for an agent?** Follow [INSTALL.md](INSTALL.md) for both build options, skill setup, and verification. See the [five-minute walkthrough](docs/quickstart.md) and [examples](examples/README.md) for more sample runs.

## How it works

```mermaid
flowchart LR
    A["Principles"] --> B["Roles"] --> C["Scenario"] --> D["Channel"] --> E["Contact"]
    E --> F["a2h brief get"] --> G["Agent drafts"] --> H["a2h draft check"]
```

The resolver combines the relevant layers into a brief with source information, rendered draft checks, and approval guidance. As part of review, the checker reports one of these results:

| Exit | Verdict | What the agent should do |
| --- | --- | --- |
| `0` | `pass` | Read the approval guidance and hand off the checked draft. |
| `20` | `revise` | Apply the suggestions and check the draft again. |
| `22` | `blocked` | Stop and address the mandatory rule violations before proceeding. |

## Commands

| Command | Purpose |
| --- | --- |
| `a2h init` | Create the database and load default policy. |
| `a2h policy validate\|apply\|export` | Check, load, or export a policy pack. |
| `a2h contact find\|get\|list` | Look up people and their relationships. Use `a2h contact --help` for contact and identity management. |
| `a2h role\|scenario\|rule list\|get` | Inspect the policy catalog. |
| `a2h brief get` | Resolve policy for a recipient, scenario, and optional channel. |
| `a2h draft check` | Run deterministic checks on a draft. |
| `a2h schema [command]` · `a2h version` | Discover commands or verify the installed CLI. |

See the [CLI reference](docs/cli.md) and [policy pack format](docs/policy.md) for flags and examples.

## Roadmap

- **M0, available today.** Local Go CLI and SQLite policy store, layered briefs, deterministic draft checks, agent skill, and synthetic examples. Sending, a server, a web UI, and model scoring are outside the current implementation.
- **Planned.** Local web policy management and preview, model-based review with calibration, then tracked requests and human approval. Channel sending and reply handling are optional later integrations.

## License

[MIT](LICENSE)
