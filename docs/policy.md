# Policy packs

A policy pack is a YAML file that declares communication policy: global style knobs, roles, scenarios, channels, contacts and rules. `a2h policy apply --file pack.yaml` loads it; `a2h policy export` prints the stored policy in the same format. `a2h init` loads the built-in default pack (`internal/policy/default.yaml`).

```sh
a2h policy validate --file team.yaml          # check only
a2h policy apply --file team.yaml --dry-run   # show the diff, exit 10
a2h policy apply --file team.yaml             # apply
a2h policy export > policy.yaml               # everything, as a pack
```

## Example

```yaml
version: 1
knobs:                       # global layer; omit to leave the stored one unchanged
  formality: 3
  length: {max_chars: 400}
  structure: conclusion_first
  emoji: few
roles:
  - id: manager
    name: 上级
    knobs: {formality: 4, length: {max_lines: 6}}
  - id: boss
    name: 老板
    extends: manager           # parent role; its knobs and rules apply first
    knobs: {length: {max_lines: 4}, emoji: none}
scenarios:
  - id: bad_news
    name: 汇报坏消息
    template: [summary, impact, plan, ask]
channels:
  - id: lark
    name: 飞书
    knobs: {length: {max_chars: 300}}
contacts:
  - id: c_zhang
    name: 张总
    org: 示例科技
    title: CEO
    roles: [{role: boss, primary: true}]
    identities: ["phone:+86 138 0000 0000", "email:zhang@example.com", "lark_union_id:on_xxx"]
    knobs: {length: {max_lines: 3}}
    tags: [只看结论]
    disable_rules: [one_core_ask]   # turn off an overridable rule for this contact
rules:
  - id: no_commitment
    scope: global
    category: content
    statement: 未经本人确认，不承诺日期、价格和范围
    strength: must
    enforcement: [check, judge]
    check: {type: commitment_terms, terms: [保证, 一定, 肯定能]}
  - id: boss_no_emoji
    scope: role:boss
    category: tone
    statement: 不使用表情
    strength: should
    enforcement: [check]
    check: {type: emoji_max, value: 0}
```

## Objects

Every object has an `id`: lowercase letters, digits and `_`, starting with a letter, unique within its kind.

| Key | Fields |
|---|---|
| `knobs` | global style knobs (below) |
| `roles[]` | `id`, `name`, `extends` (parent role id), `description`, `knobs`, `disable_rules` |
| `scenarios[]` | `id`, `name`, `description`, `template` (ordered section names), `knobs`, `disable_rules` |
| `channels[]` | `id`, `name`, `description`, `knobs`, `disable_rules` |
| `contacts[]` | `id`, `name`, `org`, `title`, `notes`, `roles[]` (`{role, primary}`; at most one primary), `identities[]`, `tags[]`, `knobs`, `disable_rules` |
| `rules[]` | see below |

### Knobs

| Knob | Values |
|---|---|
| `formality`, `directness`, `warmth` | 1–5 |
| `length` | `{level: very_short\|short\|medium\|long, max_chars: n, max_lines: n}` |
| `structure` | `conclusion_first`, `context_first`, `bullets` |
| `language` | `zh`, `en`, `mixed` |
| `honorific` | free text, e.g. `张总` |
| `emoji` | `none`, `few`, `free` |
| `ask_style` | `options`, `open` |
| `timing` | `{timezone: Asia/Shanghai, quiet_hours: "22:00-09:00", cooldown_minutes: n}` |

When a brief is built, the most specific layer that sets a knob wins (global → role chain parent to child → scenario → channel → contact), and numeric limits (`max_chars`, `max_lines`, `cooldown_minutes`) take the smallest value across layers.

### Identities

Written `kind:value`. Kinds: `phone`, `email`, `lark_open_id`, `lark_union_id`, `slack_user_id`. Values are stored normalized:

- `phone`: E.164. Spaces, dashes, dots and brackets are dropped, a leading `00` becomes `+`, and an 11-digit number starting with 1 without a country code is taken as a mainland China mobile (`+86`). Anything else needs a country code.
- `email`: lower-cased.
- `slack_user_id`: upper-cased.

One identity (kind + normalized value) belongs to at most one contact; a pack that would give an identity to a second contact is rejected with exit 5 `identity_conflict`.

### Rules

| Field | Values |
|---|---|
| `id` | unique rule id |
| `scope` | `global`, or `role:<id>`, `scenario:<id>`, `channel:<id>`, `contact:<id>` |
| `category` | `tone`, `structure`, `content`, `taboo`, `timing`, `approval`, `format` |
| `statement` | one sentence a person can read |
| `strength` | `must`, `should`, `avoid` |
| `enforcement` | any of `guide` (shown in the brief), `check` (program check), `judge` (model review; not evaluated in M0), `approval` (needs human approval). Default `[guide]` |
| `check` | required exactly when `enforcement` has `check`: `{type: ..., params}` (below) |
| `rubric` | free-form mapping for model review (1/3/5 anchors); stored, not used in M0 |
| `overridable` | whether lower layers may turn the rule off with `disable_rules`. Default `false` for `must` (and `must` rules can never be overridable), `true` otherwise |
| `examples` | `{good: [...], bad: [...]}` |
| `enabled` | default `true` |

Rule versions are not part of the pack: a2h starts each rule at version 1 and bumps it whenever an apply changes it.

### Check types

| Type | Params |
|---|---|
| `max_chars`, `max_lines`, `emoji_max`, `question_max`, `mention_max` | `value`: integer ≥ 0 |
| `forbid_terms`, `require_any` | `terms`: list of strings |
| `regex_forbid` | `patterns`: list of regular expressions (Go RE2 syntax) |
| `link_domain_allow` | `domains`: list of domains |
| `commitment_terms` | `terms` (optional; built-in list otherwise) |
| `secret_patterns` | `patterns` (optional; built-in credential patterns otherwise) |
| `language_is` | `value`: `zh` or `en` |

## Consistency

A scenario template implies a minimum message size: one line per section, the ask as a question with two options (`domain.CanonicalDraft`; a `bad_news` draft needs 6 lines). `a2h policy validate` warns when a role's resolved `length.max_lines` is below what a template needs, because an agent following the brief would then be told to revise. The default pack is tested to be consistent: a well-formed draft for every scenario passes for a contact with any single default role. Keep line limits generous and control length with `max_chars`.

## Apply semantics

- **Declarative and idempotent.** Objects are matched by `id` and replaced whole by what the pack declares. Applying the same pack twice gives an empty diff the second time.
- **Partial packs.** Objects the pack does not mention are kept. Pass `--prune` to delete them (use it with a complete pack, such as an export). The global `knobs` change only if the pack has a `knobs` key (or with `--prune`).
- **References** may point to objects already stored (without `--prune`): a pack with only contacts can use the default roles.
- **Output.** `{changed, changes[{op, kind, target, fields}], summary{create, update, delete}, policy_version}`. `--dry-run` prints the changes and exits 10.
- **Versions.** Each apply that changes something records a policy version (`pv_0001`, ...) with the snapshot hash of the resulting policy. `a2h init` records the first.
- **Export** writes every stored object, sorted by id, with defaults filled in. `export` then `apply --prune` changes nothing.

## Errors

Problems are reported together as one exit-2 error whose `details.problems` lists each with `line`, `column`, `path` and `message`:

```json
{"error":"invalid_policy","message":"team.yaml: line 4: roles[0].knobs.formality: must be 1-5, got 9 (and 1 more)", "...": "...",
 "details":{"problems":[{"path":"roles[0].knobs.formality","line":4,"column":24,"message":"must be 1-5, got 9"},
                        {"path":"rules[0].overridable","line":11,"column":18,"message":"must rules cannot be overridable"}]}}
```

Paths index lists by position as written (`roles[0]`) or, for reference problems found after merging with the stored policy, by id (`roles[vip].extends`). YAML syntax errors carry the line the YAML parser reports, which can be a line before the actual mistake.

## Changes from the M0 plan draft

- `channels` added as a layer (knobs, rules, `disable_rules`), because rule scopes and brief layering include channels.
- `disable_rules` added on roles, scenarios, channels and contacts: this is how a lower layer turns off an `overridable` rule.
- Contacts gained `org`, `title` and `notes`; rules gained `enabled`.
- Principles are `scope: global` rules; there is no separate principles table.
