# a2h CLI reference

The authoritative, always-current description is `a2h schema` (JSON) and `a2h <command> --help`. This page explains the conventions.

## Conventions

- Commands are noun-verb (`a2h contact find`); `init`, `version` and `schema` are top-level.
- Long flags only: `--name value` or `--name=value`; booleans as `--force` or `--force=false`. The one short flag is `-h`.
- Help: `a2h <command> --help`, `a2h <command> -h` and `a2h help <command>` print the same text (exit 0).
- `--format auto|json|text` (env `A2H_FORMAT`). `auto` prints text on a terminal and JSON otherwise. Text output has no colour codes, so `NO_COLOR` needs no special handling.
- stdout carries only the result. Errors are always JSON on stderr:

  ```json
  {"error":"already_initialized","message":"/home/u/.a2h/a2h.db already exists","suggestion":"a2h is ready to use; to start over, run a2h init --force (deletes all data)","retryable":false,"input":{"argv":["init"],"command":"init"}}
  ```

- Flags marked `sensitive` in `a2h schema` are echoed as `***` in the error's `input.argv`.
- The database is created owner-only (0600) and tightened to 0600 whenever a2h opens it.
- a2h never prompts. Missing required input is an error (exit 2).
- Commands that write accept `--dry-run`: they print a structured diff and exit 10 without writing.

  ```json
  {"dry_run":true,"command":"init","changes":[{"op":"create","kind":"database","target":"/home/u/.a2h/a2h.db"}]}
  ```

## Exit codes

| Code | Name | Meaning |
|---|---|---|
| 0 | ok | success; for `draft check`: passed |
| 1 | error | general error; read the JSON error on stderr |
| 2 | usage | invalid arguments or flags |
| 3 | not_found | contact, scenario, rule or command not found |
| 5 | conflict | conflicts with existing state (already initialized, identity owned by another contact) |
| 10 | dry_run | dry run succeeded; nothing was written |
| 20 | revise | `draft check`: a should-level rule failed |
| 22 | blocked | `draft check`: a must-level rule failed |

Codes 4, 6, 7 and 21 are reserved for later milestones (permission, wait timeout, service unavailable, approval required).

## Commands (M0 so far)

### `a2h init`

Creates `$A2H_HOME` (default `~/.a2h`, mode 0700) and `a2h.db`, applies migrations and loads the default policy pack (8 roles, 8 scenarios, 12 general principles plus role and scenario rules), recording policy version `pv_0001`.

- Already initialized: exit 5 `already_initialized`.
- `--force`: delete and recreate the database.
- `--dry-run`: print the planned changes, exit 10.

### `a2h policy validate --file <pack>`

Checks a pack without writing. When a database exists, references are also checked against it. Output `{valid, file, sha256, counts}`; problems are exit 2 with `details.problems[{line, column, path, message}]`; an identity claimed by two contacts is exit 5. See [policy.md](policy.md).

### `a2h policy apply --file <pack> [--prune] [--dry-run]`

Declarative, idempotent load. Output `{changed, changes[], summary{create,update,delete}, policy_version}`. `--prune` deletes objects the pack omits. Needs `a2h init` (exit 3 `not_initialized` otherwise).

### `a2h policy export [--format yaml|json]`

Prints the stored policy as a pack. This command's `--format` (yaml by default) replaces the global one.

### Roles, scenarios, rules (read-only)

- `a2h role list`, `a2h role get --id <role>`: each role with `chain` (ancestors, root first) and `rules` (ids scoped to it).
- `a2h scenario list`, `a2h scenario get --id <scenario>`: with `template` and `rules`.
- `a2h rule list [--scope global|role:<id>|scenario:<id>|channel:<id>|contact:<id>] [--strength must|should|avoid] [--enforcement guide|check|judge|approval]`, `a2h rule get --id <rule>` (includes `version`).

Unknown ids exit 3 (`role_not_found`, `scenario_not_found`, `rule_not_found`).

### Contacts

| Command | Notes |
|---|---|
| `contact list [--role <r>] [--reveal]` | `--role` also matches roles that extend it (a boss counts as a manager) |
| `contact get --id <c> [--reveal]` | adds `knobs`, `disable_rules`, `rules` (contact-scoped rule ids), `warnings` (no role / no primary role) |
| `contact find (--role <r> \| --query <text>)` | both may be given (AND). `--query` is a case-insensitive substring of name, tags, title, org or notes. Each candidate has `reasons`; best match first |
| `contact add --id --name [--org] [--title] [--notes] [--role <r>[:primary]]... [--identity <kind>:<value>]... [--tag <t>]...` | a single role becomes primary. Existing id: exit 5 `contact_exists`; unknown role: exit 3 |
| `contact update --id [--name] [--org] [--title] [--notes] [--add-role <r>[:primary]]... [--remove-role <r>]... [--add-tag]... [--remove-tag]...` | `:primary` makes that role the only primary. No flags: exit 2 `nothing_to_update` |
| `contact delete --id <c>` | also deletes the contact's identities and contact-scoped rules. Needs `--yes` when stdout is not a terminal (agents, scripts) and `--force` on a terminal; otherwise exit 2 `confirmation_required`. `--dry-run` needs neither |
| `contact link --id <c> --identity <kind>:<value>` | the value is normalized first (`phone:138 0000 0000` = `phone:+8613800000000`). Owned by another contact: exit 5 `identity_conflict`, `details.contact_ids` names the owner. Already on this contact: no change |
| `contact unlink --id <c> --identity <kind>:<value>` | removing the last identity is allowed. Not linked: exit 3 `identity_not_linked` |
| `contact merge --id <a> --into <b>` | identities, roles, tags, `disable_rules`, knobs and contact rules of `a` move to `b`; `a` is deleted. Where both set a value, `b`'s wins and `conflicts[{field, kept, dropped}]` lists it (`--dry-run` shows them in `details`). Records merge event `me_NNNN` with a snapshot of both contacts and the moved rules (for unmerge in M1) |

**Masking.** Phone numbers and emails are masked in every output (`+86138****0000`, `z***@example.com`; `masked: true`) except `contact get`/`list --reveal`. Error messages mask them too. Other identity kinds are IDs and are shown as stored.

**Versions.** Every write that changes something records a policy version with source `cli:<command>` (e.g. `cli:contact merge`), exactly like `policy apply`. `link`, `unlink` and `merge` also record a merge event. `policy export` always reflects the current state.

Write outputs share `{changed, changes[{op, kind, target, fields}], policy_version}`; contact writes add `contact` (masked).

### `a2h version`

`{version, commit, date, go, schema_version, policy_format}`.

### `a2h schema [command]`

Without an argument: `{name, version, global_flags, exit_codes, commands[]}`. With a command name (`a2h schema init`, `a2h schema policy apply`): that command's definition. Unknown command: exit 3.
