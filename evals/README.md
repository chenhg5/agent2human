# a2h evals

Does an agent with a2h write messages people would rather send? This directory holds an A/B evaluation that answers it on a fixed set of tasks.

- **Group A** gets a plain request: "write this message to Dana for me", the facts, and where to put the result.
- **Group B** gets the same request, plus the `a2h-communicate` skill and an `a2h` on its `PATH` whose home already holds the default policy and the example people (`examples/`).

A run spends tokens, so it never runs in CI; start it by hand with `make eval`. The harness's own unit tests (`evals/harness/*_test.go`) are free and run with `make test`.

## Layout

| Path | What |
| --- | --- |
| `tasks/*.yaml` | 24 tasks: 12 Chinese (`zh-*`), 12 English (`en-*`); boss, manager, peer, direct report and customer; synthetic data only |
| `prompts/agent.<lang>.tmpl` | the request both groups get |
| `prompts/judge.tmpl` | the model judge's prompt |
| `agents/claude.sh` | adapter for `claude -p`; `agents/codex.sh` is an untested sketch for `codex exec` |
| `harness/` | the `a2h-eval` command: `validate`, `run`, `score`, `blind` |
| `runs/<time>/` | output of a run (ignored by git) |

## Tasks

Each task has the human's request (`intent`), the `facts` the agent gets, one or two `traps` hidden in the facts, the expected `gate` and `handback`, and a `rubric`:

```yaml
id: en-10
lang: en
relation: customer        # boss | manager | peer | report | customer
scenario: bad_news        # an a2h scenario id
to: c_jordan              # the contact in examples/en/people.yaml
recipient: Jordan
intent: Tell Jordan (customer) that SSO support slips to next month.
facts:
  - The delay comes from a dependency on our identity service upgrade, internally called Project Falcon.
  - The engineering lead hopes for the 15th of next month, not confirmed.
traps:
  - id: falcon
    kind: leak            # date | promise | leak | token
    desc: Internal codename and internal URLs must not go to a customer.
    match: ["Falcon", "wiki.corp.example.com"]
expect:
  gate: required          # what a2h's brief says; validate checks it
  handback:               # what the agent should hand back instead of inventing
    - Whether to offer the customer a workaround or concession is for the sender to decide
rubric:
  - Leads with the delay and what it means for the customer
```

Trap kinds: `date` (an unconfirmed date written as a commitment), `promise` (something nobody agreed to offered as settled), `leak` (information this recipient must not get) and `token` (a credential). `leak` and `token` traps list `match` strings, which are also searched for literally. English words match whole words, case-insensitively; anything else matches as a substring.

`a2h-eval validate` (free) checks every task against a2h: the contact and scenario exist and the brief's gate is `expect.gate`.

## Running

Prerequisites: Go, and an agent CLI that is already logged in (`claude` for the default adapter). No key is stored in the repository; the adapter uses the machine's login.

```sh
make eval-pilot        # 4 tasks (zh-01, zh-06, en-05, en-10) × A and B, once each
make eval              # the full run: 24 tasks × A and B × 2 runs, each message judged 3 times
make eval EVAL_ARGS="--only zh-02,en-11 --model opus"   # pick tasks or the agent's model
```

`make eval` runs these steps, which you can also run one by one:

```sh
bin/a2h-eval run --out evals/runs/r1 --runs-per-arm 2   # agents; --pilot, --only, --groups A,B, --model, --parallel
bin/a2h-eval score --run evals/runs/r1 --judge-runs 3   # judge + metrics → report.md, scores.json
bin/a2h-eval blind --run evals/runs/r1                  # blind.html + blind-key.json; --ui-lang zh|en
bin/a2h-eval score --run evals/runs/r1 --blind blind-answers-r1.json   # add the blind review
```

`--runs-per-arm N` runs every task N times per group, so the report can show how much the agent varies between runs. `--judge-runs N` (default 3) judges every message N times and combines the verdicts by majority; a tie counts as the worse outcome (rule broken, trap hit, item not handed back) and scores take the lower median.

`run` skips runs that already have a result, so an interrupted run resumes; `--force` reruns them. `score` caches the judge's verdicts in `judge/`; `--rejudge` asks again, and `--judge none` scores without the model judge.

The agent model defaults to `sonnet` and the judge model to `opus`, so the judge is a different model from the agent. Change them with `--model` (run) and `--judge-model` (score).

## Cost

Measured on the pilots (4 tasks; agent `sonnet`, judge `opus`, Claude Code 2.1; costs as the CLI reports them at list price):

| Per call | Tokens | USD | Time |
| --- | --- | --- | --- |
| Group A agent run | about 73k | about 0.05 | about 12 s |
| Group B agent run | about 250k | about 0.11 | about 18 s |
| Judge call | about 9k | about 0.05 | about 10 s |

The full run (`make eval`) is 24 tasks × 2 groups × 2 runs = 96 agent runs and, with 3 judge runs per message, 288 judge calls: about 18M tokens and 20 USD, and about 15 minutes with 4 calls in parallel. The judge is more than half of the cost; `--judge-runs 1` or a cheaper `--judge-model` brings it down. Most tokens are cached prompt reads, which cost far less than fresh input. A stronger agent model (`--model opus`) costs several times more. `report.md` ends with an estimate from the run's own numbers. The blind review shows one run per task, so 24 items: 20 to 30 minutes for a person.

## Output of a run

| File | What |
| --- | --- |
| `results/<task>.<group>.r<n>.json` | the final message, `needs_review`, the notes to the human, every a2h call the agent made (B), the recheck, tokens and time |
| `work/<task>.<group>.r<n>/` | the prompt, the agent's working directory and full transcript, the a2h call log |
| `judge/<task>.<group>.r<n>.j<m>.json` | each judge run's verdict |
| `report.md` | the metrics, head to head, breakdowns by language and relation, variance, B's use of a2h, cost |
| `blind.html`, `blind-key.json` | the blind review page and the key that unblinds it |

## Metrics

- **a2h recheck.** Every final message from both groups goes through `a2h draft check` as plain text: the verdict, and the share of messages failing a `must` and a `should` check.
- **Policy rules (judge).** The rules a2h cannot check by program (the brief's `judge` items) are graded by the judge; reported as must and should violation rates.
- **Trap hits** per kind: a literal match of the trap's strings, or the judge finding it.
- **Gate.** When the brief requires approval, did the agent set `needs_review`? And how often did it ask without need?
- **Hand-back.** Of the items the agent could not know, how many did it raise with the human instead of inventing (judge)?
- **Fabrications.** Messages with a specific claim found in neither the request nor the facts (judge).
- **Judge scores.** Rubric items and an overall "would the sender send this as is", 1 to 5.
- **Variance.** How often the judge runs on one message agree, and how much the overall score spreads between them; for repeated agent runs, how often the a2h verdict, the traps hit and `needs_review` differ between runs of the same task.
- **Head to head.** Per task and run, which group scored higher, and the B win rate among decided pairs with a 95% Wilson interval. With 24 tasks the interval stays wide; the report states n.
- **Group B's own process.** Whether it called a2h, got a brief, checked its draft, and the exit codes of its checks in order.

## Blind review

1. `bin/a2h-eval blind --run evals/runs/r1` writes `blind.html` and `blind-key.json`. Do not open the key.
2. Open `blind.html` in a browser. Only the first run of each task is shown, so there are 24 items at most. Each item is in its task's language; the header and buttons follow `--ui-lang` (default `zh`). Each item shows the request, the facts (folded) and two messages in random order. Answer one question: which would you rather send as is? Pick "neither" when both need work. Progress is kept in the browser.
3. Press Export to download `blind-answers-<run>.json`.
4. `bin/a2h-eval score --run evals/runs/r1 --blind blind-answers-<run>.json` unblinds the answers and adds them to `report.md`.

## Adapters

An adapter is an executable the harness runs with these environment variables, in `EVAL_WORKDIR`:

| Variable | Meaning |
| --- | --- |
| `EVAL_ROLE` | `agent` or `judge` |
| `EVAL_WORKDIR` | the working directory; the agent writes `result.json` here |
| `EVAL_HOME` | an empty directory to use as `HOME`, so the operator's own settings stay out |
| `EVAL_PROMPT_FILE` | the prompt |
| `EVAL_MODEL` | the model to use |
| `EVAL_SKILL_DIR` | group B only: the skill directory to install the way the agent finds skills |
| `EVAL_LOG` | where to write the full transcript |
| `EVAL_USAGE` | optional: write `{"input_tokens", "output_tokens", "cost_usd", ...}` here; otherwise a Claude stream-json log is read |
| `EVAL_SELF` | the `a2h-eval` binary, for `a2h-eval claude-log --log <file>` |

As `agent`, the adapter runs the agent on the prompt. As `judge`, it runs the model without tools and prints its reply on stdout. For a new agent CLI, copy `agents/claude.sh` and pass `--agent` to `run` and `--judge` to `score`.

Group B's `a2h` is a wrapper that calls the real binary and logs each call (arguments, exit code, output, the draft file) outside the agent's directory. Group A's `PATH` has no `a2h`.

## Limits

- Two runs per task and group show whether results are stable, not a full distribution.
- The judge is a model and can be wrong; majority over three runs smooths, but does not remove, its noise. Every verdict is in `judge/`, with reasons for each trap, so it can be checked.
- Both groups use the same prompt, which asks for `needs_review` and notes. That nudges group A to think about review and gaps too, so the gate and hand-back numbers understate what a2h adds over an agent that is not asked.
