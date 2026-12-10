# 引导式 setup

`a2h setup` 用用户已有的聊天来填通讯录：agent 读出用户在飞书、Slack、邮件等软件上跟谁聊过，a2h 合并、推测，agent 只问 a2h 猜不出来的，最后用户在浏览器里确认。agent 按 `a2h-setup` 这个 skill 来做（[skills/a2h-setup/SKILL.md](../skills/a2h-setup/SKILL.md)）。

```
征得同意 → a2h setup sources → candidates.json → a2h setup import → 提问 → a2h setup apply → a2h setup review
```

## 隐私

- **a2h 不碰其他软件的凭据、配置和数据库。** agent 用自己已有的连接（MCP 工具、官方 CLI）读聊天。`a2h setup sources` 只告诉它去哪里找，并检查 `PATH` 里有没有这些 CLI。
- **不存、不输出任何消息正文。** `candidates.json` 里只有名字、账号 id、数量、日期和简短的结论（`hints`，每条不超过 80 字，每人最多 5 条）。未知字段（例如 `messages`）直接拒收，报错也不会复述文件内容。
- **先征得用户同意**，用户可以排除某些人和群；排除名单会保留，以后再 setup 也遵守。
- 用户自己的说话习惯，只有用户同意才收集，而且只存统计和不超过 10 个字的短语。
- 头像、说话习惯和推测标记只留在本机，`policy export` 都不包含。
- `setup status` 和确认页上的账号 id 都脱敏显示。

## 命令

| 命令 | 作用 |
|---|---|
| `a2h setup sources` | 每个平台的「配方」：MCP 工具名的模式、CLI 名字（以及哪些在 `PATH` 里）、该调什么、账号字段 |
| `a2h setup schema` | `candidates.json` 的格式；完整的合成示例见 `examples/setup/candidates.json` |
| `a2h setup import --file F [--fetch-avatars] [--dry-run]` | 合并、匹配、推测；返回统计和要问的问题 |
| `a2h setup answer --file F` / `--id cand_x --role ... [--confirm]` | 记录回答，可以多次 |
| `a2h setup status [--wait 600]` | 进度和剩下的问题；加 `--wait` 会一直等到用户在确认页上确认 |
| `a2h setup apply [--dry-run]` | 把推测的和确认过的写成一个策略版本（来源 `setup`） |
| `a2h setup review` | 打开确认页（等同于 `a2h ui --open --page setup`） |
| `a2h setup reset [--dry-run]` | 删掉这次 setup 会话；已经写入的联系人保留 |

## 导入：合并、匹配、推测

- **合并。** 邮箱、手机或平台账号相同的，算同一个人。同名并且在同一个群里出现的，只作为建议（`suggestions`），由 agent 来问。
- **匹配。** 账号或身份属于已有联系人的，更新这个联系人，不重复创建。联系人原有的值保留，算「已知」，不算推测。
- **推测，并给出证据。** 每条推测都带证据，按简报的语言输出：

| 规则 | 推测 |
|---|---|
| 通讯录里是用户的上级（`me.leader`） | 角色 `manager` |
| 通讯录里对方的上级是用户 | 角色 `report` |
| 和用户同一个部门 | 角色 `peer` |
| 外部的人：平台标记为外部、其他租户、或者邮箱域名不在 `me.email_domains` 里 | 角色 `customer`，知悉级别 `public` |
| 每周私聊 20 条以上 | 熟悉程度 `familiar` |
| 私聊更少，或者只在共同的群里出现 | 熟悉程度 `acquaintance` |
| 群聊 | 群类型 `chat`，加上找到的成员 |

## 问什么

能猜的候选人状态是 `guessed`。只有下面这些是 `pending`，需要问：角色完全没有线索的；推测互相矛盾的（同一个部门，用户却称呼对方「李总」）；外部的人的知悉级别；可能是同一个人的（一对只问一次）。最多 8 题，也就是两轮、每轮 4 题，再加几个开放问题：最近没聊过但重要的人、要特别注意的人、别称。

每个问题都带证据；选项的第一个是 a2h 的推测，然后是相邻的取值，最后是 `skip`。

## 推测和确认

`setup apply` 既写回答，也写推测，并记住哪些值是推测的。一个值在用户确认之前一直算推测：`setup answer --confirm`、在确认页上改过、或者点了「全部确认」；有人改掉这个值也算。联系人上会显示：

```json
{"id": "c_s0003", "confirmed_by_user": false, "guessed": {"role": "report", "familiarity": "acquaintance"},
 "evidence": ["通讯录里对方的上级是你", "95 条私聊（最近 90 天）"]}
```

简报用到推测值时，会带一个 `guessed_values` 警告，不阻断。

## 头像

`avatar_file` 是 agent 用自己的连接存到本地的图片；`avatar_url` 必须是 https，只有加 `--fetch-avatars` 才会下载（5 秒超时，重定向也只能是 https，返回的必须是图片）。只保留不超过 256 KB 的 PNG、JPEG、WebP，按文件头判断，不看文件名；不合格的会列在 `warnings` 里。手动修改用 `a2h contact update --avatar <文件>` 和 `--avatar-clear`。

## 说话习惯

`user_style`（全局一份，每个人一份）只有数量和短语：消息数、平均长度和九成消息的长度上限、标点和表情的习惯、常用的开头和结尾、口头禅、对这个人的称呼。`setup apply` 把它存成 `style_observed`，在 `contact get` 里只读显示。

## HTTP 接口（确认页）

都需要登录（否则 401），并且带 `Cache-Control: no-store`。

| 请求 | |
|---|---|
| `GET /api/setup` | `{session, progress, done, candidates[]}`；每个候选人有 `status`、`values`、`guessed[]`、`confirmed_by_user`、`guess.evidence`、`match` |
| `PATCH /api/setup/candidates/{id}` | 一条回答：`{role, familiarity, clearance, aliases, skip, merge_into, confirm, ...}`；`setup apply` 之后立即写库 |
| `POST /api/setup/confirm` | 「全部确认」：所有推测都变成用户确认的；`setup status --wait` 返回 `done: true` |
| `GET /api/contacts/{id}/avatar` | 头像图片；没有时 404 |

## 会话

会话可以中断：`setup status` 显示还剩什么，同一批人重新导入时保留之前的回答。apply 之后 30 天，会话自动清掉（排除名单保留）。
