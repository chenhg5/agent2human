# Local HTTP API

`a2h ui` serves the workbench and this JSON API on `127.0.0.1`. The API is for the workbench; agents use the CLI. Every request needs the session cookie that the one-time entry URL sets. Every request other than `GET` and `HEAD` must also carry the UI's own `Origin`. Without the cookie the answer is `401 session_required`; with a foreign `Origin` it is `403 invalid_origin`.

Errors use the CLI's error object: `{error, message, suggestion, retryable, input: {method, path}, details?}`, with `400` for invalid input, `404` for an unknown id, `409` for a conflict (a duplicate rule, a name in use) and `415` when a body is not JSON. Request bodies are JSON objects; unknown fields are rejected.

Writes take `?dry_run=1`: the answer is the same shape with `"dry_run": true` and nothing is saved. Use it for confirmation dialogs ("affects 3 people", "deletes 2 rules").

This page lists the v0.5 endpoints. Read-only endpoints from earlier versions (`/api/contacts`, `/api/groups`, `/api/messages`, `/api/brief`, `/api/setup`, ...) are unchanged unless listed here.

## Shared shapes

**Source**: where something comes from.

```json
{"layer": "tag", "id": "key_account", "scope": "tag:key_account", "name": "key_account"}
```

`layer` is one of `global`, `audience`, `locale`, `role`, `familiarity`, `attr`, `tag`, `group`, `contact`, `pack`, plus `channel` in briefs (and `scenario` for leftovers from before v0.11). `global` ("Anywhere", the baseline for every audience) is the widest layer; `audience` names are "Direct messages", "Group chats" and "Public posts", and a `pack` source carries the pack's name. `name` is the display name: the role's, group's or contact's name, the tag itself, and for `global` the localized "Everyone".

Scopes, widest to narrowest: `global` → `role:<id>` → `tag:<name>` → `group:<id>` → `contact:<id>`. The other layers (`locale:<tag>`, `familiarity:<level>`, `attr:<name>=<value>`) still apply; the workbench shows them under "More".

**Rule kind**: what the user picks instead of strength, category and enforcement.

| kind | Meaning | Stored as |
|---|---|---|
| `must` | Must | strength `must` |
| `should` | Better to | strength `should` |
| `avoid` | Try not to | strength `avoid` |
| `no_topic` | Never bring up | strength `must`, category `taboo` |
| `approve` | You check it first | strength `must`, category `approval`, enforcement `approval` |

Rules written through this API are enforced by `guide` and `judge` (the check model or the agent answers a question about them); a2h adds a programmatic `check` itself when the text names forbidden words in quotes (`Never say "guarantee"`). `should` and `avoid` rules can be turned off for one person; `must`, `no_topic` and `approve` cannot.

**RuleView**

```json
{
  "id": "r_0007",
  "scope": "tag:key_account",
  "source": {"layer": "tag", "id": "key_account", "scope": "tag:key_account", "name": "key_account"},
  "text": "Reply within one working day",
  "kind": "should",
  "why": "They escalate quickly",
  "auto_check": false,
  "can_turn_off": true,
  "affects": 4
}
```

`auto_check` is true when a2h checks the rule by program. When true, `check` contains its current spec (for example `{"type":"max_chars","value":280}` or `{"type":"forbid_terms","terms":["guarantee"]}`); it is omitted when no check exists. A rule editor can prefill the check from this field and send it back in PATCH. `can_turn_off` is true for every rule. `affects` is the number of people the scope covers.

**PersonRef**: `{"id": "c_zhang", "name": "Zhang Wei", "has_avatar": true}`.

## Rules

| Method and path | Body | Answer |
|---|---|---|
| `GET /api/rules?scope=` | | `[RuleView]` |
| `POST /api/rules` | `{scope, text, kind, why?, exception_of?, check?}` | `{rule: RuleView, policy_version, dry_run?}` |
| `PATCH /api/rules/{id}` | any of `{scope, text, kind, why, check}`; `check: {type, value}` sets a program check, `check: null` removes it | `{rule: RuleView, changes, maybe_conflicts, policy_version, dry_run?}` |
| `DELETE /api/rules/{id}` | | `{removed: "r_0007", turned_off_for: ["c_li"], policy_version, dry_run?}` |

Every change is validated like `a2h policy apply`. A rule whose text, after trimming and folding case and spaces, equals another rule's in the same scope is `409 duplicate_rule`. Deleting a rule also removes it from every `disable_rules` list (`turned_off_for`).

CLI: `a2h rule add --scope tag:key_account --text "..." --kind should [--why "..."]`, `a2h rule update --id r_0007 [--text|--kind|--scope|--why|--check type:value|--check none]`, `a2h rule remove --id r_0007`. PATCH omitting `check` leaves it unchanged when text is not edited. A text edit re-derives an inferred check, but keeps a hand-set check if the new text implies no check; `check: null` removes the program check without turning off the rule or requiring `?confirm=1`. An explicit `check` wins over check inference from `text`. Use `?dry_run=1` to preview the diff. Rule ids stay the same, and `changes` lists `check` when it changes.

## Layer settings (knobs)

`PATCH /api/layers/{scope}/knobs` with a JSON merge patch of the layer's knobs (see docs/policy.md): a value sets a setting, `null` clears it.

```json
{"formality": 4, "length": {"max_lines": null}, "emoji": "none"}
```

Answer: `{scope, source: Source, knobs: {...the layer's knobs after the change}, policy_version, dry_run?}`. `scope` is `global`, `role:<id>`, `tag:<name>`, `group:<id>`, `contact:<id>`, `locale:<tag>` or `channel:<id>` (`scenario:<id>` is `400 scope_removed` since v0.11). CLI: `a2h knob set --scope role:boss --set formality=4 --unset length.max_lines`.

## A person's rules

`GET /api/people/{id}/rules`: every rule and setting that applies to the person in a one-to-one message, grouped by where it comes from.

```json
{
  "person": {"id": "c_zhang", "name": "Zhang Wei", "has_avatar": false},
  "sources": [
    {"source": {"layer": "global", "id": "", "scope": "global", "name": "Anywhere"}, "affects": 12},
    {"source": {"layer": "role", "id": "boss", "scope": "role:boss", "name": "Manager"}, "affects": 2},
    {"source": {"layer": "tag", "id": "key_account", "scope": "tag:key_account", "name": "key_account"}, "affects": 4},
    {"source": {"layer": "contact", "id": "c_zhang", "scope": "contact:c_zhang", "name": "Zhang Wei"}, "affects": 1}
  ],
  "rules": [
    {"rule": RuleView, "status": "active"},
    {"rule": RuleView, "status": "off", "by": Source},
    {"rule": RuleView, "status": "overridden", "by": Source},
    {"rule": RuleView, "status": "active", "only_in": Source}
  ],
  "knobs": [
    {"path": "formality", "value": 4, "source": Source,
     "overridden": [{"value": 3, "source": Source}]}
  ]
}
```

- `status`: `active`; `off` (turned off for this person: their own `disable_rules`); `overridden` (turned off by a narrower shared layer, such as a tag, for everyone in it; `by` names it).
- `only_in` marks rules of a group the person is in: they apply when writing in that group, not one to one.
- `knobs` lists each setting's effective value and source, and the wider layers' values it overrides.

Layers and exceptions: `POST /api/layers/{scope}/rules/{rule}/off` turns a wider rule off for a whole layer (`role:`, `tag:`, `group:` or `contact:`), `DELETE` turns it back on. Answer `{scope, source, rule_id, off, affects, people[], warning, changes, policy_version}`. Must, no_topic and approve rules need `?confirm=1` (dry run first for the `warning`); a rule of the same or a narrower layer is `400 invalid_scope`. `POST /api/rules` and `PATCH /api/rules/{id}` take `exception_of` (with `?confirm=1` for those kinds) and answer with `maybe_conflicts: [{rule_id, text, reason}]`; rule views carry `exception_of` and `excepted_by: [{rule_id, scope}]`. `DELETE /api/rules/{id}` of an exception answers `exception_of` and a `hint`; `?reopen=1` turns the wider rule back on in that layer (`reopened: true`). `GET /api/scopes/{scope}/members` also lists `turned_off`: the wider rules the layer turns off, as rule views.

Packs: `GET /api/packs` (list), `GET /api/packs/{id}`, `POST /api/packs` (`{id, name, description?, scopes?}`), `PATCH /api/packs/{id}` (`{name?, description?, off?}`), `DELETE /api/packs/{id}`, `POST`/`DELETE /api/packs/{id}/scopes/{scope}` (attach, detach). Answers as `a2h pack` (`{pack, warning, affects, people[], changes, policy_version}`). Detaching, turning off or removing a pack with must, no_topic or approve rules needs `?confirm=1` (dry run first for the `warning` and `people`). A pack's rules are rules with scope `pack:<id>` (`POST /api/rules` with that scope). `GET /api/people/{id}/rules` gives each rule from a pack `pack` and `via` (the attaching scope as a source).

Platforms are not configured: there is no `/api/channels`, any platform name works, and a platform's rules are ordinary rules on `platform:<name>` (`channel:<id>` is read as the same scope): `POST /api/rules` with `{scope: "platform:twitter", kind: "must", text: "At most 280 characters", check: {type: "max_chars", value: 280}}` (`check` is optional on any rule; `title_max_chars` checks a draft's `title`). Knobs, turned-off rules and packs take `platform:<name>` as a layer like any other. Public places: `POST /api/groups` with `kind: "public"`, `platform`, `audience_note` and optionally `handle`; `PATCH /api/groups/{id}` takes `platform` (any name) and `audience_note`. Group views carry `audience` (`group` or `public`), `platform` and `audience_note`. Briefs and draft checks carry `audience`.

Default rules: `GET /api/rules/defaults` lists the default pack's rules as rule views, `?missing=1` only those the policy does not have (removed ones). `POST /api/rules/restore` with `{"id": "no_insults"}` writes one back exactly as the default pack has it, check params and why included; answer as `POST /api/rules`. An id already in the policy is `409 rule_exists`, one not in the default pack `404 default_rule_not_found`. CLI: `a2h rule restore --list`, `a2h rule restore --id no_insults`.

Turn an inherited rule off or back on for one person: `POST /api/people/{id}/rules/{rule}/off` and `DELETE /api/people/{id}/rules/{rule}/off`. Answer: the same object as `GET .../rules`. Any rule can be turned off. For a must, no_topic or approve rule, call with `?dry_run=1` first: the answer carries `warning` ("This rule is one to always follow; once it is off, what the agent writes to this person is no longer checked for it") to show the user; the real call needs `?confirm=1`, else `400 confirmation_required`. CLI: `a2h rule off --id r_0007 --for c_zhang`, `a2h rule on --id r_0007 --for c_zhang` (`--yes` confirms).

## Who a scope covers

`GET /api/scopes/{scope}/members` → `{scope, source: Source, count, members: [PersonRef]}` (escape the scope in the path: `tag:%E5%A4%A7%E5%AE%A2%E6%88%B7`). A role covers people with that role or a role extending it; a tag, people with the tag; a group, its members; `global`, everyone.

## Tags

| Method and path | Body | Answer |
|---|---|---|
| `GET /api/tags` | | `[{name, members, rules, knobs: bool, description}]` |
| `POST /api/tags` | `{name, description?}` | the tag |
| `PATCH /api/tags/{name}` | `{name?, description?}` | the tag, renamed everywhere: contacts, rule scopes, the tag's settings |
| `DELETE /api/tags/{name}` | | `{removed, untagged: [PersonRef], rules_removed: ["r_0007"], dry_run?}` |

A tag name is free text without `:`, `,` or line breaks, at most 40 characters. Renaming to a name in use is `409 tag_exists`. CLI: `a2h tag list|add|rename|remove`.

## Contacts and groups

| Method and path | Body | Answer |
|---|---|---|
| `POST /api/contacts` | `{name, id?, honorific?, title?, org?, roles?: [id], primary_role?, tags?, familiarity?, clearance?, locale?, notes?, aliases?, responsibilities?, accounts?: [{platform, label?, fields, primary?}]}` | `ContactResult` |
| `PATCH /api/contacts/{id}` | as before, plus `honorific` (`""` clears), `tags`, `roles` (replace the lists), `identity_mode` (`agent`, `as_user`, `as_user_direct`, `""`). Turning ghostwriting on: call with `?dry_run=1` first (answer carries `warnings` and `still_approve`: `[{person | group, rule_id, text, kind, source: {layer, id, name}}]`, the approve rules that stay on), then with `?confirm=1`; without it `400 confirmation_required`. `?dry_run=1` works for any edit | `ContactResult` |
| `DELETE /api/contacts/{id}` | | `{removed, rules_removed: ["r_0009"], messages_kept: 14, dry_run?}` |
| `PUT /api/contacts/{id}/accounts/{platform}` | `{label?, fields: {...}, primary?}` | `ContactResult` |
| `DELETE /api/contacts/{id}/accounts/{platform}?label=` | | `ContactResult` |
| `POST /api/contacts/batch` | `{ids: [...], add_tags?, remove_tags?, add_roles?, remove_roles?}` | `{updated: [PersonRef], policy_version, dry_run?}` |
| `POST /api/groups` | `{name, id?, kind, purpose?, locale?, clearance?}` | `GroupResult` |
| `PATCH /api/groups/{id}` | any of `{name, kind, purpose, locale, clearance, aliases}` | `GroupResult` |
| `DELETE /api/groups/{id}` | | `{removed, rules_removed, dry_run?}` |
| `PUT /api/groups/{id}/members/{contact}` | `{role?, key?}` | `GroupResult` |
| `DELETE /api/groups/{id}/members/{contact}` | | `GroupResult` |
| `PUT /api/groups/{id}/accounts/{platform}` | `{label?, fields}` | `GroupResult` |
| `DELETE /api/groups/{id}/accounts/{platform}?label=` | | `GroupResult` |

`ContactResult` is `{contact: ContactView, changed, changes, policy_version, dry_run?}` and `GroupResult` is `{group: GroupView, changed, changes, policy_version, dry_run?}`; `ContactView` and `GroupView` are what `GET /api/contacts/{id}` and `GET /api/groups` return. Without `id`, a2h makes one from the name (`c_zhang`, `g_weekly`). Deleting a contact deletes the rules only for them and keeps the message log. Identifier fields in answers are masked as in `GET /api/contacts`.

## What to keep in mind (plain guide)

`GET /api/people/{id}/guide` and `GET /api/groups/{id}/guide` (an `about` parameter from older clients is ignored, with the warning `scenario_ignored`): five to eight plain sentences for a person, each with its sources. Deterministic: built from templates in the brief's language, no model.

```json
{
  "person": {"id": "c_zhang", "name": "Zhang Wei", "has_avatar": false},
  "about": {"id": "bad_news", "name": "Bad news"},
  "abouts": [{"id": "status_update", "name": "Status update"}],
  "lines": [
    {"text": "Lead with the conclusion; at most 3 lines.", "why": [{"source": Source, "rule_id": "boss_conclusion_first"}, {"source": Source, "knob": "length.max_lines"}]},
    {"text": "You check bad news before it is sent.", "why": [{"source": Source, "rule_id": "bad_news_approval"}]}
  ]
}
```

CLI: `a2h brief get --to c_zhang --plain`.

## Checking a draft

`GET /api/brief` takes `identity` (agent or as_user) too, for a signature asked for one message (docs/policy.md, "Ghostwriting"). On the page the signed-in user chooses it themselves, so no words are needed: it is recorded via `web` with `said` empty (a `said` sent along is ignored).

`POST /api/draft/check` with `{to, channel?, draft, record?, brief?, judge?, identity?, said?}` (a `scenario` from older clients is ignored, with the warning `scenario_ignored`; `GET /api/brief` treats its `scenario` parameter the same way, and `GET /api/scenarios` is always `[]`); `identity` as on the brief (recorded via `web`, no words needed), and the answer then carries `identity_override`. Without them nothing changes. `"judge": false` answers at once with the hard rules only (`judge_error.code` `judge_deferred`); the workbench sends it first, shows that answer, and asks again with the judge. The answer is the CLI's `draft check` output (docs/cli.md):

```json
{
  "verdict": "unjudged",
  "summary": {"rules": 9, "rules_failed": 0, "judgment": 3, "judged": 0, "judgment_failed": 0, "judged_by": "none"},
  "checks": [CheckResult],
  "judge": [
    {"rule_id": "no_insults", "question": "Does the draft avoid belittling, mocking or blaming the recipient or anyone else?",
     "text": "No insults or belittling...", "strength": "must", "from": "a2h", "status": "not_judged"}
  ],
  "judged_by": "none",
  "judge_error": {"code": "judge_not_configured", "message": "no judge is set up (a2h judge set); have a subagent judge instead"},
  "judge_prompt": "You check a message ...",
  "gate": {...}, "text": "...", "check_id": "ck_0012", "next": "..."
}
```

- `verdict`: `ok` (good to send), `revise` (revise first), `blocked` (don't send), `unjudged` (no rule broken; tone and judgment not judged yet). Only `ok` means everything was checked and passed. The workbench shows `unjudged` as "the rules pass, tone not checked yet", never as "good to send".
- `judge[].status`: `pass`, `fail` or `not_judged`; a judged item adds `answer: {ok, quote, reason}`.
- `judged_by`: `model:<id>`, `decision:<id>`, `decision:typesafe/<model>`, `command:<name>` or `none`; after `draft judge` of a partly judged check, both names joined by `+`. `judge_prompt` holds only the items still open. `judge_error` explains `none`: `judge_not_configured`, `judge_key_missing`, `judge_timeout`, `judge_failed`, `judge_bad_answer`, `skipped_blocked`, `judge_deferred`.
- The check waits for the judge at most its timeout (8 seconds by default) and never retries.

## Message log

Every write through this API is recorded as made on the web: policy versions carry `via: "web"`, and approvals decided here `decided_via: "web"`. `GET /api/policy/versions?since=7d&limit=50` lists policy versions, newest first, as `[{id, created_at, snapshot_hash, source, changes, via, said, consent, action, rule_id, rule_text, scope, pack_id}]` (`changes` is the structured diff, including a `check` field for rule check edits; `consent` is the warning the user agreed to when a change needed `?confirm=1`; `action`, `rule_id`, `rule_text`, `scope` and `pack_id` say what the change did, as in `a2h policy history`). `GET /api/digest?since=7d` returns the same look back as `a2h digest --format json` (without `link`), for To do; each risky change carries `scope_name`, `pack_name` and a one-line `summary`. Approval views carry `decided_via` and `said`; the setup session carries `confirmed_at`, `confirmed_via`, and `confirmed_said`. This is a trail, not proof.

Message formats (docs/policy.md): `GET /api/formats` and `GET /api/formats/{id}` (`used_by` lists the layers that pick it); `POST /api/formats` with a format `{id, name, description, slots, look, example}`; `PATCH /api/formats/{id}` with `name`, `description` and/or `format` (the whole definition); `POST /api/formats/{id}/copy` with `{to, name}`; `DELETE /api/formats/{id}` (while layers pick it: `400 confirmation_required` with `used_by`; add `?confirm=1`). `POST /api/formats/{id}/preview` with `{platform: lark|slack|text, slots}` renders it (without `slots`, its example); for a format not saved yet, also send `format` with its definition (the path id is then ignored), for a live preview while editing. Writes take `?dry_run=1`. A layer picks a format with `PATCH /api/layers/{scope}/knobs` and `{"format": {"template": "<id>"}}`.

Voice corrections (local only, see docs/policy.md): `GET /api/voice?contact=&kind=&limit=` lists them newest first; `POST /api/voice` takes the fields of `a2h voice correct` (`message`, or `to` and `original`; `text`, `reason`, `note`, `kind`, `channel`) and records `via: "web"`; `PATCH /api/voice/{id}` takes `kind` and/or `reason`; `DELETE /api/voice/{id}` removes one; `DELETE /api/voice?contact=<id>&confirm=1` removes all of a person's (without `confirm`, `400 confirmation_required`). All writes take `?dry_run=1`.

`GET /api/meta` is `{version, latest, update_available, highlights, url, checked_at}`: the running a2h and, from the last new-version check (no network call), whether a newer release is out, for a banner. Only `a2h self-update`, run by the agent after the user agrees, installs it.

The background workbench (`a2h ui ensure`) serves the same API. `a2h ui ensure --open` opens the sign-in link locally and omits the token from its successful CLI output; when it cannot open a browser, it returns the sign-in link for the user. A sign-in link (`/?token=...&page=...`) works once and for 15 minutes; the browser session it opens lasts 30 days and survives restarts. After sign-in the browser lands on `/#<page>` (`#todo`, `#setup`, `#messages`, `#people/<id>`, `#todo/<ap>`; setup keeps `/?page=setup#setup`). Without a session, API calls answer `401 session_required` and `/` answers a page that asks the user to get a new sign-in link from their agent. The control endpoints under `/_a2h/` exist only for the background workbench and only with its secret; they are not for the browser.

`GET /api/messages` and `GET /api/messages/{id}` are unchanged, except that the detail adds `approval_via` and `approval_said` (where the user decided on the linked approval, and their words), `judged_by` (who judged tone for the linked check: `model:<id>`, `decision:<id>`, `command:<name>`, `subagent`, `agent_self` or `none`; absent without a check), and `approved_by`, `approved_at`, `approval_id` and `approval_edited` (true when the user edited the text as they approved it). The list takes `identity=agent`, `as_user`, `as_user_direct`, or `ghostwritten` for either ghostwriting mode, and `q=<words>` to keep only messages whose text contains them (ignoring case; `limit` counts the matches). Each list entry adds `preview`: the start of the text with whitespace collapsed, at most 140 characters plus an ellipsis, absent for entries kept without text.

## Approvals

The queue of drafts the user looks at before they are sent (the To do page). The agent requests an approval for an `ok` check whose gate requires it (`a2h approval request`); the user approves or rejects it here.

| Method and path | Body | Answer |
|---|---|---|
| `GET /api/approvals?status=pending` | | `[Approval]`, newest first; `status` is `pending`, `approved`, `rejected` or empty for all |
| `GET /api/approvals/{id}` | | `Approval` |
| `POST /api/approvals/{id}/approve` | nothing, or `{text?, by?}` | `Approval` plus `recheck` (the draft check of the edited text) |
| `POST /api/approvals/{id}/reject` | `{reason, by?}` | `Approval` |

```json
{"id": "ap_0003", "check_id": "ck_0012", "status": "pending", "created_at": "...", "note": "Dana asked for a date today",
 "text": "Dana, the payment API slips by two days...", "to": [PersonRef], "scenario": null, "channel": "",
 "reasons": [{"rule_id": "boss_approval", "text": "Messages to the boss need your look first", "from": "role:boss"}, {"rule_id": "as_user_high_risk", "text": "Bad news sent as you: you see it first", "from": "global"}],
 "decided_by": "", "decided_at": "", "reason": "", "edited": false, "final_text": "", "final_check_id": "",
 "send_text": "Dana, the payment API slips...", "send_check_id": "ck_0012"}
```

A draft whose check asked for a signature for that message alone also carries `identity_override` (`{mode, configured, configured_from, said?, via}`, as on the check).

An edited `text` is checked again against the same people and channel (and the signature the check was made with): if its rules fail the answer is `409 edited_text_fails` with `details.checks`; otherwise the approval keeps `final_text` and `final_check_id`, and the user's approval stands for the tone. A reject needs a `reason` (`400 missing_reason`). Deciding twice is `409 approval_decided`.

## Judge (settings)

| Method and path | Body | Answer |
|---|---|---|
| `GET /api/judge` | | `{configured, type, provider, model, base_url, key_env, command[], timeout_seconds, pass_above, fail_below, key_present, judged_by, types[]}` |
| `PUT /api/judge` | `{type: "llm" or "decision" or "command", provider?, model?, base_url?, key_env?, command?: [...], timeout_seconds?, pass_above?, fail_below?}` | same |
| `DELETE /api/judge` | | `{configured: false, types}` |
| `POST /api/judge/test?lang=zh` | | `{ok, judged_by, latency_ms, answers[], error?: {code, message}}` |

a2h stores only the name of the environment variable that holds the key (`key_env`), never the key; `key_present` says whether that variable is set for the running a2h. `llm` with `provider: openai` means any OpenAI-compatible API, reached with `base_url`. `decision` takes `provider: generic` (the default) or `typesafe`; typesafe fills in `model` (`jev-1.14.0`), `base_url`, `pass_above` (0.65) and `fail_below` (0.05) when left out, and the thresholds are refused for other judges or when not `0 <= fail_below < pass_above <= 1` (400 `invalid_judge`). See docs/judge.md. CLI: `a2h judge set|show|test|clear`.

## Backups and policy files

All need a signed-in session (401 without) and writes need the page's `Origin`. Uploads are the raw file as the request body; `?name=` labels it in records.

| Route | Body | Answer |
| --- | --- | --- |
| `GET /api/policy/export?format=yaml\|json` | | the pack, as a download (`a2h-policy.yaml`) |
| `POST /api/policy/preview?name=` | a pack, YAML or JSON, at most 4 MB | `{validate: {valid, file, sha256, counts, warnings[]}, apply: {changed, changes[], summary, warnings[], still_approve[]}}`; writes nothing |
| `POST /api/policy/apply?confirm=1&name=` | the same | `policy apply`'s result, recorded via `web`; changes that turn on ghostwriting need `confirm=1` (`400 confirmation_required` otherwise) |
| `GET /api/backup` | | a whole backup (`application/gzip`, `a2h-backup-<time>.tar.gz`), as `a2h backup create` writes it |
| `POST /api/backup/preview?name=` | a backup, at most 1 GB | `backup restore --dry-run`'s result: `{file, manifest, backup, current, changes[], dry_run: true, migrated, note}`; writes nothing |
| `POST /api/backup/restore?confirm=1&name=` | the same | the restore (current data backed up to `backups/` first, `auto_backup`), recorded via `web`; without `confirm=1` it is `400 confirmation_required` |

A pack that does not parse is `400 invalid_policy` with `details.problems`; a file that is not an unchanged a2h backup is `400 invalid_backup`; a backup from a newer a2h is `409 backup_too_new`; a pack over 4 MB is `413 upload_too_large`, and a backup over 1 GB is refused as `400 invalid_backup`. The backup holds messages and voice samples: the page should say so before a download.

## Review

These routes use the same workbench session and origin checks as the approval routes. The CLI equivalents are in [Review levels](review.md).

| Method and path | Request | Response |
| --- | --- | --- |
| `GET /api/review` | — | `{settings, scopes:[{scope,level,source,configured}], history:[{scope,from,to,by,via,reason,at,source?,counts}]}` |
| `PUT /api/review/level` | `{scope,level,reason?,by?}` | level change and its counts |
| `PUT /api/review/settings` | `{window_days,min_count,min_unchanged_percent,max_rejected,sample_percent,min_global_contacts?,min_role_contacts?}` | saved settings |
| `GET /api/review/stats?scope=contact:c_dana&since=7d` | both query parameters are optional | map keyed by scope with `approvals,pending,unchanged,edited,rejected,good,bad,unchanged_rate` (rate 0 to 1) |
| `GET /api/review/ratings` | — | ratings with message ID, recipients, verdict, reason and attribution |
| `POST /api/review/ratings` | `{message_id,good,reason?,better_text?,make_rule?,by?}` | rating with optional `rule_proposal` and `tightened` |
| `GET /api/review/proposals` | — | proposed and confirmed rules |
| `POST /api/review/proposals/{id}/confirm` | empty | confirmed proposal with `rule_id` |

The existing approval approve and reject bodies optionally take `make_rule`, which returns a `rule_proposal`. A proposal has `id,scope,text,kind,source,status,at` and gains `rule_id` upon confirmation. Confirmation adds the rule using the normal policy flow.

`GET /api/brief` and `POST /api/draft/check` return `review_required`, `review_level`, `review_scope`, `review_reason`, and optional `review_risks` and `review_tightened`. In a brief, `evaluate_draft` means that risk and sampling are evaluated by the draft check. `GET /api/digest` returns `review: {suggestions, tightened, after_send}`. Suggestions include the current and proposed levels, counts from eligible decisions, and `distinct_contacts`. Omit contact coverage thresholds in the settings request to keep their current values. After-send items include the message ID needed to submit a rating.
