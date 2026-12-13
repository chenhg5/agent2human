# a2h CLI reference

The authoritative, always-current description is `a2h schema` (JSON) and `a2h <command> --help`. This page explains the conventions.

## Conventions

- Commands are noun-verb (`a2h contact find`); `init`, `ui`, `version` and `schema` are top-level.
- Long flags only: `--name value` or `--name=value`; booleans as `--force` or `--force=false`. The one short flag is `-h`.
- Help: `a2h <command> --help`, `a2h <command> -h` and `a2h help <command>` print the same text (exit 0).
- `--format auto|json|text` (env `A2H_FORMAT`). `auto` prints text on a terminal and JSON otherwise. Text output has no colour codes, so `NO_COLOR` needs no special handling.
- stdout carries only the result. Errors are always JSON on stderr:

  ```json
  {"error":"already_initialized","message":"/home/u/.a2h/a2h.db already exists","suggestion":"a2h is ready to use; to start over, run a2h init --force (deletes all data)","retryable":false,"input":{"argv":["init"],"command":"init"}}
  ```

- Flags marked `sensitive` in `a2h schema` are echoed as `***` in the error's `input.argv`. Flags marked `identity` (`--identity`) are echoed masked: `phone:+86138****0000`, `email:z***@example.com`, or `kind:***` when the value does not parse. Error messages never repeat a phone number or email; they name the problem ("unexpected character 'x' at position 11").
- The database is created owner-only (0600) and tightened to 0600 whenever a2h opens it.
- a2h never prompts. Missing required input is an error (exit 2).
- Commands that write accept `--dry-run`: they print a structured diff and exit 10 without writing.

  ```json
  {"dry_run":true,"command":"init","changes":[{"op":"create","kind":"database","target":"/home/u/.a2h/a2h.db"}]}
  ```

## Exit codes

| Code | Name | Meaning |
|---|---|---|
| 0 | ok | success; for `draft check`: good to send (rules and tone checked) |
| 1 | error | general error; read the JSON error on stderr |
| 2 | usage | invalid arguments or flags |
| 3 | not_found | contact, rule or command not found |
| 5 | conflict | conflicts with existing state (already initialized, identity owned by another contact) |
| 10 | dry_run | dry run succeeded; nothing was written |
| 11 | pending | `approval wait`: the user has not decided yet; not an error |
| 20 | revise | `draft check`: a should-level rule failed |
| 21 | unjudged | `draft check`: the rules pass, tone and judgment still to judge (not a block): have a subagent run `judge_prompt`, then `draft judge` |
| 22 | blocked | `draft check`: a must-level rule failed |
| 30 | remote_unreachable | hub or proxy unreachable; retryable |
| 31 | remote_unauthorized | client unknown or revoked; pair again |
| 32 | remote_bad_server_key | server key or response authentication failed |
| 33 | remote_version_mismatch | remote protocol differs; update the older side |

Codes 4, 6 and 7 are reserved for later milestones (permission, wait timeout, service unavailable).

## Commands

### `a2h serve`, `a2h remote token create|list|revoke`, `a2h remote connect|status|disconnect`

`serve` starts the hub's encrypted remote CLI endpoint, on `127.0.0.1:8765` by default. Use `--listen <addr:port>` and `--allow-remote` for a non-loopback listener; optional `--tls-cert` and `--tls-key` enable direct TLS. Initialize the hub first. `remote token create --name <machine> [--url <public URL>]` prints a one-time code valid for 15 minutes. `remote connect --pair <code> [--ca-file <proxy CA PEM>]` pairs the client and writes a private `remote.json`. `remote status` shows the URL, pinned server key fingerprint, client name, both versions and reachability. `remote token revoke --name <machine>` blocks the client immediately; `remote disconnect` deletes only the client configuration. See [remote.md](remote.md) for setup, security and the exact server command allowlist.

`remote invite create --url <public URL> --max-uses 5 --ttl-minutes 30` returns a reusable install-and-join command. `remote invite list` reports usage without secrets and `remote invite revoke --id <id>` stops new registrations. With a compatible CLI installed, `remote join` reads the invitation on stdin, verifies pairing and installs skills for both harnesses by default (`--target codex|claude|both`).

Once paired, ordinary commands execute on the hub with their stdout, stderr and exit code preserved. `--file`, `--text-file` and `--avatar` read client files; `-` reads client stdin. `backup create --output` writes on the client, as does shell redirection from `policy export`. `version`, `self-update`, `skills *`, `schema`, `help` and `remote *` run locally; foreground `ui` opens the remote rules workbench on paired clients when the hub supports it.

### `a2h ui ensure [--open] [--page todo|setup|messages|people/<id>|approval/<ap>]`, `a2h ui status`, `a2h ui stop`

The [workbench](ui.md) on demand, for agents. `ui ensure` starts it in the background when it is not running (detached: closing the terminal does not stop it). `--open` launches the sign-in page in this machine's browser and returns only `{opened: true, page, url}` on success; `url` has no token. If opening fails, it returns the usual `login_url` with `opened: false` and `open_error`. Without `--open`, it returns `{running, url, login_url, pid, port, started, started_at, last_request, waiting}`; `--format text` prints only `login_url`. `login_url` works once and for 15 minutes; the browser then stays signed in for 30 days. `url` points at `#todo`, `#setup`, `#messages`, `#people/<id>`, or `#todo/<ap>` for an approval. The port is kept in `A2H_HOME/ui.json` (with the control secret, mode 0600); a taken port is replaced. The workbench exits after 60 minutes without requests, or after 24 hours while drafts or people wait for the user (`waiting`). `ui status` returns the same fields without a link; `ui stop` returns `{running: false, port, pid}`. Unknown page: exit 2 `invalid_page`; a start that fails: exit 1 with `A2H_HOME/ui.log` named. Give `login_url` only to the user when needed. Remote clients cannot run `ui ensure`.

### `a2h ui [--no-open] [--port <n>] [--page <page>]`

Runs the [local web interface](ui.md) in this terminal. It listens on IPv4 loopback and opens the one-time URL in the default browser. Use `--no-open` to print the URL without opening a browser; `--page` lands on a page (as above). JSON output includes `url` and `pid`. The command stays running until stopped. `--background` and `--idle-exit` are what `ui ensure` starts it with (it needs `A2H_UI_CONTROL`; exit 2 `missing_control` otherwise).

### `a2h digest [--since 7d] [--no-link]`

A look back for the user, by default over the last 7 days: `{since, until, lang, sent{total, agent, as_user}, problems{unchecked, approval_missing, text_changed_after_check, messages[{id, created_at, to[], flags[], preview}]}, approvals{pending[], decided[{id, status, decided_at, decided_via, said}]}, people_to_confirm, identity_overrides[{id, created_at, to[], mode, configured, said, via, summary}], risky_changes[{id, created_at, source, via, said, consent, action, rule_id, rule_text, scope, pack_id, scope_name, pack_name, summary}], link, text}`. `text` (and `--format text`) is a few lines in the policy's language to send as is: problems first, then drafts waiting, people to confirm and risky changes (when, what was done to which rule or pack and for whom, where they agreed, their words: `summary` holds the "what" part), then how many messages went out; "All fine this week." when nothing needs the user. `link` is a sign-in link to To do from `ui ensure` (none with `--no-link`). a2h never sends it by itself. Over HTTP: `GET /api/digest?since=7d`, the same content without `link`.

### `--via` and `--said`: where the user decided

Commands that record a decision of the user take `--via cli|web|chat` (default `cli`) and `--said "<the user's words>"` (kept, at most 500 characters; never echoed in errors): `approval approve|reject`, `setup confirm`, and every command with `--yes` (`rule off`, `rule add|update --exception-of`, `knob set`, `contact update` and `group update` with `--identity-mode`, `pack update|remove|detach`, `policy apply`). Approvals record `decided_via` and `said`; setup records `confirmed_via`, `confirmed_said`, `confirmed_at`; each policy version records `via`, `said` and, when the change needed confirmation, `consent` (the warning the user agreed to). The workbench's HTTP API records `via: web`. This is a trail, not proof: an agent with a shell can write anything.

### `a2h policy history [--since <date|7d>] [--limit 50]`

Policy versions, newest first: `[{id, created_at, snapshot_hash, source, changes[], via, said, consent, consent_code, action, rule_id, rule_text, scope, pack_id}]`. `changes[]` is the structured diff; a rule check edit lists `check` in its fields. `consent` is the warning in words; `consent_code` names it (`identity_as_user`, `still_approve`, ..., comma-separated). Turning on ghostwriting records `action: identity_as_user` (or `identity_as_user_direct`) with the layer as `scope`. `action` comes from the command (`rule_off`, `rule_add`, `pack_detach`, `contact_add`, `apply`, ...); `rule_id` and `rule_text` (the text at the time) name the rule when the change touched one, `scope` says for whom or which layer, `pack_id` the pack; each is left out when the change has no such target. Over HTTP: `GET /api/policy/versions?since=&limit=`.

### `a2h init [--lang zh|en]`

Creates `$A2H_HOME` (default `~/.a2h`, mode 0700) and `a2h.db`, applies migrations and loads the default policy pack for `--lang` (`zh` by default, `en` for English; the packs have the same roles, rule ids and message formats) (9 roles, 10 general principles plus audience, pack and role rules, 6 message formats), recording policy version `pv_0001`.

- Already initialized: exit 5 `already_initialized`.
- `--force`: delete and recreate the database.
- `--dry-run`: print the planned changes, exit 10.

### `a2h policy validate --file <pack>`

Checks a pack without writing. When a database exists, references are also checked against it. Output `{valid, file, sha256, counts, warnings[]}`; `warnings` flags message formats whose required slots cannot fit a rule's character limit where they are used, rules and settings still on a scenario (`scenario_leftovers`: they no longer apply) and, for a file written before v0.11, what became of its scenarios (`scenarios_removed`); warnings never fail validation; problems are exit 2 with `details.problems[{line, column, path, message}]`; an identity claimed by two contacts is exit 5. See [policy.md](policy.md).

### `a2h policy apply --file <pack> [--prune] [--dry-run]`

Declarative, idempotent load. Output `{changed, changes[], summary{create,update,delete}, policy_version}`. `--prune` deletes objects the pack omits. Needs `a2h init` (exit 3 `not_initialized` otherwise).

### `a2h policy export [--format yaml|json]`

Prints the stored policy as a pack. This command's `--format` (yaml by default) replaces the global one.

### `a2h backup create [--output <file>]`, `a2h backup restore --file <file> [--dry-run] [--yes]`, `a2h backup list`

`backup create` writes one owner-only `.tar.gz` (default `a2h-backup-<UTC time>.tar.gz` in the current directory; an existing file is exit 5 `file_exists`): `manifest.json` (`{format, a2h_version, schema_version, policy_format, created_at, counts{contacts, groups, rules, formats, voice_examples, voice_corrections, messages, checks, approvals, policy_versions}, avatars, files[{name, size, sha256}]}`), `a2h.db` (a consistent snapshot, `VACUUM INTO`) and `avatars/...`. Nothing else from the home goes in: not `a2h.db.lock`, `ui.json`, `ui_sessions.json`, `ui.log`, `update.json`, `skills.json` or `backups/`; the judge setting inside the database holds a key's environment variable name, never the key. Output `{file, bytes, manifest, contains}`.

`backup restore` replaces all data (database and avatars) with a backup; the home may be empty (no `init` needed). It first checks the file: gzip and tar only, only the names a2h writes (`manifest.json`, `a2h.db`, `avatars/<id>.<png|jpg|webp>`, `avatars/setup/...`; anything else, a link or `..` is exit 2 `invalid_backup`), sizes within limits (1 GB in all, 256 KB per avatar), every file matching its manifest checksum, and a database that passes `PRAGMA integrity_check` with the manifest's schema. A newer schema than this a2h knows is exit 5 `backup_too_new` (run `a2h self-update`); an older one is migrated (`migrated: true`). `--dry-run` (exit 10) returns `details: {manifest, backup{counts}, current{counts} or null, changes[], note}` and changes nothing; without `--yes` it is exit 2 `confirmation_required` with the counts in `details`. A real restore first writes the current data to `<home>/backups/pre-restore-<time>.tar.gz` (`auto_backup`), then moves the new avatars and database in (renames within the home, put back if one fails), and records a policy version with source `restore:<file>` and `--via`/`--said`. The web page keeps running: a2h opens the database per request, so its next request reads the restored data. Output `{file, manifest, backup, current, changes[], migrated, auto_backup, policy_version, note}`.

`backup list` lists `<home>/backups`, newest first: `[{file, bytes, created_at, manifest}]`.

### Roles, rules

- `a2h role list`, `a2h role get --id <role>`: each role with `chain` (ancestors, root first) and `rules` (ids scoped to it).
- Scenarios were removed in v0.11. `a2h scenario list` (always `[]`) and `a2h scenario get --id <id>` (`{id, removed: true, note}`) still answer for older agents but are not in help or `a2h schema`; nothing new can be put on a `scenario:<id>` scope (exit 2 `scope_removed`).
- `a2h rule list [--scope global|role:<id>|tag:<name>|group:<id>|contact:<id>|...] [--kind must|should|avoid|no_topic|approve] [--strength must|should|avoid] [--enforcement guide|check|judge|approval]`, `a2h rule get --id <rule>` (includes `version`). Each rule also carries `kind`, `exception_of` (the wider rule it is an exception to, or empty) and `excepted_by: [{rule_id, scope}]` (its exceptions). `--strength` is the stored strength: no_topic and approve rules are `must`; filter them with `--kind`.
- `a2h rule add --scope <scope> --kind must|should|avoid|no_topic|approve --text "..." [--why "..."] [--id <id>] [--check <type>:<value>]`: one sentence, where it hangs and its kind (docs/policy.md, Rules). `--check` adds a programmatic check: `max_chars:280`, `title_max_chars:20`, `max_lines:5`, `emoji_max:0`, `forbid_terms:a|b` (exit 2 `invalid_check` for an unknown type or bad value); over HTTP, `check: {type, value}` in `POST /api/rules`. Scopes include `platform:<any name>` (`channel:<id>` is the same): `a2h rule add --scope platform:twitter --kind must --text "At most 280 characters" --check max_chars:280`. Output `{rule: {id, scope, source, text, kind, why, auto_check, can_turn_off, affects}, changes[], policy_version}`. Same text in the same scope exits 5 (`duplicate_rule`); an unknown tag exits 3.
- `a2h rule update --id <rule> [--text] [--kind] [--scope] [--why] [--check <type>:<value>|none]`, `a2h rule remove --id <rule>` (also takes it off every `disable_rules`; output lists them as `turned_off_for`). `--check` accepts the same types and values as `rule add`; `none` removes the program check and returns a non-approval rule to judge review. An explicit `--check` wins over `--text` inference, including `none`. A text-only edit re-derives an inferred check, but preserves a hand-set check when the new text does not imply a different one. Changing a check does not turn the rule off or require `--yes`; `--dry-run` previews the change (exit 10). The result keeps the rule id and includes `auto_check`, `changes` (including `check`), `maybe_conflicts` (including `looser_limit` hints) and `policy_version`.
- `a2h rule off|on --id <rule> --scope role:<id>|tag:<name>|group:<id>|contact:<id> [--yes]`: turn a wider rule off (or back on) for a whole layer; `--for <c>` is `--scope contact:<c>` and answers as `contact rules`. Output `{scope, source, rule_id, off, affects, people[], warning, changes[], policy_version}`. A rule of the same or a narrower layer exits 2 `invalid_scope`. See docs/policy.md, Conflicts and exceptions.
- `a2h rule add|update ... --exception-of <rule> [--yes]`: the rule is an exception to a wider rule, turned off in this rule's layer in the same change. Every add and update returns `maybe_conflicts: [{rule_id, text, reason, note}]` (a hint only): a permission against a wider restriction, opposite kinds over shared words, or a looser limit that will not take effect (`looser_limit:<check>`, `note` says why); two restrictions pointing the same way are not reported (docs/policy.md). `a2h rule remove --id <rule> [--reopen]`: removing an exception leaves the wider rule off and returns a `hint`; `--reopen` turns it back on in that layer.
- `a2h pack list|show --id`, `a2h pack add --id --name [--description] [--scope]...`, `a2h pack update --id [--name] [--description] [--off|--on] [--yes]`, `a2h pack remove --id [--yes]`, `a2h pack attach|detach --id --scope <scope> [--yes]`: rule packs (see [policy.md](policy.md#packs)). Output `{pack: {id, name, description, off, scopes[], knobs, rules[], affects}, warning, affects, people[], changes[], policy_version}`; `pack remove` answers `{removed, ...}`. Detaching, turning off or removing a pack with must, no_topic or approve rules needs `--yes` (exit 2 `confirmation_required`); the dry run shows `warning` and `people`. `attach` returns `maybe_conflicts`. Errors: `pack_not_found`, `pack_not_attached` (3), `pack_exists` (5), `invalid_scope` (2). `a2h rule add --pack <id>` puts a rule in a pack (scope `pack:<id>`); `a2h knob set --scope pack:<id>` sets its knobs.
- Platforms are not configured (no `channel` commands): any platform name works, and a platform's rules hang on `platform:<name>` like any other rules; `rule off`, `knob set` and `pack attach` take `--scope platform:<name>` too. See [policy.md](policy.md#audiences), Platforms.
- `a2h rule restore --id <rule>`, `a2h rule restore --list`: put back a default rule that was removed, exactly as the default pack in the policy's language has it (check params and why included); `--list` lists the default rules the policy does not have. An id already in the policy exits 5 (`rule_exists`), one not in the default pack exits 3 (`default_rule_not_found`). `--id` may name a default pack (`work`, `public_post`): it comes back with its rules; a pack's rule brings its pack back when that is gone too.
- `a2h rule off --id <rule> --for <contact> [--yes]`, `a2h rule on ...`: turn an inherited rule off for one person, or back on. Any rule can be turned off. A must, no_topic or approve rule needs `--yes` (exit 2 `confirmation_required` without it); its `--dry-run` carries `warning` to show the user first. Output as `contact rules`.
- `a2h contact rules --id <contact>`: `{person, sources[{source, affects}], rules[{rule, status: active|off|overridden, by?, only_in?}], knobs[{path, value, source, overridden[]}]}`.
- `a2h rule scope --scope <scope>`: `{scope, source, count, members[{id, name, has_avatar}]}`; how many people a rule there reaches.
- `a2h knob set --scope <scope> [--set path=value]... [--unset path]...`: change one layer's knobs (`formality=4`, `length.max_lines=3`, `emoji=none`); values that read as numbers or booleans keep that type.
- `a2h tag list`, `a2h tag add --name <t> [--description]`, `a2h tag update --name <t> [--to <new>] [--description]`, `a2h tag remove --name <t>`: tags with `members`, `rules` and `knobs`; renaming follows contacts and rule scopes; removing untags everyone and deletes the tag's rules (`untagged[]`, `rules_removed[]`).

Every write here supports `--dry-run` (exit 10).

Unknown ids exit 3 (`role_not_found`, `rule_not_found`).

### Contacts

| Command | Notes |
|---|---|
| `contact list [--role <r>] [--reveal]` | `--role` also matches roles that extend it (a boss counts as a manager) |
| `contact get --id <c> [--reveal]` | adds `knobs`, `disable_rules`, `rules` (contact-scoped rule ids), `warnings` (no role / no primary role), and the facts `aliases[]`, `responsibilities[]`, `familiarity`, `reports_to`, `direct_reports[]`, `groups[{group, name, kind, role, key}]`, `attrs` |
| `contact find --about <text> [--role <r>]` | who to turn to for a matter: `{about, candidates[{...contact, score, reasons[], matched[], fallback[]}], groups[{id, name, kind, term, chats[]}], suggestion}`. Deterministic; see [contacts.md](contacts.md). Nobody: exit 0, empty `candidates`, `suggestion` to ask the user. Not combinable with `--query`/`--account` (exit 2 `conflicting_flags`) |
| `contact find (--role <r> \| --query <text> \| --account <platform.field=value>)` | criteria combine (AND). `--query` is a case-insensitive substring of name, aliases, tags, title, org, notes, responsibilities, searchable attributes or a descriptive account field (remark, nickname, name, ...). `--account` matches an identifier field exactly after normalization (`lark.open_id=ou_x`, `wechat.wxid=wxid_x`; `feishu` = `lark`); a descriptive field there is exit 2 `invalid_account`. Each candidate has `reasons`; best match first |
| `contact add --id --name [--locale <bcp47>] [--org] [--title] [--notes] [--role <r>[:primary]]... [--identity <kind>:<value>]... [--account <platform>:<field>=<value>[,...]]... [--tag <t>]... [--alias <a>]... [--responsibility <r>]... [--familiarity <level>] [--reports-to <c>] [--attr <name>=<value>]...` | a single role becomes primary. `--account` also takes `label=` and `primary=true`. Existing id: exit 5 `contact_exists`; a group id: exit 5 `id_taken`; unknown role: exit 3 |
| `contact update --id [--name] [--locale <bcp47>] [--org] [--title] [--notes] [--add-role <r>[:primary]]... [--remove-role <r>]... [--add-tag]... [--remove-tag]... [--account <platform>:<field>=<value>[,...]]... [--alias]... [--remove-alias]... [--responsibility]... [--remove-responsibility]... [--familiarity <level>] [--reports-to <c>] [--attr <name>=<value>]... [--remove-attr <name>]... [--avatar <file> \| --avatar-clear] [--identity-mode agent\|as_user\|as_user_direct\|"" [--yes]]` | `:primary` makes that role the only primary. `--identity-mode as_user` (important messages wait for the user) or `as_user_direct` (sent without review) turns ghostwriting on for this contact: `--dry-run` returns `warnings` and `still_approve` (approve rules that stay on), the real change needs `--yes` (otherwise exit 2 `confirmation_required`), see [policy.md](policy.md#ghostwriting-identitymode-as_user-as_user_direct). `group update --identity-mode`, `knob set` and `policy apply` take `--yes` the same way. `--avatar` takes a PNG, JPEG or WebP image of at most 256 KB (told by its bytes; otherwise exit 2 `invalid_avatar`), kept in `$A2H_HOME/avatars`, never exported; the change shows as `{op, kind: avatar}`. `--account` merges fields into the account with that platform and label. `--familiarity ""` and `--reports-to ""` clear. Errors: `invalid_familiarity`, `invalid_reports_to`, `reports_to_cycle`, `unknown_attribute` (with `details.similar`), `invalid_attr` (exit 2); `alias_not_found`, `responsibility_not_found`, `attribute_not_set` (exit 3). No flags: exit 2 `nothing_to_update` |
| `contact familiarity suggest --id <c>` | `{id, name, current, suggestion, change, reasons[], sent, first_sent_at, last_sent_at, next}` from the logged messages; writes nothing |
| `contact delete --id <c>` | also deletes the contact's identities, group memberships and contact-scoped rules, and clears `reports_to` pointing at it. Needs `--yes` when stdout is not a terminal (agents, scripts) and `--force` on a terminal; otherwise exit 2 `confirmation_required`. `--dry-run` needs neither |
| `contact link --id <c> --identity <kind>:<value>` | the value is normalized first (`phone:138 0000 0000` = `phone:+8613800000000`). Owned by another contact: exit 5 `identity_conflict`, `details.contact_ids` names the owner. Already on this contact: no change |
| `contact unlink --id <c> --identity <kind>:<value>` | removing the last identity is allowed. Not linked: exit 3 `identity_not_linked` |
| `contact account set --id <c> --platform <p> [--label <l>] --field <name>=<value>... [--primary]` | creates the account or merges the fields into it; an empty value removes a field. Identifier fields are normalized; one another contact has: exit 5 `identity_conflict`. `--primary` makes it the contact's only primary account |
| `contact account remove --id <c> --platform <p> [--label <l>]` | no such account: exit 3 `account_not_found`, the suggestion lists the contact's accounts |
| `contact reach --to <c>[,<c>...] [--platform <p>]` | `--to` also takes a chat id: its accounts, `kind: chat` and `key_members[]` (each key member's reach on the chat's platform); a team or project is exit 3 `not_a_chat`. How to find each person: `{platform, to[{id, name, honorific, locale, primary_platform, platforms[], timezone, quiet_hours, accounts[]}]}`. `honorific` is resolved as in `brief get` (empty when no layer sets one); `primary_platform` is the primary account's platform (empty when none is primary) and `platforms[]` starts with it. Accounts are **not masked** (finding the person is the point) and come primary first; with `--platform` only that platform's. A recipient without an account there: exit 3 `account_not_found`, `details.platforms` lists what they have |
| `platform list [--lang zh\|en]` | the platform registry: `[{id, aliases[], name, id_fields[], descriptive_fields[], group_fields[]}]`, descriptions in the policy's language by default; `group_fields` identify a group chat |
| `contact merge --id <a> --into <b>` | identities, roles, tags, aliases, responsibilities, attributes, group memberships, `disable_rules`, knobs and contact rules of `a` move to `b`, and `reports_to` pointing at `a` now points at `b`; `a` is deleted. Where both set a value, `b`'s wins and `conflicts[{field, kept, dropped}]` lists it (`--dry-run` shows them in `details`). Records merge event `me_NNNN` with a snapshot of both contacts and the moved rules (for unmerge in M1) |

**Setup marks.** Every contact view has `confirmed_by_user` and `has_avatar`; values that `a2h setup` guessed and the user has not confirmed add `guessed{field: value}` and `evidence[]`. `contact get` adds `style_observed` (read only) when setup recorded how the user writes to them. Customers and partners also carry `external: true`.

**Masking.** Phone numbers and emails are masked in every output (`+86138****0000`, `z***@example.com`; `masked: true`) except `contact get`/`list --reveal`. Account identifier fields are masked the same way (`ou_***le`; the account's `masked[]` names them); descriptive fields (name, remark) are not. `contact reach` and `brief get --channel` show accounts unmasked because locating the person is their job. Error messages, `details` and the echoed `input.argv` mask them too (`--account`, `--field` values are echoed as `***`).

**Deprecated identity kinds.** `--identity lark_open_id:x`, `lark_union_id:x` and `slack_user_id:x` still work and are stored as the account fields `lark.open_id`, `lark.union_id` and `slack.user_id`; the result carries a `warnings[]` entry pointing to `--account`.

**Versions.** Every write that changes something records a policy version with source `cli:<command>` (e.g. `cli:contact merge`), exactly like `policy apply`. `link`, `unlink` and `merge` also record a merge event. `policy export` always reflects the current state.

Write outputs share `{changed, changes[{op, kind, target, fields}], policy_version}`; contact writes add `contact` (masked).

### Clearance and sensitivity

| Command | Notes |
|---|---|
| `contact add\|update --clearance <level>` | `public`, `internal`, `confidential`, `restricted`; `""` goes back to the role's. Raising a contact's effective clearance adds the warning `clearance_raised` (also in a dry run's `details.warnings`); confirm with the user first. Invalid: exit 2 `invalid_clearance`. `contact get` shows `clearance` and `clearance_from` |
| `group add\|update --clearance <level>` | the chat's own clearance; a chat counts as the lowest of this and every member's |
| `sensitivity add --defaults [--lang zh\|en]` | adds the default pack's six categories (language: the policy's unless `--lang`); existing ids are skipped, never overwritten: `{lang, added[], skipped[]}`. Run it after upgrading from v0.2: with no categories, briefs, draft checks and `disclosure check` warn `no_sensitivity_categories` |
| `sensitivity list` · `sensitivity add --id --name --level --term...` · `sensitivity update --id [--name] [--level] [--term]... [--remove-term]... [--description]` · `sensitivity remove --id` | categories of information and the clearance they need. Errors: `sensitivity_exists` (5), `sensitivity_not_found`, `term_not_found` (3), `invalid_level` (2) |
| `disclosure check --to <c>[,<c>...] --topic <text>` | before answering: `{to[], allowed, clearance, limited_by{id, name, via, from}, matched[{category, name, level, term, above}], reason, suggestion}`; exit 0 either way. When not allowed, `suggestion` says how to decline. A match is reliable; no match is not proof |

Briefs carry `to[].clearance` and `disclosure: {clearance, limited_by, withheld[{id, name, level}]}`; with anything withheld, `must` has `no_disclosure_above_clearance`, `checks` a `disclosure` check and `judge_items` a reminder that keywords miss rewordings.

### Groups and attributes

| Command | Notes |
|---|---|
| `group list [--kind chat\|team\|project] [--reveal]` · `group get --id <g> [--reveal]` | `{id, name, kind, purpose, locale, aliases[], members[{contact, name, role, key}], links[], linked_from[], accounts[], attrs, knobs, disable_rules[], rules[]}`; chat identifiers masked unless `--reveal`. Unknown: exit 3 `group_not_found` |
| `group add --id --name --kind [--purpose] [--locale] [--alias]... [--link <g>]... [--attr <name>=<value>]... [--platform <name>] [--audience-note <text>] [--handle <handle>]` | contacts and groups share ids: a contact id is exit 5 `id_taken`; an existing group exit 5 `group_exists`; bad kind exit 2 `invalid_kind`. `--kind public` adds a public place: `--platform` is required (any platform name), it has no members, its clearance is always public; see [policy.md](policy.md#audiences) |
| `group update --id [--name] [--kind] [--purpose] [--locale] [--add-alias]... [--remove-alias]... [--add-link]... [--remove-link]... [--attr]... [--remove-attr]... [--platform] [--audience-note] [--handle] [--identity-mode ... --yes]` | no flags: exit 2 `nothing_to_update` |
| `group remove --id <g>` | also removes links to it and its group rules; `--yes`/`--force` as for `contact delete` |
| `group member add --id <g> --contact <c> [--role <text>] [--key \| --no-key]` | adds the member or changes their role in the group or key flag. Unknown contact: exit 3 |
| `group member remove --id <g> --contact <c>` | not a member: exit 3 `member_not_found` |
| `group account set --id <chat> --platform <p> [--label <l>] --field <name>=<value>... [--primary]` · `group account remove` | chats only (exit 2 `not_a_chat`); a group chat identifier another chat has: exit 5 `identity_conflict` |
| `attribute list` | `[{name, type, values[], description, applies_to, searchable, layers, used}]` |
| `attribute define --name --type text\|enum\|number\|date [--values A,B,C] --description <text> [--applies-to contact\|group\|both] [--searchable]` | creates or redefines (existing values must stay valid). Built-in names: exit 2 `reserved_attribute`; more than 50: exit 2 `attribute_limit` |
| `attribute remove --name <n>` | in use by a contact, group or rule: exit 5 `attribute_in_use` with `details.used_by` and `details.rules` |

A chat id works as `--to` in `brief get`, `draft check`, `contact reach` and `message log add`. Its brief lists the chat first in `to[]` (`kind: chat`), then each key member (`mention: true`, `via`, `group_role`), each resolved on their own and combined like several recipients.

### `a2h brief get --to <c>[,<c>...] [--channel <platform>]`

**Scenarios were removed in v0.11.** `--scenario` (here, in `draft check`, `message log add`, `voice correct` and HTTP's `scenario` field or parameter) is still accepted from older agents and ignored: the result is the same as without it, plus the warning `scenario_ignored`. It is left out of help and `a2h schema`.

`brief_etag` identifies what the brief says: equal for equal content, and unchanged by policy edits that do not touch these recipients and platform (unlike `policy_version`). `--if-none-match <brief_etag>` returns `{unchanged: true, brief_etag}` while it still matches, else the full brief.

`--plain` (one recipient) returns what to keep in mind for people to read: `{person|group, about, abouts[], lines[{text, why[{source, rule_id, knob}]}], warnings[]}` (`about` is always null and `abouts` empty, kept for older clients), five to eight sentences built from templates in the brief's language (how to address them, structure and length, tone and emoji, what needs the user's look first, what not to bring up, quiet hours, then their own rules), each with the rules or settings it comes from. It is deterministic and uses no model. Over HTTP: `GET /api/people/{id}/guide` and `GET /api/groups/{id}/guide`. `--compact` returns the short form `{to[], locale, scenario, channel, knobs{path: value}, must[], avoid[], withheld[], format, approval, warnings[], brief_etag, policy_version}`, about half the size or less. Over HTTP: `GET /api/brief?...&if_none_match=<etag>&compact=1`.

The effective policy for writing to these people. Every item says where it came from.

| Field | Content |
|---|---|
| `audience` | who the text is for: `dm` (contacts), `group` (a chat) or `public` (a public place); see [policy.md](policy.md#audiences) |
| `locale` | the recipients' BCP 47 locale (the first recipient's if they differ, with a warning) |
| `to[]` | `{id, name, roles[], primary_role, locale, honorific, reach[]}`: the honorific is per recipient and never merged. `reach` is present with `--channel <platform>` and lists the recipient's accounts on that platform, unmasked |
| `scenario`, `channel` | `{id, name}`; `scenario` is always empty (kept for older clients); `channel` is the platform (`id` its canonical name, `name` a known platform's display name or the name itself), `null` without `--channel` |
| `policy_version` | the stored policy version the brief was built from |
| `knobs` | dotted path → `{value, from, recipient?, sources?}`, e.g. `"length.max_lines": {"value": 3, "from": "contact:c_zhang"}` |
| `must[]`, `should[]`, `avoid[]` | the active rules grouped by strength: `{rule_id, rule_version, text, from, enforcement[]}` |
| `template` | always `[]` (kept for older clients): a message's structure comes from `format.template` |
| `checks[]` | `{rule_id, type, params, strength, from, covers[]}`: what `draft check` will run. Knob limits become checks too (`rule_id: "knob:length.max_lines"`, strength `should`; `emoji: none` → `emoji_max 0`) |
| `judge_items[]` | items of tone and judgment: `{rule_id, text, question, strength, from}`; `question` is what a judge answers (yes = the draft meets it). With the default packs, every brief has `no_insults` |
| `gate` | `{approval: required\|none, reasons[{rule_id, text, from}]}` from rules with `approval` enforcement (those rules are not repeated in must/should/avoid) |
| `disabled[]` | `{rule_id, text, scope, from}`: rules a layer turned off with `disable_rules` |
| `warnings[]` | e.g. a contact without a role, several recipients, knobs that differ between recipients |

How layers merge:

1. **Knobs** (all but `honorific`, which stays on each recipient in `to[]`): global → audience (`audience:dm|group|public`) → locale (`locale:<tag>`, see [policy.md](policy.md#locale)) → role chain (parent → child; secondary roles first, the primary role last so it wins) → platform (`platform:<name>`) → contact. The most specific layer that sets a knob wins.
2. **Rules**: union of every layer's enabled rules. `disable_rules` on a layer turns off any rule defined on the same or a less specific layer. No rule is built in: a brief holds only the policy's rules.
3. **Limits only tighten**: `length.max_chars` and `length.max_lines` take the smallest value across layers, `timing.cooldown_minutes` the largest; `from` names the deciding layer. Numeric checks of one type (`max_chars`, `max_lines`, `emoji_max`, `question_max`, `mention_max`) fold to the tightest; a looser one stays only if it is stronger (should ≤300 and must ≤600 both stay). Folded rule ids are in `covers`.
4. **Several recipients**: each is resolved alone; knobs combine to the strictest (smallest limits, highest formality, most conservative emoji, shortest length level, remaining knobs from the most formal recipient), and rules and approval requirements are unioned. Quiet hours use the union of the configured clock times without time zone conversion. Overlapping or touching windows merge, including across midnight. Disjoint windows are comma-separated, and full-day coverage is `00:00-24:00`. A merge of different windows reports a warning, sets `from` to `merged`, and lists each contributing `{from, recipient}` in `sources`. A setting selected from one recipient uses `recipient` directly.
5. **Order** is deterministic: layer type, then layer position (role chain parent → child, recipients in `--to` order), then rule id.

Unknown contact: exit 3 (`contact_not_found` suggests `a2h contact find`). Any platform name is accepted; one with a space, colon or comma is exit 2 `invalid_platform`.

**For one message only:** `--identity agent|as_user [--said "<the user's words>"] [--via cli|chat]` signs this message as the user asked, whatever the settings give: `format.identity_from` is `request` and `format.identity_configured` `{mode, from}` holds the setting. Switching to `as_user` where the settings do not ghostwrite needs `--said` (exit 2 `said_required`); `as_user_direct` is never accepted (exit 2 `identity_override_limit`). `--plain` takes it too. Details: docs/policy.md, "Ghostwriting". Pass the same to `draft check`.

### `a2h draft check --to <c>[,<c>...] [--channel <platform>] --file <draft.json>`

`--identity`, `--said` and `--via` work as in `brief get`; the output and the check record carry `identity_override {mode, configured, configured_from, said, via}`, and `draft render`, approvals and `message log add` follow it (a different `--identity` on the log warns `identity_differs_from_check`).

Resolves the same brief as `brief get` and runs exactly its `checks` (rule checks plus knob limits), so brief and check always agree. `--brief <brief_etag>` names the brief the draft was written from: the checks always run against the current policy, and when the brief has changed since, the output warns `brief_stale` and lists `brief_changes[{field, change, from, to, source, rule_id}]` (knob values, added and removed rules, withheld categories, clearance, gate, recipients); for an etag a2h does not know it returns the current brief in compact form as `brief` instead. `POST /api/draft/check` takes `brief` too. The output reports `audience` (dm, group or public). A public place (`--to <public place>`, on its own) uses its platform: the rules on `platform:<name>` apply (a `max_chars` or `title_max_chars` check there limits the text or the draft's optional `title`). The output's `scenario` is always null (kept for older clients). `ack_only: true` hints that the text is a bare acknowledgement ("Thanks!", "Got it, Dana"): only acknowledgement words, honorifics and particles, no digits, dates or times, no promise word, at most 12 Chinese characters or 6 English words. It never changes the verdict. A locale layer's `acknowledgements` replaces the default word list.

Two kinds of checks run. The **rules** are checked by program (`checks[]`). The **items of tone and judgment** (`judge[]`, from rules with `judge` enforcement, such as the default `no_insults`) are answered by a judge: the one set up with `a2h judge set` (docs/judge.md), asked once with an 8-second limit, or, without one or when it fails or times out, a subagent of the agent through `judge_prompt` and `a2h draft judge`. Only a draft whose rules pass and whose items are all judged is `ok`.

Exit code: **0** ok (good to send), **20** revise (a `should` or `avoid` rule or item failed), **21** unjudged (the rules pass; the items are still to judge: not a block, judge them and run `draft judge`), **22** blocked (a `must` rule or item failed; a blocked draft is not judged).

`draft.json` is either structured or plain text (unknown fields are an error, exit 2 `invalid_draft`):

```json
{"summary": "Bottom line: the payment launch moves to next Tuesday",
 "points": ["Reason: the callback fields changed", "Impact: Friday's demo moves to next Monday"],
 "ask": {"question": "Can we move the demo to next Monday?", "options": ["Yes", "Keep Friday with a smaller scope"], "deadline": "Wednesday 6 pm"},
 "links": [{"title": "Change log", "url": "https://example.com/changes"}],
 "facts": [{"text": "Callback fields changed", "source": "task-42"}]}
```
or `{"text": "..."}`.

What is checked is the text the recipient will read. A structured draft renders as: summary; blank line; each point as `- point`; blank line; the question (with ` (due: deadline)` in English policies, or the full-width Chinese equivalent in Chinese ones) and numbered options; blank line; links as `title: url`. Facts stay private. They are scanned for credentials and count toward the details line limit in layered mode.

Suggestions, notes and `next` are in the language of the brief's locale (`en-*` English, `zh-*` Chinese; other locales fall back to `knobs.language`), so the whole report is in one language.

Output:

| Field | Content |
|---|---|
| `verdict` | `ok`, `revise`, `blocked` or `unjudged` |
| `summary` | `{rules, rules_failed, judgment, judged, judgment_failed, judged_by}`: what was checked, and by whom |
| `checks[]` | `{rule_id, type, strength, from, pass, evidence[], suggestion}`; evidence is `{snippet, start, end, in, note}` with rune offsets into `text` (or into `facts[i]` when `in` says so) |
| `judge[]` | `{rule_id, question, text, strength, from, status: pass\|fail\|not_judged, answer{ok, quote, reason}}` |
| `judged_by` | `model:<id>`, `decision:<id>`, `decision:typesafe/<model>`, `command:<name>` or `none` (after `draft judge`: `subagent` or `agent_self`, or both names joined by `+` when the judge answered some items, e.g. `decision:typesafe/jev-1.14.0+subagent`) |
| `judge_error` | `{code, message}` when the items were not judged: `judge_not_configured`, `judge_key_missing`, `judge_timeout`, `judge_failed`, `judge_bad_answer`, `skipped_blocked` |
| `judge_prompt` | when `unjudged`: a complete prompt (instructions, questions, recipients' address and relation, the draft) to give a subagent as is; it holds only the items still open (all of them, or those the judge left `ok: null`) |
| `gate` | the brief's gate; a good draft for a boss still needs approval |
| `next` | one sentence on what to do, with the command to run; after `ok`, the `message log add` command to record the message once sent |
| `text` | the rendered draft that was checked, credentials masked (same length, so offsets stay valid) |
| `policy_version` | the policy the brief came from |
| `check_id` | `ck_NNNN`: a2h keeps the text's hash, the verdict, who judged, the answers and the gate of this check (and the text when the rules pass, for `draft judge` and `draft render`); cite it in `draft judge` and `message log add --check-id` |

### `a2h draft judge --check-id <ck> --file <answers.json> [--by subagent|agent_self]`

Records the answers to an `unjudged` check's open items: `{"answers": [{"rule_id", "ok": true|false, "quote", "reason"}]}` (a bare array works too). When the configured judge answered some items, only the rest (those in `judge_prompt`) are answered; the judge's answers stay, an answer to one of them is exit 2 `invalid_answers` ("already judged by ..."), and `judged_by` joins both names (`decision:typesafe/jev-1.14.0+subagent`). Every open item must be answered once with `ok` and a `reason`; a failing answer quotes the draft, and every quote must appear in the checked text (spaces and quote marks are ignored); otherwise exit 2 `invalid_answers` with `details.problems[{rule_id, message}]`. `--by` says who judged: a `subagent` (default), or `agent_self` when no subagent could be started. Output `{check_id, verdict, judged_by, judge[], next}`; exit 0 ok, 20 revise, 22 blocked. A check that is not `unjudged` is exit 5 `check_not_unjudged`. `draft render` needs an `ok` check (exit 5 `check_not_judged` while it is unjudged).

### `a2h approval request|get|list|wait|approve|reject`

The queue of drafts the user looks at before they are sent. `approval request --check-id <ck> [--note]` takes an `ok` check whose gate requires approval (exit 5 `approval_not_required` or `check_not_ok` otherwise) and returns `{id: ap_NNNN, check_id, status: pending, note, text, to[], scenario, channel, reasons[], created_at, ...}`; asking again for the same check returns the same approval. `approval list [--status pending|approved|rejected]`, `approval get --id`. `approval wait --id <ap> [--timeout 10m]` (at most 1h) returns once the user decided (exit 0) or when the timeout passes with the approval still pending (exit **11**, not an error). `reasons` are those the check found (including the ones read from the text: money, bad news, an apology, ...; kept with the check since v0.11), then any the brief adds now; an approval of an older check shows the brief's only.

The user decides: `approval approve --id <ap> [--text-file edited.txt] [--by <who>] [--via chat --said "..."]`, or `approval reject --id <ap> --reason "..." [--by] [--via] [--said]` (a reason is required); `decided_via` and `said` say where and in what words (see `--via` above). An edited text is checked again against the same people, scenario and channel (`recheck`); its rules must pass (exit 5 `edited_text_fails` with the checks otherwise), and the user's approval stands for its tone (`judged_by: user`). After the decision the approval carries `decided_by`, `decided_at`, `reason`, and for an edit `final_text` and `final_check_id`; `send_text` and `send_check_id` say what to send and cite. A decided approval cannot be decided again (exit 5 `approval_decided`). `message log add --check-id` links the approval (`approval_id`) and takes `approved_by` and `approved_at` from it (`message log get` adds `approval_via` and `approval_said`); sending a pending or rejected draft, or the original after an edit, adds a warning. Over HTTP: `GET /api/approvals?status=`, `GET /api/approvals/{id}`, `POST /api/approvals/{id}/approve` (`{text?, by?}`), `POST /api/approvals/{id}/reject` (`{reason, by?}`).

### `a2h judge set|show|test|eval|clear`

Who answers the items of tone and judgment; see [judge.md](judge.md). `judge set --type llm --provider anthropic|openai --model <id> --key-env <VAR> [--base-url <url>]`, `--type decision --base-url <url> [--model <id>] [--key-env <VAR>]` (provider `generic`, the default), `--type decision --provider typesafe --key-env <VAR> [--model jev-1.14.0] [--base-url https://api.typesafe.ai] [--pass-above 0.65] [--fail-below 0.05]` (at or above `--pass-above` an item passes, at or below `--fail-below` it fails, in between a subagent judges it; `0 <= fail-below < pass-above <= 1`, and only for typesafe), or `--type command --command "<program> [args]"`; `--timeout <seconds>` (default 8, 1 to 60). Only the environment variable's name is stored; `--key-env` refuses anything that is not a variable name. `judge show` → `{configured, type, provider, model, base_url, key_env, command[], timeout_seconds, pass_above, fail_below, key_present, judged_by, types[]}`. `judge test [--lang zh|en]` asks the judge about a synthetic draft once → `{ok, judged_by, latency_ms, answers[], error}` (exit 1 when it fails). `judge eval --file <set.json> [--lang zh|en] [--cached]` runs the judge over labelled drafts (`[{id, lang, to, scenario, text, fail[]}]`, see `examples/judge-eval`), asking it even when a must rule failed by program, recording nothing and bypassing the cache unless `--cached` → `{judged_by, cases, judged, totals{caught, missed, false_positives, unsure, passed}, rules[{rule_id, ...}], drafts[{id, verdict, expected_fail[], caught[], missed[], false_positives[], unsure[], not_asked[], program_failed[], latency_ms, skipped, error}], latency{avg_ms, max_ms}, usage{input_tokens, output_tokens}}`; exit 2 `judge_not_configured` without a judge, `invalid_eval_set` for a bad file. `judge clear` removes it. Over HTTP: `GET/PUT/DELETE /api/judge`, `POST /api/judge/test`.

Checkers (one file each in `internal/check`, registered by name):

| Type | Params | What it does |
|---|---|---|
| `max_chars` | `value` | characters (runes), line breaks not counted |
| `max_lines` | `value` | non-blank lines; evidence is the first extra line |
| `forbid_terms` | `terms` | any listed term (case-insensitive for Latin letters) |
| `require_any` | `terms` | at least one listed term must appear |
| `regex_forbid` | `patterns` | Go RE2 regular expressions; invalid ones are rejected by `policy apply` |
| `emoji_max` | `value` | emoji; ZWJ sequences, skin tones, variation selectors and flags count as one |
| `question_max` | `value` | `?` and the full-width question mark (U+FF1F); a run of them counts as one question |
| `mention_max` | `value` | `@name`; an `@` inside an email address is not a mention |
| `link_domain_allow` | `domains` | links must be https to a listed domain or its subdomain; `http`, `javascript:`, `file:`, `data:` and URLs with a user name or password fail |
| `commitment_terms` | `terms` (optional) | promise words. The default policies list their own terms (English: definitely, guarantee, I promise, 100%, for sure, no later than, without fail); without terms a built-in Chinese and English list is used. Optional `negations` (locale or language tag → list) exempt a promise word that closely follows a negation in the same clause ("can't guarantee"); see docs/policy.md |
| `disclosure` | `clearance`, `categories` (`[{id, name, level, terms}]`), optional `recipient`, `via`, `negations`; a rule writes it bare and the brief fills these in | from a rule with this check (the default packs' `no_disclosure_above_clearance`, must), in briefs with withheld sensitivity categories: a term of a category above the clearance blocks the draft; the evidence names the category, its level and whose clearance limits it. A negation close by in the same clause, before or after the term, exempts it ("can't share the salary", "salary details I can't share"); built-in Chinese and English lists unless `negations` is given |
| `voice_match` | `avg_chars`, `emoji`, `address`, `replaced` (`A=>B`), `dropped`, `user_avg_chars` (all optional) | added by a2h to ghostwriting briefs as a hint (strength `hint`, never changes the verdict): more than twice the user's average length, emoji from someone who never uses them, a missing form of address; from the user's voice corrections, a form of address they changed, an opening or closing they removed, and more than 1.5 times the length of their own versions |
| `format_slots` | `format`, `slots`, `mode` (filled in by a2h) | added by a2h when a layer picks a message format (`format.template`), strength should (revise, never blocked): required slots, `max_chars`, `max_items`, kinds, unknown slots; a draft in plain text where a format is picked fails it too. With a format, the `length.*` knobs give way to the slots' limits; rules with their own `max_chars`/`max_lines` still check the shown text |
| `card_valid` | `card`, `format`, `ghostwrite` (filled in by a2h) | added by a2h for a card the agent wrote (draft `card`), strength should (revise): Lark card JSON 2.0 or 1.0 with `header.title`, known elements, at most 30 KB; Slack at most 50 known blocks, header 150 and section 3000 characters, 10 fields; with a format, each required slot in the card (the title as the header, the others by label); in the user's voice it fails |
| `agent_style` | none | from a rule with this check (the default packs' `as_user_no_agent_style`, should, only when ghostwriting): list markers, headings, numbered items, bold, or stock agent phrases from a Chinese and an English list ("I hope this helps", "Feel free to reach out", and their Chinese counterparts) |
| `ghostwrite_risk` | `categories` filled in by the brief (a `scenarios` param from before v0.11 is ignored) | from a rule with this check (the default packs' `as_user_high_risk`): never blocks (strength `hint` in briefs); a ghostwritten draft whose text brings bad news (delays, outages, over budget, ...), pushes back (can't, have to decline, later), apologizes, asks the other side to decide, makes a commitment or touches money, personnel or a sensitivity category needs approval, with a gate reason in words ("Bad news sent as you: you see it first"). Bad news right after a negation in the same clause does not count ("no delay"); push-back words carry their own "not" and always count ("I can't make it"). Courtesy apologies ("sorry to bother you", "sorry for the late reply") do not count: an apology counts when it admits a fault ("my bad", "sorry, our mistake"). Picking a time or a place ("your call on the time") is not a decision. Keywords only: a rephrasing they miss is not held. Off for `as_user_direct` |
| `no_agent_denial` | none | from a rule with this check (the default packs' `no_denying_agent`, must), in every identity mode: blocks a draft that denies being an agent or claims to be the user in person ("I'm not a bot", "I'm a real person", "a bot? No", and the Chinese equivalents, also with the denial after the question). Talking about bots, or saying you are the user's agent, passes |
| `secret_patterns` | `patterns` (optional, added to the built-ins) | private key headers, AWS keys, GitHub/Slack tokens, `sk-…` keys, `Bearer …`, `password=`/`token:`/`api_key=` assignments; scans the text and the facts. Matches are masked (`ghp_****`, `password=****`) everywhere in the output |
| `language_is` | `value` (`zh`/`en`) | heuristic: share of CJK characters among CJK characters plus Latin words; ≥70% zh, ≤30% en, otherwise mixed (which passes neither) |

### Message formats

| Command | Notes |
|---|---|
| `format list` | `[{id, name, description, slots[], look, example, used_by[]}]`; `used_by`: the layers whose `format.template` picks it |
| `format show --id <f>` | one format; unknown id: exit 3 `format_not_found` |
| `format add --file <yaml\|json>` | `{id, name, description, slots: [{id, label, kind, required, max_chars, max_items}], look, example}`; kinds `line`, `text`, `list`, `ask`, `links`, `fields`; an id in use: exit 5 `format_exists`; problems: exit 2 `invalid_input`. Supports `--dry-run` |
| `format update --id <f> [--name] [--description] [--file]` | `--file` replaces slots, look and example (the id stays). Supports `--dry-run` |
| `format copy --id <f> --to <new> [--name]` | copy (a built-in one, say) to change it. Supports `--dry-run` |
| `format remove --id <f> [--yes]` | while layers still pick it: exit 2 `confirmation_required` with `details.used_by`; with `--yes` those layers stop using a format. Supports `--dry-run` |
| `format preview --id <f> --platform lark\|slack\|text [--file draft.json]` | renders the draft's `slots` (or the format's `example`): `{channel, layout: format, format, payload, text, footer}` |

Pick a format with `knob set --scope <layer> --set format.template=<id>`. Briefs, checks (`format_slots`, `card_valid`) and rendering: docs/policy.md, "Message formats".

### `a2h draft render --check-id <id> [--channel lark|slack|text]`

Renders a saved passing check with its checked text, layout and agent footer. It does not send messages. The check's channel is used by default. Output includes `payload`, the equivalent plain-text representation `text`, `layout`, `identity`, `visible_text`, `details_text` and `footer`.

- `lark` emits a Card JSON 2.0 object with the collapsible details closed initially when supported by the channel. Serialize the object as the content of an interactive message.
- `slack` emits the parent message body and optional `thread_replies[]`. Set the destination on both. Post the parent first, then set `thread_ts` on each reply to the timestamp Slack returned.
- `text` emits the conclusion, inline details and footer as `payload.text`.
- A draft written in a message format's slots renders as a Lark card JSON 2.0 (header, one labelled block per slot, folded slots, links as buttons), Slack `{text, blocks}`, or plain text, with `layout: format` and `format: <id>`; a card the agent wrote is sent as is (`layout: card`). The footer is added either way.

Revisions and blocked drafts return exit 22 with `check_not_passed`; a check still `unjudged` returns exit 5 `check_not_judged` (judge it with `draft judge` first). Checks made before this version need to be run again to save a renderable copy. The authenticated, same-origin web API accepts `POST /api/draft/render` with `{check_id, channel}`. API clients can save a check with `record: true` on `POST /api/draft/check`.

Full and compact briefs contain `format`. Format changes update `brief_etag`. Layered length failures identify the conclusion or details. Message logs linked to a check inherit `layout` and `identity`. For an unlinked record, use `--layout` and `--identity` if known.

### Setup

Fills the address book from the user's chats; the agent follows the `a2h-setup` skill. See [setup.md](setup.md).

| Command | Notes |
|---|---|
| `setup sources` | recipes per platform: `{platform, name, mcp_pattern, clis[], found_clis[], list_chats, get_user, fields[], notes}`; a2h checks `PATH` only |
| `setup schema` | the `candidates.json` format and its rules |
| `setup import --file <f> [--fetch-avatars]` | `{session, stats{people, merged, matched, excluded, groups, kept}, plan{questions[{id, name, text, options[], evidence[], ask[], suggest[]}], open[], guessed, deferred, remaining}, avatars, warnings[]}`. Unknown fields (message text) or a hint over 80 characters: exit 2 `invalid_candidates`, without repeating the content. Supports `--dry-run` |
| `setup answer (--file <f> \| --id <cand> [--role] [--familiarity] [--clearance] [--alias]... [--skip] [--merge-into <cand>] [--confirm] ...)` | `{updated[], added[], progress, plan}`. Unknown candidate: exit 3 `candidate_not_found`; bad value: exit 2 `invalid_answer` |
| `setup status [--wait <seconds>]` | `{session, progress{total, pending, guessed, confirmed, skipped, merged}, done, plan, timed_out, next}`; `--wait` (up to 600) returns when the user confirms on the review page. No session: exit 3 `no_setup` |
| `setup apply` | writes guessed and confirmed candidates as one policy version with source `setup`: `{changed, changes[], policy_version, created[], updated[], skipped, pending, added_sensitivity[]}`. Supports `--dry-run` |
| `setup review [--no-open] [--port <n>]` | `a2h ui --page setup` (agents on the user's machine: `a2h ui ensure --open --page setup`; if opening fails or the user is elsewhere, give `login_url` only to them) |
| `setup confirm [--via chat --said "..."]` | the user confirmed in the conversation rather than with "confirm all" on the page: same effect, and the session records `confirmed_at`, `confirmed_via`, `confirmed_said`. Supports `--dry-run` |
| `setup reset` | deletes the session and imported avatars; written contacts stay. Supports `--dry-run` |

### Style

How the user writes, for ghostwriting. Kept on this machine only; never in policy packs.

| Command | Notes |
|---|---|
| `style show [--contact <c>]` | `{contact, name, observed{messages, avg_chars, p90_chars, punctuation, emoji, emoji_common[], openings[], closings[], phrases[], address}, sources{field: contact\|overall}, examples[{id, contact, text, created_at}]}`; observed statistics come from setup |
| `style example add --text <t> [--contact <c>]` | a sentence the user picked as typical: at most 50 characters (exit 2 `example_too_long`), 10 overall and 5 per contact (exit 5 `too_many_examples`). Supports `--dry-run` |
| `style example add --file <path> [--contact <c>]` | the user's own sent messages, one per line or JSON `[{contact, text}]`, only with their consent: `{added[], skipped[{line, reason}]}` (reasons `too_long`, `contact_not_found`, `limit`, `empty`); the limits above still hold. Supports `--dry-run` |
| `style example remove --id <se>` | unknown id: exit 3 `example_not_found`. Supports `--dry-run` |

### Voice corrections

What the agent wrote and how the user would have said it, for writing in their voice. Kept on this machine only: never in policy packs, exports or any outside request. At most 200 per contact or group (the oldest go). See docs/policy.md.

| Command | Notes |
|---|---|
| `voice correct --message <ml> --text <t>` | after sending: the message's text is the original (`source: after_send`); a message with several recipients or logged without text is refused (exit 2, exit 5) |
| `voice correct --to <c> --original <o> --text <t>` | from the conversation (`source: chat`). Both take `--reason too_formal\|too_long\|too_short\|not_me\|address\|wording\|content\|other`, `--note`, `--kind voice\|content` (default: content for reason content, voice otherwise), `--channel`, `--via`, `--said`, `--dry-run`. `{changed, changes[], correction{id, contact\|group, message_id, approval_id, original, text, reason, note, kind, source, via, said, created_at}}` |
| `voice list [--contact <c>] [--kind voice\|content] [--limit n]` | newest first |
| (merging) | recording the same `original` and `text` again for the same contact or group (any source, including an edited approval) updates that correction's reason, note, via, said and time instead of adding one; the result says `merged: true` |
| `voice update --id <vc> [--kind ...] [--reason ...]` | a new reason sets its kind unless `--kind` is given; unknown id: exit 3 `correction_not_found` |
| `voice remove --id <vc>`, `--contact <c> --all --yes`, `--all --yes` | removing more than one without `--yes` is exit 2 `confirmation_required`; `{removed}` |
| `voice suggest [--contact <c>]` | rules proposed from habits seen three times or more: `[{text, kind, scope, evidence[], count, pattern}]`. Nothing is written; add one with `rule add --via chat --said` after the user agrees |

Edits the user makes while approving a ghostwritten draft (`approval approve --text-file`) are recorded on their own (`source: approval_edit`). A ghostwriting brief for one recipient carries `voice.corrections`: that recipient's latest five voice corrections within about 1500 characters.

### Message log

a2h does not send messages. Whatever an agent uses to send (an API, a CLI, computer use in a chat app, a human), it records the result afterwards, so a2h knows what was said to whom on the human's behalf. See [records.md](records.md).

| Command | Notes |
|---|---|
| `message log add --to <c>[,<c>...] --method <m> --status <s> (--text-file <f> \| --text <t>) [--check-id <ck>] [--platform <p>] [--account <platform.field=value>] [--approved-by <who>] [--no-text] ...` | Outgoing (default `--direction out`): `--method` `cli\|api\|computer_use\|human\|other`; `--status` `sent\|failed\|cancelled\|scheduled`. Also `--external-ref`, `--in-reply-to` or `--reply-to`, `--actor`, `--notes`. `--no-text` keeps only the SHA-256. Output now adds `memory_prompt`; see [relationship memory](relationship.md). Unknown check: exit 3 `check_not_found` |
| `message log add --direction in --from <c> --reply-to <ml_...\|external> --text-file <f>` | Incoming `status: received`, `method: api` by default; returns `memory_prompt` and, when a logged outgoing message matches, `outcome_prompt`. Raw text is hashed but not stored by default. `--summary` is required when `inbound_text=summary` |
| `message log list [--to <c>] [--platform <p>] [--status <s>] [--flag text_changed\|unchecked\|approval_missing] [--identity agent\|as_user\|as_user_direct] [--since <date>] [--text <words>] [--limit <n>]` | newest first; `--limit` defaults to 50, 0 for all, and counts matches. `--text` keeps entries whose text contains the words, ignoring case (like `q=` on `GET /api/messages`); entries kept with `--no-text` never match. Each entry has `preview`, the start of the text (whitespace collapsed, 140 characters and an ellipsis). `--identity as_user` lists ghostwritten messages; `agent` includes records made before identity was kept |
| `message log get --id <ml>` | one entry; unknown id: exit 3 `message_not_found` |
| `message log prune --before <date>` | deletes older entries and the checks no remaining entry cites; `--dry-run` reports how many |

Flags on an entry:

| Flag | Set when |
|---|---|
| `text_changed_after_check` | the final text's hash differs from the checked text's (line endings, trailing spaces and surrounding blank lines do not count) |
| `unchecked` | there is no `--check-id` |
| `approval_missing` | the check's gate was `required` and `--approved-by` is empty |

### `a2h version`

`{version, commit, date, go, schema_version, policy_format, latest, update_available}`. `latest` and `update_available` come from the last new-version check (see below); `latest` is left out before the first one.

### `a2h self-update [--version vX.Y.Z] [--check] [--yes] [--dry-run]`

Updates a2h to the latest release (never a pre-release), or to `--version`. It looks the release up through the GitHub REST API (`repos/chenhg5/agent2human/releases/latest`; `A2H_UPDATE_URL` replaces the repository URL, for tests), downloads this platform's package (`a2h_<version>_<os>_<arch>.tar.gz`, `.zip` on Windows), verifies its SHA-256 against the release's `checksums.txt`, and replaces the running executable: on Unix a file written next to it is renamed over it; on Windows the running `a2h.exe` is renamed to `a2h.exe.old` (removed on a later start) and the new file takes its name. Then it refreshes the skill directories `a2h skills install` recorded, replacing only the `a2h-communicate` and `a2h-setup` folders. Output: `{from, to, up_to_date, update_available, downgrade, asset, verified, replaced, executable, skills_updated[], highlights, url, message}`.

- Already on the latest release: exit 0, `up_to_date: true`, nothing downloaded.
- `--check` only looks (and records what it found for the notices); `--dry-run` lists the steps in `details.steps` (exit 10).
- An older release needs `--version` and `--yes` (otherwise exit 2 `confirmation_required`).
- If anything fails before the replace, nothing is changed. Errors: `release_lookup_failed` and `download_failed` (exit 1, `retryable: true`), `checksum_mismatch` (exit 1, retryable), `release_not_found`, `package_not_found`, `checksum_missing` (exit 3), `package_incomplete` (exit 1), `invalid_version` (exit 2).
- The checksum only protects against a damaged download, not against a forged release; signed releases come later.

**New-version check.** At most once a day (a failed attempt is retried after an hour), `brief get`, `draft check`, `setup status` and `version` start `a2h self-update --check` in the background, detached, with a short timeout: no command waits for the network, and without one nothing is shown. The result is cached in `update.json` in `A2H_HOME`. When a newer release is known, the JSON output of `brief get`, `draft check` and `setup status` gets a top-level `notices: [{code: "update_available", current, latest, message}]`, at most once a day per version and home; `message` names the version, one or two sentences from the release notes, and asks the agent to update only after the user agrees. `A2H_NO_UPDATE_CHECK=1` turns the check and the notices off.

### `a2h skills install --target <claude|codex|agents|dir>`, `a2h skills update`, `a2h skills list`

`install` copies the skills built into this a2h into `~/.claude/skills` (claude), `~/.agents/skills` (codex, agents) or a directory, replacing only the `a2h-communicate` and `a2h-setup` folders there, and records the directory in `skills.json` in `A2H_HOME`: `{dir, skills[], files, recorded}`. `update` copies them into every recorded directory: `{updated[], missing[]}` (`missing`: directories that no longer exist, skipped). `list`: `[{dir, installed, up_to_date}]`, where `up_to_date` compares with the skills in this binary. `self-update` refreshes the recorded directories from the new release's package.

### `a2h schema [command]`

Without an argument: `{name, version, global_flags, exit_codes, commands[]}`. With a command name (`a2h schema init`, `a2h schema policy apply`): that command's definition. Unknown command: exit 3.

### Relationship memory and outcomes

The full flow and retention rules are in [relationship.md](relationship.md). `memory propose --contact <id> --file <items.json>` accepts `{source, items[], resolves?, needs_reply?, new_kind?}` and applies each kind's `auto_confirm`; `source` is a message id, check id or `manual`. Use a sent or received message for `resolves`, and an incoming message for `needs_reply`. Message logs accept `--sent-at <RFC3339>` when the message time differs from the logging time. `memory list [--contact] [--status] [--kind] [--due-before]`, `memory add`, `memory update`, `memory confirm|done|dismiss|remove --id <mem_...>` manage entries. `memory kind list|add|update|remove` manages the taxonomy; `memory kind update --name <name> --confirm` accepts a proposed kind, while removal refuses kinds still in use. `message outcome set --id <ml_out> [--expects-reply|--no-expects-reply] [--result ...] [--tone ...] [--tags comma,separated]` records the model's or user's judgment; `message outcome list [--contact]` derives `no_reply` at read time. `message inbound-text [--mode none|summary|text]` shows or changes what incoming text is retained. Every mutating command supports `--dry-run` (exit 10).
