<h1 align="center">agent2human</h1>
<p align="center"><b>Give your agents rules for talking to real people.</b></p>
<p align="center">
  <a href="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml"><img src="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/chenhg5/agent2human/releases/latest"><img src="https://img.shields.io/github/v/release/chenhg5/agent2human" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT license"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.26 or later"></a>
</p>
<p align="center"><a href="README.md">English</a> · <a href="README.zh-CN.md">Chinese</a> · <a href="INSTALL.md">Install</a></p>

Claude Code and Codex can each draft a message. Put several agents on the same team and one messages the wrong person, another asks the same question for the third time, and a third tells a customer “definitely Thursday.” Soon the boss is reading a wall of text and an internal schedule or API token has gone out. A prompt is a poor place to keep a shared address book, personal preferences, and rules you can actually check.

**a2h is a local CLI backed by a SQLite file.** Store your communication principles, relationship roles, message formats, contact directory, and each person's preferences. Before the agent writes, `a2h brief get` tells it how to approach this person. After it writes, `a2h draft check` checks the draft against the same policy.

![The a2h workbench showing Dana Chen and her communication rules](docs/images/ui-person-en.png)

## A draft a2h blocks

The agent is updating Dana Chen, the CEO, about a delay:

```text
Hi Dana! 🙂 The payment API integration is delayed, but we will definitely be done Thursday.
Should we move Friday's demo to next Monday?
Should I let Alex know?
Do you want me to update the schedule?
```

**Exit 22, blocked.** These are the failed checks from a real run with the English default policy:

| Rule and source | Evidence | Suggestion |
| --- | --- | --- |
| `no_commitment`<br>`global` | "definitely" | Remove the promise "definitely": for dates, prices and scope your human has not confirmed, say "expected" or "planned" and offer to confirm |
| `boss_no_emoji`<br>`role:boss` | "🙂" | Remove all emoji (now 1) |
| `knob:length.max_lines`<br>`contact:c_dana` | "Do you want me to update the schedule?" | Cut to 3 lines: conclusion + impact + request (now 4 lines) |
| `one_core_ask`<br>`global` | "Should we move Friday's demo to next Monday?"<br>"Should I let Alex know?"<br>"Do you want me to update the schedule?" | Ask at most 2 questions in one message (now 3): merge them into one core request, or move the others to a follow-up |

A revised draft keeps the impact and one request:

```text
Dana, the payment API integration is delayed and Friday's demo may be affected.
We are still confirming whether Thursday is realistic.
I suggest moving the demo to next Monday. Does that work for you?
```

**Exit 0, ok** (after a subagent judged the tone: without a judge the first check is exit 21, `unjudged`). The brief still says `approval: required` for Dana, so the agent shows the draft to the person who can approve it before sending it by its own means, then records it with `a2h message log add`. a2h does not send messages.

## Why a2h

### Write for the person receiving it

Look up Dana or Alex by name or role. A delay update for the CEO can require three lines and zero emoji, while a note to a peer can leave room for more questions. The agent gets those preferences from the brief each time it writes.

### See where every check comes from

The brief gives the source of each rule or style setting. The checker returns rule IDs, evidence from the draft, and suggested changes. Numeric limits take the strictest applicable value. Plain text and structured JSON drafts use the same checks.

### Give agents a CLI they can drive

a2h follows the [agent-cli-guide](https://github.com/Johnixr/agent-cli-guide): discover commands with `schema`, get JSON on stdout and errors on stderr, preview writes with `--dry-run`, and branch on the exit code. The CLI never prompts.

### Keep policy local

One SQLite database lives at `$A2H_HOME/a2h.db` (default `~/.a2h/a2h.db`). The CLI and deterministic checks run locally with no account, API token, or model call. Use YAML to import and export policy packs.

### Find the person on any platform, keep a record

a2h does not send; your agent sends with whatever it has (an API, a CLI, computer use in WeChat or Lark, or you). `a2h contact reach --to c_jordan --platform wechat` tells it exactly which account to message and when not to. After sending, `a2h message log add` records what went to whom, flagging text that changed after the check, sends without a check and missing approvals. See [contacts](docs/contacts.md) and the [message log](docs/records.md).

### English or Chinese

`a2h init --lang en` loads the English default policy and `a2h init` the Chinese one. Check results, suggestions and next steps follow the recipient's locale, so an English team sees English output throughout. Locale is also a policy layer of its own: how people in `en-US` or `zh-CN` address each other and how directly they say no live there, not in a translation.

## Quick start

No Go toolchain? [Download a prebuilt binary](INSTALL.md#download-a-prebuilt-binary) instead, or run `go install github.com/chenhg5/agent2human/cmd/a2h@latest`.

Allow about five minutes. You need Go 1.26+, Git, and Make. This walkthrough uses a scratch database and synthetic contacts.

```sh
git clone https://github.com/chenhg5/agent2human.git
cd agent2human
make build
export PATH="$PWD/bin:$PATH"
export A2H_HOME="$(mktemp -d)"

a2h init --lang en
a2h policy apply --file examples/en/people.yaml
a2h contact find --query Dana
a2h brief get --to c_dana
```

The lookup returns `c_dana`. The brief shows the effective policy, including the three-line limit, no emoji, and the approval requirement. Reproduce the two drafts above with the same contact:

```sh
cat > "$A2H_HOME/before.json" <<'JSON'
{"text":"Hi Dana! 🙂 The payment API integration is delayed, but we will definitely be done Thursday.\nShould we move Friday's demo to next Monday?\nShould I let Alex know?\nDo you want me to update the schedule?"}
JSON
cat > "$A2H_HOME/after.json" <<'JSON'
{"text":"Dana, the payment API integration is delayed and Friday's demo may be affected.\nWe are still confirming whether Thursday is realistic.\nI suggest moving the demo to next Monday. Does that work for you?"}
JSON

rc=0
a2h draft check --to c_dana --file "$A2H_HOME/before.json" --format json || rc=$?
test "$rc" -eq 22
a2h draft check --to c_dana --file "$A2H_HOME/after.json" --format json
```

**Installing for an agent?** Follow [INSTALL.md](INSTALL.md) for both build options, skill setup, and verification. See the [five-minute walkthrough](docs/quickstart.md) and [examples](examples/README.md) for more sample runs.

## How it works

```mermaid
flowchart LR
    A["Principles"] --> B["Roles"] --> D["Channel"] --> E["Contact"]
    E --> F["a2h brief get"] --> G["Agent drafts"] --> H["a2h draft check"]
```

The resolver combines the relevant layers into a brief with source information, rendered draft checks, and approval guidance. As part of review, the checker reports one of these results:

| Exit | Verdict | What the agent should do |
| --- | --- | --- |
| `0` | `ok` | Good to send: rules and tone were checked. Get approval if the gate requires it, send by your own means, then `a2h message log add`. |
| `20` | `revise` | Apply the suggestions and check the draft again. |
| `21` | `unjudged` | The rules pass; tone and judgment still need a look. Not a block: have a subagent answer `judge_prompt`, then `a2h draft judge`. With a judge set up (`a2h judge set`: a model, a decision model or a command), a2h asks it directly. |
| `22` | `blocked` | Stop and address the mandatory rule violations before proceeding. Insulting or belittling anyone is always blocked. |

## Commands

| Command | Purpose |
| --- | --- |
| `a2h init` | Create the database and load default policy. |
| `a2h policy validate\|apply\|export` | Check, load, or export a policy pack. |
| `a2h contact find\|get\|list` | Look up people and their relationships; `find --about` proposes who handles a matter; `find --account` finds who a platform account belongs to. Use `a2h contact` for contact and account management. |
| `a2h group …` · `a2h attribute …` | Projects, teams and chats with each member's role in them; custom attributes such as a customer tier. A chat can be a recipient. |
| `a2h contact reach` · `a2h platform list` | How to find a person on a platform (accounts unmasked, quiet hours); the known platforms and their fields. |
| `a2h role\|rule\|format list\|get` | Inspect the policy catalog. |
| `a2h brief get` | Resolve policy for a recipient and optional channel, with the message format to use. |
| `a2h draft check` | Run deterministic checks on a draft; returns a `check_id`. |
| `a2h message log add\|list\|get\|prune` | Record what was sent by any means, and review it. |
| `a2h schema [command]` · `a2h version` | Discover commands or verify the installed CLI. |

See the [CLI reference](docs/cli.md) and [policy pack format](docs/policy.md) for flags and examples.

## Local web interface

Run `a2h ui` to open the local workbench: each person's and chat's rules by where they come from, how to write to them, trying a message before it goes out, the checking model, and the log of what was sent. People and rules can be edited there. See the [web interface guide](docs/ui.md).

### What it looks like

**Rules by source.** See which rules come from the work pack, language, roles, tags, and this person.

![Dana Chen's rules grouped by source](docs/images/ui-rules-en.png)

**Try a message.** A blocked phrase is highlighted with the rule and a concrete suggestion.

![A blocked draft with highlighted evidence and a suggested change](docs/images/ui-try-en.png)

**Approval.** A waiting draft shows why it needs your review and what the agent proposes to send.

![A pending approval for Dana Chen](docs/images/ui-approval-en.png)

**Message formats.** Define the parts once and preview the result as a Feishu card.

![A weekly report format with a Feishu card preview](docs/images/ui-format-en.png)

## Roadmap

- **Available today.** Local Go CLI and SQLite policy store, layered briefs, deterministic draft checks, platform accounts and `contact reach`, a message log, groups and chats, familiarity, custom attributes, `contact find --about`, agent skill, synthetic examples, and a local web workbench.
- **Planned.** Model-based review with calibration, then tracked requests and human approval. Channel sending and reply handling are optional later integrations.

## Disclaimer

a2h is provided “as is,” without warranty, under the MIT License. You are responsible for how you and your agents use it and for the messages sent: comply with applicable laws and platform terms, and respect recipients’ rights, including privacy, consent, anti-spam rules, and disclosure of automated or AI-written messages where required. Do not use a2h for illegal or unlawful purposes, including fraud, impersonation, harassment, spam, deceptive manipulation, or collecting personal data without a lawful basis. The authors are not liable for misuse.

## License

[MIT](LICENSE)
