# Policy packs

A policy pack is a YAML file that declares communication policy: global style knobs, roles, scenarios, channels, contacts and rules. `a2h policy apply --file pack.yaml` loads it; `a2h policy export` prints the stored policy in the same format. `a2h init` loads the built-in Chinese default pack (`internal/policy/default.yaml`); `a2h init --lang en` loads the English one (`internal/policy/default.en.yaml`). Both have the same roles, scenarios and rule ids.

```sh
a2h policy validate --file team.yaml          # check only
a2h policy apply --file team.yaml --dry-run   # show the diff, exit 10
a2h policy apply --file team.yaml             # apply
a2h policy export > policy.yaml               # everything, as a pack
```

## Example

```yaml
version: 2
knobs:                       # global layer; omit to leave the stored one unchanged
  formality: 3
  length: {max_chars: 600}
  structure: conclusion_first
  language: en               # language of check messages: en or zh
  emoji: few
roles:
  - id: manager
    name: Manager
    knobs: {formality: 4, length: {max_lines: 8}}
  - id: boss
    name: Executive
    extends: manager           # parent role; its knobs and rules apply first
    knobs: {length: {max_lines: 6}, emoji: none}
scenarios:
  - id: bad_news
    name: Deliver bad news
    template: [summary, impact, plan, ask]
channels:
  - id: slack
    name: Slack
    knobs: {length: {max_chars: 500}}
contacts:
  - id: c_dana
    name: Dana Chen
    org: Example Corp
    title: CEO
    roles: [{role: boss, primary: true}]
    identities: ["phone:+1 415 555 0100", "email:dana@example.com"]
    accounts:
      - {platform: slack, user_id: U0EXAMPLE1, display_name: dana, primary: true}
      - {platform: whatsapp, phone: "+1 415 555 0100", name: Dana}
    knobs: {length: {max_lines: 3}}
    tags: [bottom line only]
    disable_rules: [one_core_ask]   # turn off an overridable rule for this contact
rules:
  - id: no_commitment
    scope: global
    category: content
    statement: Do not commit to dates, prices or scope your human has not confirmed
    strength: must
    enforcement: [check, judge]
    check: {type: commitment_terms, terms: [definitely, guarantee, I promise]}
  - id: boss_no_emoji
    scope: role:boss
    category: tone
    statement: No emoji in messages to executives
    strength: should
    enforcement: [check]
    check: {type: emoji_max, value: 0}
```

## Objects

Every object has an `id`: lowercase letters, digits and `_`, starting with a letter, unique within its kind.

| Key | Fields |
|---|---|
| `locale` | default BCP 47 locale for contacts without one, e.g. `en-US` (see Locale) |
| `knobs` | global style knobs (below) |
| `locales` | map of BCP 47 tag to `{description, knobs, rules[], disable_rules}` (see Locale) |
| `roles[]` | `id`, `name`, `extends` (parent role id), `description`, `knobs`, `disable_rules` |
| `scenarios[]` | `id`, `name`, `description`, `template` (ordered section names), `knobs`, `disable_rules` |
| `channels[]` | `id`, `name`, `description`, `knobs`, `disable_rules` |
| `contacts[]` | `id`, `name`, `locale`, `org`, `title`, `notes`, `roles[]` (`{role, primary}`; at most one primary), `identities[]`, `accounts[]`, `tags[]`, `knobs`, `disable_rules` |
| `rules[]` | see below |

### Knobs

| Knob | Values |
|---|---|
| `formality`, `directness`, `warmth` | 1–5 |
| `length` | `{level: very_short\|short\|medium\|long, max_chars: n, max_lines: n}` |
| `structure` | `conclusion_first`, `context_first`, `bullets` |
| `language` | `zh`, `en`, `mixed`; also selects the language of check results (`en` gives English, anything else Chinese) |
| `honorific` | free text, e.g. `Dana` |
| `emoji` | `none`, `few`, `free` |
| `ask_style` | `options`, `open` |
| `timing` | `{timezone: Asia/Shanghai, quiet_hours: "22:00-09:00", cooldown_minutes: n}` |

When a brief is built, the most specific layer that sets a knob wins (global → locale → role chain parent to child → scenario → channel → contact), and numeric limits (`max_chars`, `max_lines`, `cooldown_minutes`) take the smallest value across layers.

### Identities

Written `kind:value`. Kinds: `phone` and `email`, the identifiers that work across platforms. Values are stored normalized:

- `phone`: E.164. Spaces, dashes, dots and brackets are dropped, a leading `00` becomes `+`, and an 11-digit number starting with 1 without a country code is taken as a mainland China mobile (`+86`). Anything else needs a country code.
- `email`: lower-cased.

One identity (kind + normalized value) belongs to at most one contact; a pack that would give an identity to a second contact is rejected with exit 5 `identity_conflict`.

Format 1 also had the kinds `lark_open_id`, `lark_union_id` and `slack_user_id`. They are still accepted and become account fields (`lark.open_id`, `lark.union_id`, `slack.user_id`); see below.

### Accounts

How to find the person on each platform. A contact can have any number of accounts, also several on one platform:

```yaml
accounts:
  - platform: lark          # feishu is accepted as an alias
    open_id: ou_example
    union_id: on_example
    name: Zhang San
  - platform: wechat
    wxid: wxid_example
    remark: Mr Zhang (Example Corp)
    primary: true           # the platform to use by default; at most one
  - platform: slack
    user_id: U0EXAMPLE1
    label: client workspace # tells apart two accounts on one platform
```

For a single account per platform, the map form also works: `accounts: {lark: {open_id: ou_example}}`. Export always writes the list.

- `platform`: an open string, `[a-z][a-z0-9_]*`. `a2h platform list` shows the known platforms (lark, slack, wechat, wecom, dingtalk, teams, telegram, whatsapp, discord) and their fields.
- `label`: required when a contact has a second account on the same platform; `(platform, label)` is unique per contact.
- Every other key is a platform field, `[a-z][a-z0-9_]*`, with a string value.

Fields are of two kinds:

| Kind | Examples | Behaviour |
|---|---|---|
| Identifier | `open_id`, `union_id`, `user_id`, `wxid`, `email`, `phone` | Normalized (email lower-cased, phone E.164, Slack `user_id` upper-cased, no spaces); unique per `(platform, field, value)` across contacts (exit 5 `identity_conflict` otherwise); used for reverse lookup (`contact find --account`); masked by default |
| Descriptive | `name`, `nickname`, `remark`, `display_name`, `handle`, `workspace` | Not unique, searchable, never masked; for finding the person in an app's interface |

The registry decides for known platforms. For any other field, and on unknown platforms, a field named `id`, `email` or `phone`, or ending in `_id`, is an identifier; everything else is descriptive.

### Rules

| Field | Values |
|---|---|
| `id` | unique rule id |
| `scope` | `global`, or `locale:<tag>`, `role:<id>`, `scenario:<id>`, `channel:<id>`, `contact:<id>` |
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
| `commitment_terms` | `terms` (optional; built-in list otherwise); `negations` (optional): locale or language tag → list of negations, see below |
| `secret_patterns` | `patterns` (optional; built-in credential patterns otherwise) |
| `language_is` | `value`: `zh` or `en` |

## Locale

Locale is a policy dimension of its own. People in different places write differently: how they address a boss, how directly they say no, how much warmth a request needs, which words read as a promise. Those habits belong on the locale layer. It is not for translation: the language of the message follows the brief, and the locale layer describes how messages are written in that place.

- Locales are BCP 47 tags (`zh-CN`, `en-US`, `ja-JP`, `zh-Hant-TW`); case is normalized (`en_us` becomes `en-US`).
- A contact's `locale` is its own, else the policy's `locale`, else derived from the global `language` knob (`en` gives `en-US`, otherwise `zh-CN`).
- The `locales:` section gives each locale a layer with `knobs`, `rules` and `disable_rules`. Rules written under `locales.<tag>.rules` get `scope: locale:<tag>`; top-level rules may also use that scope. A tag does not need an entry to be used.
- The brief resolves global → **locale** → role chain → scenario → channel → contact, and items from this layer show `from: locale:<tag>`. The brief has `locale` and each recipient `to[].locale`.
- Recipients with different locales in one brief get a warning: one message rarely fits both ways of writing, so send one per locale.
- Check messages (suggestions, notes, `next`) are rendered in the language of the brief's locale (`en-*` English, `zh-*` Chinese), falling back to the `language` knob.
- Checker parameters can depend on the locale: attach a rule with a check to the locale layer, e.g. a `commitment_terms` list for `de-DE` or a stricter `question_max` for another locale, instead of changing code.
- `commitment_terms` takes `negations` keyed by locale: a promise word right after a negation in the same clause is not a promise ("can't guarantee"), while a negation after it does not count ("I guarantee we won't slip" is still reported). "Right after" means at most 3 words or 4 Chinese characters in between, with no clause punctuation. A negated promise word also covers the next promise word close by ("we can't guarantee the demo will definitely run"). The brief's locale picks the list: the exact tag (`en-US`) first, then its language (`en`); with no match every promise word is reported. Add a key such as `de: [nicht, kein]` to cover another language.

```yaml
locale: en-US
locales:
  en-US:
    description: US workplace habits
    knobs: {directness: 4}
    rules:
      - id: en_first_names
        category: tone
        statement: Address people by first name, executives included
        strength: should
  de-DE:
    knobs: {formality: 4, directness: 5}
    rules:
      - id: de_promises
        category: content
        statement: Do not promise dates your human has not confirmed
        strength: must
        enforcement: [check]
        check: {type: commitment_terms, terms: [garantiert, auf jeden Fall, versprochen],
                negations: {de: [nicht, kein, keine]}}
```

The default packs each carry one locale layer as an example (`zh-CN`: address leaders and customers by surname and title; `en-US`: first names and saying no plainly).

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

## Format versions

`version: 2` (a2h v0.2) added `accounts`. a2h writes format 2 and reads 1 and 2. In a format 1 pack, the identities `lark_open_id`, `lark_union_id` and `slack_user_id` become account fields; a contact's first value of each kind goes to the unlabelled account of that platform, further values to accounts labelled `migrated_2`, `migrated_3`, ... The database migration (0005) does the same for stored contacts.

## Changes from the M0 plan draft

- `channels` added as a layer (knobs, rules, `disable_rules`), because rule scopes and brief layering include channels.
- `disable_rules` added on roles, scenarios, channels and contacts: this is how a lower layer turns off an `overridable` rule.
- Contacts gained `org`, `title` and `notes`; rules gained `enabled`.
- Principles are `scope: global` rules; there is no separate principles table.
