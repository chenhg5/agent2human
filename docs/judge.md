# Judges: who checks tone and judgment

`a2h draft check` checks a draft in two ways. The **rules** are checked by program: limits, forbidden words, insults, promises, secrets. The **items of tone and judgment** need reading: "does the bad news lead with the impact and the fix?", "does the draft belittle anyone?", "does it hint at something not to share?". Each such item is a yes/no question (`judge[].question`). A judge answers them.

Only a draft whose rules pass and whose items were all answered yes is `ok` (exit 0). When the items were not judged, the verdict is `unjudged` (exit 21): the rules pass, the tone still needs a look. It is not a block.

## Without a judge: a subagent

With no judge set up (or when the judge fails or does not answer in time), `draft check` answers `unjudged` at once with `judge_prompt`: a complete prompt with the instructions, the questions, how the draft addresses its recipients and their relation to the user, and the draft. The agent hands it to a **subagent**, a fresh context that did not write the draft (Claude Code's Task or Agent tool, a Codex sub-session), and passes the reply on:

```sh
a2h draft check --to c_dana --scenario bad_news --file draft.json      # exit 21, check_id ck_0012
# the subagent answers judge_prompt with {"answers": [...]}
a2h draft judge --check-id ck_0012 --file answers.json                  # exit 0, 20 or 22
```

Only when no subagent can be started does the agent judge itself, with `--by agent_self`. The record says who judged: `model:<id>`, `decision:<id>`, `command:<name>`, `subagent`, `agent_self` or `none`.

Answers are checked: every item answered once, `ok` true or false, a reason; a failing answer quotes the draft, and every quote must appear in it word for word. Invented quotes are refused (exit 2, `invalid_answers`).

## Setting up a judge

```sh
a2h judge set --type llm --provider anthropic --model claude-opus-5-5 --key-env ANTHROPIC_API_KEY
a2h judge set --type llm --provider openai --base-url https://llm.example.com/v1 --model my-model --key-env MY_LLM_KEY
a2h judge set --type decision --base-url https://decide.example.com/v1/decide --model decider-1 --key-env DECIDER_KEY
a2h judge set --type command --command "/usr/local/bin/my-judge --fast"
a2h judge show      # never shows the key; key_present says whether the variable is set
a2h judge test      # one question round on a synthetic draft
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
- **`decision`**: a decision model gets each question with its options and picks one. a2h posts the generic decision protocol to `--base-url` (with `Authorization: Bearer <key>` when `--key-env` is set):

  ```json
  {"model": "decider-1", "lang": "en", "draft": "...", "context": {"recipients": [...]},
   "decisions": [{"id": "no_insults", "question": "...", "strength": "must", "options": ["yes", "no", "cannot_judge"]}]}
  ```

  and reads `{"decisions": [{"id": "no_insults", "choice": "yes", "evidence": "<quote>", "reason": "..."}]}`. A native adapter for a particular decision service is added once its API is documented.
- **`command`**: an external program gets the request as JSON on stdin and writes the answers as JSON on stdout, then exits 0. Private models and gateways connect this way. The key, when `--key-env` is set, is in the program's environment as `A2H_JUDGE_KEY`. A non-zero exit, or output that is not the answer JSON, makes the check `unjudged` (`judge_failed`, `judge_bad_answer`).

New types implement `port.Judge` in `internal/adapter/judge/<type>`, register in `judge.Types`, and run the contract tests in `internal/port/judgetest`.
