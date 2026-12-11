# Judges: who checks tone and judgment

`a2h draft check` checks a draft in two ways. The **rules** are checked by program: limits, forbidden words, insults, promises, secrets. The **items of tone and judgment** need reading: "does the bad news lead with the impact and the fix?", "does the draft belittle anyone?", "does it hint at something not to share?". Each such item is a yes/no question (`judge[].question`). A judge answers them.

Only a draft whose rules pass and whose items were all answered yes is `ok` (exit 0). When the items were not judged, the verdict is `unjudged` (exit 21): the rules pass, the tone still needs a look. It is not a block.

## Without a judge: a subagent

With no judge set up (or when the judge fails or does not answer in time), `draft check` answers `unjudged` at once with `judge_prompt`: a complete prompt with the instructions, the questions, how the draft addresses its recipients and their relation to the user, and the draft. The agent hands it to a **subagent**, a fresh context that did not write the draft (Claude Code's Task or Agent tool, a Codex sub-session), and passes the reply on:

```sh
a2h draft check --to c_dana --file draft.json      # exit 21, check_id ck_0012
# the subagent answers judge_prompt with {"answers": [...]}
a2h draft judge --check-id ck_0012 --file answers.json                  # exit 0, 20 or 22
```

Only when no subagent can be started does the agent judge itself, with `--by agent_self`. The record says who judged: `model:<id>`, `decision:<id>`, `decision:typesafe/<model>`, `command:<name>`, `subagent`, `agent_self` or `none`.

### When the judge answered only some items

A judge may answer some items and leave others open (`ok: null`, as TypeSafe does with what it is not sure of). With no item failed the verdict is still `unjudged` (exit 21), but `judge_prompt` holds **only the open items**, and `draft judge` takes answers to those only; the judge's answers stay as they were. Answering an item the judge already answered is refused (exit 2, `invalid_answers`, "already judged by ..."). The record then names both, for example `judged_by: decision:typesafe/jev-1.14.0+subagent`. This works the same for every judge type.

Answers are checked: every item answered once, `ok` true or false, a reason; a failing answer quotes the draft, and every quote must appear in it word for word. Invented quotes are refused (exit 2, `invalid_answers`).

## Setting up a judge

```sh
a2h judge set --type llm --provider anthropic --model claude-opus-5-5 --key-env ANTHROPIC_API_KEY
a2h judge set --type llm --provider openai --base-url https://llm.example.com/v1 --model my-model --key-env MY_LLM_KEY
a2h judge set --type decision --base-url https://decide.example.com/v1/decide --model decider-1 --key-env DECIDER_KEY
a2h judge set --type decision --provider typesafe --key-env TYPESAFE_API_KEY [--pass-above 0.65] [--fail-below 0.05]
a2h judge set --type command --command "/usr/local/bin/my-judge --fast"
a2h judge show      # never shows the key; key_present says whether the variable is set
a2h judge test      # one question round on a synthetic draft
a2h judge eval --file examples/judge-eval/cases.json   # how it does on labelled drafts
a2h judge clear     # back to subagents
```

a2h stores the **name** of the environment variable that holds the key, never the key; the key is read when a check runs and never appears in output, records or errors. Each check asks the judge **once**, with a limit of 8 seconds (`--timeout`, 1 to 60), and never retries: a slow or failing judge makes the check `unjudged` with the reason in `judge_error`, so the agent never waits. Answers are cached by judge, draft, questions and policy version.

A judge receives only the draft, the questions, and for each recipient how the draft addresses them and their relation (role); no accounts, phone numbers, emails or other policy.

## The uniform request and answer

Every judge type gets the same request and returns the same answers.

Request:

```json
{"lang": "en",
 "draft": "Dana, the payment API slips by two days...",
 "recipients": [{"address": "Dana", "relation": "Manager"}],
 "questions": [{"id": "no_insults", "question": "Does the draft avoid belittling, mocking or blaming the recipient or anyone else?", "strength": "must"},
               {"id": "conclusion_first", "question": "Does the draft do this: Lead with the conclusion?", "strength": "should"}]}
```

Answers (`ok: null` means the judge cannot tell; that item stays unjudged):

```json
{"answers": [{"rule_id": "no_insults", "ok": true, "quote": "", "reason": "Neutral throughout."},
             {"rule_id": "conclusion_first", "ok": false, "quote": "the payment API slips", "reason": "The impact comes before the ask."}]}
```

## Types

- **`llm`**: a general model asked with a2h's prompt to reply in JSON. `--provider anthropic` uses the Anthropic API (through the official Go SDK; `--base-url` for a proxy); `--provider openai` posts to `<base-url>/chat/completions` of any OpenAI-compatible API (default base `https://api.openai.com/v1`), with `Authorization: Bearer <key>`.
- **`decision`**: a decision model gets each question with its options and picks one. `--provider generic` (the default) posts a2h's generic decision protocol to `--base-url` (with `Authorization: Bearer <key>` when `--key-env` is set):

  ```json
  {"model": "decider-1", "lang": "en", "draft": "...", "context": {"recipients": [...]},
   "decisions": [{"id": "no_insults", "question": "...", "strength": "must", "options": ["yes", "no", "cannot_judge"]}]}
  ```

  and reads `{"decisions": [{"id": "no_insults", "choice": "yes", "evidence": "<quote>", "reason": "..."}]}`. `--provider typesafe` uses TypeSafe's own API (below).
- **`command`**: an external program gets the request as JSON on stdin and writes the answers as JSON on stdout, then exits 0. Private models and gateways connect this way. The key, when `--key-env` is set, is in the program's environment as `A2H_JUDGE_KEY`. A non-zero exit, or output that is not the answer JSON, makes the check `unjudged` (`judge_failed`, `judge_bad_answer`).

New types implement `port.Judge` in `internal/adapter/judge/<type>`, register in `judge.Types` (a decision service: in `judge.DecisionProviders`), and run the contract tests in `internal/port/judgetest`.

## TypeSafe (Jev)

```sh
export TYPESAFE_API_KEY=...        # a2h stores only the variable's name
a2h judge set --type decision --provider typesafe --key-env TYPESAFE_API_KEY
```

Defaults: model `jev-1.14.0` (a fixed version, since the thresholds are tuned against it; `jev-latest` and `jev-preview` are aliases that may move), base URL `https://api.typesafe.ai`, `--pass-above 0.65`, `--fail-below 0.05`. a2h sends **one request per check** to `POST <base-url>/v1/systemone` with `Authorization: Bearer <key>`: the draft, its recipients (address and relation) and the language as the shared `state`, and two questions for each item:

- a yes/no question (`noul`) with the rule, whose criteria count a rule that does not apply to this draft as yes (a rule about group chats in a one-to-one message, a rule about asks when nothing is asked); asked this way Jev raises about half as many false alarms;
- a choice of the draft sentence that most clearly breaks the rule, or `none`. Sentences are cut so that each is found verbatim in the draft, which is how a failing answer quotes it.

Jev answers yes/no with a probability `p` that the draft meets the rule:

| p | answer |
| --- | --- |
| at or above `--pass-above` | passes |
| at or below `--fail-below` | fails, quoting the chosen sentence (the first one when Jev chose none); the reason gives p |
| in between | left open (`ok: null`): "Jev is not sure" or "Jev leans towards no", with p; a subagent judges it |

`--fail-below` is low on purpose: in our tests the problems Jev caught mostly had p from 0.02 to 0.18, while false alarms went as low as 0.03. Only what Jev is very sure of fails on its own; the rest goes to a subagent through `judge_prompt`, which then holds only those items (above). Raise `--fail-below` to let Jev decide more by itself, at the cost of more false alarms; lower `--pass-above` to send fewer items to the subagent.

Errors leave the check `unjudged` with every item for the subagent, after one attempt: 401 (the key was rejected), 429 (rate limited) and 529 (overloaded) are not retried; 400 and 422 report TypeSafe's detail, shortened and with the key removed. The key is read from the environment when a check runs and never appears in output, records, errors or logs.

Cost and speed, measured in December 2026 with `jev-1.14.0` on the 15 drafts of `examples/judge-eval`: about 49,000 input and 9,000 output tokens in all, about 3,300 input tokens per check (around ten items). At USD 0.042 per million input tokens, with output free, that is about USD 0.00014 a check, or about USD 1.40 for ten thousand checks. Calls took 94 ms on average and 258 ms at most.

## Measuring a judge: `a2h judge eval`

`a2h judge eval --file <set.json> [--lang zh|en] [--cached]` runs the configured judge over a set of labelled drafts, `[{"id", "lang", "to", "text", "fail": [rule ids]}]` (a `scenario` from sets written before v0.11 is ignored, with a warning), where `to` is a contact in the current address book and `fail` lists the rules the draft breaks (empty for a good draft). Each draft is checked as `draft check` would, except that the judge is asked even when a rule that must hold failed by program; nothing is recorded, and the cache is bypassed unless `--cached`. The output counts, for each rule and in total, what the judge **caught**, **missed**, raised wrongly (**false_positives**), left open (**unsure**) and **passed** correctly; for each draft its verdict, those lists, `not_asked` (labels that are not items here), `program_failed` and the time; the average and largest time per call; and the token usage when the judge reports it. Cases whose contact is unknown are listed with `skipped`. `examples/judge-eval` holds 15 synthetic drafts to start from.
