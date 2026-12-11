# Changelog

All notable changes for users of a2h. Each version has the English notes first, then the same notes in Chinese after a `**中文**` line.

## Unreleased

- **No rule is built in any more.** `no_insults`, `no_denying_agent` and `no_disclosure_above_clearance` are ordinary global must rules in both default packs, with their checks written on the rule. They show in `rule list`, `/api/rules` and under Everyone on the Rules page, and can be changed, turned off for someone or removed like any other rule. a2h checks only the rules the policy holds: remove `no_insults` and insults are no longer checked; remove `no_disclosure_above_clearance` and nothing is blocked by how much a recipient may know (sensitivity categories and clearances stay, so adding the rule back makes it work again). An existing database gets the three rules once, the first time a2h opens it, as a policy version with source `migration`; ids already taken are left alone.
- **Any rule can be turned off for one person.** `can_turn_off` is true for every rule. Turning off a must, no_topic or approve rule needs confirmation: `a2h rule off ... --yes` (exit 2 `confirmation_required` without it), or `?confirm=1` over HTTP; the dry run carries a `warning` to show the user. A pack's `disable_rules` may now name must rules.
- **Removed:** the `builtin` field of rule views and the `a2h` source layer; Everyone (`global`) is the widest layer.
- Open the workbench with a sign-in button so link previews leave the one-time entry available. Expired browser sessions show recovery instructions.

**中文**

- **不再有内置规则。** `no_insults`、`no_denying_agent`、`no_disclosure_above_clearance` 现在是中英文默认策略包里普通的全局“一定要遵守”的规矩，检查写在规矩上。它们出现在 `rule list`、`/api/rules` 和规矩页的“所有人”下，和别的规矩一样可以修改、只对某人关掉或删除。a2h 只检查策略里有的规矩：删掉 `no_insults`，就不再检查骂人；删掉 `no_disclosure_above_clearance`，就不会再因为对方能知道的范围拦下草稿（敏感类别和可知范围的数据都还在，把规矩加回来就又生效）。已有的数据库第一次被打开时，会把这三条加进去一次，记为来源是 `migration` 的一个策略版本；已经有同名 id 的不动。
- **任何规矩都可以只对某个人关掉。** 每条规矩的 `can_turn_off` 都是 true。关掉一定要遵守、不能提或要本人过目的规矩需要确认：`a2h rule off ... --yes`（不加会以退出码 2 `confirmation_required` 结束），HTTP 加 `?confirm=1`；先试运行会返回一句 `warning`，给用户看。策略包里的 `disable_rules` 现在也可以写一定要遵守的规矩。
- **去掉：** 规矩视图里的 `builtin` 字段和来源层 `a2h`；“所有人”（`global`）是最宽的一层。
- 打开工作台入口后，点击按钮才登录，链接预览不会消耗一次性入口。浏览器会话失效时，页面会给出恢复方法。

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
