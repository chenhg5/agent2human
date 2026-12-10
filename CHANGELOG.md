# Changelog

All notable changes for users of a2h. Each version has the English notes first, then the same notes in Chinese after a `**中文**` line.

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
