# Contacts, groups and platform accounts

a2h decides what to say and keeps a record of it; it does not decide how a message gets sent. One agent sends through an API, another types into a chat app with computer use, a third hands the text to a person. Whatever the method, it has to find the right person on the right platform. That is what platform accounts are for. [Chinese version](contacts.zh-CN.md)

## What a contact holds

| Part | Example | Use |
|---|---|---|
| `identities` | `phone:+14155550100`, `email:dana@example.com` | identifiers that work across platforms |
| `accounts` | `{platform: wechat, wechat_id: jordan_example, remark: Jordan Lee (Example Customer)}` | who the person is on one platform |
| roles, tags, knobs, rules | `boss`, `bottom line only` | how to write to them (see [policy.md](policy.md)) |
| facts | `aliases`, `responsibilities`, `familiarity`, `reports_to` | who they are to you, what they handle, who to ask instead |
| `attrs` | `customer_tier: A` | custom attributes you define yourself |
| group memberships | `g_pay` as `ops` | the projects, teams and chats they are in, with their role there |

A contact can have any number of accounts, several on one platform (a `label` tells them apart) and one `primary` account, the platform to use when nothing else says otherwise.

## Fields

Every account field is either an **identifier** or **descriptive**:

| Kind | Examples | Behaviour |
|---|---|---|
| Identifier | `open_id`, `union_id`, `user_id`, `wxid`, `wechat_id`, `email`, `phone` | normalized (email lower-cased, phone E.164, Slack `user_id` upper-cased), unique per platform across contacts, used for reverse lookup, masked in `contact get` |
| Descriptive | `name`, `nickname`, `remark`, `display_name`, `handle`, `workspace` | not unique, searched by `contact find --query`, never masked; what you type into an app's search box |

`a2h platform list` prints the known platforms and their fields. Known platforms: `lark` (alias `feishu`), `slack`, `wechat`, `wecom`, `dingtalk`, `teams`, `telegram`, `whatsapp`, `discord`. Any other platform id works too: on an unknown platform, a field named `id`, `email` or `phone` or ending in `_id` is an identifier, everything else is descriptive.

## Adding accounts

```sh
a2h contact account set --id c_jordan --platform wechat --field wechat_id=jordan_example --field "remark=Jordan Lee (Example Customer)" --primary
a2h contact account set --id c_jordan --platform teams --field email=jordan@customer.example.com
a2h contact account set --id c_alex --platform slack --label client --field user_id=U0EXAMPLE9   # a second Slack account
a2h contact add --id c_kai --name "Kai Wong" --role peer --account "slack:user_id=U0EXAMPLE7,display_name=kai"
a2h contact account remove --id c_alex --platform slack --label client
```

`set` merges the given fields into the account (an empty value removes a field). An identifier another contact already has is exit 5 `identity_conflict`, naming the owner and masking the value. In a policy pack, accounts are written as in [policy.md](policy.md#accounts).

## Finding the person: `contact reach`

```sh
a2h contact reach --to c_jordan --platform wechat
```

```json
{
  "platform": "wechat",
  "to": [
    {
      "id": "c_jordan",
      "name": "Jordan Lee",
      "honorific": "Jordan",
      "locale": "en-US",
      "primary_platform": "wechat",
      "platforms": ["wechat", "teams"],
      "timezone": "America/New_York",
      "quiet_hours": "22:00-08:00",
      "accounts": [
        {"platform": "wechat", "primary": true, "wechat_id": "jordan_example", "remark": "Jordan Lee (Example Customer)"}
      ]
    }
  ]
}
```

- Accounts are **not masked** here: locating the person is the command's purpose.
- `primary_platform` is the platform of the primary account and comes first in `platforms`; both fields are always present (empty when not set).
- `honorific`, `timezone` and `quiet_hours` come from the person's resolved settings, so the agent knows how to address them and whether now is a good time before it sends.
- Without `--platform`, every account is listed, the primary one first.
- No account on that platform: exit 3 `account_not_found`; `details.platforms` and the suggestion list the platforms the person does have.
- Several recipients: `--to c_jordan,c_dana`.

`a2h brief get --channel <id>` adds `to[].reach` with the same accounts when the channel id is a platform (`wechat`, `lark`, ...).

## Who wrote this? `contact find --account`

When a message arrives from a platform account, look the sender up before replying:

```sh
a2h contact find --account wechat.wechat_id=jordan_example
a2h contact find --account feishu.open_id=ou_example_zhang     # feishu = lark
a2h contact find --query "Example Customer"                     # also matches remarks and nicknames
```

`--account` takes an identifier field only and matches it exactly after normalization. No match is an empty list: ask your human who it is.

## Facts, not preferences

Record what is true about a person and let the policy work out how to write to them:

| Field | Flag | Example |
|---|---|---|
| `aliases` | `--alias` | `DC`; `contact find --query` and `--about` search them |
| `responsibilities` | `--responsibility` | `ops`, `payments API`; what `contact find --about` matches first after group roles |
| `familiarity` | `--familiarity` | `stranger`, `acquaintance`, `familiar`, `close`; shifts tone relative to the role, never a limit |
| `reports_to` | `--reports-to` | `c_sam`; `contact get` lists direct reports, `find --about` offers the manager as fallback |

`contact update` also takes `--remove-alias` and `--remove-responsibility`; `--familiarity ""` and `--reports-to ""` clear. A reporting cycle is refused. `a2h contact familiarity suggest --id c_alex` proposes a level from the logged messages and writes nothing; it only ever suggests one step up and never `close`, which is for the user to say.

A brief for a contact without a familiarity warns, so the agent asks the user. The same boss written to as `close` and as `stranger` gets a different formality, warmth and familiarity rule; line and character limits stay the same.

## Groups

A group is a `chat` (a group conversation on a platform), a `team` or a `project`:

```sh
a2h group add --id g_pay --name "Payments project" --kind project --purpose "Payments API rework" --alias payments
a2h group add --id g_pay_chat --name "Payments project channel" --kind chat --link g_pay
a2h group member add --id g_pay --contact c_morgan --role ops          # their role in this project
a2h group member add --id g_pay_chat --contact c_dana --key            # a key member of the chat
a2h group account set --id g_pay_chat --platform slack --field channel_id=C0EXAMPLEPAY
```

A member's `role` is their role in that group, in free text; their job, in `responsibilities`, belongs to the person. Only a chat receives messages and has accounts; group chat fields (`chat_id`, `chatroom_id`, `channel_id`, `open_conversation_id`, `group_id`) are identifiers: unique across groups and masked in `group get` unless `--reveal`. A project or team given as `--to` is exit 3 `not_a_chat`, whose suggestion names its chats and members.

Writing to a chat: `contact reach --to g_pay_chat` returns the chat's accounts and each key member's account (to @ them); `brief get --to g_pay_chat` resolves the chat (global → locale → `group_kind:chat` → scenario → channel → `group:g_pay_chat`) and each key member on their own, then combines them as for several recipients. `to[]` lists the chat first, then the key members with `mention: true`. Other members are not resolved, so a large chat does not tighten everything. `draft check` and `message log add` take the chat id too.

## Who handles this? `contact find --about`

```sh
a2h contact find --about "Tell ops on the payments project we release tonight"
```

Matching is deterministic, without a model. A group whose name, alias or purpose phrase the question uses is matched first, and within it the members whose group role the question names (score 100); then responsibilities (60), other members of a named group (30), title (25), org (20), name and aliases (15), searchable attributes (10) and notes (5). Terms with CJK characters match as substrings, others as whole words. Each candidate has a `score`, `reasons` in the policy's language, the structured `matched` list and a `fallback` (their `reports_to`). Named projects list their chats in `groups`. Nobody matching is exit 0 with an empty list and a `suggestion` to ask the user and record the answer.

## Custom attributes

```sh
a2h attribute define --name customer_tier --type enum --values A,B,C --description "Customer tier, A matters most" --searchable --dry-run
a2h attribute list
a2h contact update --id c_jordan --attr customer_tier=A
```

Types are `text`, `enum`, `number` and `date`; every attribute has a description, so an agent knows what it means before setting it. An undefined name is exit 2 `unknown_attribute` with the closest defined names (`customerTier` → `customer_tier`). An attribute applies to contacts, groups or both, at most 50 can be defined, and one still in use cannot be removed (exit 5). Rules can use the scope `attr:customer_tier=A`, and an enum value can carry knobs and `disable_rules` in the policy pack (see [policy.md](policy.md)).

## Clearance: what someone may be told

Each person has a `clearance`: `public` < `internal` < `confidential` < `restricted`. It comes from their role (interns and external people are public, peers internal, managers confidential, the boss restricted), and `contact update --clearance` overrides it. Familiarity and custom attributes never change it: knowing someone well is not authorization. Raising it warns `clearance_raised`; an agent writes it only after the user explicitly confirms.

Sensitivity categories (`a2h sensitivity list`) say which information needs which clearance: compensation, fundraising and valuation, personnel changes, contract value and terms, non-public financials, unreleased product plans. Every brief carries `disclosure`: the recipients' lowest clearance, who sets it, and the categories withheld. A draft that mentions a withheld category is blocked, with evidence such as "mentions "bonus" (Compensation, confidential); Casey's clearance is public". Before answering someone's question, run `a2h disclosure check --to <id> --topic "<their question>"`; when it is not allowed, decline as its `suggestion` says, without hinting at the details.

A store upgraded from v0.2 has no categories until you run `a2h sensitivity add --defaults`; until then briefs and checks warn `no_sensitivity_categories`.

A chat counts as its lowest member, key or not: one external customer makes the whole chat public. A chat whose members are not all recorded can be set `--clearance public`.

## Masking

`contact get` and `contact list` mask identifier fields (`wxid_example_zhang` → `wxi***ng`) and list them in the account's `masked`; `--reveal` shows them. Descriptive fields are shown as they are. `contact reach` and `brief get --channel` are unmasked. Errors never repeat an identifier, and `--account`/`--field` values are echoed as `***`.

## Upgrading from v0.1

Earlier versions stored Lark and Slack IDs as identities (`lark_open_id`, `lark_union_id`, `slack_user_id`). The database migration moves them into accounts (`lark.open_id`, `lark.union_id`, `slack.user_id`); format 1 policy packs are converted the same way when read. `--identity lark_open_id:...` still works and returns a deprecation warning that points to `--account`.
