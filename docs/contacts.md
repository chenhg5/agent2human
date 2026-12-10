# Contacts and platform accounts

a2h decides what to say and keeps a record of it; it does not decide how a message gets sent. One agent sends through an API, another types into a chat app with computer use, a third hands the text to a person. Whatever the method, it has to find the right person on the right platform. That is what platform accounts are for. [Chinese version](contacts.zh-CN.md)

## What a contact holds

| Part | Example | Use |
|---|---|---|
| `identities` | `phone:+14155550100`, `email:dana@example.com` | identifiers that work across platforms |
| `accounts` | `{platform: wechat, wechat_id: jordan_example, remark: Jordan Lee (Example Customer)}` | who the person is on one platform |
| roles, tags, knobs, rules | `boss`, `bottom line only` | how to write to them (see [policy.md](policy.md)) |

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

## Masking

`contact get` and `contact list` mask identifier fields (`wxid_example_zhang` → `wxi***ng`) and list them in the account's `masked`; `--reveal` shows them. Descriptive fields are shown as they are. `contact reach` and `brief get --channel` are unmasked. Errors never repeat an identifier, and `--account`/`--field` values are echoed as `***`.

## Upgrading from v0.1

Earlier versions stored Lark and Slack IDs as identities (`lark_open_id`, `lark_union_id`, `slack_user_id`). The database migration moves them into accounts (`lark.open_id`, `lark.union_id`, `slack.user_id`); format 1 policy packs are converted the same way when read. `--identity lark_open_id:...` still works and returns a deprecation warning that points to `--account`.
