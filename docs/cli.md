# a2h CLI reference

The authoritative, always-current description is `a2h schema` (JSON) and `a2h <command> --help`. This page explains the conventions.

## Conventions

- Commands are noun-verb (`a2h contact find`); `init`, `version` and `schema` are top-level.
- Long flags only: `--name value` or `--name=value`; booleans as `--force` or `--force=false`.
- `--format auto|json|text` (env `A2H_FORMAT`). `auto` prints text on a terminal and JSON otherwise. Text output has no colour codes, so `NO_COLOR` needs no special handling.
- stdout carries only the result. Errors are always JSON on stderr:

  ```json
  {"error":"already_initialized","message":"/home/u/.a2h/a2h.db already exists","suggestion":"a2h is ready to use; to start over, run a2h init --force (deletes all data)","retryable":false,"input":{"argv":["init"],"command":"init"}}
  ```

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

Creates `$A2H_HOME` (default `~/.a2h`, mode 0700) and `a2h.db`, applies migrations and loads the default policy pack (a placeholder until the policy model lands).

- Already initialized: exit 5 `already_initialized`.
- `--force`: delete and recreate the database.
- `--dry-run`: print the planned changes, exit 10.

### `a2h version`

`{version, commit, date, go, schema_version, policy_format}`.

### `a2h schema [command]`

Without an argument: `{name, version, global_flags, exit_codes, commands[]}`. With a command name (`a2h schema init`, `a2h schema policy apply`): that command's definition. Unknown command: exit 3.
