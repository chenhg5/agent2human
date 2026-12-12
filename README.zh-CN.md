<h1 align="center">agent2human</h1>
<p align="center"><b>让你的 Agent 按规矩跟真人沟通。</b></p>
<p align="center">
  <a href="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml"><img src="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/chenhg5/agent2human/releases/latest"><img src="https://img.shields.io/github/v/release/chenhg5/agent2human" alt="最新版本"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT license"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.26 or later"></a>
</p>
<p align="center"><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="INSTALL.zh-CN.md">安装指南</a></p>

Claude Code 和 Codex 都能替你起草消息。一群 Agent 一起干活，一个找错人，一个把同一件事问了三遍，另一个跟客户说「周四一定交」。老板收到长篇汇报，客户收到随手写的消息，内部排期或 token 还可能被发出去。通讯录、个人偏好和可执行的规则，靠一段提示词很难管住。

**a2h 是一个本地 CLI，数据存在一个 SQLite 文件里。** 你可以配置通用原则、关系角色、消息格式、通讯录和每个人的偏好。Agent 写之前用 `a2h brief get` 查「对这个人该怎么说」，写完用 `a2h draft check` 按同一份策略逐条检查。

![a2h 工作台：张总的资料和沟通规矩](docs/images/ui-person-zh.png)

## 一条被 a2h 拦截的草稿

Agent 给张总汇报延期：

```text
张总好！🙂 支付接口联调延期了，我们一定周四搞定。
周五的演示要改成下周一吗？
要我通知李工吗？
需要我更新排期表吗？
```

**退出码 22 · 拦截。** 下面是实际运行中未通过的检查，证据和建议来自 CLI 输出。

| 规则 · 来源 | 证据 | 修改建议 |
| --- | --- | --- |
| `no_commitment`<br>`global` | 「一定」 | 去掉承诺用语「一定」：未经本人确认的日期、价格和范围改成「预计」「计划」（节选） |
| `boss_no_emoji`<br>`role:boss` | 「🙂」 | 去掉全部表情（现在 1 个） |
| `knob:length.max_lines`<br>`contact:c_zhang` | 「需要我更新排期表吗？」 | 压缩到 3 行：结论 + 影响 + 请求，现在 4 行 |
| `one_core_ask`<br>`global` | 「周五的演示要改成下周一吗？」<br>「要我通知李工吗？」<br>「需要我更新排期表吗？」 | 一条消息最多问 2 个问题（现在 3 个）：合并成一个核心请求（节选） |

改稿保留了影响和一个请求：

```text
张总，支付接口联调延期，周五演示可能受影响。
周四能否完成还在确认。
建议将演示改到下周一，您看可以吗？
```

**退出码 0 · 能发**（subagent 判断过语气之后；没配判断器时，第一次检查是退出码 21 `unjudged`）。张总的简报依然标有 `approval: required`。Agent 先把稿件交给有权确认的人过目，确认后用自己的方式发出，再用 `a2h message log add` 记一笔。a2h 本身不发送消息。

## 为什么用 a2h

### 看人下菜

用名字或角色找到张总、李工。给老板汇报延期可以限定三行、不用表情，和同级沟通则可以多问几个问题。Agent 每次写之前都能查到当前适用的偏好。

### 每项检查都能追溯

简报显示规则或风格设置的来源。检查结果给出规则 ID、草稿原文里的证据和修改建议。数值上限按最严格的适用限制合成。纯文本和结构化 JSON 草稿使用同一组检查。

### 为 Agent 设计的 CLI

遵循 [agent-cli-guide](https://github.com/Johnixr/agent-cli-guide)。用 `schema` 发现命令，标准输出返回数据，错误走 stderr，写操作可用 `--dry-run` 预览。Agent 可以按退出码决定下一步，CLI 全程不交互。

### 数据保存在本地

数据库在 `$A2H_HOME/a2h.db`，默认是 `~/.a2h/a2h.db`。CLI 和程序化检查都在本地运行，无需账号、API token 或模型调用。策略包支持 YAML 导入导出。

### 在任何平台上找到人，发完留下记录

a2h 不负责发送，Agent 用自己手上的方式发：接口、命令行、在微信或飞书里用 computer use，或者交给你。`a2h contact reach --to c_zhang --platform wechat` 告诉它该给哪个账号发、什么时候不该打扰。发完用 `a2h message log add` 记下发给了谁、发了什么，检查之后改过文本、没检查就发、缺少审批都会被标记出来。详见[联系人](docs/contacts.zh-CN.md)和[消息记录](docs/records.zh-CN.md)。

### 中文或英文

`a2h init` 载入中文默认策略，`a2h init --lang en` 载入英文默认策略。检查结果、修改建议和下一步提示都跟随收件人的 locale：中文团队看到的全是中文，英文团队看到的全是英文。locale 本身也是一个策略层：`zh-CN`、`en-US` 各自的称呼方式、说「不」的直接程度等表达习惯都放在这一层，而不是靠翻译。

## 五分钟上手

没有装 Go？可以[下载预编译二进制](INSTALL.zh-CN.md#下载预编译二进制)，也可以运行 `go install github.com/chenhg5/agent2human/cmd/a2h@latest`。

需要 Go 1.26 或更新版本、Git 和 Make。下面使用临时数据库和虚构联系人。

```sh
git clone https://github.com/chenhg5/agent2human.git
cd agent2human
make build
export PATH="$PWD/bin:$PATH"
export A2H_HOME="$(mktemp -d)"

a2h init
a2h policy apply --file examples/people.yaml
a2h contact find --query '张'
a2h brief get --to c_zhang
```

查询会返回 `c_zhang`。简报会列出三行上限、禁止表情和审批要求。用同一个联系人复现上面的两份草稿：

```sh
cat > "$A2H_HOME/before.json" <<'JSON'
{"text":"张总好！🙂 支付接口联调延期了，我们一定周四搞定。\n周五的演示要改成下周一吗？\n要我通知李工吗？\n需要我更新排期表吗？"}
JSON
cat > "$A2H_HOME/after.json" <<'JSON'
{"text":"张总，支付接口联调延期，周五演示可能受影响。\n周四能否完成还在确认。\n建议将演示改到下周一，您看可以吗？"}
JSON

rc=0
a2h draft check --to c_zhang --file "$A2H_HOME/before.json" --format json || rc=$?
test "$rc" -eq 22
a2h draft check --to c_zhang --file "$A2H_HOME/after.json" --format json
```

**给 Agent 安装请看 [INSTALL.zh-CN.md](INSTALL.zh-CN.md)。** 里面有两种安装方式、Skill 安装和验证步骤。更多可运行案例见[上手教程](docs/quickstart.zh-CN.md)和[示例](examples/README.zh-CN.md)。

## 工作原理

```mermaid
flowchart LR
    A["原则"] --> B["角色"] --> D["渠道"] --> E["联系人"]
    E --> F["a2h brief get"] --> G["Agent 起草"] --> H["a2h draft check"]
```

a2h 合成各层策略，生成带来源的简报、对成稿执行的检查项和审批建议。检查有四种结论：

| 退出码 | 结论 | Agent 的下一步 |
| --- | --- | --- |
| `0` | `ok`，能发 | 硬规则和语气都检查过了。需要审批时先拿到审批，用自己的方式发送，然后执行 `a2h message log add`。 |
| `20` | `revise`，改一下再发 | 按建议修改后重查。 |
| `21` | `unjudged`，语气还没判断 | 硬规则都过了，这不是拦截。起一个 subagent 按 `judge_prompt` 判断，再执行 `a2h draft judge`。配置了判断器（`a2h judge set`：普通大模型、决策模型或外部命令）时，a2h 会直接问它。 |
| `22` | `blocked`，不能发 | 停下来，先处理违反的硬规则。骂人、贬低人一定会被拦下。 |

## 命令一览

| 命令 | 用途 |
| --- | --- |
| `a2h init` | 创建数据库并加载默认策略。 |
| `a2h policy validate\|apply\|export` | 校验、加载或导出策略包。 |
| `a2h contact find\|get\|list` | 查找联系人和关系；`find --about` 给出某件事该找谁；`find --account` 查出某个平台账号是谁。联系人和账号管理见 `a2h contact`。 |
| `a2h group …` · `a2h attribute …` | 项目、团队和群，以及每个成员在里面担任什么；客户等级这类自定义属性。群可以作为收件对象。 |
| `a2h contact reach` · `a2h platform list` | 在某个平台上怎么找到这个人（账号不打码、免打扰时段）；已知平台及其字段。 |
| `a2h role\|rule\|format list\|get` | 查询策略目录。 |
| `a2h brief get` | 按收件人和可选渠道生成简报，并给出要用的消息格式。 |
| `a2h draft check` | 对草稿执行程序化检查，返回 `check_id`。 |
| `a2h message log add\|list\|get\|prune` | 记录用任何方式发出的消息，并查看记录。 |
| `a2h schema [command]` · `a2h version` | 发现命令或验证当前 CLI。 |

参数和示例见 [CLI 参考](docs/cli.md)和[策略包格式](docs/policy.md)。

## 本地网页界面

运行 `a2h ui` 打开本地工作台：每个人、每个群按来源列出的规矩和说话方式，发出前试写一条，检查模型设置，以及发过的消息记录。人和规矩都可以在这里修改。使用方式见[网页界面指南](docs/ui.zh-CN.md)。

### 界面一览

**按来源看规矩。** 工作沟通规矩包、语言、角色、标签和这个人自己的规矩分别列出。

![按来源列出的张总的规矩](docs/images/ui-rules-zh.png)

**试写一条。** 被拦下的词会标出来，同时显示对应规矩和修改建议。

![被拦下的草稿、标出的词和修改建议](docs/images/ui-try-zh.png)

**等你过目。** 待处理草稿写明为什么要你看，以及 agent 准备发什么。

![给张总的待过目草稿](docs/images/ui-approval-zh.png)

**消息格式。** 定好内容格子后，直接预览飞书卡片发出去的样子。

![周报格式及飞书卡片预览](docs/images/ui-format-zh.png)

## 路线图

- **当前可用。** 本地 Go CLI 和 SQLite 策略库、分层简报、程序化草稿检查、平台账号与 `contact reach`、消息记录、组和群、熟悉程度、自定义属性、`contact find --about`、Agent Skill、合成示例和本地网页工作台。
- **计划中。** 带校准的模型评审，之后增加事项跟踪和人工审批。渠道发送和收回复作为后续可选集成。

## 免责声明

a2h 按 MIT 许可证“原样”提供，不作任何担保。你应对自己和 Agent 如何使用 a2h、以及发出的消息负责：遵守适用法律和平台条款，尊重收件人的权利，包括隐私、同意、反垃圾信息规定，以及在要求时披露消息由自动化工具或 AI 撰写。不得将 a2h 用于违法或非法目的，包括欺诈、冒充、骚扰、发送垃圾信息、欺骗性操纵，或在缺乏合法依据时收集个人数据。作者不对滥用承担责任。

## 许可证

[MIT](LICENSE)
