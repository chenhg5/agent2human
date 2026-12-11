# 判断器：谁来判断语气和分寸

`a2h draft check` 用两种方式检查草稿。**硬规则**由程序检查：长度、禁用词、骂人、承诺、密钥。**要看语气和分寸的地方**需要读懂再判断：「坏消息有没有先讲影响和补救？」「有没有贬低人？」「有没有暗示不能说的事？」。每一项都是一个是或否的问题（`judge[].question`），由判断器回答。

只有硬规则都过了、而且每一项都回答「是」，结论才是 `ok`（退出码 0）。语义项还没判断时，结论是 `unjudged`（退出码 21）：硬规则没问题，语气还要再看一眼。这不是拦截。

## 没有判断器：交给 subagent

没配判断器，或者判断器失败、超时，`draft check` 会立刻返回 `unjudged`，并附上 `judge_prompt`：一段完整的提示词，包括要求、各项问题、草稿怎么称呼收件人以及他们和本人的关系，还有草稿本身。agent 把它交给一个 **subagent**（没写这份草稿的新上下文，例如 Claude Code 的 Task 或 Agent 工具、Codex 的子会话），再把回答交回来：

```sh
a2h draft check --to c_zhang --file draft.json      # 退出码 21，check_id 是 ck_0012
# subagent 按 judge_prompt 回答 {"answers": [...]}
a2h draft judge --check-id ck_0012 --file answers.json                  # 退出码 0、20 或 22
```

只有实在起不了 subagent 时，agent 才自己判断，并加上 `--by agent_self`。记录里写明是谁判断的：`model:<id>`、`decision:<id>`、`decision:typesafe/<模型>`、`command:<名字>`、`subagent`、`agent_self` 或 `none`。

### 判断器只判了一部分

判断器可以只回答一部分项，其余留空（`ok: null`；TypeSafe 对拿不准的项就是这样）。只要没有项不通过，结论仍是 `unjudged`（退出码 21），但 `judge_prompt` **只包含还没判的项**，`draft judge` 也只收这几项的回答，判断器已经给出的结果原样保留。回答判断器已经判过的项会被拒绝（退出码 2，`invalid_answers`，提示 already judged by ……）。记录里会写明两者，例如 `judged_by: decision:typesafe/jev-1.14.0+subagent`。所有判断器类型都是这样。

回答会被校验：每项都要答且只答一次，`ok` 是 true 或 false，并给出理由；判为不通过的项必须引用草稿原文，而且引用的原文必须真的出现在草稿里。编造的引用会被拒绝（退出码 2，`invalid_answers`）。

## 配置判断器

```sh
a2h judge set --type llm --provider anthropic --model claude-opus-5-5 --key-env ANTHROPIC_API_KEY
a2h judge set --type llm --provider openai --base-url https://llm.example.com/v1 --model my-model --key-env MY_LLM_KEY
a2h judge set --type decision --base-url https://decide.example.com/v1/decide --model decider-1 --key-env DECIDER_KEY
a2h judge set --type decision --provider typesafe --key-env TYPESAFE_API_KEY [--pass-above 0.65] [--fail-below 0.05]
a2h judge set --type command --command "/usr/local/bin/my-judge --fast"
a2h judge show      # 不会显示密钥；key_present 说明环境变量有没有设置
a2h judge test      # 用一条合成草稿试问一次
a2h judge eval --file examples/judge-eval/cases.json   # 在标注好的草稿上看它表现如何
a2h judge clear     # 回到 subagent 判断
```

a2h 只保存存放密钥的**环境变量名**，从不保存密钥本身；检查时才读取，密钥不会出现在输出、记录和错误信息里。每次检查只问判断器**一次**，最多等 8 秒（`--timeout` 可设 1 到 60 秒），不重试：判断器慢了或出错，检查就返回 `unjudged`，原因写在 `judge_error` 里，agent 不用等待。判断结果按判断器、草稿、问题和策略版本缓存。

判断器只会收到：草稿、各项问题，以及每位收件人的称呼和关系（角色）。不会收到账号、电话、邮箱和其他策略内容。

## 统一的输入和输出

所有类型的判断器收到同样的请求，返回同样的回答。

请求：

```json
{"lang": "zh",
 "draft": "张总，支付接口要延期两天……",
 "recipients": [{"address": "张总", "relation": "老板"}],
 "questions": [{"id": "no_insults", "question": "草稿是否没有贬低、嘲讽或指责收件人或任何人？", "strength": "must"},
               {"id": "conclusion_first", "question": "草稿是否做到了这条：先说结论或请求，再说原因和细节？", "strength": "should"}]}
```

回答（`ok: null` 表示判断不了，这一项仍算没判断）：

```json
{"answers": [{"rule_id": "no_insults", "ok": true, "quote": "", "reason": "语气平和。"},
             {"rule_id": "conclusion_first", "ok": false, "quote": "支付接口要延期两天", "reason": "请求放在了最后。"}]}
```

## 类型

- **`llm`**：普通大模型，由 a2h 组织提示词，要求它只回 JSON。`--provider anthropic` 走 Anthropic 的接口（用官方 Go SDK，可用 `--base-url` 指向代理）；`--provider openai` 向任意 OpenAI 兼容接口的 `<base-url>/chat/completions` 发请求（默认地址 `https://api.openai.com/v1`），带 `Authorization: Bearer <密钥>`。
- **`decision`**：决策模型，逐项拿到问题和候选答案，选一个。`--provider generic`（默认）按 a2h 通用的 decision 协议向 `--base-url` 发请求（设置了 `--key-env` 时带 `Authorization: Bearer <密钥>`）：

  ```json
  {"model": "decider-1", "lang": "zh", "draft": "……", "context": {"recipients": [...]},
   "decisions": [{"id": "no_insults", "question": "……", "strength": "must", "options": ["yes", "no", "cannot_judge"]}]}
  ```

  并读取 `{"decisions": [{"id": "no_insults", "choice": "yes", "evidence": "<引用>", "reason": "……"}]}`。`--provider typesafe` 走 TypeSafe 自己的接口（见下文）。
- **`command`**：外部命令。标准输入收到 JSON 请求，标准输出写出 JSON 回答，然后以 0 退出。私有模型、网关都可以这样接入。设置了 `--key-env` 时，密钥放在程序环境变量 `A2H_JUDGE_KEY` 里。退出码不是 0，或者输出不是回答 JSON，检查就会是 `unjudged`（`judge_failed`、`judge_bad_answer`）。

新的类型要在 `internal/adapter/judge/<类型>` 里实现 `port.Judge`，注册到 `judge.Types`（决策服务注册到 `judge.DecisionProviders`），并跑 `internal/port/judgetest` 里的契约测试。

## TypeSafe（Jev）

```sh
export TYPESAFE_API_KEY=...        # a2h 只保存变量名
a2h judge set --type decision --provider typesafe --key-env TYPESAFE_API_KEY
```

默认值：模型 `jev-1.14.0`（固定版本号，因为阈值是对着它调的；`jev-latest` 和 `jev-preview` 是别名，指向的版本会变）、地址 `https://api.typesafe.ai`、`--pass-above 0.65`、`--fail-below 0.05`。每次检查只向 `POST <地址>/v1/systemone` 发**一个请求**，带 `Authorization: Bearer <密钥>`：草稿、收件人（称呼和关系）和语言放在共用的 `state` 里，每个判断项发两道题：

- 一道是非题（`noul`），写明规矩；判定标准里写清「规矩不适用于这份草稿也算是」（比如一对一消息遇到关于群聊的规矩，或者根本没有提请求却遇到关于请求的规矩）。这样问，Jev 的误报大约少一半；
- 一道选择题：从草稿里挑出最明显违反这条规矩的一句，或者选 `none`。句子的切法保证每句都能在草稿里原样找到，不通过时就用它作为原文引用。

Jev 对是非题给出草稿符合规矩的概率 `p`：

| p | 结果 |
| --- | --- |
| 不低于 `--pass-above` | 通过 |
| 不高于 `--fail-below` | 不通过，引用挑出的那句（选了 none 就用第一句），理由里写 p |
| 两者之间 | 留空（`ok: null`）：「Jev 拿不准」或「Jev 倾向不行」，带上 p，交给 subagent 复核 |

`--fail-below` 特意定得很低：我们测下来，Jev 抓到的问题 p 多在 0.02 到 0.18，而误报的项最低到 0.03。只有 Jev 很确定的才直接判不通过，其余通过 `judge_prompt` 交给 subagent，这时它只包含这些项（见上文）。调高 `--fail-below`，Jev 自己定的会更多，但误报也更多；调低 `--pass-above`，交给 subagent 的项会更少。

出错时检查返回 `unjudged`，所有项都交给 subagent，只试一次：401（密钥被拒）、429（限流）、529（过载）都不重试；400 和 422 会带上 TypeSafe 给的说明，截短并去掉密钥。密钥在检查时才从环境变量读取，不会出现在输出、记录、错误信息和日志里。

费用和速度（2026 年 12 月用 `jev-1.14.0` 在 `examples/judge-eval` 的 15 份草稿上实测）：共约 4.9 万输入 token、0.9 万输出 token，平均每次检查约 3,300 输入 token（10 个判断项左右）。按每百万输入 token 0.042 美元、输出不收费计算，每次检查约 0.00014 美元，一万次检查约 1.4 美元。平均每次调用 94 毫秒，最慢 258 毫秒。

## 衡量判断器：`a2h judge eval`

`a2h judge eval --file <标注集.json> [--lang zh|en] [--cached]` 用当前配置的判断器把一组标注好的草稿都跑一遍。标注集是 `[{"id", "lang", "to", "text", "fail": [规矩 id]}]`（v0.11 之前的标注集里如果还有 `scenario`，会被忽略并给出提示）：`to` 是当前通讯录里的联系人，`fail` 列出这份草稿违反的规矩（正常草稿为空）。每份草稿都按 `draft check` 的方式检查，区别是即使有一定要遵守的规矩被程序判为不通过，也照样问判断器；什么都不记录，除非加 `--cached`，否则不用缓存。输出按规矩和总计统计判断器**抓到**（caught）、**漏掉**（missed）、**误报**（false_positives）、**拿不准**（unsure）和正确**通过**（passed）的数量；每份草稿给出结论、上述清单、`not_asked`（标注了但在这里不是判断项的规矩）、`program_failed` 和耗时；以及每次调用的平均和最长耗时，判断器返回用量时再加上 token 用量。联系人不存在的用例会列出来并带 `skipped`。`examples/judge-eval` 里有 15 份合成草稿可以直接用。
