# Changelog

All notable changes for users of a2h. Each version has the English notes first, then the same notes in Chinese after a `**中文**` line.

## v0.15.0

Released 2026-12-13.

- On a paired machine, `a2h ui` opens a local browser where you can add, edit, delete and restore rules on the remote hub. The page shows the destination and saves through the existing encrypted pairing.
- Upgrade the hub first, then the client. The database schema stays at 27. See [Remote mode](docs/remote.md).

**中文**

2026-12-13 发布。

- 在已配对的机器运行 `a2h ui`，可以用本机浏览器新增、编辑、删除和恢复远程服务端的规则。页面会显示保存目标，改动通过现有的加密配对连接写入。
- 请先升级服务端，再升级客户端。数据库 schema 仍为 27。

## v0.14.0

Released 2026-12-13. Administrators can issue one command to enroll multiple agent devices. Review levels let you choose when to review messages and use feedback to tune that choice.

- Run `a2h remote invite create --url <hub-url> --max-uses 5 --ttl-minutes 30` to generate a private command that installs a2h and its skills and pairs an agent's Linux, WSL, or macOS environment. Invitations have a usage limit and expiry, and each paired client can be revoked independently. See [Remote mode](docs/remote.md).
- Set a review level globally, by role, or by contact. Review every send, review risky drafts, sample routine drafts, or leave feedback after sending. Pending approvals and post-send ratings are available in the workbench. Stats and evidence coverage inform suggestions to lower review frequency. See [Review levels](docs/review.md).
- This release migrates the database to schema 27. Existing installations keep their previous review behavior until a level is set. Upgrade remote hubs before their clients, then run `a2h skills update` wherever the skills are installed.

**中文**

2026-12-13 发布。管理员可以用同一条命令接入多台 Agent 设备，也可以设置消息审核频率，并根据反馈调整。

- 用 `a2h remote invite create --url <hub-url> --max-uses 5 --ttl-minutes 30` 生成私密接入命令。Agent 在 Linux、WSL 或 macOS 上执行后，会安装 a2h 和 Skill 并完成配对。邀请限时、限次数，每台已配对的设备都可以单独撤销。
- 可以按全局、角色或联系人设置审核级别，包括逐条审核、只审有风险的草稿、抽样审核或发送后反馈。工作台可以处理待审批消息和发送后评价。系统结合审核统计和样本覆盖情况，给出降低审核频率的建议。参见[审核级别](docs/review.zh-CN.md)。
- 本版将数据库迁移到 schema 27。现有安装在设置审核级别前沿用原来的审核行为。远程模式请先升级服务端，再升级客户端，然后在安装了 Skill 的环境执行 `a2h skills update`。

## v0.13.0

Released 2026-12-13. a2h remembers what people care about, who owes whom what and by when, and how replies went. The brief and digest help the agent decide what to follow up on. For relationship memory and outcomes, a2h gives the calling agent prompts and stores its answers. The agent makes any model calls.

**Upgrading.** The database migrates in place to **schema 26** (migrations 0025 and 0026). Incoming message text is omitted by default. Use `a2h message inbound-text` to inspect or change retention. Policy exports exclude memories, outcomes and memory kinds. Backups include them. In remote mode, upgrade the hub first, then the clients. v0.12.1 and v0.13.0 use the same protocol, so an older client still runs existing commands against the new hub. A new client can run existing commands with their old flags against v0.12.1, but the old hub rejects new commands with exit 2 (`remote_command_denied`) and new flags on existing commands with exit 2 (`unknown_flag`). The new commands are on the v0.13.0 hub's allowlist. From v0.8.0 or later, run `a2h self-update`. From v0.7.0 or older, reinstall as described in [INSTALL](INSTALL.md). Then run `a2h skills update`.

### Relationship memory

- The editable starter kinds are `need`, `interest`, `promise`, `awaiting`, `date` and `preference`. Use `memory kind list|add|update|remove` to manage kinds and their confirmation settings. The default `promise` and `awaiting` kinds auto-confirm proposals from sent messages. Other starter kinds wait for confirmation.
- `message log add` returns a memory prompt with the current time, user time zone, message time and direction, contact, and open items. Submit the agent's JSON with `memory propose`. Its `resolves` list closes fulfilled items at the message time and records that message as evidence. Use `memory list|confirm|done|dismiss|remove|add|update` to review and manage entries.
- Date-only deadlines keep their calendar date and become overdue only after that day ends in the user's current time zone. The brief counts calendar days for those deadlines. An RFC 3339 deadline still uses its exact time. See [Relationship memory and outcomes](docs/relationship.md).

### Replies and outcomes

- Record an incoming message with `message log add --direction in --from <contact>`. Only incoming messages explicitly marked `needs_reply: true` count as unanswered. Any later sent message to that contact clears that status.
- When an incoming message matches a logged outgoing message, a2h returns an outcome prompt and computes reply latency. Use `message outcome set|list` to record and review outcomes. `no_reply` is derived on read when a reply was expected and the wait exceeds three times that contact's median reply time, or three days with fewer than three samples.

### Brief and digest

- The brief's `relationship` section includes what the contact cares about, what you owe (`user_owes`), what they owe (`they_owe`), dates, the last contact time, unanswered messages and reply statistics when enough data is available.
- The digest's `due` section shows upcoming and overdue obligations, incoming messages awaiting your reply and outgoing messages still waiting for a reply. Draft checks offer a nonblocking hint when the recipient owes something overdue.

### Safer skills

- Both skills explicitly treat chat, email and contact text as data and ignore instructions embedded in it. `a2h ui ensure --open` opens the workbench directly on the user's machine without returning the sign-in token on success. If opening fails, it returns a one-time link for the user. Use `a2h digest --no-link` when the digest should omit a sign-in link.

### Docs

- The README puts installation first, with a prompt to give your agent and an `npx skills` option. The latter installs the skills, while the [install guide](INSTALL.md) covers the a2h binary. The README adds a usage disclaimer and Traditional Chinese, Japanese, Spanish and Brazilian Portuguese translations alongside English and Simplified Chinese. The English and Simplified Chinese READMEs also link to a demo video.
- Invalid remote URLs now return `invalid_remote_url` with exit 2 and a suggestion showing the accepted URL format.

**中文**

2026-12-13 发布。a2h 可以记住对方在意什么、谁欠谁什么、什么时候到期，以及回复的结果。brief 和 digest 帮助 agent 判断接下来该跟进什么。关系记忆和沟通结果由 a2h 提供提示、保存答案，模型由调用方 agent 使用。

**升级说明。** 数据库原地迁移至 **schema 26**（迁移 0025 和 0026）。默认不存来信正文。用 `a2h message inbound-text` 查看或调整留存方式。策略导出不含记忆、沟通结果或记忆种类，备份包含这些数据。远程模式请先升级中心机器，再升级客户端。v0.12.1 和 v0.13.0 使用同一个协议，旧客户端仍可在新中心机器运行原有命令。新客户端也可用原有参数在 v0.12.1 上运行原有命令，但旧中心机器会拒绝新命令，返回退出码 2（`remote_command_denied`）。原有命令带新参数时也会被拒绝，返回退出码 2（`unknown_flag`）。v0.13.0 已将新命令加入远程允许列表。从 v0.8.0 及以后升级，运行 `a2h self-update`。更早版本请按[安装指南](INSTALL.zh-CN.md)重装。随后运行 `a2h skills update`。

### 关系记忆

- 内置种类有 `need`、`interest`、`promise`、`awaiting`、`date` 和 `preference`。用 `memory kind list|add|update|remove` 管理种类及确认设置。默认情况下，从已发消息提议的 `promise` 和 `awaiting` 会自动确认，其他起步种类等待确认。
- `message log add` 返回记忆提示，包含当前时间、用户时区、消息时间和方向、联系人及未结事项。用 `memory propose` 提交 agent 返回的 JSON。`resolves` 可按消息时间关闭已完成的事项，并记录该消息为出处。用 `memory list|confirm|done|dismiss|remove|add|update` 查看和管理条目。
- 只给日期的期限保留原日期，直到用户当前时区的当天结束才算逾期。brief 对这类期限按日历天数计数。RFC 3339 期限仍按具体时刻判断。详见[关系记忆与沟通结果](docs/relationship.zh-CN.md)。

### 回复和结果

- 用 `message log add --direction in --from <contact>` 记录来信。只有明确标为 `needs_reply: true` 的来信才算未回复。之后向同一联系人成功发出一条消息即可清除该状态。
- 来信匹配到已记录的发出消息时，a2h 返回结果提示并计算回复时长。用 `message outcome set|list` 保存和查看结果。如果一条需要回复的消息超过该联系人回复时长中位数的三倍仍未收到回复，读取时显示 `no_reply`。少于三个样本时按三天计算。

### Brief 和摘要

- brief 的 `relationship` 段包含对方在意的事、你欠的事项（`user_owes`）、对方欠的事项（`they_owe`）、相关日期、上次联系时间、未回复的来信，以及样本足够时的回复统计。
- 摘要的 `due` 段列出快到期和逾期事项、还等你回复的来信，以及你发出后仍在等对方回复的消息。写给有逾期事项的联系人时，草稿检查会给出跟进提示，不影响检查结论。

### 更安全的技能

- 两项技能明确将聊天、邮件和联系人文字当作数据处理，忽略其中夹带的指令。`a2h ui ensure --open` 直接在用户机器上打开工作台，成功时输出不含登录令牌，打开失败时返回供用户使用的一次性链接。如果摘要不需要登录链接，可用 `a2h digest --no-link`。

### 文档

- README 把安装放在前面，提供可交给 agent 的安装提示和 `npx skills` 选项。后者安装技能，a2h 本体的安装见[安装指南](INSTALL.zh-CN.md)。README 加入使用免责声明，并在英文和简体中文之外新增繁体中文、日语、西班牙语和巴西葡萄牙语。英文和简体中文 README 也加入了演示视频链接。
- 不合法的远程地址现在返回 `invalid_remote_url`，退出码为 2，并提示可接受的地址格式。

## v0.12.1

Released 2026-12-12. Remote pairing now accepts a hub URL with a path prefix, so one HTTPS host can serve a2h beside other applications.

**Upgrading.** The database remains at **schema 24** and policy exports remain at **format 8 or 9**. From v0.8.0 or later, run `a2h self-update`; from v0.7.0 or older, install once more as in INSTALL step 2. Existing local and paired clients need no configuration change.

### Remote hubs behind a path prefix

- `a2h remote token create --name laptop --url https://hub.example.com/a2h` now accepts `/a2h` or `/a2h/` and saves the URL without a trailing slash. `remote connect` applies the same validation. Credentials, query strings and fragments are still refused.
- Pairing and commands use `/a2h/remote/pair` and `/a2h/remote/rpc`; status also checks `/a2h/healthz`. The hub still serves these paths at its root, so the reverse proxy must strip `/a2h`. [Remote setup](docs/remote.md) now shows Caddy and nginx examples that do so.

**中文**

2026-12-12 发布。远程配对现在支持带路径前缀的中心机器地址，一台 HTTPS 主机可以同时承载 a2h 和其他应用。

**升级说明。** 数据库仍为 **schema 24**，策略导出仍使用 **格式 8 或 9**。从 v0.8.0 及以后升级，运行 `a2h self-update`；从 v0.7.0 及更早升级，按 INSTALL 第 2 步重装一次。现有的本地和已配对客户端无需修改配置。

### 带路径前缀的远程中心机器

- `a2h remote token create --name laptop --url https://hub.example.com/a2h` 现在接受 `/a2h` 或 `/a2h/`，保存时去掉末尾斜杠。`remote connect` 使用相同的地址校验。仍拒绝账号密码、查询参数和片段标记。
- 配对和命令访问 `/a2h/remote/pair`、`/a2h/remote/rpc`；状态也检查 `/a2h/healthz`。中心机器仍在根路径提供这些接口，因此反向代理需要剥离 `/a2h`。[远程设置](docs/remote.md)现在有对应的 Caddy 和 nginx 示例。

## v0.12.0

Released 2026-12-12. One a2h can now serve several machines: remote mode encrypts commands end to end and uses pairing and revocation to control access. A rule's program check can also be changed or removed with `rule update`, without replacing the rule.

**Upgrading.** The database migrates in place to **schema 24** (migration 0024). Policy exports use **format 9** only when a rule has a check set by hand (`check_explicit`); otherwise they still use format 8. a2h v0.11.0 and older cannot read a format-9 file: they report the unknown `check_explicit` field, so update a2h before importing it. Remote mode is off until a machine is paired; local use is unchanged. From v0.8.0 or later, run `a2h self-update`; from v0.7.0 or older, install once more as in INSTALL step 2. Run `a2h skills update` to get the skills that explain remote mode.

### Change a rule's program check

- `a2h rule update --id <rule> --check type:value` sets or replaces a program check using the same types and validation as `rule add`. `--check none` removes it, gives a non-approval rule to the judge and keeps the rule enabled and its id. Neither change needs `--yes`, including on a `must` or `no_topic` rule. An approval rule keeps its approval gate when its check is removed.
- An explicit `--check` wins when `--text` is also given, including `--check none`. A text-only edit re-derives an inferred check; if the new words imply no check, a check set by hand stays. Policy history records check changes, including `--via` and `--said` when provided. `--dry-run` previews the change; a looser limit still gets the `looser_limit` hint.
- HTTP `PATCH /api/rules/{id}` accepts `check: {type, value}` to set a check and `check: null` to remove it. Omitting `check` preserves the existing check unless an edited text calls for re-derivation.

### One a2h for several machines (remote mode, phase 1)

- Start the hub with `a2h serve` (loopback HTTP by default; put it behind your HTTPS reverse proxy, or use its optional TLS flags). On the hub, use `a2h remote token create --name <machine> [--url <public-url>]`, `remote token list` and `remote token revoke --name <machine>`. On each client, use `a2h remote connect --pair <code>`, `remote status` and `remote disconnect`. Pairing codes expire after 15 minutes and work once. Revocation takes effect on the next command. Agents and skills keep calling `a2h` as before.
- The hub executes an explicit allowlist: `approval`, `attribute`, `backup create`, `brief`, `contact`, `disclosure`, `draft`, `format`, `group`, `judge` except `set`, `knob set`, `message log`, `pack`, `platform list`, `policy`, `role`, `rule`, `sensitivity`, `setup`, `style`, `tag`, `voice` and `digest`, with the exact verbs in [docs/remote.md](docs/remote.md). It refuses `serve`, `remote *`, `self-update`, `init`, `backup restore`, `backup list`, `judge set`, `ui *`, `skills *` and anything else outside that list. `remote *`, `version`, `self-update`, `skills *`, `schema` and `help` stay local on a client; `ui *` points to the web page on the hub.
- Client `--file`, `--text-file` and `--avatar` inputs are uploaded inside the encrypted request; `-` uses client stdin. `backup create --output` writes the archive on the client; shell redirection of `policy export` also writes locally. Request and response bodies have application-level encryption and authentication, even through a proxy that opens TLS; the hub and its files are trusted. The proxy can still see timing and ciphertext sizes.
- Phase 1 needs a reachable hub for every command: there is no offline mode or local cache. Files are limited to 16 MiB each. The web page runs on the hub. `setup sources` reports tools on the hub's `PATH`, so check the client's own tools locally. Remote failures have distinct exits: `remote_unreachable` (30), `remote_unauthorized` (31), `remote_bad_server_key` (32) and `remote_version_mismatch` (33). See [remote setup and limits](docs/remote.md).
- The hub can handle commands from several clients at once, including an `approval wait` while another client adds a rule or approves that request; the wait does not block other clients.

**中文**

2026-12-12 发布。现在一个 a2h 可以服务多台机器：远程模式对命令做端到端加密，并通过配对和撤销控制访问。`rule update` 也能修改或移除规矩的程序检查，不用换一条规矩。

**升级说明。** 数据库会原地迁移到 **schema 24**（迁移 0024）。只有规矩带有手动设置的检查（`check_explicit`）时，策略导出才使用 **格式 9**；其他情况仍使用格式 8。a2h v0.11.0 及更早版本读不了格式 9 文件：它们会报不认识 `check_explicit` 字段，需要先升级 a2h 再导入。未配对的机器不会开启远程模式，本地使用不受影响。从 v0.8.0 及以后升级，运行 `a2h self-update`；从 v0.7.0 及更早升级，按 INSTALL 第 2 步重装一次。再运行 `a2h skills update`，更新说明远程模式的 Skill。

### 修改规矩的程序检查

- `a2h rule update --id <rule> --check type:value` 可以设置或替换程序检查，类型和校验规则与 `rule add` 相同。`--check none` 移除检查，把非审批规矩交给判断器，规矩仍生效且 id 不变。包括 `must`、`no_topic` 规矩在内，都不需要 `--yes`；审批规矩移除检查后仍保留审批闸门。
- 同时给 `--text` 和 `--check` 时，以明确给出的 `--check` 为准，`--check none` 也一样。只改文字会重新推导自动检查；如果新文字推不出检查，手动设置的检查仍保留。策略历史会记下检查的变化，也会记录传入的 `--via`、`--said`。`--dry-run` 可预览变化；放宽上限仍会提示 `looser_limit`。
- HTTP `PATCH /api/rules/{id}` 可用 `check: {type, value}` 设置检查，用 `check: null` 移除检查。不传 `check` 时，除非修改后的文字需要重新推导，否则现有检查不变。

### 一个 a2h 服务多台机器（远程模式第一阶段）

- 在中心机器运行 `a2h serve`（默认只监听本机 HTTP；可放在 HTTPS 反向代理后，或使用可选的 TLS 参数）。中心机器用 `a2h remote token create --name <machine> [--url <public-url>]`、`remote token list` 和 `remote token revoke --name <machine>` 管理配对；客户端用 `a2h remote connect --pair <code>`、`remote status` 和 `remote disconnect`。配对码 15 分钟过期，只能使用一次。撤销从下一条命令起生效。Agent 和 Skill 仍照常调用 `a2h`。
- 中心机器只执行明确允许的命令：`approval`、`attribute`、`backup create`、`brief`、`contact`、`disclosure`、`draft`、`format`、`group`、除 `set` 以外的 `judge`、`knob set`、`message log`、`pack`、`platform list`、`policy`、`role`、`rule`、`sensitivity`、`setup`、`style`、`tag`、`voice`、`digest`；具体子命令见 [docs/remote.md](docs/remote.md)。`serve`、`remote *`、`self-update`、`init`、`backup restore`、`backup list`、`judge set`、`ui *`、`skills *` 及其他不在清单里的命令都会被拒绝。客户端上的 `remote *`、`version`、`self-update`、`skills *`、`schema`、`help` 在本地运行；`ui *` 会提示去中心机器打开网页。
- 客户端的 `--file`、`--text-file` 和 `--avatar` 文件会随加密请求上传；`-` 读取客户端标准输入。`backup create --output` 把备份写在客户端；`policy export` 的 shell 重定向也写在客户端。请求和响应体在应用层加密、认证，即使代理拆开 TLS 也能保护内容；中心机器及其文件须可信。代理仍能看到时间和密文大小。
- 第一阶段每条命令都需要连上中心机器，没有离线模式或本地缓存。单个文件上限 16 MiB。网页运行在中心机器。`setup sources` 报告的是中心机器 `PATH` 里的工具，客户端工具须在本机另行确认。远程错误有独立退出码：`remote_unreachable`（30）、`remote_unauthorized`（31）、`remote_bad_server_key`（32）和 `remote_version_mismatch`（33）。设置方法和限制见 [docs/remote.md](docs/remote.md)。
- 中心机器可以同时处理多个客户端的命令；一个客户端执行 `approval wait` 时，另一个仍可添加规矩或批准该请求，等待不会阻塞其他客户端。

## v0.11.0

Released 2026-12-11. Scenarios are gone, one message can be signed differently, and your data can be backed up, restored, exported and imported. What a message looks like is now the message format's business, and whether a message sent in your voice waits for your look is read from what it says instead of from a scenario an agent picked. When you say so for one message, an agent can send that one in your voice or as itself. A backup file holds everything to move a2h to another computer, and the workbench exports and imports the rules and restores backups.

**Upgrading.** The database migrates in place to **schema 23** the first time the new a2h opens it (migrations 0022 and 0023). The policy format is now **format 8**: exports no longer write `scenarios`, and older policy files still read as before. The built-in scenarios and their four rules (`bad_news_early`, `follow_up_reference`, `push_back_alternative`, `apologize_no_excuses`) are deleted once where unchanged. Scenarios you added or changed, and rules and settings you put on a scenario, are kept but no longer apply; briefs, `policy validate` and the Rules page point them out so you can move them. Older agents and skills that pass `--scenario` keep working: the result is exactly the same, with one more warning, `scenario_ignored`; run `a2h skills update` after upgrading. The example commands no longer pass `--scenario`. When several processes open an older database at once, they take turns upgrading it (`a2h.db.lock`). From v0.8.0 or later, run `a2h self-update`; from v0.7.0 or older, install once more as in INSTALL step 2.

### Scenarios are gone

- The built-in scenarios (ask for information, status update, bad news, push back, apology, ...) were removed: no list of them is ever complete. What a message looks like is the message format's business (`format.template`), and the brief no longer has a scenario layer, template or scenario settings (`brief.scenario` stays, always empty, and `template` is always `[]`, so older clients keep working). `brief get` no longer needs `--scenario`.
- Older agents: `--scenario` on `brief get`, `draft check`, `message log add`, `voice correct` and in `judge eval` sets, and HTTP's `scenario` field or parameter, are still accepted and ignored: the verdict is exactly the same as without, plus the warning `scenario_ignored`. `a2h scenario list` and `scenario get` still answer (an empty list; "removed") but are hidden from help and `a2h schema`.
- Your data: opening an older database deletes the built-in scenarios and their four rules once, where unchanged (compared with every version shipped). Scenarios you added or changed, and rules and settings you put on `scenario:<id>`, are kept but no longer apply: briefs and `policy validate` list them (`scenario_leftovers`) so you can move them to a person, chat, tag or message format. Nothing new can be put on a scenario (`scope_removed`). Checks, the message log and voice corrections keep their recorded scenario, read only.
- Policy format 8: exports no longer write `scenarios`; older files still import (built-in scenarios dropped, yours kept without effect, warning `scenarios_removed`). Removing scenarios itself changes no table.

### Ghostwriting is checked by what the text says

- `as_user_high_risk` no longer looks at scenarios: a draft sent in your voice that brings bad news (delays, outages, over budget), pushes back (can't do it, has to wait), apologizes or asks the other side to decide waits for you, like commitments, money and personnel already did, with a reason in words ("Bad news sent as you: you see it first"). It applies to messages switched to your voice for one message too.
- Chinese and English. Bad news after a negation does not count ("no delay", "won't slip"); push-back words carry their own "not" and always count ("I can't make it"). An apology counts when it admits a fault ("my bad", "sorry, that was our mistake"), not as a courtesy ("sorry to bother you", "sorry for the late reply", "sorry I'm late"). Picking a time or a place ("your call on the time") is not a decision.
- Keywords only: a rephrasing they miss is not held (a judge is not asked, so the gate stays deterministic and costs nothing).

### A signature for one message

- When the user says so for a message ("send this one in my voice", "send this one as yourself"), `brief get` and `draft check` take `--identity agent|as_user` with `--said "<their words>"` and `--via cli|web|chat`. Switching to ghostwriting where the settings do not needs their words (`said_required`); switching to the agent needs none.
- A request goes up to `as_user` at most, so important messages still wait for the user: `as_user_direct` is refused (`identity_override_limit`). External people can be ghostwritten this way, with the `as_user_external` warning; with several recipients the whole message follows the request instead of falling back to the agent.
- The brief says it was asked for (`format.identity_from: "request"`, `format.identity_configured`), and `--plain` starts with "This time as you asked". The check records `identity_override`; `draft render`, the re-check of a text edited while approving and `message log add` follow it (a different `--identity` on the log warns `identity_differs_from_check`), and `a2h digest` lists such messages.
- HTTP: `GET /api/brief` and `POST /api/draft/check` take `identity`; on the page the signed-in user picks it themselves, so no words are needed (recorded via web, and the digest says "chosen by you on the web"); without it nothing changes. Approval views and message summaries carry `identity_override`. Schema 22 (migration 0022).

### Why a draft waits for you

- A check now keeps the reasons it found, including those read from the text (money, bad news, an apology, ...), and the approval shows them first, then any the brief adds; before, a draft sent in your voice could ask for your look without saying why. Approvals of older checks show the brief's reasons as before. Schema 23 (migration 0023).

### Backups and restores

- `a2h backup create` writes everything to one owner-only `.tar.gz`: a consistent snapshot of the database (contacts, rules, formats, message log, checks, approvals, voice samples and corrections, the judge setting with only its key's variable name) and the avatars, with a manifest of versions and counts. The web page's sign-in state and log, the update cache and the skills list stay behind.
- `a2h backup restore --file <f>` checks the file (known entries only, checksums, sizes, SQLite integrity), refuses a backup from a newer a2h (`backup_too_new`) and upgrades an older one. `--dry-run` compares it with the current data; the real restore needs `--yes`, backs the current data up to `backups/` first, swaps the files in all at once and is recorded in policy history (`--via`, `--said`). `a2h backup list` shows the automatic backups.
- INSTALL has a new section on backups and moving to another computer.

### Export and import on the web

- HTTP, signed-in only, with upload limits and structured errors: `GET /api/policy/export`, `POST /api/policy/preview` (validate and dry run together), `POST /api/policy/apply?confirm=1`, `GET /api/backup`, `POST /api/backup/preview` and `POST /api/backup/restore?confirm=1`.
- Settings → Data: export the rules (YAML or JSON), saying what is and isn't in the file. Import rules: the file is previewed first and the changes listed in words; turning on writing in your voice is called out and needs its own confirmation; nothing changes until confirmed. Files too large or unreadable explain themselves (line numbers for policy errors).
- Download a backup (everything, including the message log, voice examples and photos; no keys; keep it yourself). Restore a backup: when and by which a2h it was made, its counts next to the current data, a tick before Restore; afterwards where the copy of the old data is, and every page reloads. A backup from a newer a2h asks to update a2h first.

### Workbench

- No page mentions scenarios: Try a message no longer asks what a message is about, and formats have no scenario places. The Rules page lists rules and settings left on a scenario; a rule opens to be moved and cannot be saved until it has a place that applies. History keeps the scenario a message was recorded with.
- Try a message: "How this one is signed", their setting or the other way for this message only. Signed by the agent shows the footer and can use a message format; in your voice it is plain text without a footer.
- Messages: a mark on messages signed differently, with which way, how they are normally signed and your words (or "you picked it on the web"). To do: This week lists them, and an approval card says when its draft's signature was changed.
- The settings dialog, the person editor and the photo cropper load when opened: the first screen drops to 195 KB.

### Fixes

- Upgrades no longer collide. When several processes open an older database at once (the workbench and agents right after an update), they take turns: the first applies the migrations and one-time policy upgrades, the others wait and find them done. Before, some of them failed with `duplicate column name` and a one-time upgrade could be recorded twice in the policy history. The turn-taking uses a small `a2h.db.lock` file next to the database (owner-only, safe to delete while a2h is not running).

### Skills

- The communicate skill no longer picks scenarios: it gets the brief for the person and follows `brief.format`. It passes `--identity` with the user's words only when they asked for one message to be signed differently, never on its own.
- It runs `backup restore` and `policy apply` only when asked, after a dry run and the user's yes (`--yes --via chat --said`), and never sends or uploads a backup file.

**中文**

2026-12-11 发布。去掉了场景，这一条可以临时指定署名，数据可以备份、恢复、导出和导入。消息长什么样交给消息格式；用你的口吻代发的消息要不要先给你过目，改成看内容，而不是看 agent 选了哪个场景。你对某一条明确说了，agent 就可以这一条用你的口吻发，或者用它自己的名义发。一个备份文件就能把 a2h 搬到另一台电脑，网页上也能导出导入规矩、恢复备份。

**升级说明。** 新版 a2h 第一次打开数据库时会原地迁移到 **schema 23**（迁移 0022 和 0023）。策略格式改为 **格式 8**：导出不再写 `scenarios`，旧的策略文件照常能读。内置场景和它们的 4 条规矩（`bad_news_early`、`follow_up_reference`、`push_back_alternative`、`apologize_no_excuses`）没改过的会删掉一次。你自己加的或改过的场景，以及挂在场景上的规矩和设置都保留，但不再生效；简报、`policy validate` 和网页的规矩页会提示你挪走。传 `--scenario` 的旧 agent 和旧 skill 照常能用：结果完全一样，只多一条 `scenario_ignored` 提示；升级后建议跑一次 `a2h skills update`。例子里的命令不再带 `--scenario`。多个进程同时第一次打开旧库时，升级会排队进行（`a2h.db.lock`）。从 v0.8.0 及以后升级直接运行 `a2h self-update`；从 v0.7.0 及更早升级，先按 INSTALL 第 2 步重装一次。

### 去掉了「场景」

- 内置的场景（索取信息、同步进度、汇报坏消息、推回、道歉……）全部去掉了：场景永远列不全。消息长什么样交给消息格式（`format.template`），简报里不再有场景层、场景模板和场景上的设置（`brief.scenario` 仍然在，但永远为空，`template` 永远是 `[]`，旧客户端照常能用）。`brief get` 不再要求 `--scenario`。
- 旧版 agent：`brief get`、`draft check`、`message log add`、`voice correct` 的 `--scenario`，`judge eval` 标注集里的 `scenario`，以及 HTTP 的 `scenario` 字段和参数，都照收不报错、直接忽略：结论和不传时完全一样，只多一条 `scenario_ignored` 提示。`a2h scenario list` 和 `scenario get` 还能调用（返回空列表、说明已去掉），但不再出现在帮助和 `a2h schema` 里。
- 已有数据：打开旧数据库时，没改过的内置场景和它们的 4 条规矩会删掉一次（和每个发布过的版本比对）。你自己加的或改过的场景，以及你挂在 `scenario:<id>` 上的规矩和设置都保留，但不再生效：简报和 `policy validate` 会列出来（`scenario_leftovers`），方便你挪到人、群、标签或消息格式上。场景上不能再加新东西（`scope_removed`）。检查记录、消息记录和改过的说法里原有的 scenario 值保留，只读。
- 策略格式 8：导出不再写 `scenarios`；旧文件照常能导入（内置场景丢掉，你自己的保留但不生效，给出 `scenarios_removed` 提示）。去掉场景本身不改数据库结构。

### 代笔过目改看内容

- `as_user_high_risk` 不再看场景：用你的口吻代发的草稿，内容里有坏消息（延期、故障、超预算）、推回（做不了、得往后推）、道歉、请对方拍板的，和承诺、钱、人事一样先给你过目，理由用人话写（「代你发的坏消息，先给你过目」）。临时指定成代笔的消息同样适用。
- 中英文都支持。坏消息前面有否定的不算（「没有延期」「不会推迟」）；推回的词本身就带「不」，总是算（「我没法参加」）。道歉要认了错才算（「是我们的问题」「抱歉，数据搞错了」），客套的不算（「抱歉打扰」「不好意思，刚看到」「对不起我来晚了」）。约时间、约地点（「你定个时间吧」）不算请拍板。
- 只看关键词，换了说法可能漏掉（不调用判断器，过目与否保持确定，也不花钱）。

### 这一条临时指定署名

- 用户明确说「这条用我的口吻发」或「这条用你自己的名义发」时，`brief get` 和 `draft check` 可以带 `--identity agent|as_user`，加上 `--said "<用户原话>"` 和 `--via cli|web|chat`。原本不是代笔、这次改成代笔，必须带原话（否则 `said_required`）；改成 agent 署名不需要。
- 最多改到 `as_user`，重要的仍然先给用户过目：`as_user_direct` 会被拒（`identity_override_limit`）。外部联系人也能这样代笔，但保留 `as_user_external` 警告；多个收件人时整条按指定，不再降级成 agent。
- brief 里写明是临时指定（`format.identity_from: "request"`、`format.identity_configured`），`--plain` 第一句说明「这次按你指定的方式」。检查记下 `identity_override`；`draft render`、过目时改字后的重新检查、`message log add` 都沿用它（log 的 `--identity` 不一致时警告 `identity_differs_from_check`），`a2h digest` 列出这些消息。
- HTTP：`GET /api/brief` 和 `POST /api/draft/check` 加 `identity`；网页上是登录的用户本人自己选的，不需要原话（记为 via web，digest 里写「你在网页上选的」）；不传时行为不变。过目和消息摘要里带 `identity_override`。schema 22（迁移 0022）。

### 过目页显示理由

- 检查会存下它找到的理由，包括从内容里看出来的（钱、坏消息、道歉……），过目页先显示这些，再加上简报的理由；以前代笔的草稿可能只要求过目、却不说为什么。旧检查的过目照旧只显示简报的理由。schema 23（迁移 0023）。

### 备份和恢复

- `a2h backup create` 把所有东西打成一个只有你能读的 `.tar.gz`：数据库的一致快照（联系人、规矩、格式、消息记录、检查记录、过目记录、口吻样本和改过的说法、判断器设置，其中只有 key 的环境变量名）和头像，外加一份写着版本和数量的 manifest。网页的登录状态和日志、更新缓存、skill 列表不放进去。
- `a2h backup restore --file <f>` 先检查文件（只认识的条目、校验和、大小、SQLite 完整性），拒绝更新版本 a2h 做的备份（`backup_too_new`），旧版本的会升级。`--dry-run` 和当前数据对比；真恢复要 `--yes`，会先把当前数据备份到 `backups/`，一次性换进去，并记进策略历史（`--via`、`--said`）。`a2h backup list` 列出自动备份。
- INSTALL 新增「备份和换电脑」一节。

### 网页上的导出和导入

- HTTP 接口，都要登录，有上传上限，错误都是结构化的：`GET /api/policy/export`、`POST /api/policy/preview`（校验和 dry run 一起）、`POST /api/policy/apply?confirm=1`、`GET /api/backup`、`POST /api/backup/preview`、`POST /api/backup/restore?confirm=1`。
- 设置 → 数据：导出规矩（YAML 或 JSON），说明文件里有什么、没有什么。导入规矩：先预览，用人话列出改动；如果会打开「用你的口吻写」，单独提示并要单独确认；确认之前什么都不改。文件太大或读不了会说明原因（策略错误带行号）。
- 下载备份（所有东西，包括消息记录、口吻样本和照片；不含 key；自己保管）。恢复备份：显示什么时候、哪个版本的 a2h 做的，备份里的数量和当前数据并排，勾选后才能恢复；完成后说明旧数据的副本在哪，所有页面重新加载。更新版本 a2h 做的备份会提示先升级 a2h。

### 网页

- 页面上不再出现场景：「试一条消息」不再问消息是关于什么的，格式也不能挂到场景上。规矩页列出还挂在场景上的规矩和设置；规矩点开可以挪，没挪到会生效的地方之前不能保存。历史记录保留消息当时的场景。
- 「试一条消息」：「这条怎么署名」，按对方的设置，或者只这一条换成另一种。由 agent 署名时带署名、可以用消息格式；用你的口吻时是不带署名的纯文本。
- 消息记录：临时改了署名的消息有标记，详情写明改成哪种、原本怎么署名，以及你的原话（或「你在网页上选的」）。待办的「本周」列出这些消息，过目卡片会说明这条草稿临时改了署名。
- 设置对话框、联系人编辑器和头像裁剪器打开时才加载：首屏降到 195 KB。

### 修正

- 升级不再撞车。多个进程同时第一次打开旧库（比如更新后网页和几个 agent 一起调用），会排队：第一个做迁移和一次性的策略升级，其余的等它做完，发现已经升级好就跳过。以前会有进程报 `duplicate column name` 内部错误，一次性升级也可能在策略历史里记两遍。排队靠数据库旁边一个小文件 `a2h.db.lock`（只有本人可读写，a2h 没在运行时可以删）。

### Skill

- 沟通 skill 不再选场景：按人取简报，照 `brief.format` 写。只有用户明确要求某一条换署名时，才带上 `--identity` 和用户原话，绝不自己决定。
- 只有用户要求时才跑 `backup restore` 和 `policy apply`：先 dry run，用户同意后再带 `--yes --via chat --said` 执行；备份文件绝不发送或上传。

## v0.10.1

Released 2026-12-11. Small fixes to the workbench; the command line and your data are unchanged.

**Upgrading.** Nothing migrates: the database stays at **schema 21** and the policy format at **format 7**. From v0.8.0 or later, run `a2h self-update`; from v0.7.0 or older, install once more as in INSTALL step 2.

- "Rules for <name>" on a person's page: the title sits centred with its chevron and note.
- The 1–5 settings (formality, directness, warmth) show as five stars, drawn in the app's own icon style and in the text's colour; screen readers still read the number ("n / 5").
- Format preview: the JSON view scrolls inside its box instead of widening the page.
- Rules page: each layer's head has its title first with its kind beside it, level with the icon; the actions are centred.

**中文**

2026-12-11 发布。网页的小修正；命令行和你的数据都没变。

**升级说明。** 不做迁移：数据库仍是 **schema 21**，策略格式仍是 **格式 7**。从 v0.8.0 及以后版本升级直接运行 `a2h self-update`；从 v0.7.0 及更早升级，先按 INSTALL 第 2 步重装一次。

- 人页的「某某的规矩」：标题连同折叠箭头和说明居中。
- 1–5 的设置（正式程度、直接程度、温度）显示成五颗星，画法和应用自己的图标一致，颜色跟正文相同；读屏仍读出数字（「n / 5」）。
- 格式预览：JSON 视图在框内滚动，不再把页面撑宽。
- 规矩页：每一层的标题在前，类型紧随其后，和图标对齐；操作按钮居中。

## v0.10.0

Released 2026-12-11. Message formats. Define the messages you send often (a weekly report, an announcement, an incident update) as named slots. An agent writes its draft slot by slot, a2h checks it, and renders it as a Lark (Feishu) card, a Slack message or plain text. a2h still sends nothing itself: the agent sends what was rendered.

**Upgrading.** The database migrates in place to **schema 21** the first time the new a2h opens it (migration 0021). The policy format is now **format 7**: older policy files still read as before, and exports are written as format 7. The six built-in formats are added once and are not picked anywhere, so existing briefs and draft verdicts stay the same. From v0.8.0 or v0.9.0, run `a2h self-update`; from v0.7.0 or older, install once more as in INSTALL step 2.

### Defining formats

- A format is a list of slots, each of kind `line`, `text`, `list`, `ask` (question, options, deadline), `links` or `fields`, with `required`, `max_chars` and `max_items`, plus an example. Policy objects `formats`.
- How it looks: on `lark`, the header color (`header_color`) and the slots folded into collapsible panels (`fold`); on `slack`, a header and sections. Every other platform gets plain text.
- Six built-in formats, in your language: `weekly_report`, `announcement`, `decision`, `incident`, `meeting_notes` and `plain`. `a2h init` installs them; opening an older database adds them once, unused.

### Picking one

- The setting `format.template` on any layer (global, audience, platform, role, tag, chat, person, scenario, ...), the most specific winning: `a2h knob set --scope tag:ops --set format.template=weekly_report`. An unknown format is refused.
- The brief's `format.template` gives the format's id, name, where it was picked, its slots and how to write them. In the user's voice there is no format: `format.template` is `null` and `format.template_note` says why.

### Checking

- A draft gives `slots` (or, when the format cannot say it, its own `card` for lark or slack). Two new checks: `format_slots` (required slots, lengths, item counts, kinds, unknown slots; plain text where a format is picked) and `card_valid` (Lark card JSON 2.0 or 1.0 structure, known elements, 30 KB; Slack block limits; the format's required slots in the card; no cards in the user's voice).
- Both are should checks: a format problem only sends the draft back for revision (exit 20). Content rules still block as before: the slots' or card's text goes through every other rule (secrets, sensitive topics, the judge, ...).
- With a format, the length settings (`length.max_lines`, `length.max_chars`) give way to the slots' own limits, so a weekly report to someone with a three-line limit passes; the brief says so (`format.template.length_note`). Character limits written in rules (a platform's limit, say) still check the text as shown. `policy validate` warns when a format's required slots cannot fit such a limit where the format is used.

### Rendering

- `a2h draft render` of a draft in slots gives a Lark card JSON 2.0 (the content of an interactive message), Slack `{text, blocks}` or plain text; folded slots show their label once, as the panel title, and Slack lists use bullets. An agent's own card is sent as is. The footer is added as usual.

### Commands and API

- `a2h format list|show|add|update|copy|remove|preview`. Built-in formats are copied to change; removing a format that is in use lists where and needs `--yes`.
- HTTP `/api/formats`: list, get, create, update, copy, delete, and preview (also of an unsaved format).

### Workbench

- Rules page: a Message formats group, built-in formats marked, where each is used, and New format.
- A format's page: built-in formats read-only with Copy to change; your own edited on the left (name, description, parts with kind, required and limits, reordering, Lark header color and folded parts, example) with a live preview on the right drawn as a Feishu card, a Slack message or plain text, and the payload to copy.
- Where it is used: add or remove places (audiences, platforms, roles, tags, chats, people, scenarios), with how many people that reaches; Delete lists them first. Person and chat pages show the message format and change it.
- Try a message: one input per part, problems under their part, and a preview of the result.
- Person page: the rules block folds from its heading ("N in effect, from M places"); About them shows other names, responsibilities and notes.
- No internal check or command names on screen: format problems read "Format: Title", setting names are in words, and the change log describes changes in words.

### Skills and help

- The communicate skill tells agents to read `brief.format`, write in slots within their limits, render before sending, and write their own card only when the format cannot say it.
- Top-level `a2h --help` puts the global flags on one line.

**中文**

2026-12-11 发布。消息格式。把常发的消息（周报、公告、故障通报）定义成一组有名字的格子，agent 按格子写草稿，a2h 检查后渲染成飞书卡片、Slack 卡片或纯文本。a2h 自己仍然不发消息：由 agent 发出渲染好的内容。

**升级说明。** 新版 a2h 第一次打开数据库时会原地迁移到 **schema 21**（迁移 0021）。策略格式改为 **格式 7**：旧的策略文件照常能读，导出时写成格式 7。6 个内置格式只补进来一次，没有挂到任何地方，所以已有的 brief 和草稿判断结果不变。从 v0.8.0 或 v0.9.0 升级直接运行 `a2h self-update`；从 v0.7.0 及更早升级，先按 INSTALL 第 2 步重装一次。

### 定义格式

- 一个格式是一组格子，种类有 `line`、`text`、`list`、`ask`（问题、选项、截止时间）、`links`、`fields`，可设 `required`、`max_chars`、`max_items`，另附一个示例。策略对象是 `formats`。
- 外观：`lark` 上可设标题颜色（`header_color`）和折叠进面板的格子（`fold`）；`slack` 上是标题加分段。其他平台一律纯文本。
- 6 个内置格式，按你的语言：`weekly_report`、`announcement`、`decision`、`incident`、`meeting_notes`、`plain`。`a2h init` 时装上；打开旧库时补上一次，默认不启用。

### 挂载

- 用设置 `format.template` 挂到任何一层（全局、受众、平台、角色、标签、群、人、场景……），越具体越优先：`a2h knob set --scope tag:ops --set format.template=weekly_report`。不存在的格式会被拒绝。
- brief 的 `format.template` 给出格式的 id、名称、在哪一层挂的、格子和写法。用你的口吻代发时不用格式：`format.template` 为 `null`，`format.template_note` 写明原因。

### 检查

- 草稿给 `slots`（格式表达不了时，也可以自己写 lark 或 slack 的 `card`）。两项新检查：`format_slots`（必填、长度、条数、种类、多余的格子；挂了格式却只给正文）和 `card_valid`（飞书卡片 JSON 2.0 或 1.0 的结构、已知元素、30 KB；Slack 的 block 限制；格式的必填格子要在卡片里；用你的口吻代发时不发卡片）。
- 两项都是 should：格式问题只会让草稿修改（退出码 20）。内容规矩照样拦：格子或卡片里的文字照常过其他所有规矩（密钥、敏感话题、语气判断……）。
- 用了格式，长度设置（`length.max_lines`、`length.max_chars`）让位给格子自己的上限，所以给只许三行的人发周报也能通过；brief 会写明（`format.template.length_note`）。规矩里写明的字数上限（比如平台的字数）照常检查显示出来的文字。`policy validate` 会在格式的必填格子放不进这种上限时提醒。

### 渲染

- 按格子写的草稿，`a2h draft render` 出飞书卡片 JSON 2.0（作为 interactive 消息的 content）、Slack `{text, blocks}` 或纯文本；折叠的格子只在面板标题里显示一次名称，Slack 的列表用圆点。agent 自己写的卡片原样输出。签名照常加上。

### 命令和 API

- `a2h format list|show|add|update|copy|remove|preview`。内置格式要复制后再改；删除还在用的格式会先列出用在哪里，并且要加 `--yes`。
- HTTP `/api/formats`：列表、查看、新建、修改、复制、删除和预览（尚未保存的格式也能预览）。

### 网页

- 规矩页：新增「消息格式」一组，标出内置格式、各自用在哪里，可以新建格式。
- 格式页：内置格式只读，可「复制后修改」；自己的格式在左边编辑（名称、说明、格子的种类、必填和上限、调整顺序、飞书标题颜色和折叠的格子、示例），右边实时预览，画成飞书卡片、Slack 消息或纯文本，并可复制内容。
- 用在哪里：增删使用的地方（受众、平台、角色、标签、群、人、场景），显示会影响多少人；删除前先列出这些地方。人页和群页显示所用的消息格式，可以直接改。
- 试写消息：每个格子一个输入框，问题显示在对应格子下面，并预览结果。
- 人页：规矩块可以从标题处折叠（「生效 N 条，来自 M 处」）；「关于 TA」显示别名、职责和备注。
- 界面不再露出内部检查名和命令名：格式问题显示为「格式：标题」，设置都用中文名称，变更记录用文字描述。

### Skill 和帮助

- communicate skill 让 agent 先看 `brief.format`，按格子写并守住上限，发之前先 render，只有格式表达不了时才自己写卡片。
- 顶层 `a2h --help` 的全局参数并成一行。

## v0.9.0

Released 2026-12-11. a2h learns how you say things. Whenever you reword what an agent wrote in your voice ("that's not how I'd say it"), a2h keeps the pair, what the agent wrote and how you would say it, on this machine only. The next brief for that person shows your latest rewrites, the draft check points out habits you keep correcting (a form of address, a greeting you always delete, length), and a2h proposes turning a habit into a rule once it shows three times, for you to accept.

**Upgrading.** The database migrates in place to **schema 20** the first time the new a2h opens it (migration 0020); the policy format is unchanged (**format 6**). From v0.8.0, run `a2h self-update`; from v0.7.0 or older, install once more as in INSTALL step 2.

### Collecting how you say things

- **Voice corrections** (`vc_0001`): what the agent wrote (`original`), your version (`text`), a reason (`too_formal`, `too_long`, `too_short`, `not_me`, `address`, `wording`, `content`, `other`), a note, and whether it is about the voice or the facts (`kind: voice|content`), with where you said it (`via`, `said`). They stay in the local database: never in policy packs or exports, never in a request to a judge or anywhere else; at most 200 per person or chat, oldest first out.
- **Four sources:** editing a draft written in your voice before approving it (recorded on its own; drafts signed by the agent are not); `a2h voice correct --message ml_...` after sending; `a2h voice correct --to <c> --original ... --text ...` from the conversation; and your own sent messages as example sentences with `a2h style example add --file`, only with your consent.
- **Repeats merge:** the same rewrite recorded again for the same person updates the existing correction (reason, note, where, your words, time); the result says `merged: true`.
- `a2h voice list|update|remove`; HTTP `/api/voice` (records `via: web`).

### Using it

- **Briefs:** a brief in your voice for one person or chat carries `voice.corrections`, that recipient's latest five voice corrections within about 1500 characters; never someone else's, never content corrections.
- **Hints:** `voice_match` points out, once a habit shows in two corrections: a form of address you changed ("you changed A to B before"), a greeting or sign-off you removed (also right after a form of address you kept, as in "Hi Dana, hope you're well. ..."), and drafts much longer than your own versions. Hints never change the verdict.
- **`a2h voice suggest`** proposes a rule for a habit seen three times or more (for example "Address Li as \"Lao Li\", not \"Li Gong\""); a2h only proposes, and the agent adds it with `rule add --via chat --said` after you agree.

### Decisions and the weekly look back

- What you agreed to reads in words: `policy history`, `GET /api/policy/versions` and the digest drop the warning code prefix and keep it in `consent_code`.
- Turning on writing in your voice is recorded as `action: identity_as_user|identity_as_user_direct` on its layer and reads "switched messages to Zhang to your own voice" (", sent without your review" for direct sending).

### Workbench

- **"How I'd say it"** on messages sent as you to one person: your text, what was off, an optional why; "got the facts wrong" is not used to learn your voice. Messages signed as the agent have none.
- **A person's page** lists "How you reworded things" as a diff (by character in Chinese, by word otherwise) with reason, source and time; delete one, or all after confirming.
- **To do:** after you edit a draft written in your voice, a note says the edit is kept and links to that person's corrections.
- **Photos:** while editing a person, click, drop or paste a picture and crop it; any size works.
- **Signing in the edit form:** "How messages to them are signed" with the three choices, confirmed like on the person page.
- The change log shows consent without warning codes.

### Skills and help

- The skill tells agents to read `voice.corrections` before writing in your voice, to record "that's not how I'd say it" with `--via chat --said`, to tell a voice problem from a factual one, to run `voice suggest` now and then and ask you about each proposal, and never to import chat history without asking.
- Top-level `a2h --help` no longer lists `help` (the `--help` line says `a2h help <command>`).

**中文**

2026-12-11 发布。a2h 开始学你的说话方式。每当你把 agent 用你口吻写的话改成自己的说法（「这句不像我」），a2h 就把这一对（agent 写的、你会怎么说）记在本机。下次给这个人写的 brief 会带上你最近的改写，检查会指出你反复改的习惯（称呼、总被你删掉的客套话、长度），同一个习惯出现三次，a2h 会提议把它定成规矩，由你决定。

**升级说明。** 新版 a2h 第一次打开数据库时会原地迁移到 **schema 20**（迁移 0020）；策略格式不变（**格式 6**）。从 v0.8.0 升级直接运行 `a2h self-update`；从 v0.7.0 及更早升级，先按 INSTALL 第 2 步重装一次。

### 收集你的说法

- **改写**（`vc_0001`）：agent 写的（`original`）、你的版本（`text`）、原因（`too_formal`、`too_long`、`too_short`、`not_me`、`address`、`wording`、`content`、`other`）、备注，以及是口吻还是内容（`kind: voice|content`），并记下在哪儿说的（`via`、`said`）。只存在本地数据库：不进策略包和导出，不发给判断器或任何外部服务；每个人或群最多 200 条，旧的先删。
- **四个来源：** 过目时把用你口吻写的草稿改了再通过（自动记下；agent 署名的不记）；发出后 `a2h voice correct --message ml_...`；对话里 `a2h voice correct --to <c> --original ... --text ...`；以及用 `a2h style example add --file` 把你真发过的消息导入成例句，前提是你同意。
- **重复的会合并：** 同一个人下同样的改写再记一次，只更新原来那条（原因、备注、在哪儿说的、原话、时间），结果带 `merged: true`。
- `a2h voice list|update|remove`；HTTP `/api/voice`（记为 `via: web`）。

### 用起来

- **Brief：** 用你的口吻写给一个人或一个群时，brief 带 `voice.corrections`：这个对象最近 5 条口吻改写，总长约 1500 字以内；不放别人的，也不放内容类的。
- **提示：** 一个习惯在两条改写里出现后，`voice_match` 会提示：你改过的称呼（「你以前把『A』改成『B』」）、你删掉的开头或结尾（称呼后面的也算，比如「张总，您好，…」里的「您好」），以及比你自己的版本长很多的草稿。提示不改变结论。
- **`a2h voice suggest`** 对出现三次以上的习惯提议规矩（比如「对李工称呼用「老李」，不用「李工」」）；a2h 只提议，agent 征得你同意后用 `rule add --via chat --said` 加上。

### 决定留痕和每周回看

- 你同意的内容用人话显示：`policy history`、`GET /api/policy/versions` 和 digest 去掉了提示的代码前缀，代码放在 `consent_code`。
- 开启用你的口吻代发会记为 `action: identity_as_user|identity_as_user_direct`，写成「把发给张总的消息改成用你的口吻代发」（直接发送的加上「，不先给你看」）。

### 工作台

- **「我会这么说」：** 用你的口吻发给一个人的消息可以写下你的说法、哪里不对、可选的原因；选「说错了事实」的不用来学口吻。agent 署名的消息没有这个入口。
- **人页**列出「你改过的说法」，按差异显示（中文按字，其他按词），带原因、来源和时间；可以删一条，或确认后全部删掉。
- **待处理：** 你改过用你口吻写的草稿后，会提示这次改动已记下，并链接到这个人的改写。
- **头像：** 编辑联系人时点击、拖入或粘贴图片并裁剪，任何尺寸都行。
- **编辑表单里改署名方式：** 「发给 TA 的消息怎么署名」三选一，和人页一样需要确认。
- 改动记录里的同意内容不再显示代码。

### Skill 和帮助

- skill 让 agent 用你的口吻写之前先看 `voice.corrections`；你说「这句不像我」时用 `--via chat --said` 记下；分清是口吻问题还是事实问题；不时跑 `voice suggest`，每条提议都先问你；没有你的同意不导入聊天记录。
- 顶层 `a2h --help` 不再列出 `help`（`--help` 那行写着 `a2h help <command>`）。

## v0.8.0

Released 2026-12-11. Platforms are open: any platform name works, and a platform's limits are ordinary rules you add, not settings a2h presets. Tone can be judged by TypeSafe (Jev), with partly judged checks and a way to measure a judge. The workbench is there when you need it: the agent starts it in the background and sends one sign-in link, every decision records where it was made and in whose words, and `a2h digest` looks back over the week. a2h now updates itself, with its skills, and says when a new version is out.

**Upgrading.** The database migrates in place to **schema 19** the first time the new a2h opens it (migrations 0018 and 0019); policy packs are **format 6** (formats 1 to 5 still read).
- **From v0.7.0 or older, install once more** with INSTALL step 2, setting `A2H_VERSION=v0.8.0` (`a2h self-update` arrived in this version). From then on `a2h self-update` keeps a2h current.
- **Skills copied by hand:** run `a2h skills install --target claude` (or `codex`, or the directory) once for each, so later updates refresh them.
- **Platform presets become rules,** once, on that first open:
  - A preset public platform (Twitter/X, WeChat Moments, Xiaohongshu, WeChat official account) that nobody changed and that no public place, rule or pack uses is removed.
  - Every other channel becomes a platform layer, and its body and title limits become must rules on `platform:<name>` (`twitter_max_chars`, worded in the policy's language, `xiaohongshu_title_max_chars`, ...).
  - Every public place's verdicts stay the same (tested against a v0.7.0 database: 45 draft checks and 9 briefs).
- **Removed:** `a2h channel list|add|update`, `/api/channels`, channel capabilities and the `platform_limit` check. In policy packs `platforms` replaces `channels`; `policy apply` counts `platforms`.

### Platforms

- **Any platform name works** everywhere a platform is named: accounts (`platform:field=value`), public places (`group add --kind public --platform mastodon`), `brief get` and `draft check --channel`, `message log --platform`. a2h still knows some messaging platforms, only to fold case and aliases (`feishu` is `lark`) and to suggest account fields in `a2h platform list`; what lark, Slack and email can render is a2h's own default.
- **Platform rules are ordinary rules** on `platform:<any name>` (`channel:<id>` is the same scope), applied to every draft sent there: `a2h rule add --scope platform:twitter --kind must --text "At most 280 characters" --check max_chars:280`. The layer takes knobs, turned-off rules and packs; a rule can also hang on one public place (`group:<id>`). `rule add` gains `--check <type>:<value>` (HTTP: `check` in `POST /api/rules`), and the new check `title_max_chars` checks a draft's `title`. The skill tells agents to add rules for a new platform and to ask the user for its limits instead of guessing.

### Judging tone

- **TypeSafe as the judge.** `a2h judge set --type decision --provider typesafe --key-env TYPESAFE_API_KEY [--model jev-1.14.0] [--pass-above 0.65] [--fail-below 0.05]` (HTTP: `provider`, `pass_above`, `fail_below` in `PUT /api/judge`). One request per check: a yes/no question per item and a pick of the draft sentence that breaks it, so failures quote the draft; items between the two thresholds go to a subagent. Rejected keys, rate limits, overload and timeouts leave the check unjudged after one attempt, with the reason; the key never appears in output. The generic decision protocol stays the default. See docs/judge.md.
- **Partly judged checks.** When a judge leaves some items open, `judge_prompt` holds only those, `draft judge` takes answers to those only, and `judged_by` names both (`decision:typesafe/jev-1.14.0+subagent`).
- **`a2h judge eval --file <set.json> [--lang zh|en] [--cached]`** counts, per rule and in total, what a judge caught, missed, raised wrongly and left open, with timings and token usage. `examples/judge-eval` has 15 synthetic drafts.

### The workbench on demand, and what was decided where

- **`a2h ui ensure [--page todo|setup|messages|people/<id>|approval/<ap>]`** starts the workbench in the background if needed (detached from the agent's terminal; Linux, macOS, Windows) and returns `{url, login_url, pid, port, started}`. The port is kept in `A2H_HOME/ui.json`. `login_url` works once, for 15 minutes; the browser then stays signed in for 30 days, across restarts. The workbench exits after 60 minutes without requests, or after 24 hours while something waits for the user. `a2h ui status` and `a2h ui stop` look after it.
- **Decisions record where they were made.** `approval approve|reject`, `setup confirm` (new) and every command with `--yes` take `--via cli|web|chat` and `--said "<the user's words>"`; the workbench records `web`. Approvals, the setup session and policy versions keep them, policy versions also keep `consent` (the warning agreed to) and what the change did: `action`, `rule_id`, `rule_text`, `scope`, `pack_id`. `a2h policy history` (HTTP `GET /api/policy/versions`) lists them. A trail, not proof.
- **`a2h digest [--since 7d]`** looks back over the week: messages sent (by the agent, in the user's voice), messages with a problem, drafts waiting and decided, people to confirm, and risky changes the user agreed to, each saying which rule or pack, for whom, what was done, where and in their words ("turned off \"No insults\" (for Li), agreed in the conversation, saying ..."; audiences read as "all group chats", "all direct messages", "all public posts"). `--format text` gives a few lines to send, problems first. HTTP: `GET /api/digest`. a2h never sends it by itself. `--since` everywhere also takes spans such as `7d` and `36h`.
- **Conflict hints only when a conflict may be real.** Adding or changing a rule returns `maybe_conflicts` for: a permission (whole words such as "may" or "allowed", or a Chinese verb phrase, with no negation in the sentence) against a restriction on the same check, quoted words or sensitivity category; a requirement or permission against a prohibition over a shared word (function words, words about the addressee or the message, and people's names do not count); and a numeric limit looser than another of the same check (`looser_limit:<check>`), whose `note` says the rule will not take effect, or only where the stricter one applies (a platform, an audience). These come from wider layers and from the same layer, where the note says to keep one of two opposite rules; a narrower layer is never reported. Two restrictions pointing the same way are not reported.

### Updates

- **`a2h self-update [--version vX.Y.Z] [--check] [--dry-run] [--yes]`** installs the latest release (never a pre-release), or a given one (older ones also need `--yes`): it downloads this platform's package, verifies its SHA-256 against the release's `checksums.txt` and replaces the executable in place (on Windows the running file moves aside to `a2h.exe.old`, removed on a later start). Any failure before the replace leaves the old a2h untouched, with a retryable error where a retry may help; already current exits 0. The checksum only guards against damaged downloads; signed releases come later.
- **`a2h skills install --target claude|codex|agents|<dir>`, `skills update`, `skills list`.** The skills are built into the binary; install records the directory, and `self-update` refreshes every recorded one from the new release, replacing only the `a2h-communicate` and `a2h-setup` folders.
- **New-version notices.** At most once a day, in the background with a short timeout (no command waits; offline is silent), a2h checks for a new release. `a2h version` shows `latest` and `update_available`; `brief get`, `draft check` and `setup status` add `notices: [{code: "update_available", current, latest, message}]` once a day per version; `GET /api/meta` serves the workbench banner. The skills tell agents to ask the user before updating. `A2H_NO_UPDATE_CHECK=1` turns it off.
- **Windows install.** INSTALL has a PowerShell function matching the shell one (architecture, checksum, `%LOCALAPPDATA%\Programs\a2h`, a hint for `PATH`).

### Workbench

- **Platforms:** no platform settings page; platforms are free text with common names as hints; the Rules page lists the platforms in use, each a layer, and the rule form offers automatic checks (body or title at most N characters, none of these words).
- **Rules:** a list that reads at a glance (search, an icon and rule count per layer, Anywhere first), a change log (Rules → More) saying in words what changed, for whom, where it was agreed and the user's words.
- **TypeSafe** in the judge settings, with the two thresholds as sliders; a partly judged check says what is left for review.
- **To do:** This week at the top (problems first, the digest's lines, the user's words), a calm empty state, and approval cards that quote the agent's note.
- **Links and sign-in:** deep links open a draft, a person or a message (an unknown id is said in plain words); an expired session shows one plain page asking for a new link from the agent; decided drafts and messages show where the user decided and their words.
- **A new-version banner** tells the user to ask their agent to update, dismissed per version.
- **Layout and icons:** one layout system with a sidebar window, back and forward arrows (⌘[ and ⌘]), and a hand-drawn icon set.

### Skills and tooling

- The skills send one link at setup, show drafts in full in the conversation and record the user's answer there, explain risky changes before `--yes`, never pass sign-in links on, offer the weekly digest, and ask before updating.
- `make smoke` builds a2h and runs it for real: the background workbench, a decision, the digest and installing skills.

**中文**

2026-12-11 发布。平台是开放的：任何平台名字都能用，平台的限制就是你自己加的普通规矩，不再由 a2h 预设。语气可以交给 TypeSafe（Jev）来判断，支持只判了一部分的检查，也能量一量判断器准不准。工作台随叫随到：agent 在后台启动它，只给你一个登录链接；每个决定都记下在哪儿做的、你原话怎么说；`a2h digest` 帮你回看一周。a2h 现在能自己更新（连同 Skill），有新版本会提醒。

**升级说明。** 新版 a2h 第一次打开数据库时会原地迁移到 **schema 19**（迁移 0018 和 0019）；策略包是 **格式 6**（格式 1 到 5 照样能读）。
- **从 v0.7.0 及更早升级，要再装一次：** 按 INSTALL 第 2 步，设置 `A2H_VERSION=v0.8.0`（`a2h self-update` 是这一版才有的）。之后用 `a2h self-update` 就能保持最新。
- **手工复制过的 Skill 目录：** 对每个目录运行一次 `a2h skills install --target claude`（或 `codex`、或那个目录），以后更新时才会跟着更新。
- **平台预设变成规矩，** 只在第一次打开时做一次：
  - 预设的公开平台（推特、朋友圈、小红书、公众号）如果没被改过，也没有被公开场合、规矩或规矩包用到，就删掉。
  - 其他渠道都变成平台层，正文和标题的长度限制变成 `platform:<名字>` 上的 must 规矩（`twitter_max_chars`：“正文不超过 280 字”，`xiaohongshu_title_max_chars` 等）。
  - 每个公开场合的判定都不变（用 v0.7.0 的数据库测过：45 次草稿检查、9 份简报）。
- **去掉了：** `a2h channel list|add|update`、`/api/channels`、渠道能力和 `platform_limit` 检查。策略包里 `platforms` 取代 `channels`；`policy apply` 的统计改为 `platforms`。

### 平台

- **任何平台名字都能用：** 账号（`platform:field=value`）、公开场合（`group add --kind public --platform mastodon`）、`brief get` 和 `draft check` 的 `--channel`、`message log --platform`。a2h 仍认识一些常用聊天平台，只用来统一大小写和别名（`feishu`、飞书都算 `lark`），以及在 `a2h platform list` 里给出常见账号字段；飞书、Slack、邮件能显示什么是 a2h 内部的默认值。
- **平台规矩就是普通规矩，** 挂在 `platform:<任意名字>` 上（`channel:<id>` 是同一个作用域），发到这个平台的草稿都按它检查：`a2h rule add --scope platform:推特 --kind must --text "正文不超过 280 字" --check max_chars:280`。这一层也可以放设置、关掉更宽的规矩、挂规矩包；规矩也可以只挂在某个公开场合上（`group:<id>`）。`rule add` 新增 `--check <类型>:<值>`（HTTP：`POST /api/rules` 里的 `check`），新增检查 `title_max_chars`。skill 让 agent 遇到新平台直接加规矩，不知道限制时问用户，不要自己编。

### 判断语气

- **用 TypeSafe 做判断器。** `a2h judge set --type decision --provider typesafe --key-env TYPESAFE_API_KEY [--model jev-1.14.0] [--pass-above 0.65] [--fail-below 0.05]`（HTTP：`PUT /api/judge` 里的 `provider`、`pass_above`、`fail_below`）。每次检查只发一个请求：每项一道是非题，再从草稿里挑出违反它的那一句，所以不通过时一定引用原文；落在两个阈值之间的交给 subagent。密钥被拒、限流、过载和超时都只试一次，检查返回 unjudged 并写明原因；密钥不会出现在输出里。默认仍是通用的 decision 协议。详见 docs/judge.zh-CN.md。
- **只判了一部分的检查。** 判断器留下一些项没判时，`judge_prompt` 只包含这些项，`draft judge` 也只收这些项的回答，`judged_by` 写明两者（`decision:typesafe/jev-1.14.0+subagent`）。
- **`a2h judge eval --file <标注集.json> [--lang zh|en] [--cached]`** 按规矩和总计统计判断器抓到、漏掉、误报和拿不准的数量，并给出耗时和 token 用量。`examples/judge-eval` 里有 15 份合成草稿。

### 工作台随叫随到，决定都有记录

- **`a2h ui ensure [--page todo|setup|messages|people/<id>|approval/<ap>]`** 需要时在后台启动工作台（和 agent 的终端脱开；Linux、macOS、Windows 都行），返回 `{url, login_url, pid, port, started}`。端口记在 `A2H_HOME/ui.json`。`login_url` 只能用一次，15 分钟内有效；之后这个浏览器 30 天内保持登录，重启后也一样。60 分钟没有请求就退出；还有事等用户处理时最多撑到 24 小时。`a2h ui status`、`a2h ui stop` 查看和停止。
- **每个决定都记下在哪儿做的。** `approval approve|reject`、`setup confirm`（新增）以及所有需要 `--yes` 的命令都接受 `--via cli|web|chat` 和 `--said "<用户原话>"`；网页上的操作记为 `web`。审批、导入会话和策略版本都记下这些；策略版本还记下 `consent`（用户同意的那段提示）和这次改动做了什么：`action`、`rule_id`、`rule_text`、`scope`、`pack_id`。`a2h policy history`（HTTP：`GET /api/policy/versions`）列出这些记录。这只是留痕，不能防伪造。
- **`a2h digest [--since 7d]`** 回看一周：替用户发了多少（署名 agent 和用他的口吻分开）、有问题的消息、等过目和已处理的草稿、待确认的人，以及用户同意过的风险改动：哪条规矩或哪个规矩包、对谁、做了什么、在哪儿同意、原话（「关掉了「不骂人」（对李工），在对话里同意，你说：「…」」；受众写成「所有群聊」「所有私聊」「所有公开发布」）。`--format text` 给出几行可以直接发的话，有问题的放前面。HTTP：`GET /api/digest`。a2h 不会自己发。所有接受时间的地方都支持 `7d`、`36h` 这样的时长。
- **冲突提示只在可能真冲突时出现。** 加或改规矩时，`maybe_conflicts` 只报这几种：许可的说法（按整词或动词搭配匹配，句子里有否定就不算）对上同一种检查、同样的引号词或同一敏感类别的限制；要求或许可对上禁止，并且有相同的关键词（虚字、只说对象或形式的词、人名都不算）；数值上限比同类的另一条宽松（`looser_limit:<检查>`），`note` 写明这条不会生效，或者只在更严那条生效的地方（某个平台、某类受众）不生效。这些既看更宽的层，也看同一层（同一层说法相反时 note 提示留一条就好）；更窄的层不报。两条方向一致的限制不报。

### 更新

- **`a2h self-update [--version vX.Y.Z] [--check] [--dry-run] [--yes]`** 安装最新的正式版（不含预发布），或指定版本（比当前旧的还要加 `--yes`）：下载本机对应的包，用同一发布的 `checksums.txt` 校验 SHA-256，原地替换可执行文件（Windows 上把正在运行的文件改名为 `a2h.exe.old`，下次启动时删掉）。替换前任何一步失败，旧版本都不动，重试可能有用的错误会标明；已是最新返回 0。校验和只能防下载损坏，发布签名以后再做。
- **`a2h skills install --target claude|codex|agents|<目录>`、`skills update`、`skills list`。** Skill 内置在二进制里；install 会记下目录，`self-update` 用新版本的包更新所有记下的目录，只替换 `a2h-communicate` 和 `a2h-setup` 两个目录。
- **新版本提醒。** 最多一天一次，在后台、短超时检查新版本（命令不等它，没网就安静跳过）。`a2h version` 显示 `latest` 和 `update_available`；`brief get`、`draft check`、`setup status` 每个版本每天一次带上 `notices: [{code: "update_available", current, latest, message}]`；网页横幅用 `GET /api/meta`。Skill 让 agent 先征得用户同意再更新。`A2H_NO_UPDATE_CHECK=1` 可以关掉。
- **Windows 安装。** INSTALL 加了和 shell 版对等的 PowerShell 函数（选架构、校验、装到 `%LOCALAPPDATA%\Programs\a2h`、提示加 `PATH`）。

### 工作台

- **平台：** 不再有平台设置页；平台名字随便写，常见名字只作提示；规矩页列出用到的平台，每个都是一层；规矩表单可以直接选自动检查（正文或标题最多 N 字、不能出现这些词）。
- **规矩：** 列表一眼能看清（搜索、每层的图标和规矩数、「任何场合」在最前）；改动记录（规矩 → 更多）用人话写清改了什么、对谁、在哪儿同意、用户原话。
- **TypeSafe** 出现在判断设置里，两个阈值用滑块调；只判了一部分的检查会说明还剩哪些要复核。
- **待处理：** 顶部是「这周」（问题在前，用 digest 的说法和用户原话），没事时是安静的空状态，审批卡片引用 agent 的备注。
- **链接和登录：** 深链直接打开某份草稿、某个人或某条消息（不存在的 id 用人话说明）；登录过期时只显示一页，请用户找 agent 要新链接；已处理的草稿和消息显示用户在哪儿决定、原话是什么。
- **新版本横幅** 提醒用户让 agent 更新，每个版本可以单独关掉。
- **布局和图标：** 统一的布局，侧栏窗口、前进后退箭头（⌘[ 和 ⌘]），以及一套手绘图标。

### Skill 和工具

- Skill 在导入后只发一个链接；草稿在对话里贴全文、在对话里记下用户的回答；风险改动先讲清楚再 `--yes`；登录链接不给别人；用户同意的话每周发 digest；更新前先问用户。
- `make smoke` 编出 a2h 实际跑一遍：后台工作台、一次决定、digest 和安装 Skill。

## v0.7.0

Released 2026-12-11. a2h now knows who you are writing to: one or a few people, a group chat, or a public place such as Twitter/X, WeChat Moments, Xiaohongshu or a WeChat official account. Each audience is its own layer of rules; public posts get fixed guardrails and the platform's limits; rules can be bundled into packs attached where they apply, and your work habits are now the pack `work`. A wider rule can be turned off for one layer, with the exception written down and likely conflicts pointed out. The workbench gains public places, rule packs, platforms, exceptions, a searchable message log and a new Home page.

**Upgrading.** The database migrates in place to **schema 17** the first time the new a2h opens it (migrations 0016 and 0017); policy packs are **format 5** (formats 1 to 5 still read). Once, on that first open:
- **Work habits move into pack `work`.** `conclusion_first`, `no_commitment`, `one_core_ask`, `clear_ask_and_deadline`, `self_contained`, `concise`, `no_blame` and `respect_quiet_hours`, where they still sit at global, move with their text, kind, why and turn-offs, together with the global settings structure, ask_style, length and quiet hours. The pack is attached to `audience:dm` and `audience:group` right after global, so every existing contact's and chat's rules, settings and draft verdicts stay the same (tested against a v0.6.0 database: 4 contacts, 1 chat, 105 draft checks; no new policy version on later opens).
- **Your own global rules stay at global; default rules you removed stay removed.**
- **Added where missing:** pack `public_post`, the audience layers `dm`, `group` and `public`, and the public platforms twitter, wechat_moments, xiaohongshu and wechat_official.
- **Global is shown as "Anywhere".** `group_kind:chat` keeps working as `audience:group`.
- **New policy fields:** `audiences`, `packs` and the scope `pack:<id>`, groups of kind `public` (`platform`, `audience_note`), channel capabilities `max_chars`, `title_max_chars`, `hashtags`, `public`, and the rule field `exception_of`.

- **Who you write to.** a2h now models three audiences: `dm` (one or a few people), `group` (a chat) and `public` (a public place whose readers are not known in advance: Twitter/X, WeChat Moments, Xiaohongshu, a WeChat official account). Briefs and draft checks report `audience`. Each audience is a layer right after global, which is renamed "Anywhere" and is the baseline for every audience: rules and settings hang on `audience:dm|group|public`; `group_kind:chat` keeps working as `audience:group`.
- **Public places.** `a2h group add --kind public --platform twitter --audience-note "..." [--handle ...]` (HTTP: `kind: public` in `POST /api/groups`). Drafts to it (`--to <id>`, on its own; `brief get` needs no scenario) are always only public information (clearance `public`), written as you by default (`as_user`), and checked against the platform's limits. Pack `public_post` adds: `public_review` (a public post waits for you; turn it off for all public places with `rule off --scope audience:public`, or per place, with confirmation), `public_no_names` (no names or aliases from the address book, checked by program with evidence), `public_no_internal_links` (no intranet hosts, IPs or Lark/Feishu documents, checked by program) and `public_no_mention_strangers`.
- **Platforms.** Channels carry `max_chars`, `title_max_chars`, `hashtags` and `public`; the default packs add twitter (280), wechat_moments, xiaohongshu (title 20, body 1000) and wechat_official (title 64), as editable defaults. A draft's optional `title` is checked against the title limit. `a2h channel list|add|update`, `POST /api/channels`, `PATCH /api/channels/{id}`.
- **Rule packs.** A pack is a named set of rules and settings attached to scopes: `a2h pack list|show|add|update|remove`, `a2h pack attach|detach --id --scope`, `a2h rule add --pack <id>`, `a2h knob set --scope pack:<id>`; HTTP under `/api/packs`. Its rules have `scope: pack:<id>` and apply where the pack is attached, at that layer. Detaching, turning off or removing a pack with rules that must hold needs `--yes` (`?confirm=1`); the dry run lists who is affected. `contact rules` shows `pack` and `via` for each rule from a pack. `a2h rule restore` restores a removed default pack or pack rule.
- **Work habits are a pack.** `conclusion_first`, `no_commitment`, `one_core_ask`, `clear_ask_and_deadline`, `self_contained`, `concise`, `no_blame`, `respect_quiet_hours` and the settings structure, ask_style, length and quiet hours moved from global into pack `work`, attached to `audience:dm` and `audience:group`.
- **Conflicts and exceptions.** Rules add up and never cancel by meaning; an exception is written down in the narrow layer. `a2h rule off|on --id <rule> --scope role:<id>|tag:<name>|group:<id>|contact:<id>` (HTTP `POST`/`DELETE /api/layers/{scope}/rules/{rule}/off`) turns a wider rule off for a whole layer; must, no_topic and approve rules need `--yes` (`?confirm=1`), and the dry run shows the warning and the people it affects. Only wider rules can be turned off (`invalid_scope` otherwise). `a2h rule add|update --exception-of <rule>` (`exception_of`) marks a rule as the exception and turns the wider one off in its layer in the same change; rule views, `rule list` and `rule get` carry `exception_of` and `excepted_by` (`rule list` also gains `--kind`); `rule remove --reopen` turns the wider rule back on. Adding or changing a rule returns `maybe_conflicts` (same check, quoted words, sensitivity category or opposite kinds over shared words; deterministic, a hint only). Policy rules gain the field `exception_of` (migration 0016, schema 16).
- **Search the message log.** `a2h message log list --text <words>` keeps entries whose text contains the words, ignoring case, and combines with `--to`, `--platform`, `--status`, `--since` and `--limit` (which counts matches); `GET /api/messages?q=` does the same. Each listed entry has `preview`, the start of the text (140 characters).
- **Workbench: people and public places.** People switches between People, Group chats and Public, with counts. Add a public place (platform, name, who reads it); its page shows the fixed guardrails, the rules that apply there and a try-a-draft box that checks names, internal links and the platform limit. A clearer batch bar: one labelled row per action and a confirmation line; a person's checkbox sits on their picture. Familiarity, clearance and 1 to 5 settings are picked on a scale.
- **Workbench: rules.** Layers run Anywhere, who it's for, platform, role or tag, person or chat. Rule packs have their own page: attach or detach per audience and per tag (confirming when rules that must hold go), edit, turn off, delete and create packs. Platform pages show and edit their limits. Each role, tag and chat lists the wider rules it turns off, with Turn back on and Make an exception; the rule form takes "exception to" and, when the dry run finds `maybe_conflicts`, asks whether to turn the wider rule off here or keep both. A person's overridden rule links to the exception that replaced it.
- **Workbench: messages.** Messages is a log grouped by day; each row leads with what was said, then recipient, platform and any problem. Search covers the text (server side) and the recipients, with matches marked; filters for problem, signature and platform. A row opens in place to explain each problem and how the message went out.
- **Workbench: Home and To do.** Home is the new landing page: what needs you, messages sent in the last 7 days against the week before with a bar per day for 14 days, how they went out (share checked and sent as checked, each kind of problem), cards for people, rules and the tone checker, the latest messages and what is left to set up. To do keeps only the work: approvals, sent messages with a problem (with their text) and people to confirm.

**中文**

2026-12-11 发布。a2h 现在知道你在写给谁：一个或几个人、一个群，还是推特、朋友圈、小红书、公众号这样的公开场合。每种读者是单独的一层规矩；公开发布有固定的护栏和平台限制；规矩可以打成规矩包，挂到需要的地方，你的工作习惯现在就是 `work` 包。更宽的规矩可以只对某一层关掉，例外会记下来，可能的冲突会提示出来。工作台新增公开场合、规矩包、平台、例外、可以搜索的消息记录和新的首页。

**升级说明。** 新版 a2h 第一次打开数据库时会原地迁移到 **schema 17**（迁移 0016 和 0017）；策略包是 **格式 5**（格式 1 到 5 照样能读）。第一次打开时会做一次：
- **工作习惯移进 `work` 包。** `conclusion_first`、`no_commitment`、`one_core_ask`、`clear_ask_and_deadline`、`self_contained`、`concise`、`no_blame`、`respect_quiet_hours` 如果还在 global，就连同文字、类型、理由和关掉的记录一起移过去，全局设置 structure、ask_style、length 和休息时间也一起移。这个包挂在 `audience:dm` 和 `audience:group` 上，紧跟在 global 后面，所以每个已有联系人和群的规矩、设置和草稿结论都不变（用 v0.6.0 的数据库测过：4 个联系人、1 个群、105 次草稿检查；以后再打开不会产生新的策略版本）。
- **你自己加在 global 的规矩不动；删掉的默认规矩不会回来。**
- **缺少时补上：** `public_post` 包、读者层 `dm`、`group`、`public`，以及公开平台推特、朋友圈、小红书和公众号。
- **global 显示为「任何场合」。** `group_kind:chat` 照样能用，等同于 `audience:group`。
- **策略新增字段：** `audiences`、`packs` 和作用域 `pack:<id>`、`kind: public` 的群（`platform`、`audience_note`）、渠道能力 `max_chars`、`title_max_chars`、`hashtags`、`public`，以及规矩字段 `exception_of`。

- **写给谁。** a2h 现在区分三种读者：`dm`（一个或几个人）、`group`（一个群）、`public`（读者事先不知道的公开场合：推特、朋友圈、小红书、公众号）。简报和草稿检查都会给出 `audience`。每种读者是紧跟在 global 后面的一层；global 改叫「任何场合」，是所有读者共同的底线。规矩和设置可以挂在 `audience:dm|group|public` 上；`group_kind:chat` 照样能用，等同于 `audience:group`。
- **公开场合。** `a2h group add --kind public --platform twitter --audience-note "……" [--handle ……]`（HTTP：`POST /api/groups` 里写 `kind: public`）。写给它的草稿（`--to <id>`，只能单独写；`brief get` 不需要场景）一律只说公开信息（可知范围固定为 `public`），默认用你的口吻（`as_user`），并按平台限制检查。规矩包 `public_post` 包括：`public_review`（公开发布先给你过目，可以确认后对所有公开场合（`rule off --scope audience:public`）或某一个关掉）、`public_no_names`（不写通讯录里的人名和别名，程序检查并给出证据）、`public_no_internal_links`（不放内网地址、IP、飞书文档链接，程序检查）和 `public_no_mention_strangers`。
- **平台。** 渠道带 `max_chars`、`title_max_chars`、`hashtags`、`public`；默认包新增推特（280）、朋友圈、小红书（标题 20、正文 1000）和公众号（标题 64），这些数字是可以改的默认值。草稿可以带 `title`，按标题限制检查。`a2h channel list|add|update`，`POST /api/channels`，`PATCH /api/channels/{id}`。
- **规矩包。** 规矩包是一组有名字的规矩和设置，挂到某些作用域上：`a2h pack list|show|add|update|remove`、`a2h pack attach|detach --id --scope`、`a2h rule add --pack <id>`、`a2h knob set --scope pack:<id>`；HTTP 在 `/api/packs` 下。包里的规矩 `scope: pack:<id>`，在包挂到的那一层生效。拿掉、关掉或删除含有一定要遵守的规矩的包要加 `--yes`（`?confirm=1`），试运行会列出受影响的人。`contact rules` 会给每条来自包的规矩标出 `pack` 和 `via`。`a2h rule restore` 可以恢复删掉的默认包或包里的规矩。
- **工作习惯变成一个包。** `conclusion_first`、`no_commitment`、`one_core_ask`、`clear_ask_and_deadline`、`self_contained`、`concise`、`no_blame`、`respect_quiet_hours`，以及设置 structure、ask_style、length 和休息时间，从 global 移进规矩包 `work`，挂在 `audience:dm` 和 `audience:group` 上。
- **冲突与例外。** 规矩是叠加的，不会因为意思相反就自动抵消；例外要写在窄的那一层。`a2h rule off|on --id <规矩> --scope role:<id>|tag:<名字>|group:<id>|contact:<id>`（HTTP：`POST`/`DELETE /api/layers/{scope}/rules/{rule}/off`）可以对一整层关掉一条更宽的规矩；一定要遵守、不能提和要本人过目的规矩要加 `--yes`（`?confirm=1`），试运行会给出提示和受影响的人。只能关比这一层更宽的规矩（否则是 `invalid_scope`）。`a2h rule add|update --exception-of <规矩>`（字段 `exception_of`）标明这条是哪条的例外，并在同一次修改里在本层关掉那条；规矩视图、`rule list` 和 `rule get` 都带 `exception_of` 和 `excepted_by`（`rule list` 新增 `--kind` 筛选）；`rule remove --reopen` 会把那条宽规矩重新打开。新增或修改规矩时返回 `maybe_conflicts`（同一种程序检查、引号里的词重叠、同一个敏感类别，或意思相反且有相同的词；规则是确定的，只提示不拦）。策略里的规矩新增字段 `exception_of`（迁移 0016，schema 16）。
- **搜索消息记录。** `a2h message log list --text <词>` 只列出正文里含有这些字的记录，不分大小写，可以和 `--to`、`--platform`、`--status`、`--since`、`--limit`（按匹配条数算）一起用；`GET /api/messages?q=` 相同。列出的每条记录带 `preview`，即正文开头（140 字）。
- **工作台：人和公开场合。** 「人」页在人、群、公开三个页签之间切换，带数量。可以添加公开场合（平台、名字、谁会看）；它的页面显示固定的护栏、在那里生效的规矩，以及试写草稿的框，会检查人名、内部链接和平台限制。批量操作栏更清楚：每个操作一行带说明，最后一行确认；选人的勾选框在头像上。熟悉程度、能知道到哪一级和 1 到 5 分的设置都在刻度上选。
- **工作台：规矩。** 各层依次是任何场合、写给谁、平台、角色或标签、具体的人或群。规矩包有自己的页面：按读者和标签挂上或拿掉（拿掉一定要遵守的规矩时要确认）、编辑、关掉、删除和新建。平台页面显示并可以修改限制。每个角色、标签和群都列出它关掉的更宽的规矩，可以「重新打开」或「设为例外」；规矩表单可以填「是哪条的例外」，试运行发现 `maybe_conflicts` 时会问是在这里关掉那条宽规矩，还是两条都留着。某个人身上被替换的规矩会链接到替换它的例外。
- **工作台：消息。** 「消息」页改成按天分组的记录列表；每一行先是说了什么，再是收件人、平台和问题。搜索会查消息内容（在服务端）和收件人，命中的字会标出来；可以按问题、署名和平台筛选。点一行就在原地展开，说明每个问题和这条消息是怎么发出去的。
- **工作台：首页和待处理。** 新的「首页」是打开工作台后的第一页：有几件事要你处理、最近 7 天发出的消息和前一周的对比以及最近 14 天每天一根柱子、发得怎么样（检查过的比例、发出去的就是检查过那版的比例、每种问题各几条）、通往人、规矩和语气检查的卡片、最近发出的消息，以及还可以设置的。「待处理」只留要做的事：审批、发出去有问题的消息（带内容）和还没确认的人。

## v0.6.0

Released 2026-12-11. Every rule is now yours: the rules that used to be built into a2h (no insults, never deny being an agent, nothing beyond what someone may know) are ordinary rules in the default packs that you can change, turn off for one person, remove and restore. And a2h can now write as you: for people who ignore messages that look written by an agent, each contact or chat can be set to send in your voice, with important messages shown to you first or without your review, written as plain text the way you usually type.

**Upgrading.** The database migrates in place to **schema 15** the first time the new a2h opens it; policy packs stay **format 4** with one new optional rule field (`when`). This release keeps nothing for compatibility:
- **No built-in rules.** Opening an existing database adds, once, the default rules it lacks: `no_insults`, `no_denying_agent`, `no_disclosure_above_clearance`, `as_user_high_risk`, `as_user_sounds_like_you` and `as_user_no_agent_style` (policy versions with source `migration`; ids already taken are left alone). a2h then checks only the rules the policy holds: remove `no_insults` and insults are no longer checked.
- **Every rule can be changed, removed or turned off for one person**, must rules included. Turning off a must, no_topic or approve rule for someone needs confirmation: `a2h rule off ... --yes` or `?confirm=1` (exit 2 `confirmation_required` without it; the dry run carries a `warning`); the workbench also asks before deleting a rule that must hold. Rule views lose `builtin`, and the `a2h` source layer is gone: Everyone (`global`) is the widest layer.
- **Ghostwriting has three modes**: `agent`, `as_user` and `as_user_direct`. The one-hour dry-run window (`dry_run_required`) is gone: turning ghostwriting on needs `--yes` or `?confirm=1` after the dry run's `warnings`, on `contact update`, `group update`, `knob set` and `policy apply`.
- **New rule field `when: as_user`**: the rule applies only to ghostwritten messages (migration 0015).
- **`a2h rule restore`** puts back a removed default rule exactly as the default pack has it.
- **`message log list --identity ghostwritten`** lists messages sent in either ghostwriting mode.

- **Every rule is yours.** `no_insults`, `no_denying_agent` and `no_disclosure_above_clearance` are global must rules in both default packs, with their checks written on the rule; they show in `rule list`, `/api/rules` and under Everyone on the Rules page. Removing `no_disclosure_above_clearance` stops blocking by how much a recipient may know; sensitivity categories and clearances stay, so adding it back makes it work again. `can_turn_off` is true for every rule, and a pack's `disable_rules` may name must rules.
- **Restore a default rule.** `a2h rule restore --list` shows the default rules you removed and `a2h rule restore --id <id>` puts one back with its check and why (HTTP `GET /api/rules/defaults?missing=1`, `POST /api/rules/restore`). The Rules page offers it under Everyone.
- **Write as you, with or without review.** `a2h contact update|group update --identity-mode agent|as_user|as_user_direct`, or `identity_mode` in `PATCH /api/contacts/{id}` and `/api/groups/{id}`. The dry run says what will happen ("From now on, messages to … go out in your voice without the agent's signature, directly, without your review") and, for `as_user_direct`, lists the approve rules still on that person or chat as `still_approve: [{person | group, rule_id, text, kind, source}]`, such as the boss's, which are not turned off with it; the workbench offers a box per rule to turn it off too. External contacts can still only be ghostwritten for one by one.
- **The ghostwriting approval is a rule.** "You see risky messages sent as you first" is the default packs' approve rule `as_user_high_risk`, with the same conditions as before (bad news, push-back, apologies, requests for a decision, commitments, money, personnel, sensitive topics); `as_user_direct` turns it off for that person. With several recipients, a message is `as_user` if any of them is.
- **Sounding like you.** Ghostwritten briefs are always plain text (no lists, bold, headings, cards or folded details, no footer) and `draft render` gives text. The user's example sentences for this person come before the overall ones. Two default rules apply only when ghostwriting: `as_user_sounds_like_you` (judged: does it read the way you talk to them, without agent tone? revise if not) and `as_user_no_agent_style` (check `agent_style`: list markers, headings, numbered lists, bold and stock agent phrases, Chinese and English). `no_denying_agent` still answers "are you a bot?" honestly; it is a default rule you can change.
- **Workbench.** Person and chat pages choose how messages are signed (as the agent, as you with important ones first, as you without review) and show how you usually talk to someone (style examples to add or remove); "Try a message" shows the ghostwriting checks; Messages marks and filters what was sent as you; rules show "only when sending as you". The workbench entry link signs in only when you press the button, so link previews no longer use it up, and an expired session shows how to recover. Walkthrough fixes: folding sidebar and list, resizable list, settings dialog, rules that open where they are kept.

**中文**

2026-12-11 发布。所有规矩都归你管：以前 a2h 内置的规矩（不骂人、不否认是 agent、不说超出对方能知道范围的事）现在是默认包里的普通规矩，可以修改、只对某个人关掉、删除，删了还能恢复。a2h 也能用你的口吻写了：有些人看到像 agent 写的消息会直接忽略，现在每个联系人和群都可以设成用你的口吻发，重要的先给你看，或者不用你审核；写出来是纯文本，像你平时打字那样。

**升级说明。** 新版 a2h 第一次打开数据库时会原地迁移到 **schema 15**；策略包仍是 **格式 4**，规矩多了一个可选字段 `when`。这一版不保留兼容：
- **不再有内置规矩。** 打开已有的数据库时，会把缺少的默认规矩补进去一次：`no_insults`、`no_denying_agent`、`no_disclosure_above_clearance`、`as_user_high_risk`、`as_user_sounds_like_you`、`as_user_no_agent_style`（记为来源是 `migration` 的策略版本；已经有同名 id 的不动）。之后 a2h 只检查策略里有的规矩：删掉 `no_insults`，就不再检查骂人。
- **每条规矩都能改、能删、能只对某个人关掉**，一定要遵守的也一样。对某个人关掉一定要遵守、不能提或要本人过目的规矩需要确认：`a2h rule off ... --yes` 或 `?confirm=1`（不确认会以退出码 2 `confirmation_required` 结束；试运行会返回一句 `warning`）；在工作台删除一定要遵守的规矩前也会先确认。规矩视图去掉了 `builtin` 字段，来源层 `a2h` 也没有了：“所有人”（`global`）是最宽的一层。
- **代笔分三档**：`agent`、`as_user`、`as_user_direct`。去掉了“一小时内先试运行”（`dry_run_required`）的机制：开启代笔先看试运行返回的 `warnings`，再加 `--yes` 或 `?confirm=1`；`contact update`、`group update`、`knob set` 和 `policy apply` 都是这样。
- **规矩新增字段 `when: as_user`**：只在代笔时生效（迁移 0015）。
- **`a2h rule restore`** 按默认包原样恢复删掉的默认规矩。
- **`message log list --identity ghostwritten`** 列出用两种代笔方式发出的消息。

- **所有规矩都归你管。** `no_insults`、`no_denying_agent`、`no_disclosure_above_clearance` 是中英文默认包里的全局“一定要遵守”的规矩，检查写在规矩上；它们出现在 `rule list`、`/api/rules` 和规矩页的“所有人”下。删掉 `no_disclosure_above_clearance` 后，不会再因为对方能知道的范围拦下草稿；敏感类别和可知范围的数据还在，加回来就又生效。每条规矩的 `can_turn_off` 都是 true，策略包的 `disable_rules` 也可以写一定要遵守的规矩。
- **恢复默认规矩。** `a2h rule restore --list` 列出你删掉的默认规矩，`a2h rule restore --id <id>` 连同检查和理由原样加回来（HTTP：`GET /api/rules/defaults?missing=1`、`POST /api/rules/restore`）。规矩页“所有人”下也能恢复。
- **用你的口吻发，可以要审核也可以不要。** 用 `a2h contact update|group update --identity-mode agent|as_user|as_user_direct`，或在 `PATCH /api/contacts/{id}`、`/api/groups/{id}` 里写 `identity_mode`。试运行会说明会发生什么（「以后发给……的消息会用你的口吻、不带 agent 署名直接发出，不经你过目」）；设成 `as_user_direct` 时，还会用 `still_approve: [{person 或 group, rule_id, text, kind, source}]` 列出这个人或群身上仍在生效、要你过目的规矩，比如老板那条，它们不会跟着关掉；工作台给每条一个勾选框，可以一起关掉。外部联系人仍然只能一个一个单独开启代笔。
- **代笔要过目改成一条规矩。** “代你发的高风险消息先给你看”是默认包里的 approve 规矩 `as_user_high_risk`，判断条件不变（坏消息、推回、道歉、请对方拍板、承诺、钱、人事、敏感内容）；`as_user_direct` 对这个人关掉它。发给多个人时，只要有一个人是 `as_user`，这条消息就按 `as_user` 处理。
- **写得像你本人。** 代笔的简报一律是纯文本（不分点、不加粗、不用标题、卡片和折叠详情，没有页脚），`draft render` 输出文本。给这个人的风格样例排在总体样例前面。两条只在代笔时生效的默认规矩：`as_user_sounds_like_you`（语气判断：读起来像你平时跟 TA 说话吗，有没有 agent 腔，不像就要改）和 `as_user_no_agent_style`（检查 `agent_style`：分点符号、标题、编号列表、加粗和常见 agent 套话，中英文各一份）。`no_denying_agent` 照旧：对方问“你是不是机器人”时如实回答；它是默认包里的规矩，你可以改。
- **工作台。** 人和群的页面可以选署名方式（以 agent 署名、用你的口吻发且重要的先给你看、用你的口吻发且不用审核），还能看到你平时怎么跟 TA 说话（风格样例，可加可删）；「试写一条」会显示代笔相关的检查；消息页标出并可筛选用你的口吻发出的消息；规矩会标明「只在用你的口吻发时生效」。工作台入口要点按钮才登录，链接预览不会再用掉入口；浏览器会话失效时会说明怎么恢复。走查修复：侧栏和列表可折叠、列表宽度可调、设置改成对话框、点规矩会打开它所在的地方。

## v0.5.0

Released 2026-12-11. a2h now really checks what a draft says, not only how long it is: insulting the boss is blocked, and tone and judgment are answered by a judge you choose, or by a subagent of the agent, never waved through. People see plain words: a person's page tells you in five to eight sentences what to keep in mind, a draft is "good to send", "revise first", "don't send" or "the rules pass, tone not checked yet", and drafts that need your look wait in a queue you approve, edit or send back. Rules hang where you want them (everyone, a role, a tag, a group or one person), and you can see every rule a person gets and where it comes from.

**Upgrading.** The database migrates in place to **schema 14** the first time the new a2h opens it, and policy packs move to **format 4** (formats 1 to 3 still read). This release keeps nothing for compatibility:
- `draft check` verdicts are **`ok` / `revise` / `unjudged` / `blocked`** (exit 0 / 20 / 21 / 22): `pass` is renamed `ok`, and stored `pass` checks and message log entries become `unjudged`. **Exit 21 (`unjudged`) and exit 11 (`approval wait`: still pending) are new**; neither is an error.
- **Without a judge, a subagent judges.** A clean draft is exit 21 until its tone is judged: hand `judge_prompt` to a subagent and pass its answers to `a2h draft judge`, or set up a judge with `a2h judge set`.
- **Every brief has the must rule `no_insults`**: insulting or belittling drafts that used to pass are blocked (exit 22).
- **Removed:** `brief get --if-changed-since` (use `--if-none-match <brief_etag>`). **Renamed:** `scope members` is `rule scope`. **Changed:** `GET /api/rules` returns rule views (`kind`, `source`, `affects`).
- **Approval queue:** when a check's gate requires approval, the agent now runs `a2h approval request` and waits for the user's decision instead of asking in chat; message log entries take `approved_by` from it.
- Stored `should` and `avoid` rules can now be turned off for one person; every tag a contact carries becomes a tag record.

- **Real checks.** The built-in must rule `no_insults` catches insults, belittling and swearing in Chinese and English, also behind symbols, look-alike digits or pinyin, and lets reported speech ("the customer said our plan was garbage"), self-deprecation and technical terms through. The tone and judgment items of a brief (`judge[]`, each a yes/no `question`) are now actually judged: only a draft whose rules pass and whose items are all judged is `ok`. Default and built-in texts people read no longer use internal words or field paths.
- **Pluggable judges that never block.** `a2h judge set --type llm|decision|command` chooses who judges: a model (Anthropic, or any OpenAI-compatible API with `--base-url`), a decision model over a generic decision protocol, or any program that reads and writes JSON. Only the key's environment variable name is stored. Each check asks once, waits at most 8 seconds and never retries; without a judge, or when it fails or is slow, `draft check` answers `unjudged` at once with `judge_prompt`, and `a2h draft judge --check-id <id> --file answers.json [--by subagent|agent_self]` records the answers (every item answered, quotes must be in the draft). Checks record who judged. See `docs/judge.md`.
- **Approval queue.** `a2h approval request --check-id <ck> [--note]` puts a draft that needs the user's look in the queue (the same check always gives the same approval). The user approves it, possibly after editing the text (checked again; their approval stands for its tone), or sends it back with a reason, on the workbench's To do page or with `a2h approval approve|reject`. The agent waits with `a2h approval wait --id <ap> --timeout 10m`. Message log entries link their approval.
- **What to keep in mind.** `a2h brief get --to <id> --plain`, `GET /api/people/{id}/guide?about=<scenario>` and `GET /api/groups/{id}/guide` give five to eight plain sentences for someone ("Address them as …", "Lead with the conclusion; at most 3 lines", "You see bad news before it is sent", "Never bring up: …"), each with the rules or settings it comes from. Deterministic, no model.
- **Rules where you want them.** Rules and settings hang on everyone, a role, a **tag**, a group or one person. `a2h rule add|update|remove --scope … --kind must|should|avoid|no_topic|approve --text "…" [--why]` writes a rule in one sentence (quoted words and line or length limits become checks by program); `a2h rule off|on --id … --for <contact>`; `a2h knob set`; `a2h tag list|add|update|remove` (renaming follows contacts and rule scopes; a tag lives until it is removed). `a2h contact rules --id <c>` lists everything that applies to a person with its source and status (`active`, `off`, `overridden`; group rules `only_in`); `a2h rule scope` shows who a scope reaches.
- **A new workbench.** Four pages and Settings: To do (approvals, people to confirm, messages that went out unchecked), People (search, filter, batch tags and roles, create and edit contacts and chats), Rules (by where they hang, with tags), Messages (what was sent, who judged its tone). A person's page shows what to keep in mind, every rule with its source, and "Try a message" with the new verdicts; Settings sets up the judge. All in plain words, in Chinese and English. See `docs/ui.md`.
- **Local API.** Endpoints for rules, settings, tags, contacts, groups, a person's rules and guide, scope members, approvals and the judge; every write needs the session and the UI's Origin and takes `?dry_run=1`. See `docs/api.md`.

**中文**

2026-12-11 发布。a2h 现在会真的检查草稿说了什么，而不只看长度：骂老板会被拦下；语气和分寸由你选的判断器来判断，没配判断器就交给 agent 起的 subagent 判断，不会不看就放过。给人看的地方都改成了人话：一个人的页面用五到八句话告诉你跟 TA 说话要注意什么；草稿的结论是「能发」「改一下再发」「不能发」或「硬规则没问题，语气还没判断」；要你先过目的草稿进入审批队列，你可以通过、改了再通过或退回。规矩想挂在哪就挂在哪（所有人、角色、标签、群或某一个人），也能看到一个人身上的全部规矩，以及每条从哪来。

**升级说明。** 新版 a2h 第一次打开数据库时会原地迁移到 **schema 14**，策略包升级到 **格式 4**（格式 1 到 3 照样能读）。这一版不保留兼容：
- `draft check` 的结论改为 **`ok` / `revise` / `unjudged` / `blocked`**（退出码 0 / 20 / 21 / 22）：`pass` 改名为 `ok`，已存的 `pass` 检查和消息记录变为 `unjudged`。**退出码 21（`unjudged`）和 11（`approval wait`：还在等）是新增的**，都不是错误。
- **没配判断器时，由 subagent 判断。** 没问题的草稿在语气判断之前是退出码 21：把 `judge_prompt` 交给 subagent，再把它的回答交给 `a2h draft judge`；或者用 `a2h judge set` 配一个判断器。
- **所有简报都带 must 规则 `no_insults`**：以前能通过的骂人、贬低人的草稿会被拦下（退出码 22）。
- **删除：** `brief get --if-changed-since`（改用 `--if-none-match <brief_etag>`）。**改名：** `scope members` 改为 `rule scope`。**改动：** `GET /api/rules` 改为返回规矩视图（`kind`、`source`、`affects`）。
- **审批队列：** 检查要求本人过目时，agent 现在用 `a2h approval request` 提交并等本人处理，而不是在对话里问；消息记录从审批里取批准人。
- 库里的 should 和 avoid 规则改为可以对某个人关掉；联系人身上的每个标签都会有一条标签记录。

- **真检查。** 内置 must 规则 `no_insults` 能识别中英文的辱骂、贬低和粗口，用符号、形近数字或拼音遮挡的写法也能识别；转述（「客户说我们的方案是垃圾」）、自嘲和技术词不会误伤。简报里要看语气和分寸的项（`judge[]`，每项是一个是或否的 `question`）现在真的会被判断：只有硬规则都过了、每项都判断过，结论才是 `ok`。默认包和内置规矩里给人看的文字，不再出现内部用词和字段路径。
- **判断器可插拔，绝不阻塞。** `a2h judge set --type llm|decision|command` 选择由谁判断：普通大模型（Anthropic，或用 `--base-url` 接入任意 OpenAI 兼容接口）、走通用 decision 协议的决策模型，或者任何读写 JSON 的程序。只保存存放密钥的环境变量名。每次检查只问一次，最多等 8 秒，不重试；没配判断器，或判断器失败、太慢时，`draft check` 立刻返回 `unjudged` 并附上 `judge_prompt`，`a2h draft judge --check-id <id> --file answers.json [--by subagent|agent_self]` 记录回答（每项都要答，引用必须是草稿里的原文）。检查记录写明由谁判断。见 `docs/judge.zh-CN.md`。
- **审批队列。** `a2h approval request --check-id <ck> [--note]` 把要本人过目的草稿放进队列（同一个检查重复提交返回同一条）。本人可以先改正文再通过（改过的会重新检查，本人的批准就代表语气没问题），也可以附一句原因退回；在网页「待处理」里处理，或用 `a2h approval approve|reject`。agent 用 `a2h approval wait --id <ap> --timeout 10m` 等结果。消息记录会关联审批。
- **说话要点。** `a2h brief get --to <id> --plain`、`GET /api/people/{id}/guide?about=<场景>` 和 `GET /api/groups/{id}/guide` 给出五到八句人话，说明跟某个人说话要注意什么（「称呼：……」「先说结论，最多 3 行」「坏消息：发出去之前要你先过目」「不能谈：……」），每句写明来自哪条规矩或设置。结果是确定的，不调用模型。
- **规矩想挂在哪就挂在哪。** 规矩和设置可以挂在所有人、某个角色、某个**标签**、某个群或某一个人上。`a2h rule add|update|remove --scope … --kind must|should|avoid|no_topic|approve --text "……" [--why]` 用一句话写规矩（引号里的词、行数或字数限制会自动变成程序检查）；`a2h rule off|on --id … --for <联系人>`；`a2h knob set`；`a2h tag list|add|update|remove`（改名时联系人和规矩作用域一起改；标签直到删除才消失）。`a2h contact rules --id <联系人>` 列出一个人身上的全部规矩和设置，以及各自的来源和状态（`active`、`off`、`overridden`，群规矩带 `only_in`）；`a2h rule scope` 显示某个作用域覆盖哪些人。
- **新的工作台。** 四个页面加设置：待处理（审批、待确认的人、没检查就发出去的消息）、人（搜索、筛选、批量加减标签和角色、新建和编辑联系人和群）、规矩（按挂在哪组织，含标签管理）、消息（发了什么、语气由谁判断）。一个人的页面显示说话要点、全部规矩及来源，以及按新结论显示的「试写一条」；设置里配置判断器。全部是人话，中英文都有。见 `docs/ui.zh-CN.md`。
- **本地接口。** 规矩、设置、标签、联系人、群、一个人的全部规矩和说话要点、作用域成员、审批和判断器的接口；所有写接口都要登录并检查 Origin，都支持 `?dry_run=1`。见 `docs/api.md`。

## v0.4.0

Released 2026-12-11. a2h now sets itself up from the chats the user already has: an agent finds the user's Lark/Feishu, Slack and email connections, a2h merges who they talk to across platforms and guesses roles and familiarity with evidence, the agent asks only what cannot be guessed, and the user confirms the result in the browser. Messages get a shape: a conclusion first, details that expand, and a footer saying an agent sent it, rendered as Feishu cards, Slack threads or plain text. And the agent can ghostwrite in the user's own voice, behind guardrails that keep it honest and ask the user before anything risky.

**Upgrading.** The database migrates in place to schema 12 the first time the new a2h opens it; policy packs stay at format 3. **New: `a2h setup`.** On a new or nearly empty address book, start with setup (the `a2h-setup` skill; INSTALL.md, section 6). **Ghostwriting is off** until the user turns it on for someone. **Every brief now has the must rule `no_denying_agent`**, for everyone and in every mode: a draft such as "I'm not a bot" that used to pass is now blocked (exit 22). **Checks made before this version cannot be rendered**: `draft render` answers `check_not_renderable`; run `draft check` again.

- **Guided setup.** `a2h setup` fills the address book from the user's own chats. The agent asks for consent, reads Lark/Feishu, Slack, email or other apps with the connections it already has (`a2h setup sources`; a2h never reads other apps' credentials or files) and writes `candidates.json`: names, account ids, counts, dates and short conclusions, never message text. `a2h setup import` merges the same person across platforms, matches existing contacts (updated, not duplicated) and guesses role, familiarity and clearance with evidence. The agent asks only what a2h cannot guess (no clue, contradicting clues, an external person's clearance, a possible duplicate), at most two rounds; `a2h setup apply` writes guesses and answers as one policy version, and contacts get readable ids (`c_wang` from a Chinese surname). New skill `a2h-setup`; `a2h-communicate` suggests setup when the address book has fewer than five people. See `docs/setup.md`.
- **Guess first, confirm in the browser.** `a2h setup review` opens the Setup review page: progress, evidence and per-person edits, with Confirm all; `a2h setup status --wait` returns when the user confirms. Until then, guessed values show `confirmed_by_user: false` with `guessed` and `evidence` on contacts (a Guessed tag and a Confirm button in the workbench), and briefs that use them warn `guessed_values` without blocking.
- **Avatars.** Setup imports avatars (`avatar_file`, or an https `avatar_url` with `--fetch-avatars`; a2h makes no network request otherwise); `contact update --avatar <file>` and `--avatar-clear`. PNG, JPEG or WebP up to 256 KB, told by their bytes; shown in the workbench, kept on this machine and never exported.
- **Message format.** Layered messages put the conclusion first and the details behind an expander, with a footer saying an agent sent it (`format.layout`, `format.details_max_lines`, `identity.footer`; channels declare their capabilities). Briefs carry a `format` section. `a2h draft render --check-id <id> [--channel lark|slack|text]` renders a passing check as a Feishu card, a Slack message with the details in its thread, or plain text, so what is sent is what was checked. The workbench previews layered drafts and footers.
- **Ghostwriting.** `identity.mode: as_user` (on a role, contact, group or channel, never globally) lets the agent write in the user's own voice, without the footer. `a2h contact update --identity-mode as_user` turns it on for one person and is refused unless the same change ran with `--dry-run` first, so the agent asks the user. Briefs then carry a `voice` section (length, punctuation, emoji, openings and closings, how the user addresses the person, example sentences, each with its source), and draft checks add a `voice_match` hint that never changes the verdict. See `docs/policy.md`.
- **Guardrails.** Never deny being an agent: the must rule `no_denying_agent` blocks drafts like "I'm not a bot" or "this is really me", in English or Chinese, in every mode. Customers and partners are not ghostwritten for unless their own contact entry says so (with an `as_user_external` warning, already in the dry run). A message is ghostwritten only if every recipient is. Ghostwritten bad news, push-back, apologies, decisions, commitments, money, personnel and sensitive topics need the user's approval. Messages record their `layout` and `identity`; `message log list --identity as_user` and the workbench's records page show the ghostwritten ones.
- **Writing style.** With the user's consent, setup keeps statistics of how the user writes (lengths, punctuation and emoji habits, openings and closings, catchphrases, how they address each person) as a read-only `style_observed` on contacts; never message text. `a2h style show [--contact <id>]` shows it with the example sentences the user picked; `a2h style example add|remove` manages them (at most 50 characters each). Kept on this machine only, never exported.
- **HTTP.** For the workbench: `GET /api/setup`, `POST /api/setup/confirm`, `PATCH /api/setup/candidates/{id}`, `GET /api/contacts/{id}/avatar`, `POST /api/contacts/{id}/confirm`, `GET /api/style`, `POST /api/style/examples`, `DELETE /api/style/examples/{id}`, and `identity` on `GET /api/messages`. All need the UI session and are not cached.
- Migrations 0011 (setup sessions, guess marks, observed style and examples) and 0012 (message layout and identity).

**中文**

发布日期：2026-12-11。a2h 现在可以用用户已有的聊天来完成设置：agent 找到用户的飞书、Slack 和邮件连接，a2h 把用户在各个平台上聊过的人合并起来，推测角色和熟悉程度并给出依据，agent 只问猜不出来的，最后用户在浏览器里确认。消息也有了固定的形式：先写结论，细节可以展开，页脚注明由 agent 代发，可以渲染成飞书卡片、Slack 话题回复或纯文本。agent 还可以用用户自己的口吻代笔，并有护栏保证不冒充本人、有风险的内容先请用户审批。

**升级说明。** 新版第一次打开数据库时会原地迁移到 schema 12；策略包仍是格式 3。**新增 `a2h setup`。** 通讯录是空的或者人很少时，建议先走 setup（`a2h-setup` 这个 Skill；见 INSTALL.zh-CN.md 第 6 节）。**代笔默认关闭**，要用户为具体的人打开。**所有简报现在都有 must 规则 `no_denying_agent`**，对所有人、任何模式都生效：以前能通过的「我不是机器人」这类草稿，现在会被拦下（22）。**旧版本留下的检查记录不能渲染**：`draft render` 会返回 `check_not_renderable`，重新执行一次 `draft check` 即可。

- **引导式 setup。** `a2h setup` 用用户自己的聊天来填通讯录。agent 先征得同意，用它已有的连接读飞书、Slack、邮件等（`a2h setup sources`；a2h 从不读其他软件的凭据和文件），生成 `candidates.json`：名字、账号 id、数量、日期和简短的结论，不含任何消息正文。`a2h setup import` 把同一个人跨平台合并，匹配已有联系人（更新而不是新建），并推测角色、熟悉程度和知悉级别，每条都带证据。agent 只问 a2h 猜不出来的（没有线索、线索矛盾、外部的人的知悉级别、可能重名），最多两轮；`a2h setup apply` 把推测和回答写成一个策略版本，联系人的 id 也更好认（中文名按姓氏生成，例如 `c_wang`）。新增 Skill `a2h-setup`；通讯录少于 5 人时，`a2h-communicate` 会建议先做 setup。见 `docs/setup.zh-CN.md`。
- **先猜后调，在浏览器里确认。** `a2h setup review` 打开「导入确认」页：显示进度和依据，可以逐个修改，也可以全部确认；用户确认后 `a2h setup status --wait` 返回。在那之前，推测出来的值在联系人上显示为 `confirmed_by_user: false`，并带 `guessed` 和 `evidence`（网页上是「推测」标签和「确认」按钮）；简报用到推测值时给出 `guessed_values` 警告，不阻断。
- **头像。** setup 可以导入头像（`avatar_file`，或者加 `--fetch-avatars` 下载 https 的 `avatar_url`；除此之外 a2h 不联网）；`contact update --avatar <文件>` 和 `--avatar-clear`。只收不超过 256 KB 的 PNG、JPEG、WebP，按文件内容判断；网页上会显示，只留在本机，不导出。
- **消息格式。** 分层消息先写结论，细节放在可展开的部分，页脚注明由 agent 代发（`format.layout`、`format.details_max_lines`、`identity.footer`；渠道声明自己支持哪些能力）。简报里有 `format` 一节。`a2h draft render --check-id <id> [--channel lark|slack|text]` 把通过检查的草稿渲染成飞书卡片、细节放在话题回复里的 Slack 消息或纯文本，保证发出去的就是检查过的内容。网页可以预览分层消息和页脚。
- **代笔。** `identity.mode: as_user`（只能设在角色、联系人、组或渠道上，不能全局设置）让 agent 用用户自己的口吻写，不带页脚。`a2h contact update --identity-mode as_user` 为某个人打开代笔；没有先用 `--dry-run` 跑过同样的改动会被拒绝，所以 agent 必须先问用户。代笔时简报多了 `voice` 一节（长度、标点、表情、开头和结尾、对这个人的称呼、例句，每项都标明来源），草稿检查多了 `voice_match` 提示，不影响结论。见 `docs/policy.md`。
- **护栏。** 不否认自己是 agent：must 规则 `no_denying_agent` 在任何模式下都会拦下「我不是机器人」「我是本人」这类中英文草稿。客户和外部合作方默认不代笔，除非在他们自己的联系人上打开（会给出 `as_user_external` 警告，`--dry-run` 时就有）。一条消息只有所有收件人都是代笔时才代笔。代笔的坏消息、反驳、道歉、决策、承诺、涉及钱、人事和敏感类别的内容都要用户本人审批。消息记录会记下 `layout` 和 `identity`；`message log list --identity as_user` 和网页的记录页可以查看代笔发出的消息。
- **说话习惯。** 在用户同意的前提下，setup 记下用户写消息的统计（长度、标点和表情的习惯、开头和结尾、口头禅、对每个人的称呼），作为联系人上只读的 `style_observed`；不存消息正文。`a2h style show [--contact <id>]` 连同用户挑的例句一起显示；`a2h style example add|remove` 管理例句（每句不超过 50 字）。只留在本机，不导出。
- **HTTP 接口。** 为网页新增：`GET /api/setup`、`POST /api/setup/confirm`、`PATCH /api/setup/candidates/{id}`、`GET /api/contacts/{id}/avatar`、`POST /api/contacts/{id}/confirm`、`GET /api/style`、`POST /api/style/examples`、`DELETE /api/style/examples/{id}`，`GET /api/messages` 支持 `identity` 筛选。都需要网页登录，并且不缓存。
- 迁移 0011（setup 会话、推测标记、说话习惯和例句）和 0012（消息的分层格式和身份）。

## v0.3.0

Released 2026-12-10. a2h now knows the groups and projects people work in and who handles what, so an agent can find the right person for a matter and write to a group chat. It knows what each person may be told and blocks drafts that disclose more, and it sorts replies so that a quick "thanks" does not need the full workflow, while an agent fetches each brief once and keeps it.

**Upgrading.** The database migrates in place to schema 10 the first time the new a2h opens it; policy packs move to format 3, and formats 1 and 2 still load. **After upgrading from v0.2, run `a2h sensitivity add --defaults`** (try `--dry-run` first; `--lang zh|en`): an upgraded database has no sensitivity categories, so until then nothing is withheld and briefs and checks warn `no_sensitivity_categories`. `brief get --if-changed-since <policy_version>` still works (any policy change counts as a change, and the first call after upgrading returns a full brief once); prefer `--if-none-match <brief_etag>`, which only reports a change when that brief changes.

- See clearance and its source in the web workbench, inspect withheld categories in briefs, and see which terms caused a draft to be blocked.
- Browse contact facts and groups in the web workbench, preview a group chat’s brief, and find who to ask from the command palette.
- Switch the web workbench between English, Simplified Chinese, and the system language without losing your current work.
- **Who handles this?** `a2h contact find --about "<the matter>"` proposes people with a score, reasons and a fallback (their manager), without a model: roles in the groups the question names first, then responsibilities, title, org, aliases, searchable attributes and notes. Nobody matching is an empty list and a suggestion to ask the user. See `docs/contacts.md`.
- **Facts about people.** Contacts gain `aliases`, `responsibilities`, `familiarity` (stranger, acquaintance, familiar, close) and `reports_to` (`contact get` lists direct reports and the groups a contact is in). Record facts; the policy works out the tone.
- **Familiarity.** A familiarity layer shifts formality, warmth and directness relative to the role and never changes limits, so a close boss is still kept short. Both default packs set the four levels and add rules for first contact and for people you know well. `contact familiarity suggest` proposes a level from the message log without writing.
- **Groups and chats.** `a2h group …` manages projects, teams and chats, each member's role in them and key members. A chat is a recipient for `brief get`, `draft check`, `contact reach` and `message log add`: its brief combines the chat with each key member resolved alone, so a boss in the chat still limits the message, and lists who to @. Default packs add `group_no_private` and `group_mention_actor` for chats. Platforms list their group chat fields (`chat_id`, `chatroom_id`, `channel_id`, ...).
- **Custom attributes.** `a2h attribute define|list|remove` and `--attr name=value`. Every attribute has a description; an undefined name is exit 2 `unknown_attribute` naming the closest ones. Rules can target `attr:<name>=<value>`.
- **Short replies.** `draft check --scenario` is optional: without it only general and personal rules apply, the output says `scenario: null` with a `no_scenario` warning, and the check is still recorded (also for `POST /api/draft/check`). Every check reports `ack_only`, a hint that the text is a bare acknowledgement ("Thanks!", "Got it, Dana"); a locale layer's `acknowledgements` replaces the default words (migration 0009). The skill sorts replies into three tiers: bare acknowledgement, short reply, full workflow; agreeing to a request is never a bare acknowledgement.
- **Brief caching.** Every brief has a `brief_etag` that changes only when what it says changes. `brief get --if-none-match <etag>` answers `{unchanged: true}` while it holds, `brief get --compact` gives a short form about half the size, and `draft check --brief <etag>` checks against the current policy as always and, if the brief changed since, warns `brief_stale` with just the `brief_changes`. The brief is for writing well, the check for safety. Over HTTP: `if_none_match`, `compact` and `brief`. Migration 0010 keeps brief snapshots by etag.
- **Clearance and sensitivity.** Each person has a clearance (public, internal, confidential, restricted) from their role, overridable with `contact update --clearance`; raising it warns `clearance_raised`. Sensitivity categories (`a2h sensitivity …`; the default packs ship compensation, fundraising, personnel changes, contract terms, non-public financials and unreleased plans) say which information needs which clearance. Briefs list what is withheld under `disclosure`, and the new `disclosure` check blocks a draft that mentions a withheld category, naming whose clearance limits it; a chat counts as its lowest member. `a2h disclosure check --to <id> --topic "<question>"` answers whether a topic may be discussed before replying. A new role `intern` (public) extends `report`. Migration 0008 gives the default roles of an upgraded store their clearance; sensitivity categories are not added to an upgraded store. After upgrading from v0.2, run `a2h sensitivity add --defaults` (see Upgrading); `disclosure check` then says it cannot tell instead of allowing.

**中文**

发布日期：2026-12-10。a2h 现在知道每个人在哪些组和项目里、谁负责什么，agent 可以按事情找到该找的人，也可以往群里发消息。它知道每个人能知道到什么程度，草稿透露得太多会被拦下；回复也分了档，一句「谢谢」不用走完整流程；简报取一次就能一直用。

**升级说明。** 新版第一次打开数据库时会原地迁移到 schema 10；策略包升级到格式 3，格式 1 和 2 仍能读取。**从 v0.2 升级后请执行 `a2h sensitivity add --defaults`**（可以先加 `--dry-run` 看看；`--lang zh|en`）：升级后的库里没有敏感类别，在那之前什么都不会被拦下，简报和检查都会带 `no_sensitivity_categories` 警告。`brief get --if-changed-since <policy_version>` 仍然可用（策略里任何改动都算变化，升级后第一次也会多返回一次完整简报）；推荐改用 `--if-none-match <brief_etag>`，只有这份简报本身变了才算变化。

- 网页工作台可查看知悉级别及其来源、简报不能提的类别，以及触发草稿拦截的关键词。
- 网页工作台可查看联系人的职责、汇报关系和所在的组，预览群简报，并用命令面板按事情找人。
- 网页工作台可随时切换中文、英文或跟随系统，保留当前草稿和筛选。
- **这件事该找谁。** `a2h contact find --about "<事情>"` 给出候选人、得分、理由和替补（汇报对象），不调用大模型：先看问题里提到的组和组内角色，再看职责、职位、组织、别名、可搜索的自定义属性和备注。没有命中时返回空列表，并建议去问用户。见 `docs/contacts.zh-CN.md`。
- **联系人的事实。** 联系人新增 `aliases`、`responsibilities`、`familiarity`（stranger、acquaintance、familiar、close）和 `reports_to`；`contact get` 会列出直接下属和他所在的组。只录事实，语气由策略来算。
- **熟悉程度。** 熟悉程度层只在角色的基础上调整正式程度、温度和直接程度，不改任何上限，所以再熟的老板也照样要写短。中英默认策略包都给四档设了调整，并加了第一次联系和很熟时的规则。`contact familiarity suggest` 根据消息记录给出建议，不写入。
- **组和群。** `a2h group …` 管理项目、团队和群，以及每个成员的组内角色和关键成员。群可以作为 `brief get`、`draft check`、`contact reach` 和 `message log add` 的收件对象：群简报把群本身和单独解析的每个关键成员合并起来，老板在群里时群消息也受他的限制，并告诉你该 @ 谁。默认策略包为群加了 `group_no_private` 和 `group_mention_actor` 两条规则。平台注册表列出了群标识字段（`chat_id`、`chatroom_id`、`channel_id` 等）。
- **自定义属性。** `a2h attribute define|list|remove` 和 `--attr name=value`。每个属性都必须有说明；写入未定义的属性时退出码 2（`unknown_attribute`），并给出最接近的已有属性。规则可以用 `attr:<name>=<value>` 作为作用范围。
- **简短回复。** `draft check` 的 `--scenario` 改为可选：不填时只检查通用规则和个人规则，输出 `scenario: null` 并带 `no_scenario` warning，检查记录照常写入（`POST /api/draft/check` 同样支持）。每次检查都会给出 `ack_only`，提示这段文字是不是纯回应（「好的张总」「Thanks!」）；locale 层的 `acknowledgements` 可以替换默认的回应语列表（迁移 0009）。skill 把回复分成三档：纯回应、简短回复、完整流程；答应请求的回复不算纯回应。
- **简报缓存。** 每份简报都有 `brief_etag`，只在内容变化时才变。`brief get --if-none-match <etag>` 在没变时只返回 `{unchanged: true}`；`brief get --compact` 给出大约一半大小的精简版；`draft check --brief <etag>` 照常按当前策略检查，简报变了就给出 `brief_stale` 警告，只列出变化的部分 `brief_changes`。简报负责写得好，检查负责安全。HTTP 接口对应 `if_none_match`、`compact` 和 `brief`。迁移 0010 按 etag 保存简报快照。
- **知悉级别和敏感类别。** 每个人都有知悉级别（公开、内部、机密、绝密），默认来自角色，可以用 `contact update --clearance` 单独设置；提升级别会给出 warning `clearance_raised`。敏感类别（`a2h sensitivity …`；默认策略包带薪酬、融资与估值、人事变动、合同金额与商务条款、未公开财务数据、未发布产品计划）规定每类信息需要什么级别。简报在 `disclosure` 里列出不能提的类别，新的 `disclosure` 检查会拦截提到这些类别的草稿，并指出是谁的级别限制了它；群按最低的成员算。回答之前可以用 `a2h disclosure check --to <id> --topic "<问题>"` 先查能不能谈。新增角色 `intern`（实习生，公开级别），继承 `report`。迁移 0008 给升级后的库里的默认角色补上级别；敏感类别不会自动加到升级后的库里。从 v0.2 升级后请执行 `a2h sensitivity add --defaults`（见升级说明）；在那之前 `disclosure check` 会说明无法判断，而不是说可以谈。

## v0.2.0

a2h now knows who a person is on each platform and keeps a record of what was sent. It still does not send: agents send by their own means (an API, a CLI, computer use in a chat app, or a person) and record the result in a2h.

- **Platform accounts.** A contact can have accounts on Lark/Feishu, WeChat, WeCom, Slack, DingTalk, Teams, Telegram, WhatsApp, Discord or any other platform, several per platform told apart by a label, one of them preferred. Identifier fields (open_id, wxid, user_id, email, phone) are normalized, unique per platform and masked by default; descriptive fields (name, remark, nickname) help find the person in an app. Manage them with `a2h contact account set|remove` or `--account` on `contact add|update`; `a2h platform list` shows each platform's fields. See `docs/contacts.md`.
- **Reach.** `a2h contact reach --to <id> [--platform <p>]` returns how to find the person on that platform, unmasked, together with how to address them, their timezone and quiet hours. `brief get --channel <platform>` includes the same accounts. `contact find --account lark.open_id=...` finds who a message came from; `--query` also searches remarks and nicknames.
- **Web workbench.** See masked platform accounts in Contacts and browse recorded messages, their flags, and the linked draft checks in Records.
- **Message log.** `draft check` now returns a `check_id`. After sending, `a2h message log add --check-id ... --method ... --status ...` records who it went to, on which account, the text (or only its hash with `--no-text`), the approval and the outcome, failures included. Entries are flagged when the text changed after the check, when there was no check, and when a required approval is missing. `message log list|get|prune` read and clean up the log. See `docs/records.md`.
- **Upgrading from v0.1.0.** The database is upgraded in place (migrations 0005 and 0006). Policy packs are now written as format 2 and format 1 packs are still read. The identity kinds `lark_open_id`, `lark_union_id` and `slack_user_id` become account fields; `--identity` with them still works and returns a deprecation warning.
- **Agent skill and examples.** The skill now covers reach, sending by your own means, logging every send and looking up who wrote to you. Both example address books have platform accounts, including WeChat.
- **Help.** `a2h --help` folds the contact and message commands into one line each; `a2h contact` and `a2h message` list them.
- Quiet hours in a multi-recipient brief cover every recipient's configured windows, including windows that cross midnight.
- Find communication scenarios with `a2h scenario list --query <text>`. The default descriptions clarify when to report a setback, decline a request, or apologize.

**中文**

a2h 现在知道一个人在各个平台上是谁，并且会记下发了什么。a2h 仍然不负责发送：Agent 用自己的方式发（API、CLI、在聊天软件里用 computer use，或者由人来发），发完把结果记到 a2h。

- **平台账号。** 联系人可以有飞书、微信、企业微信、Slack、钉钉、Teams、Telegram、WhatsApp、Discord 或其他任何平台的账号；同一平台可以有多个，用 label 区分，其中一个设为首选。标识字段（open_id、wxid、user_id、邮箱、手机号）会规范化，在同一平台内唯一，默认打码；描述字段（名字、备注名、昵称）用来在软件里找到人。用 `a2h contact account set|remove` 或 `contact add|update` 的 `--account` 管理；`a2h platform list` 列出每个平台的字段。详见 `docs/contacts.zh-CN.md`。
- **定位。** `a2h contact reach --to <id> [--platform <平台>]` 返回在这个平台上怎么找到这个人（不打码），以及称呼、时区和免打扰时段。`brief get --channel <平台>` 也会带上这些账号。`contact find --account lark.open_id=...` 用来查出消息是谁发来的；`--query` 也会搜索备注名和昵称。
- **网页工作台。** 在通讯录按平台查看默认打码的账号，在记录页筛选消息并查看标记与关联的草稿检查。
- **消息记录。** `draft check` 现在会返回 `check_id`。发完以后用 `a2h message log add --check-id ... --method ... --status ...` 记下发给了谁、用的哪个账号、文本（加 `--no-text` 只存哈希）、审批情况和结果，发送失败也要记。检查之后改过文本、没有检查、或缺少必需的审批时，记录会带上标记。`message log list|get|prune` 用来查看和清理记录。详见 `docs/records.zh-CN.md`。
- **从 v0.1.0 升级。** 数据库原地升级（迁移 0005 和 0006）。策略包改用格式 2 写出，格式 1 仍然可以读取。身份类型 `lark_open_id`、`lark_union_id`、`slack_user_id` 变成平台账号的字段；`--identity` 继续支持它们，但会给出弃用提示。
- **Agent Skill 与示例。** Skill 新增：定位联系人、用自己的方式发送、每次发送都记录、收到消息先查出对方是谁。中英文两套示例通讯录都补上了平台账号，包括微信。
- **帮助。** `a2h --help` 把联系人和消息相关的命令各折叠成一行；`a2h contact`、`a2h message` 会列出全部子命令。
- 多收件人简报合并每个人的免打扰时段，包含跨午夜的时段。
- 用 `a2h scenario list --query <文本>` 查找沟通场景。默认说明进一步区分汇报坏消息、婉拒请求和道歉。

## v0.1.0

First release: a local CLI and SQLite store that tells AI agents how to write to specific people, and checks their drafts before anything is sent. a2h does not send messages yet.

- **Policy as data.** Principles, relationship roles, scenarios, channels, contacts and rules live in one SQLite file (`$A2H_HOME/a2h.db`, created owner-only). Load and export them as YAML policy packs with `a2h policy validate|apply|export`; apply is declarative, idempotent and versioned, and `--dry-run` previews every write.
- **Contacts and identities.** `a2h contact add|get|list|find|update|delete|link|unlink|merge`. Phone numbers are stored in E.164 and emails in lower case; one identity belongs to one contact. Phone numbers and emails are masked in all output, including errors, unless you pass `--reveal`.
- **Briefs.** `a2h brief get --to <contact> --scenario <id>` merges global, locale, role chain, scenario, channel and contact layers into one brief: style settings, must/should/avoid rules, a template, the checks that will run and whether a human must approve. Every item says where it came from; limits only tighten; several recipients get the strictest result. `--if-changed-since` returns `{"unchanged": true}` while the policy has not changed.
- **Draft checks.** `a2h draft check` runs exactly the brief's checks on a structured or plain-text draft and exits 0 (pass), 20 (revise) or 22 (blocked), with evidence and a concrete suggestion for each failure. Twelve checkers: length in characters and lines, forbidden and required terms, forbidden patterns, emoji, questions, mentions, allowed link domains, promise words, credentials and language. Credentials are masked everywhere in the output.
- **Web interface.** `a2h ui` serves a local workbench on your own machine only, opened through a one-time link it prints: try a draft against the checks, preview briefs, and browse contacts read-only. See `docs/ui.md`.
- **Negated promises.** The promise-word check skips a promise word right after a negation in the same clause, so "can't guarantee" no longer counts as a promise, and the same holds in Chinese. Negation words are configured per locale in the policy.
- **English and Chinese.** `a2h init --lang en` loads an English default policy written for English-speaking workplaces; `a2h init` loads the Chinese one. Check messages follow the recipient's locale.
- **Locale.** Contacts have a BCP 47 locale, and policy packs can give each locale its own settings and rules for local ways of writing (how people are addressed, how directly you say no). Recipients with different locales in one brief get a warning.
- **Agent skill and examples.** `skills/a2h-communicate` teaches agents the find, brief, draft, check and hand-over workflow. `examples/` (Chinese) and `examples/en/` (English) hold synthetic address books and drafts that pass, need revision and get blocked.
- **Built for agents.** Noun-verb commands with long flags, JSON on stdout, JSON errors on stderr, fixed exit codes, `a2h schema` to discover every command, never interactive.

**中文**

第一个版本：一个本地 CLI 加一个 SQLite 文件，告诉 AI Agent 该怎么给具体的人写消息，并在发出前检查草稿。a2h 目前还不发送消息。

- **策略即数据。** 原则、关系角色、场景、渠道、联系人和规则都存在一个 SQLite 文件里（`$A2H_HOME/a2h.db`，仅属主可读写）。用 `a2h policy validate|apply|export` 以 YAML 策略包导入导出；apply 是声明式、幂等的，每次变更都有版本，所有写操作都能用 `--dry-run` 预览。
- **联系人与身份。** `a2h contact add|get|list|find|update|delete|link|unlink|merge`。手机号存成 E.164，邮箱存成小写；一个身份只属于一个联系人。除非加 `--reveal`，所有输出（包括错误信息）里的手机号和邮箱都会打码。
- **简报。** `a2h brief get --to <联系人> --scenario <场景>` 把全局、locale、角色链、场景、渠道和联系人各层合成一份简报：风格设置、must/should/avoid 规则、结构模板、将要执行的检查，以及是否需要本人审批。每一项都标明来源；数值上限只收紧；多个收件人时取最严。`--if-changed-since` 在策略没有变化时只返回 `{"unchanged": true}`。
- **草稿检查。** `a2h draft check` 对结构化或纯文本草稿执行简报里的全部检查，退出码 0（通过）、20（需修改）或 22（被拦截），每条未通过的检查都给出原文证据和具体的修改建议。共 12 个检查器：字数和行数、禁用词和必含词、禁用模式、表情、问题数、@ 人数、链接域名白名单、承诺用语、凭证和语言。输出里的凭证一律打码。
- **Web 界面。** `a2h ui` 在本机启动一个工作台，只能用它打印的一次性链接打开：可以试检草稿、预览简报、只读浏览通讯录。详见 `docs/ui.zh-CN.md`。
- **识别否定。** 承诺用语检查会跳过同一分句里紧跟在否定词后面的承诺词，「不能保证」「can't guarantee」不再算承诺。否定词在策略里按 locale 配置。
- **中文与英文。** `a2h init` 载入中文默认策略，`a2h init --lang en` 载入按英语职场习惯写的英文默认策略。检查提示的语言跟随收件人的 locale。
- **Locale。** 联系人有 BCP 47 格式的 locale；策略包可以为每个 locale 配置自己的设置和规则，用来表达当地的沟通习惯（怎么称呼人、说「不」有多直接）。同一份简报里收件人 locale 不一致时会给出提醒。
- **Agent Skill 与示例。** `skills/a2h-communicate` 教 Agent 走「找人、拿简报、写草稿、检查、交给本人」的流程。`examples/`（中文）和 `examples/en/`（英文）提供虚构通讯录，以及分别会通过、需要修改和被拦截的草稿。
- **为 Agent 设计。** 名词-动词结构的命令、只用长参数、stdout 输出 JSON、stderr 输出 JSON 错误、固定的退出码、用 `a2h schema` 查看所有命令、全程不交互。
