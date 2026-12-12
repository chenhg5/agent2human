# Policy packs

A policy pack is a YAML file that declares communication policy: global style knobs, roles, platforms, contacts, rules and message formats. `a2h policy apply --file pack.yaml` loads it; `a2h policy export` prints the stored policy in the same format. `a2h init` loads the built-in Chinese default pack (`internal/policy/default.yaml`); `a2h init --lang en` loads the English one (`internal/policy/default.en.yaml`). Both have the same roles, scenarios and rule ids.

```sh
a2h policy validate --file team.yaml          # check only
a2h policy apply --file team.yaml --dry-run   # show the diff, exit 10
a2h policy apply --file team.yaml             # apply
a2h policy export > policy.yaml               # everything, as a pack
```

## Example

```yaml
version: 3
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
platforms:
  - name: slack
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
    disable_rules: [one_core_ask]   # turn off a rule for this contact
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

Every object has an `id`: lowercase letters, digits and `_`, starting with a letter, unique within its kind. Contacts and groups share one id space.

| Key | Fields |
|---|---|
| `locale` | default BCP 47 locale for contacts without one, e.g. `en-US` (see Locale) |
| `knobs` | global style knobs (below) |
| `locales` | map of BCP 47 tag to `{description, knobs, rules[], disable_rules, acknowledgements[]}` (see Locale); `acknowledgements` replaces the words `draft check` treats as a bare acknowledgement (`ack_only`) |
| `roles[]` | `id`, `name`, `extends` (parent role id), `description`, `knobs`, `disable_rules` |
| `scenarios[]` | removed in format 8 (a2h v0.11): read from older packs (built-in ones as shipped are dropped, others kept without effect, with the warning `scenarios_removed`), never written |
| `platforms[]` | `name` (any platform name), `description`, `knobs`, `disable_rules`: the platform's layer (see Platforms below) |
| `contacts[]` | `id`, `name`, `locale`, `org`, `title`, `notes`, `roles[]` (`{role, primary}`; at most one primary), `identities[]`, `accounts[]`, `tags[]`, `aliases[]`, `responsibilities[]`, `familiarity`, `reports_to`, `attrs`, `knobs`, `disable_rules` |
| `groups[]` | `id`, `name`, `kind` (`chat`, `team`, `project`), `purpose`, `locale`, `aliases[]`, `members[]` (`{contact, role, key}`), `links[]` (group ids), `accounts[]` (chats only), `attrs`, `knobs`, `disable_rules` (see Groups) |
| `familiarity` | map of level to `{description, adjust, disable_rules}` (see Familiarity) |
| `attributes[]` | custom attribute definitions (see Attributes) |
| `sensitivity[]` | categories of information and the clearance they need (see Clearance) |
| `tags[]` | `name`, `description`, `knobs`, `disable_rules`: the layer of a tag (see Tags) |
| `rules[]` | see below |

### Contact facts

| Field | Meaning |
|---|---|
| `aliases` | other names people use for the contact; `contact find --query` and `--about` search them |
| `responsibilities` | what the contact is in charge of or good at (`ops`, `payments API`); `contact find --about` matches them |
| `familiarity` | `stranger`, `acquaintance`, `familiar` or `close`: how well you know them, independent of their role |
| `reports_to` | the contact id of their manager; no cycles. `contact get` also lists direct reports |
| `attrs` | custom attribute values, by attribute name; each must be defined in `attributes` |

Record facts, not preferences: tone and length come out of the policy, and a contact's `knobs` override them where needed.

### Groups

```yaml
groups:
  - id: g_pay
    name: Payments project
    kind: project
    purpose: Payments API rework, live by the end of December
    aliases: [payments]
    members:
      - {contact: c_chen, role: ops}
      - {contact: c_li, role: backend lead, key: true}
    links: [g_pay_chat]
  - id: g_pay_chat
    name: Payments project chat
    kind: chat
    accounts:
      - {platform: lark, chat_id: oc_example_pay}
    members:
      - {contact: c_li, key: true}
    knobs: {length: {max_lines: 8}}
```

`members[].role` is the member's role in this group, free text. `key: true` marks a key member: a chat's brief resolves each key member on their own and combines them with the chat. Only a `chat` (and a public place, below) receives messages and only they have `accounts`; group chat fields (`chat_id`, `chatroom_id`, `channel_id`, ...) are identifier fields like a contact's and are unique across groups. `a2h platform list` shows them.

### Audiences

Every draft is for one of three audiences, reported as `audience` in `brief get` and `draft check`:

| Audience | Who | Written to with |
|---|---|---|
| `dm` | one person; several contacts in one draft count as dm too | `--to <contact>[,<contact>...]` |
| `group` | a chat whose members are roughly known (Slack channel, Lark group, WeChat group) | `--to <chat id>` |
| `public` | a public place whose readers are not known in advance (Twitter/X followers, WeChat Moments, Xiaohongshu, a WeChat official account) | `--to <public place id>`, on its own |

Each audience is a layer right after global ("Anywhere", the baseline for every audience): global → `audience:<kind>` → locale → roles → familiarity → attributes → tags → platform → the contact or group. Rules and knobs hang on it with `scope: audience:dm|group|public`, and `audiences:` gives each a `description`, `knobs` and `disable_rules`. The scope `group_kind:chat` keeps working and means the same as `audience:group`. Exceptions (`rule off --scope audience:public`, `exception_of`) work on it like on any layer.

```yaml
audiences:
  dm: {description: To one or a few contacts}
  public: {description: Public posts, knobs: {emoji: none}}
```

**Public places.** A public place is a group with `kind: public`: a `name`, a `platform` (any name: `twitter`, `xiaohongshu`, `mastodon`, a name in your own language), an `audience_note` saying who reads it, optional `accounts` for your handle, and no members. `a2h group add --id p_twitter --name "My Twitter" --kind public --platform twitter --audience-note "followers, mostly developers" [--handle @me]`. Guardrails a2h applies to every draft to it, whatever the layers say:

- **Only public information.** Its clearance is always `public`; a higher `clearance` on it is a validation error, and no wider layer raises it.
- **Posted as you.** The default identity is `as_user` (the group's own `identity.mode` can change it), so ghostwriting's rules apply, `as_user_high_risk` included.
- **On its platform.** The brief uses the place's platform: rules on `platform:<name>` (its limits, say) apply, and the text is plain unless a2h knows the platform renders more.

A public place is written to on its own: `--to p_twitter,c_li` is exit 2 `public_alone`.

**Platforms.** A platform is just a name, and any name works: in accounts (`platform: mastodon`), public places, `--channel` of `brief get` and `draft check`, and `message log --platform`. a2h knows some messaging platforms (lark, slack, wechat, wecom, dingtalk, teams, telegram, whatsapp, discord): their aliases are folded (`feishu` and the Chinese name of Feishu are `lark`; names are lower-cased) and `a2h platform list` suggests their account fields. That is a hint, never a list of what is allowed. Nothing about a platform is configured: what a platform expects is written as ordinary rules on the scope `platform:<name>` (`channel:<id>` is the same scope), for example `a2h rule add --scope platform:twitter --kind must --text "At most 280 characters" --check max_chars:280` or `--check title_max_chars:20` for a title. Those rules apply to every draft that goes out on that platform: to a public place on it, or with `--channel <name>`. The platform layer sits where channels used to (after the scenario, before the contact or group); it can also hold knobs (`a2h knob set --scope platform:<name>`), turned-off rules (`rule off --scope platform:<name>`) and packs (`pack attach --scope platform:<name>`). A rule can also hang on one public place (`group:<id>`). a2h ships no platform rules: ask the user for a platform's limits rather than guessing.

### Packs

A pack is a named set of rules and knobs attached to one or more scopes; it is how business habits are added without hard-coding them. Its rules hang on it with `scope: pack:<id>` (a pack's rule has no other scope); they and the pack's `knobs` apply at each scope the pack is attached to, at that scope's layer position, as if written there. `off: true` turns the whole pack off.

```yaml
packs:
  - id: work
    name: Work
    scopes: [audience:dm, audience:group]
    knobs: {length: {level: short, max_chars: 900}, structure: conclusion_first, ask_style: options, timing: {quiet_hours: "22:00-08:00"}}
rules:
  - id: conclusion_first
    scope: pack:work
    category: structure
    statement: Lead with the conclusion or request, then reasons and details
    strength: should
    enforcement: [guide, judge]
```

A pack's knobs come just before the attached layer's own, so the layer's settings win. When a pack is attached to several scopes that all apply to someone, its rules apply once, at the widest of them. `a2h contact rules` and `GET /api/people/{id}/rules` show `pack` and `via` (the attaching scope) for each rule from a pack. Turning a pack's rule off works like any other (`rule off --id conclusion_first --scope tag:friends`), and also at a layer the pack is attached to: `rule off --id public_review --scope audience:public` turns it off wherever that attachment applies.

Commands: `a2h pack list|show|add|update|remove`, `a2h pack attach|detach --id <pack> --scope <scope>`, `a2h rule add --pack <id> ...` and `a2h knob set --scope pack:<id> ...`. Detaching, turning off or removing a pack that has must, no_topic or approve rules needs `--yes` (HTTP `?confirm=1`); the dry run shows `warning`, `affects` and `people[]`. Attaching and `rule add --pack` return `maybe_conflicts`.

**Default packs.** Global ("Anywhere") keeps the baseline: `no_insults`, `no_denying_agent`, `no_disclosure_above_clearance`, the three ghostwriting rules, `no_fabrication`, `no_public_criticism`, `no_secrets` and `no_internal_info_external`, and the knobs language, timezone, clearance, warmth, formality, directness and emoji. Pack `work`, attached to `audience:dm` and `audience:group`, holds the work habits: `conclusion_first`, `no_commitment`, `one_core_ask`, `clear_ask_and_deadline`, `self_contained`, `concise`, `no_blame`, `respect_quiet_hours`, and the knobs structure, ask_style, length and quiet hours. Pack `public_post`, attached to `audience:public`:

| Rule | Kind | What |
|---|---|---|
| `public_review` | approve | a public post waits for you; turn it off for every public place with `rule off --id public_review --scope audience:public --yes`, or for one with `--scope group:<id>` |
| `public_no_names` | must, check `contact_names` | no names or aliases of anyone in your address book (the brief fills in the names; evidence quotes each) |
| `public_no_internal_links` | must, check `internal_links` | no internal links: other schemes than http(s), IP addresses, localhost and one-word hosts, intranet suffixes (`.local`, `.internal`, `.corp`, ...), Lark/Feishu documents |
| `public_no_mention_strangers` | should, judged | do not @mention people you do not know |

`a2h rule restore --id <pack>` brings back a removed default pack with its rules; `--id <rule>` a single rule (and its pack if that is gone too).

### Familiarity

```yaml
familiarity:
  close:
    adjust: {formality: -1, warmth: +1}
  stranger:
    adjust: {formality: +1, warmth: -1}
```

A familiarity layer does not set knobs; `adjust` shifts `formality`, `warmth` and `directness` by -4 to +4 from what the earlier layers produced, clamped to 1-5. Rules reach a level with scope `familiarity:<level>`.

### Clearance

```yaml
knobs: {clearance: public}            # global default
roles:
  - id: manager
    knobs: {clearance: confidential}
sensitivity:
  - id: compensation
    name: Compensation
    level: confidential               # internal | confidential | restricted
    terms: [salary, bonus, equity]
    description: Pay, bonuses and equity
```

`clearance` is a knob (`public` < `internal` < `confidential` < `restricted`): what a recipient may be told. Only the global layer, roles, contacts and groups may set it; on a locale, platform or attribute layer it is a validation error (familiarity has no knobs). Several recipients get the lowest; a chat gets the lowest of its own setting and every member's, key or not. A brief withholds every category above that level and adds the must check `disclosure`. The default packs give `customer`, `user`, `partner` and `intern` public, `peer`, `cross_team` and `report` internal, `manager` confidential and `boss` restricted, and ship six categories. Reading a format 1 or 2 pack, and migration 0008, give roles with those ids the same clearance when they set none. Migration 0008 adds no categories: after upgrading from v0.2 run `a2h sensitivity add --defaults` (`--lang zh|en`, `--dry-run`), which adds the default pack's six and skips ids that exist. With no categories at all, `brief get`, `draft check` and `disclosure check` warn `no_sensitivity_categories`.

### Attributes

```yaml
attributes:
  - name: customer_tier
    type: enum            # text | enum | number | date
    values: [A, B, C]     # enum only
    description: Customer tier; A matters most
    applies_to: contact   # contact (default) | group | both
    searchable: true      # contact find --query and --about match it
    layers:               # enum only: a policy layer per value
      A: {knobs: {formality: 4}}
```

Every attribute needs a `description`. Names follow the id rules and cannot be a built-in field name (`familiarity`, `aliases`, ...); at most 50 attributes can be defined. Values are checked against the type: an enum value must be one of `values` (matched without case), a number is stored without trailing zeros, a date as `YYYY-MM-DD`. Rules reach a value with scope `attr:<name>=<value>`.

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

When a brief is built, the most specific layer that sets a knob wins (global → locale → role chain parent to child → platform → contact), and numeric limits (`max_chars`, `max_lines`, `cooldown_minutes`) take the smallest value across layers.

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

- `platform`: any name, without spaces, colons or commas (at most 40 characters), lower-cased; known platforms' aliases are folded. `a2h platform list` shows the known platforms (lark, slack, wechat, wecom, dingtalk, teams, telegram, whatsapp, discord) and their usual fields.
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
| `scope` | `global`, or `locale:<tag>`, `role:<id>`, `familiarity:<level>`, `attr:<name>=<value>`, `group_kind:<kind>`, `tag:<name>`, `platform:<name>` (`channel:<id>` is read as the same), `group:<id>`, `contact:<id>` |
| `category` | `tone`, `structure`, `content`, `taboo`, `timing`, `approval`, `format` |
| `statement` | one sentence a person can read |
| `strength` | `must`, `should`, `avoid` |
| `enforcement` | any of `guide` (shown in the brief), `check` (program check), `judge` (a yes/no question a judge answers in draft check; see judge.md), `approval` (needs human approval). Default `[guide]` |
| `check` | required exactly when `enforcement` has `check`: `{type: ..., params}` (below) |
| `check_explicit` | format 9 only: optional provenance for a check supplied by a person; a2h writes `true` for explicit CLI or web checks so later text edits can preserve them |
| `rubric` | free-form mapping for model review (1/3/5 anchors); stored, not used in M0 |
| `overridable` | kept for older packs: default `false` for `must` (and `must` rules can never be overridable), `true` otherwise. Any rule can be turned off with `disable_rules`; turning off a must, no_topic or approve rule for a person needs the user's confirmation (`rule off --yes`) |
| `examples` | `{good: [...], bad: [...]}` |
| `enabled` | default `true` |
| `why` | the reason a person gave for the rule (optional; shown with it) |
| `when` | `as_user`: the rule applies only to ghostwritten messages (optional) |
| `exception_of` | the wider rule this one is an exception to; it must hang on a wider layer; `rule add|update --exception-of` also turns it off in this rule's layer (optional; see Conflicts and exceptions) |

People write rules with `a2h rule add --scope <scope> --kind <kind> --text "..."` (or the workbench) instead of choosing strength, category and enforcement. The kind sets them:

| Kind | Strength | Category | Enforcement |
|---|---|---|---|
| `must` | `must` | kept, else `content` | `guide`, `judge` |
| `should` | `should` | kept, else `content` | `guide`, `judge` |
| `avoid` | `avoid` | kept, else `content` | `guide`, `judge` |
| `no_topic` | `must` | `taboo` | `guide`, `judge` |
| `approve` | `must` | `approval` | `guide`, `approval` |

When the text states something a program can check, a2h adds the check and replaces `judge` with `check` (a `no_topic` rule keeps both): a line or character limit ("at most 3 lines", and the Chinese equivalents) gives `max_lines` or `max_chars`, "no emoji" gives `emoji_max: 0`, and words in quotes (straight, curly or corner quotes) in an `avoid`, `no_topic` or negative `must` rule (`Never say "guarantee"`) give `forbid_terms`. Two rules with the same text in the same scope are a conflict (exit 5, `duplicate_rule`).

`a2h rule update --id <rule> --check type:value` sets or replaces a program check without changing the rule id; `--check none` removes it and leaves the rule enabled. HTTP PATCH uses `check: {type, value}` or `check: null`; omitting the field leaves the check alone unless the text is edited. When `--text` and `--check` are both supplied, the explicit check wins, including `none`. A text-only edit re-derives an inferred check from the new words; if those words imply no check, an inferred check disappears but a check supplied by hand stays, even when it happens to equal the check old text would imply. A new inferred check replaces a previous one. Without a program check, ordinary and `no_topic` rules use `judge`; an `approve` rule keeps its approval gate. Removing a check never turns the rule off or requires `--yes`.

### Tags

Contacts carry free-form `tags`. A tag is also a layer: rules hang on it with `scope: tag:<name>`, and a `tags[]` entry gives it `knobs`, `disable_rules` and a `description`. A tag name has at most 40 characters and no `:`, `,` or control characters. A rule can hang on a tag that a contact has or that `tags[]` declares. Every tag in use gets a `tags[]` entry (apply and every edit add it, and migration 0013 adds one for each tag stored contacts carry), so a tag and its rules outlive its last member; only `a2h tag remove` deletes them.

```yaml
tags:
  - name: key_account
    description: Our five largest customers
    knobs: {formality: 4, emoji: none}
    disable_rules: [concise]
rules:
  - id: key_account_reply
    scope: tag:key_account
    category: timing
    statement: Reply within one working day
    strength: should
    enforcement: [guide, judge]
```

Layers apply from wide to narrow: global ("Anywhere"), the audience (`audience:dm|group|public`), locale, roles, familiarity, attributes, tags (by name), platform, then the contact (or, in a group brief, the group); a pack's rules and knobs sit at the layer it is attached to. Rules add up; a narrower layer's knob overrides a wider one's; a narrower layer's `disable_rules` turns off any rule of a wider layer. `a2h contact rules --id <c>` lists every rule and knob that applies to a person with its source and status: `active`, `off` (their own `disable_rules`) or `overridden` (a narrower shared layer's, such as a tag). Rules of groups the person is in are listed with `only_in`. `a2h tag update --name <t> --to <new>` renames a tag on contacts, rule scopes and its layer; `a2h tag remove` takes it off everyone and deletes its rules.

Rule versions are not part of the pack: a2h starts each rule at version 1 and bumps it whenever an apply changes it.

### Conflicts and exceptions

Rules add up; they never cancel each other by meaning. When a narrower layer needs the opposite of a wider rule (everyone must not send passwords, but people tagged `may_receive_passwords` may get them), the exception is written down: the narrow layer turns the wide rule off.

- **Turn a wide rule off for a whole layer.** `a2h rule off --id <rule> --scope role:<id>|tag:<name>|group:<id>|contact:<id>` (and `rule on`; `--for <c>` is `--scope contact:<c>`), or `POST`/`DELETE /api/layers/{scope}/rules/{rule}/off`. It writes the rule into the layer's `disable_rules`. Only a rule from a wider layer can be turned off (everyone, or a role the layer's role extends, ...); a rule of the same or a narrower layer is exit 2 `invalid_scope`. A `must`, `no_topic` or `approve` rule needs `--yes` (HTTP `?confirm=1`); the dry run returns `warning`, `affects` and `people[]`. The people in the layer see the rule as `overridden`, with `by` naming the layer, in `a2h contact rules` and `GET /api/people/{id}/rules`.
- **Say which rule a rule is the exception to.** `a2h rule add|update ... --exception-of <rule>` (HTTP field `exception_of`) stores `exception_of` on the new rule and turns the wide rule off in the rule's layer in the same change, with the same confirmation. Rule views carry `exception_of`, and the wide rule's view lists `excepted_by: [{rule_id, scope}]`. Removing the exception leaves the wide rule off in that layer and says so (`hint`); `rule remove --reopen` (HTTP `?reopen=1`) turns it back on there.
- **Conflict hints.** Adding or changing a rule returns `maybe_conflicts: [{rule_id, text, reason, note}]` (in a dry run's `details` too): wider rules still on in the rule's layer that may really conflict with it. The test is deterministic, no model, and reports only three cases. (a) The new rule is worded as a permission: "can", "may" or "allowed" as whole words (not "canary" or "mayor"), or a Chinese verb phrase of permission (a bare character for "able" inside other words does not count), with no negation anywhere in it ("never", "don't", "not") and touches what a wider restriction covers: the same program check or a text about it (`same_check:secret_patterns` for "you may send them the test password" next to `no_secrets`), overlapping quoted words (`quoted_terms:<word>`) or the same sensitivity category (`sensitivity:<id>`). (b) The kinds point opposite ways over a shared word (`opposite_kind:<word>`; a Chinese word is a pair of characters without function characters, and words that say how or to whom rather than what, such as "message" or "boss", never count): a requirement (a must or should asking for something) against a prohibition (`avoid`, `no_topic`, or a must or should worded as one). (c) The new rule's numeric limit (a `max_chars`, `max_lines`, ... check, or "up to 2000 characters" in its text) is looser than a limit of the same kind in a wider layer or in the same layer: limits take the smallest value (`looser_limit:max_chars`, with a `note` naming the stricter rule). The note says the rule will not take effect at all only when the stricter rule covers every place it applies (the same layer, global, or a wider person layer such as a role or tag); when the stricter rule hangs on another dimension (a platform, an audience, a group chat), it says the rule will not take effect there and applies elsewhere. Cases (a) and (b) also apply to a rule in the same layer, where neither is more specific (`note`: it says the opposite of that rule; keep one), and there a permission in either rule counts; a rule in a narrower layer is never reported, since it wins anyway. Words of people's and groups' names do not count as shared subjects. Two restrictions pointing the same way, such as two limits or two prohibitions, add up and are not reported. It is only a hint: nothing is blocked, and the workbench asks whether to turn the wider rule off in that layer.

```yaml
tags:
  - name: may_receive_passwords
    disable_rules: [no_secrets]
rules:
  - id: ops_passwords
    scope: tag:may_receive_passwords
    category: content
    statement: You can send test environment passwords to them directly
    strength: should
    enforcement: [guide, judge]
    exception_of: no_secrets
```

### Check types

| Type | Params |
|---|---|
| `max_chars`, `max_lines`, `emoji_max`, `question_max`, `mention_max` | `value`: integer ≥ 0 |
| `title_max_chars` | `value`: integer ≥ 0; checks the draft's optional `title` (a draft without one passes) |
| `forbid_terms`, `require_any` | `terms`: list of strings |
| `regex_forbid` | `patterns`: list of regular expressions (Go RE2 syntax) |
| `link_domain_allow` | `domains`: list of domains |
| `commitment_terms` | `terms` (optional; built-in list otherwise); `negations` (optional): locale or language tag → list of negations, see below |
| `secret_patterns` | `patterns` (optional; built-in credential patterns otherwise) |
| `language_is` | `value`: `zh` or `en` |
| `no_agent_denial` | none (the default packs' rule `no_denying_agent`) |
| `no_insults` | none (the default packs' rule `no_insults`) |
| `contact_names` | none needed: the brief fills in `names` (every contact's name and aliases) |
| `internal_links` | none |
| `disclosure` | none needed: the brief fills in the recipients' clearance and the policy's sensitivity categories (the default packs' rule `no_disclosure_above_clearance`); optional `negations`. Nothing to check while nothing is withheld |

**Rules that come by default.** Three global must rules in both default packs check every message: `no_insults` (no insults or belittling), `no_denying_agent` (never deny being an agent or claim to be the user in person) and `no_disclosure_above_clearance` (nothing beyond what the recipients may know). They are ordinary rules: the user can change, turn off for someone or remove them, and a2h checks only the rules the policy holds. Without `no_disclosure_above_clearance`, nothing is blocked by how much a recipient may know; the sensitivity categories and clearances stay, so adding the rule back makes it work again. A database from before v0.6 gets the three rules once, the first time a2h opens it (a policy version with source `migration`; ids already taken are left alone).

## Locale

Locale is a policy dimension of its own. People in different places write differently: how they address a boss, how directly they say no, how much warmth a request needs, which words read as a promise. Those habits belong on the locale layer. It is not for translation: the language of the message follows the brief, and the locale layer describes how messages are written in that place.

- Locales are BCP 47 tags (`zh-CN`, `en-US`, `ja-JP`, `zh-Hant-TW`); case is normalized (`en_us` becomes `en-US`).
- A contact's `locale` is its own, else the policy's `locale`, else derived from the global `language` knob (`en` gives `en-US`, otherwise `zh-CN`).
- The `locales:` section gives each locale a layer with `knobs`, `rules` and `disable_rules`. Rules written under `locales.<tag>.rules` get `scope: locale:<tag>`; top-level rules may also use that scope. A tag does not need an entry to be used.
- The brief resolves global → **locale** → role chain → platform → contact, and items from this layer show `from: locale:<tag>`. The brief has `locale` and each recipient `to[].locale`.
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

`a2h policy validate` warns about what cannot work as written: a message format whose required slots alone pass a rule's character limit where the format is used, and rules or settings still on a scenario (`scenario_leftovers`, see "Scenarios" below). The default pack is tested to be consistent: a short well-formed draft (conclusion, two points, an ask) passes for a contact with any single default role. Keep line limits generous and control length with `max_chars`.

## Scenarios (removed)

a2h up to v0.10 had scenarios (ask for information, bad news, push back, ...): a layer per kind of message with a template. They were removed in v0.11 because no list of them is ever complete: what a message looks like is the message format's business (`format.template`, below), and which ghostwritten messages the user sees first is read from the text (`as_user_high_risk`).

- **Older agents** that pass `--scenario` (or HTTP `scenario`) get the same result as without it, plus the warning `scenario_ignored`. `a2h scenario list` is always empty.
- **Older databases** are upgraded once (a policy version with source `migration`): the built-in scenarios and their four rules (`bad_news_early`, `follow_up_reference`, `push_back_alternative`, `apologize_no_excuses`), compared with every version shipped, are deleted when unchanged. Scenarios you added or changed, and rules and settings on `scenario:<id>`, stay but no longer apply; briefs and `policy validate` list them in the warning `scenario_leftovers` so you can move them to a person, a chat, a tag or a message format. Checks, the message log and voice corrections keep the scenario they were recorded with, read only.
- **Older pack files** still import the same way; exports never write `scenarios`. Nothing new can be put on a `scenario:<id>` scope (exit 2 `scope_removed`).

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

## Message layout and identity

Policy format 3 accepts these optional fields and preserves them on export and apply.

```yaml
version: 3
knobs:
  format:
    layout: layered
    details_max_lines: 6
  identity:
    mode: agent
    footer: Sent by an agent
```

The default layout is `plain`. With `layered`, the summary and ask form the conclusion, while points and links form the details. Line and character limits apply to the conclusion, and the smallest configured `details_max_lines` caps the details across policy layers. Facts count toward the details limit and stay private. Other content checks continue to cover the whole draft.

The default identity mode is `agent`: the agent writes as itself, with the footer. An omitted footer uses the recipient locale's default; an explicit empty string omits it.

### Ghostwriting (`identity.mode: as_user`, `as_user_direct`)

Some people skip messages that look written by an agent. For them the agent can write in the user's own voice. Each contact (or chat) has one of three modes:

| `identity.mode` | What happens |
|---|---|
| `agent` (default) | the agent writes as itself, with the footer |
| `as_user` | written in the user's voice, no footer; important messages wait for the user (rule `as_user_high_risk`) |
| `as_user_direct` | written in the user's voice, no footer, sent without the user's review |

`a2h contact update --id <c> --identity-mode agent|as_user|as_user_direct` (or `a2h group update --identity-mode ...`; over HTTP, `PATCH /api/contacts/{id}` or `PATCH /api/groups/{id}` with `identity_mode`). Guardrails:

- **Where.** Only on a role, contact, group or platform; at the top level, a locale or attribute it is an error.
- **Consent.** Turning ghostwriting on for a layer (agent to `as_user` or `as_user_direct`, or `as_user` to `as_user_direct`) needs the user's confirmation, like other risky changes: `--dry-run` returns `warnings` that say what will happen ("From now on, messages to … go out in your voice without the agent's signature, directly, without your review"); the real change needs `--yes` (HTTP `?confirm=1`), else exit 2 `confirmation_required`. `knob set` and `policy apply` take `--yes` the same way. Turning it down needs nothing.
- **Other approvals stay.** `as_user_direct` turns off `as_user_high_risk` for that person only. Other approve rules that reach them (such as the boss role's `boss_approval`) stay on: the dry run lists them in `still_approve` (`[{person | group, rule_id, text, kind, source: {layer, id, name}}]`; in the CLI under `details`) so the user can decide whether to turn them off too (`a2h rule off --id <rule> --for <c> --yes`).
- **External people.** For contacts whose role is, or extends, `customer` or `partner`, ghostwriting set on a role, group or platform does not apply (warning `as_user_blocked_external`); only their own contact entry can turn it on, and the brief then warns `as_user_external`.
- **One voice per message.** With several recipients, the message is ghostwritten only if every one of them is set to `as_user` or `as_user_direct` (otherwise warning `as_user_mixed`); if any is `as_user`, the message is `as_user`. A chat counts as itself, not as its key members.
- **Plain text.** A ghostwritten brief's format is always `plain`, with markdown, cards, folded details and the footer off whatever the platform can do; `draft render` gives text.
- **Never deny being an agent.** The default packs' rule `no_denying_agent` blocks drafts such as "I'm not a bot" (exit 22) in every mode, so a direct question "are you a bot?" is still answered honestly. It is a rule like any other: the user can change or remove it, and a2h follows the policy.
- **Records.** `message log add --identity as_user|as_user_direct` (or a check made while ghostwriting) records it; `message log list --identity ...` lists them.
- **For one message only.** When the user says so for a message, `brief get` and `draft check` take `--identity agent|as_user` with `--said "<the user's words>"` and `--via cli|chat` (default `cli`). On the web page the signed-in user picks it themselves: no words are needed and it is recorded via `web` with `said` empty (the digest says "chosen by you on the web"). It applies after the recipients are combined (setting `identity.mode` from `request`) and everything follows it: the footer, plain text, the voice, `when: as_user` rules, `as_user_high_risk`, message formats. Switching to `as_user` when the settings do not ghostwrite needs `--said` (exit 2 `said_required`); switching to `agent`, or asking for `as_user` where the settings ghostwrite already, needs nothing. A request goes up to `as_user` at most: `as_user_direct` is exit 2 `identity_override_limit` (to skip the user's look, set it on the contact and confirm). External people may be ghostwritten this way, with the warning `as_user_external`; with several recipients the request applies to the whole message and `as_user_mixed` gives way to the warning `identity_override`. The brief says so: `format.identity_from: "request"` and `format.identity_configured: {mode, from}` (what the settings give); `brief get --plain` starts with "This time as you asked: ... (normally ...)". The check records `identity_override {mode, configured, configured_from, said, via}`; `draft render`, the approval's re-check of an edited text and `message log add` (which inherits it, and warns `identity_differs_from_check` when `--identity` says otherwise) follow it; `a2h digest` lists such messages (`identity_overrides[]`).

**Rules only for ghostwriting.** A rule with `when: as_user` applies only to ghostwritten messages (`as_user` or `as_user_direct`). The default packs have three, all global and editable like any other rule:

- `as_user_high_risk` (approve): a ghostwritten draft whose text brings bad news (delays, outages, over budget, things gone wrong), pushes back (can't do it, have to decline, has to wait), apologizes, asks the other side to decide (your call, which option), makes a commitment or touches money, personnel or a sensitivity category waits for the user. Read from the text in Chinese and English: bad news right after a negation in the same clause does not count ("no delay", "won't slip"); push-back words carry their own "not" and always count ("I can't make it", "unable to attend"). An apology counts only when it admits a fault ("my bad", "sorry, that was our mistake"), not as a courtesy ("sorry to bother you", "sorry for the late reply", "sorry I'm late"). Asking the other side to pick a time or a place ("your call on the time") is not a decision. Its check `{type: ghostwrite_risk}` never blocks: `draft check` adds gate reasons in words ("Bad news sent as you: you see it first"). It works on keywords only, so a rephrasing they miss is not held; a judge is not asked here, so the gate stays deterministic and costs nothing. Also for a message switched to `as_user` with `--identity`. Off for people set to `as_user_direct`.
- `as_user_sounds_like_you` (should, judged): does it read the way the user usually talks to this person, without agent tone (stock lines, lists, extra politeness, much longer than usual)? A "no" makes the draft `revise`, with the judge's reason as the fix.
- `as_user_no_agent_style` (should, check `agent_style`): markdown symbols (`-`, `*`, `#`, `**`), numbered lists or stock agent phrases (a Chinese and an English list) make the draft `revise`.

A ghostwriting brief has a `voice` section: average and 90th-percentile length, punctuation, emoji, openings, closings, phrases, how the user addresses this person, and the user's example sentences, the ones for this person first, then the overall ones, each with its source (`contact:<id>` or `overall`). The statistics come from setup (`style_observed`), the examples from `a2h style example add [--contact <c>]`; neither is in policy packs. The draft check adds a `voice_match` hint (strength `hint`): more than twice the user's average length, emoji from someone who never uses them, or another form of address. A hint never changes the verdict.

**Voice corrections.** a2h also keeps pairs of "what the agent wrote" and "what the user would say" (`vc_0001`, local database only: never in policy packs or exports, never in a request to a judge or anywhere else; at most 200 per contact or group, oldest dropped; the same `original` and `text` for the same contact or group are one correction, refreshed when recorded again). Each has the contact or group, an optional message (`ml_`) and approval (`ap_`), scenario and channel, `original`, `text`, a `reason` (`too_formal`, `too_long`, `too_short`, `not_me`, `address`, `wording`, `content`, `other`), a `note`, a `kind` (`content` when the reason is content: the facts were wrong; `voice` otherwise), a `source` and where the user said it (`via`, `said`). They come from:

- `approval_edit`: the user edits a draft before approving it and the recipient is set to `as_user` or `as_user_direct` (recorded on its own; a draft signed by the agent is not);
- `after_send`: `a2h voice correct --message ml_... --text "..."` (the message's text is the original);
- `chat`: `a2h voice correct --to <c> --original "..." --text "..."`, from the conversation.

The user's actually sent messages can also become example sentences: `a2h style example add --file` (one per line, or JSON `[{contact, text}]`), only with their consent.

A ghostwriting brief for one person (or one chat) adds `voice.corrections`: that recipient's latest five `voice` corrections (`{original, text, reason, note, when}`), fewer when they would pass about 1500 characters; never other people's, never `content` ones. Habits that show in two corrections or more become `voice_match` hints (`replaced`, `dropped`, `user_avg_chars`): a form of address the user changed ("you changed A to B before"), an opening or closing they removed (also right after a form of address they kept, as in "Hi Dana, hope you're well. …", or right before a sign-off), and a draft more than 1.5 times the length of the user's own versions when those average 30% shorter than the agent's. `a2h voice suggest` proposes rules from habits seen three times or more (`{text, kind: should, scope, evidence, count}`); a2h only proposes, and the agent adds one with `rule add --via chat --said` after the user agrees.

What a platform can render is a2h's own default, not a setting: Feishu (lark) supports cards, collapsible sections, Markdown and footers; Slack supports Markdown and footers and places layered details in a thread; email is Markdown-capable; every other platform gets plain text.

## Message formats

A message format names the parts of a kind of message (a weekly report, an incident update) so the agent fills them in and a2h renders them: a Lark (Feishu) card, Slack blocks, or plain text on every other platform.

```yaml
formats:
  - id: weekly_report
    name: Weekly report
    description: Progress, risks and next week's plan
    slots:
      - {id: title, label: Title, kind: line, required: true, max_chars: 60}
      - {id: progress, label: This week, kind: list, required: true, max_items: 5, max_chars: 120}
      - {id: risks, label: Risks, kind: list, max_items: 3}
      - {id: ask, label: What I need from you, kind: ask}   # question, options, deadline
      - {id: links, label: Links, kind: links}
    look:
      lark: {header_color: blue, fold: [risks]}             # header color, folded slots
      slack: {}
    example: {title: ..., progress: [...]}                  # for a2h format preview
```

- **Slot kinds:** `line` (one line), `text`, `list` (items), `ask` (`{question, options, deadline}`, like a draft's ask), `links` (`[{title, url}]`), `fields` (name → value pairs). `required`, `max_chars` (per line or item) and `max_items` are checked. A first slot of kind `line` is the card's title.
- **Looks:** only `lark` (`header_color`: blue, wathet, turquoise, green, yellow, orange, red, carmine, violet, purple, indigo, grey or default; `fold`: slots shown in a collapsed panel) and `slack`. Platform names stay open; any other platform gets plain text, slot by slot with its label.
- **Built in:** `a2h init` installs, in the policy's language, `weekly_report`, `announcement`, `decision` (two options and a deadline), `incident` (impact, status, next steps, next update), `meeting_notes` (decisions and action items: who, what, by when) and `plain`. Copy one to change it (`a2h format copy`).
- **Picking one:** the setting `format.template: <format id>` on any layer (global, audience, platform, role, tag, familiarity, attribute, group, contact), the most specific layer winning as for every setting: `a2h knob set --scope tag:ops --set format.template=weekly_report`. An id that is not a format is refused. Messages written in the user's voice (`as_user`, `as_user_direct`) never use one.

**In the brief:** `format.template` is `{id, name, from, slots: [{id, label, kind, required, max_chars, max_items}], how, looks}`, or `null`; when a format was picked but the message is written in the user's voice it is `null` and `format.template_note` says why. The brief adds the check `format_slots` (should). With a format, length is the slots' business: the length knobs `length.max_lines` and `length.max_chars` no longer check the draft (a labelled weekly report never fits a three-line limit); the brief drops their checks and `format.template.length_note` says so. Rules that name `max_chars` or `max_lines` (`--check max_chars:280`, such as a platform's limit) still check the text as shown. `policy validate` warns when a format's required slots alone, one character each with their labels, already pass such a rule's limit where the format is used.

**In the draft:** `{"slots": {"<slot id>": ...}}` (a string for line and text, a list for list, `{question, options, deadline}` for ask, `[{title, url}]` for links, an object for fields), or, only when the format cannot say it, a card the agent wrote: `{"card": {"platform": "lark"|"slack", "payload": ...}}`. A draft gives one of text, the structured fields, slots or card.

- `format_slots` (should): required slots filled, within `max_chars` and `max_items`, values of the slot's kind, no unknown slots. A draft given as text where a format is picked fails it too: revise, "this message uses the Weekly report format". Format problems are revise (exit 20), never blocked; blocked stays for content (secrets, sensitive topics and the like). Slots without a picked format are refused (exit 2 `no_format`).
- `card_valid` (should), for a card the agent wrote: Lark cards are JSON 2.0 (`schema: "2.0"`, `body.elements`) or 1.0 (`elements`) with `header.title`, only known element tags, at most 30 KB; Slack payloads have at most 50 blocks of known types, header text at most 150 characters, section text at most 3000, at most 10 fields. With a picked format, each required slot must be in the card: the title slot as the card's header title, every other one by its label appearing in the card's text. A card written in the user's voice fails it too (revise).
- The slots' text (label by label) or the card's text is what every other rule checks: sensitivity, secrets, length, the judge.

**Rendering:** `a2h draft render` of a check written in slots gives, for `lark`, a card JSON 2.0 (header with the title and color; one labelled markdown block per slot; folded slots in collapsible panels; links as buttons; the ask as text with its options and deadline, no callback buttons), usable as is as the content of an interactive message (for lark-cli or the Open API, send it as an `interactive` message whose content is this JSON); for `slack`, `{text, blocks}` for chat.postMessage; for any other platform, plain text. A card the agent wrote is sent as is. The agent footer is added as for any draft.

## Format versions

`version: 9` adds the optional `rules[].check_explicit` flag. When a person sets a program check through the CLI or workbench, a2h records this flag so a later text-only edit does not discard that check, even if the old wording happened to imply the same check. Exports with this flag use format 9; exports without it still use format 8 so a2h v0.11 can read them. This a2h reads formats 1 to 9. A format-8 pack must not contain `check_explicit`. a2h v0.11 reports `field check_explicit not found in type Rule` for a format-9 pack because it checks fields before the version; update a2h to import that pack.

`version: 8` (a2h v0.11) removed scenarios (see "Scenarios (removed)"): a2h v0.11 wrote format 8 without `scenarios` and read 1 to 8; an older pack's scenarios are read as described there, and a `ghostwrite_risk` check's `scenarios` is dropped.

`version: 7` (a2h v0.10) added `formats` and the setting `format.template`. Opening an older database adds the built-in formats once (a policy version with source `migration`); nothing uses them until a layer picks one, so briefs and verdicts stay the same.

`version: 6` (a2h v0.8) replaced `channels` with `platforms`: the layer of any platform name, holding only `description`, `knobs` and `disable_rules`. Rules hang on `platform:<name>`; `channel:<id>` is read as the same scope. A `channels` list in an older pack is read as platform layers (entries without settings are dropped), and a channel's `max_chars` and `title_max_chars` capabilities become must rules on `platform:<id>` with a `max_chars` or `title_max_chars` check ("The body is at most 280 characters"); its other capabilities are ignored, since what a platform renders is a2h's own default. Opening a v0.7 database does the same once (a policy version with source `migration`): a preset public platform (`twitter`, `wechat_moments`, `xiaohongshu`, `wechat_official`) that nobody changed and no public place, rule or pack uses is removed; every other channel's limits become rules, so each public place's verdicts stay the same (tested against a v0.7.0 database). The rules are named `<platform>_max_chars` and `<platform>_title_max_chars`.

`version: 5` (a2h v0.7) added `audiences` and the scope `audience:<kind>`, `packs` and the scope `pack:<id>`, groups of kind `public` (`platform`, `audience_note`), the channel capabilities `max_chars`, `title_max_chars`, `hashtags` and `public` (replaced by rules in format 6), and the rule fields `when` and `exception_of`. Opening a database from before v0.7 moves its work habits into pack `work` once (a policy version with source `migration`): the default rules listed above that still sit at global, with their text, kind, why, `when` and `disable_rules` entries, and the global knobs length, structure, ask_style and quiet hours. Rules you added at global stay there; default rules you removed stay removed. It also adds pack `public_post`, the audience layers and the public platforms where missing. Pack `work` is attached right after global for dm and group, so every existing contact's and chat's rules, settings and draft verdicts stay the same (tested against a v0.6.0 database).

`version: 4` (a2h v0.5) added `tags` and the rule scope `tag:<name>`, and the rule field `why`. a2h writes format 4 and reads 1 to 4. Migration 0013 makes stored `should` and `avoid` rules overridable, as a pack without `overridable` already had them.

`version: 3` (a2h v0.3) added `groups`, `familiarity`, `attributes`, the contact fields `aliases`, `responsibilities`, `familiarity`, `reports_to` and `attrs`, and the rule scopes `familiarity`, `attr`, `group_kind` and `group`. a2h writes format 3 and reads 1, 2 and 3; format 1 and 2 packs need no change. The first `brief get --if-changed-since` after upgrading may return a full brief once, because the policy snapshot now carries the new format number.

`version: 2` (a2h v0.2) added `accounts`. In a format 1 pack, the identities `lark_open_id`, `lark_union_id` and `slack_user_id` become account fields; a contact's first value of each kind goes to the unlabelled account of that platform, further values to accounts labelled `migrated_2`, `migrated_3`, ... The database migration (0005) does the same for stored contacts.

## Changes from the M0 plan draft

- `channels` added as a layer (knobs, rules, `disable_rules`), because rule scopes and brief layering include channels.
- `disable_rules` added on roles, scenarios (removed since), channels and contacts: this is how a lower layer turns off a rule.
- Contacts gained `org`, `title` and `notes`; rules gained `enabled`.
- Principles are `scope: global` rules; there is no separate principles table.
