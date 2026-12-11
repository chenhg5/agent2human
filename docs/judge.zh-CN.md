# 判断器：谁来判断语气和分寸

`a2h draft check` 用两种方式检查草稿。**硬规则**由程序检查：长度、禁用词、骂人、承诺、密钥。**要看语气和分寸的地方**需要读懂再判断：「坏消息有没有先讲影响和补救？」「有没有贬低人？」「有没有暗示不能说的事？」。每一项都是一个是或否的问题（`judge[].question`），由判断器回答。

只有硬规则都过了、而且每一项都回答「是」，结论才是 `ok`（退出码 0）。语义项还没判断时，结论是 `unjudged`（退出码 21）：硬规则没问题，语气还要再看一眼。这不是拦截。

## 没有判断器：交给 subagent

没配判断器，或者判断器失败、超时，`draft check` 会立刻返回 `unjudged`，并附上 `judge_prompt`：一段完整的提示词，包括要求、各项问题、草稿怎么称呼收件人以及他们和本人的关系，还有草稿本身。agent 把它交给一个 **subagent**（没写这份草稿的新上下文，例如 Claude Code 的 Task 或 Agent 工具、Codex 的子会话），再把回答交回来：

```sh
a2h draft check --to c_zhang --scenario bad_news --file draft.json      # 退出码 21，check_id 是 ck_0012
# subagent 按 judge_prompt 回答 {"answers": [...]}
a2h draft judge --check-id ck_0012 --file answers.json                  # 退出码 0、20 或 22
```

只有实在起不了 subagent 时，agent 才自己判断，并加上 `--by agent_self`。记录里写明是谁判断的：`model:<id>`、`decision:<id>`、`command:<名字>`、`subagent`、`agent_self` 或 `none`。

回答会被校验：每项都要答且只答一次，`ok` 是 true 或 false，并给出理由；判为不通过的项必须引用草稿原文，而且引用的原文必须真的出现在草稿里。编造的引用会被拒绝（退出码 2，`invalid_answers`）。

## 配置判断器

```sh
a2h judge set --type llm --provider anthropic --model claude-opus-5-5 --key-env ANTHROPIC_API_KEY
a2h judge set --type llm --provider openai --base-url https://llm.example.com/v1 --model my-model --key-env MY_LLM_KEY
a2h judge set --type decision --base-url https://decide.example.com/v1/decide --model decider-1 --key-env DECIDER_KEY
a2h judge set --type command --command "/usr/local/bin/my-judge --fast"
a2h judge show      # 不会显示密钥；key_present 说明环境变量有没有设置
a2h judge test      # 用一条合成草稿试问一次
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
- **`decision`**：决策模型，逐项拿到问题和候选答案，选一个。a2h 按通用的 decision 协议向 `--base-url` 发请求（设置了 `--key-env` 时带 `Authorization: Bearer <密钥>`）：

  ```json
  {"model": "decider-1", "lang": "zh", "draft": "……", "context": {"recipients": [...]},
   "decisions": [{"id": "no_insults", "question": "……", "strength": "must", "options": ["yes", "no", "cannot_judge"]}]}
  ```

  并读取 `{"decisions": [{"id": "no_insults", "choice": "yes", "evidence": "<引用>", "reason": "……"}]}`。某个具体决策服务的原生适配器，要等拿到它的接口文档后再加。
- **`command`**：外部命令。标准输入收到 JSON 请求，标准输出写出 JSON 回答，然后以 0 退出。私有模型、网关都可以这样接入。设置了 `--key-env` 时，密钥放在程序环境变量 `A2H_JUDGE_KEY` 里。退出码不是 0，或者输出不是回答 JSON，检查就会是 `unjudged`（`judge_failed`、`judge_bad_answer`）。

新的类型要在 `internal/adapter/judge/<类型>` 里实现 `port.Judge`，注册到 `judge.Types`，并跑 `internal/port/judgetest` 里的契约测试。
