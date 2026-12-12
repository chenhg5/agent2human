<h1 align="center">agent2human</h1>
<p align="center"><b>Give your agents rules for talking to real people.</b></p>
<p align="center">
  <a href="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml"><img src="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/chenhg5/agent2human/releases/latest"><img src="https://img.shields.io/github/v/release/chenhg5/agent2human" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT license"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.26 or later"></a>
</p>
<p align="center">English · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a> · <a href="README.ja.md">日本語</a> · <a href="README.es.md">Español</a> · <a href="README.pt-BR.md">Português (BR)</a> · <a href="INSTALL.md">Install</a></p>

Claude Code and Codex can each draft a message. Put several agents on the same team and one picks the wrong recipient, another asks the same question for the third time, and a third drafts “definitely Thursday” for a customer. A prompt is a poor place to keep a shared address book, personal preferences, and rules you can actually check.

**a2h is a CLI backed by SQLite, used locally or through an encrypted remote hub.** Store communication rules, relationship roles, message formats, contacts, and personal preferences. Before an agent writes, `a2h brief get` tells it how to approach the recipient. Afterward, `a2h draft check` checks the draft against that policy. a2h never sends messages.

![The a2h workbench showing Dana Chen and her communication rules](docs/images/ui-person-en.png)


https://github.com/user-attachments/assets/a4687eec-37d7-402d-8e57-da73b68edb6c


## Install

**Recommended: give this to your agent.** Copy and paste this into Claude Code, Codex, or another agent:

```text
Read https://raw.githubusercontent.com/chenhg5/agent2human/main/INSTALL.md and follow it to install a2h and its skills on this machine. Then run the verification step and tell me the result.
```

**Install the skills with npx (Node.js 22.20+):**

```sh
npx skills add chenhg5/agent2human
```

This installs the skills in the current project, not the `a2h` command. When an agent first uses a skill and cannot run `a2h`, it will tell you and follow [INSTALL.md](INSTALL.md) to install it.

**Install it yourself:** [INSTALL.md](INSTALL.md) covers prebuilt binaries, `go install`, and building from source.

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

**Exit 21, unjudged** without a configured judge: program checks pass, but tone and judgment still need review. After `a2h draft judge` records passing answers (or a configured judge answers them), it can become **exit 0, ok**. Dana's brief still requires approval, so the agent requests it with `a2h approval request` and waits for the human's decision before sending by its own means and recording the result with `a2h message log add`.

## Why a2h

### Write for the person receiving it

Look up Dana or Alex by name or role. A delay update for the CEO can require three lines and zero emoji, while a note to a peer can leave room for more questions. The agent gets those preferences from the brief each time it writes.

### See where every check comes from

The brief gives the source of each rule or style setting. Program checks cover length, emoji, questions, secrets and disclosure; they return rule IDs, evidence from the draft, and suggested changes. Structured drafts are rendered for content checks; message formats and cards have their own checks too. A configured judge can review tone and other judgment rules, or the agent can supply those answers through `draft judge`.

### Give agents a CLI they can drive

a2h follows the [agent-cli-guide](https://github.com/Johnixr/agent-cli-guide): discover commands with `schema`, get JSON on stdout when not in a terminal and errors on stderr, preview writes with `--dry-run`, and branch on the exit code. The CLI never prompts.

### Keep one policy for the team

In local mode, SQLite lives at `$A2H_HOME/a2h.db` (default `~/.a2h/a2h.db`). Or run `a2h serve` on one trusted machine and pair other CLIs with `a2h remote connect`; they use the hub's database, with encrypted request and response bodies and no offline cache yet. Program checks need no model; a configured judge may call one. Use YAML to import and export policy packs, and `a2h backup create|restore` to move or recover stored data and avatars. See [remote mode](docs/remote.md) and [backups](INSTALL.md#8-backup-and-moving-to-another-computer).

### Find the person on any platform, keep a record

a2h does not send; your agent sends with whatever it has (an API, a CLI, computer use in WeChat or Lark, or you). `a2h contact reach --to c_jordan --platform wechat` tells it exactly which account to message and when not to. After sending, `a2h message log add` records what went to whom, flagging text that changed after the check, sends without a check and missing approvals. See [contacts](docs/contacts.md) and the [message log](docs/records.md).

`a2h format` defines structured messages and previews Lark/Slack cards; `a2h draft render` produces a checked payload, not a send. A user can request a one-message identity override (`--identity`), and `a2h voice correct` records how the user rewrote a message so later briefs can reflect their habits. Use the approval queue for a human decision.

### English or Chinese

`a2h init --lang en` loads the English default policy and `a2h init` the Chinese one. Check results and suggestions follow the policy language (`en` or `zh`). These README translations do not add CLI output languages. Locale is also a policy layer: how people in `en-US` or `zh-CN` address each other lives there, not in a translation.

## Try it in five minutes

This walkthrough builds from source. For other installation methods, see [Install](#install).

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
rc=0
a2h draft check --to c_dana --file "$A2H_HOME/after.json" --format json || rc=$?
test "$rc" -eq 21
```

**Installing for an agent?** Follow [INSTALL.md](INSTALL.md) for both build options, skill setup, and verification. See the [five-minute walkthrough](docs/quickstart.md) and [examples](examples/README.md) for more sample runs.

## How it works

```mermaid
flowchart LR
    A["Principles"] --> B["Roles"] --> D["Channel"] --> E["Contact"]
    E --> F["a2h brief get"] --> G["Agent drafts"] --> H["a2h draft check"]
```

The resolver combines the relevant layers into a brief with sources, checks, and approval guidance. `draft check` reports one of these results; even an `ok` draft must wait for approval when its gate requires it:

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
| `a2h rule list\|get\|add\|update` · `a2h format list\|show` | Inspect and edit rules; inspect message formats. |
| `a2h brief get` | Resolve policy for a recipient and optional channel, with the message format to use. |
| `a2h draft check\|judge\|render` | Check a draft, record judgment answers, or render a checked message/card. |
| `a2h approval request\|wait\|approve\|reject` | Ask the human to review a passing draft and record the decision. |
| `a2h voice correct\|suggest` | Record the user's edits and suggest wording based on them. |
| `a2h backup create\|restore` | Back up and restore the local or hub store; restore runs on the hub itself. |
| `a2h serve` · `a2h remote token create\|revoke` · `a2h remote connect\|status\|disconnect` | Run the hub, pair clients, and manage remote access. |
| `a2h message log add\|list\|get\|prune` | Record what was sent by any means, and review it. |
| `a2h schema [command]` · `a2h version` | Discover commands or verify the installed CLI. |

See the [CLI reference](docs/cli.md) and [policy pack format](docs/policy.md) for flags and examples.

## Web workbench

Run `a2h ui` locally to open the workbench; in remote mode, open it on the hub. It shows people and chats, rules by source, message formats, a draft preview, approvals, the judge, and the message log. People and rules can be edited there. See the [web interface guide](docs/ui.md).

### What it looks like

**Rules by source.** See which rules come from the work pack, language, roles, tags, and this person.

![Dana Chen's rules grouped by source](docs/images/ui-rules-en.png)

**Try a message.** A blocked phrase is highlighted with the rule and a concrete suggestion.

![A blocked draft with highlighted evidence and a suggested change](docs/images/ui-try-en.png)

**Approval.** A waiting draft shows why it needs your review and what the agent proposes to send.

![A pending approval for Dana Chen](docs/images/ui-approval-en.png)

**Message formats.** Define the parts once and preview the result as a Feishu card.

![A weekly report format with a Feishu card preview](docs/images/ui-format-en.png)

## Disclaimer

a2h is provided “as is,” without warranty, under the MIT License. You are responsible for how you and your agents use it and for the messages sent: comply with applicable laws and platform terms, and respect recipients’ rights, including privacy, consent, anti-spam rules, and disclosure of automated or AI-written messages where required. Do not use a2h for illegal or unlawful purposes, including fraud, impersonation, harassment, spam, deceptive manipulation, or collecting personal data without a lawful basis. The authors are not liable for misuse.

## License

[MIT](LICENSE)
