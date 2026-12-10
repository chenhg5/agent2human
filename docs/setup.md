# Guided setup

`a2h setup` fills the address book from the chats the user already has: an agent reads who the user talks to on
Lark/Feishu, Slack, email or another app, a2h merges and guesses, the agent asks only what a2h cannot guess, and the
user checks the result in the browser. The agent follows the `a2h-setup` skill ([skills/a2h-setup/SKILL.md](../skills/a2h-setup/SKILL.md)).

```
consent → a2h setup sources → candidates.json → a2h setup import → questions → a2h setup apply → a2h setup review
```

## Privacy

- **a2h never touches other apps' credentials, config or databases.** The agent reads the chats with its own
  connections (MCP tools, official CLIs). `a2h setup sources` only tells it where to look and checks `PATH` for CLIs.
- **No message text is stored or printed.** `candidates.json` holds names, account ids, counts, dates and short
  conclusions (`hints`, at most 80 characters, at most 5 per person). Unknown fields such as `messages` are
  rejected, and errors never repeat the file's content.
- **The user consents first** and can exclude people and chats; the exclude list is kept for later setups.
- The user's own writing style is collected only with consent, as statistics and phrases of at most 10 characters.
- Avatars, writing style and guess marks stay on this machine: `policy export` carries none of them.
- Identifiers are masked in `setup status` and on the review page.

## Commands

| Command | What it does |
|---|---|
| `a2h setup sources` | Recipes per platform: MCP tool name pattern, CLI names (and which are on `PATH`), calls, account fields |
| `a2h setup schema` | The `candidates.json` format; `examples/setup/candidates.json` is a full synthetic example |
| `a2h setup import --file F [--fetch-avatars] [--dry-run]` | Merge, match, guess; returns stats and the questions |
| `a2h setup answer --file F` / `--id cand_x --role ... [--confirm]` | Record answers; any number of times |
| `a2h setup status [--wait 600]` | Progress and what is left; with `--wait`, until the user confirms on the review page |
| `a2h setup apply [--dry-run]` | Write guessed and confirmed candidates as one policy version (source `setup`) |
| `a2h setup review` | Open the review page (same as `a2h ui --open --page setup`) |
| `a2h setup reset [--dry-run]` | Delete the session; written contacts stay |

## Import: merge, match, guess

- **Merge.** Entries with the same email, phone or platform account are one person. The same name in a shared chat
  is only a suggestion (`suggestions`): the agent asks.
- **Match.** A person whose account or identity belongs to an existing contact updates it, never duplicates it. The
  contact's own values are kept and count as known, not as guesses.
- **Guess, with evidence.** Every guess lists its evidence in the brief's language:

| Rule | Guess |
|---|---|
| The directory says they are the user's manager (`me.leader`) | role `manager` |
| Their manager in the directory is the user | role `report` |
| Same department as the user | role `peer` |
| External: flagged by the platform, another tenant, or an email domain not in `me.email_domains` | role `customer`, clearance `public` |
| 20 or more direct messages a week | familiarity `familiar` |
| Fewer direct messages, or only shared chats | familiarity `acquaintance` |
| A group chat | group kind `chat`, with the members found |

## What gets asked

Candidates a2h can settle are `guessed`. Only these are `pending` and asked about: no clue to the role,
contradicting clues (same department, but the user calls them "Boss"), an external person's clearance, and a
possible duplicate (one question per pair). At most 8 questions, so two rounds of four, plus the open questions:
people they have not talked to lately, people to be careful with, nicknames.

Each question carries the evidence; its options start with a2h's guess, then the next likely values, then `skip`.

## Guesses and confirmation

`setup apply` writes guesses as well as answers, and remembers which values are guesses. A value stays a guess
until the user confirms it (`setup answer --confirm`, a change on the review page, or "confirm all") or anyone
changes it. Contacts show:

```json
{"id": "c_s0003", "confirmed_by_user": false, "guessed": {"role": "report", "familiarity": "acquaintance"},
 "evidence": ["their manager in the directory is you", "95 direct messages in the last 90 days"]}
```

A brief that uses a guessed value warns `guessed_values: ...` and does not block.

## Avatars

`avatar_file` is an image the agent saved with its own connection; `avatar_url` must be https and is downloaded only
with `--fetch-avatars` (5 seconds, https redirects only, an image content type). Only PNG, JPEG and WebP images of
at most 256 KB are kept, told by their first bytes, not their file names; others are reported in `warnings`.
`a2h contact update --avatar <file>` and `--avatar-clear` change one by hand.

## Writing style

`user_style` (overall, and per person) holds counts and short phrases: message count, average and 90th-percentile
length, punctuation and emoji habits, common openings and closings, catchphrases, how the user addresses the
person. `setup apply` stores it as `style_observed`, read-only on `contact get`.

## HTTP API (review page)

All need the UI session (401 otherwise) and answer `Cache-Control: no-store`.

| Request | |
|---|---|
| `GET /api/setup` | `{session, progress, done, candidates[]}`; each candidate has `status`, `values`, `guessed[]`, `confirmed_by_user`, `guess.evidence`, `match` |
| `PATCH /api/setup/candidates/{id}` | An answer: `{role, familiarity, clearance, aliases, skip, merge_into, confirm, ...}`; applied at once after `setup apply` |
| `POST /api/setup/confirm` | "Confirm all": every guess becomes the user's; `setup status --wait` returns `done: true` |
| `GET /api/contacts/{id}/avatar` | The image; 404 without one |

## Sessions

A session survives interruptions: `setup status` shows what is left, and a new import of the same people keeps
earlier answers. Thirty days after it is applied, the session is dropped (the exclude list stays).
