# Message log

a2h does not send messages. The agent sends by its own means (an API, a CLI, computer use in a chat app, or by handing the text to a person) and then records what happened. The log is the record of what was said to whom on your behalf, and it shows when the sent text is not the checked text. [Chinese version](records.zh-CN.md)

## The flow

1. `a2h draft check ...` → keep the `check_id` (`ck_0001`). a2h stores the hash of the checked text, the verdict (`ok`, `revise`, `blocked` or `unjudged`), who judged the tone (`judged_by`), the approval gate and the policy version. An `unjudged` check becomes `ok`, `revise` or `blocked` with `a2h draft judge`.
2. When the gate requires approval: `a2h approval request --check-id ck_0001` puts it in the queue; the user approves (possibly editing the text, which is checked again) or rejects it with a reason, in the workbench or with `a2h approval approve|reject`; the agent waits with `a2h approval wait`. Then cite the approval's `send_check_id`.
3. Send the text by your own means.
4. Record it, also when sending failed (the approval is linked from the check: `approval_id`, `approved_by`, `approved_at`; `--approved-by` is only for approval given outside a2h):

```sh
a2h message log add --check-id ck_0001 --to c_jordan --platform wechat --account wechat.wechat_id=jordan_example \
  --method computer_use --status sent --text-file final.txt --approved-by "Sam (in chat)"
```

The `next` field of a passing `draft check` prints this command with the check id filled in.

## How much process a reply needs

Not every reply needs a fresh brief. The skill sorts replies into three tiers:

1. **A bare acknowledgement** ("Thanks!", "Got it") can be sent directly, as long as it does not agree to a request, adds no new information and is not the first message to that person. `draft check` reports `ack_only: true` for such text; it is a hint, not a verdict.
2. **A short reply**, or a later message to the same person in the same scenario, reuses the brief already fetched in this conversation: `draft check --brief <brief_etag>` checks against the current policy and, if the brief changed, warns `brief_stale` with only the `brief_changes`, so the agent adjusts without fetching the whole brief again. `--scenario` can be left out, which checks the general and personal rules only. The brief is for writing well; the check is for safety and always uses the current policy.
3. **Everything else** goes through the full flow: brief, draft, check, approval if required, send, log.

An "OK" that agrees to a request ("OK, I'll send it Friday") is tier 3, not tier 1.

## What an entry holds

| Field | Meaning |
|---|---|
| `id`, `created_at` | `ml_0001`, UTC time of recording |
| `actor` | which agent or person sent it (free text, `--actor`) |
| `to[]`, `platform`, `account` | recipients, the platform, and the account used (`{platform, field, value}` from `--account platform.field=value`) |
| `scenario`, `channel` | default to the check's |
| `text`, `text_sha256` | the final text; with `--no-text` only the hash is kept and `text` is `null` |
| `check_id`, `verdict`, `policy_version` | the check before sending |
| `approval`, `approved_by`, `approved_at` | `required` or `none`; who approved and when (default: now) |
| `method` | `cli`, `api`, `computer_use`, `human` or `other` |
| `status`, `error` | `sent`, `failed`, `cancelled` or `scheduled`; what went wrong |
| `external_ref`, `in_reply_to`, `notes` | the platform's message id, what this answers, anything else |

## Flags

The entry is always written. Three flags mark what a human should look at, each with a warning in the output:

| Flag | Set when |
|---|---|
| `text_changed_after_check` | the final text's hash differs from the checked text's. Line endings, trailing spaces and blank lines at the start or end do not count; any other edit does |
| `unchecked` | no `--check-id` (for example, a human sent it directly) |
| `approval_missing` | the check's gate was `required` and `--approved-by` is empty |

```json
{
  "flags": ["text_changed_after_check", "approval_missing"],
  "warnings": [
    "text_changed_after_check: the text differs from the text checked in ck_0001; check the final text with a2h draft check before sending next time",
    "approval_missing: the brief requires approval and --approved-by is empty; tell your human"
  ]
}
```

Other warnings: the check was for different recipients, the check did not pass but the message was sent, `--account` does not belong to any recipient, or `status failed` without `--error`.

## Reading and cleaning up

```sh
a2h message log list --to c_jordan --since 2026-05-01
a2h message log list --flag text_changed            # also unchecked, approval_missing
a2h message log list --platform wechat --status failed
a2h message log get --id ml_0001
a2h message log prune --before 2026-01-01 --dry-run  # how many would go
a2h message log prune --before 2026-01-01
```

`list` is newest first, 50 entries by default (`--limit 0` for all). `prune` deletes entries created before the date and the checks no remaining entry cites.

## Where decisions were made

Each decision keeps where it was made and, when the user decided in the conversation with the agent, their own words. It is a trail, not proof: an agent with a shell could write anything, so read it as a record of what the agent reported, not as a signature.

- **Approvals.** `a2h approval approve|reject --via chat --said "Send it"` records `decided_via` (`cli` by default, `web` from the workbench, `chat` in the conversation) and `said`. A message logged with that check shows them as `approval_via` and `approval_said` (`message log get`).
- **Risky changes.** Every command that needs `--yes` (turning off a rule that must hold, ghostwriting without review or for someone external, detaching or turning off a pack with such rules) also takes `--via` and `--said`. The policy version records `via`, `said` and `consent`, the warning the user agreed to. Every other policy version records `via` too.
- **Setup.** `a2h setup confirm --via chat --said "..."` (or "confirm all" on the page, `via: web`) records `confirmed_at`, `confirmed_via` and `confirmed_said` on the setup session.

`a2h policy history [--since 7d] [--limit n]` lists policy versions with these fields (HTTP `GET /api/policy/versions`). `a2h digest [--since 7d] [--format text]` sums up a week for the user: what went out (signed by the agent or written as the user), messages with a problem, drafts waiting and decided (with where), people to confirm, the risky changes they agreed to, and a link to To do. a2h never sends it by itself.

## Privacy

The log lives only in your local database, which is owner-only (0600). Use `--no-text` to keep only a hash of what was sent, and `prune` to drop old entries. `--text` is echoed as `***` in errors.
