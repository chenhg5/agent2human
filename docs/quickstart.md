# a2h in 5 minutes · 5 分钟上手

From zero to a checked draft with synthetic people. 用合成人物，从零走到一次草稿检查。

## English

```sh
make build && export PATH=$PWD/bin:$PATH     # or go install ./cmd/a2h
export A2H_HOME=$(mktemp -d)                 # try it in a scratch home (default ~/.a2h)

a2h init                                     # default roles, scenarios and rules
a2h policy apply --file examples/people.yaml # synthetic people: 张总, 王经理, 李工, 小陈, 刘总

a2h contact find --query 张                  # → c_zhang (never guess ids)
a2h brief get --to c_zhang --scenario bad_news
#   how to write to 张总 about bad news: tone, ≤3 lines, no emoji, must/should rules,
#   template, the checks that will run, and that he must approve first

a2h draft check --to c_zhang --scenario bad_news --file examples/drafts/blocked.json
echo $?                                      # 22: blocked, it promises 「一定」; see evidence and suggestions
a2h draft check --to c_li --scenario ask_info --file examples/drafts/pass.json   # 0
```

More in [examples/README.md](../examples/README.md). For agents, install the skill in [skills/a2h-communicate](../skills/a2h-communicate/SKILL.md): it teaches find → brief → draft → check → hand over.

Useful anytime: `a2h --help`, `a2h <noun> --help`, `a2h schema`.

## 中文

```sh
make build && export PATH=$PWD/bin:$PATH     # 或 go install ./cmd/a2h
export A2H_HOME=$(mktemp -d)                 # 在临时目录里试用（默认 ~/.a2h）

a2h init                                     # 默认角色、场景和规则
a2h policy apply --file examples/people.yaml # 合成人物：张总、王经理、李工、小陈、刘总

a2h contact find --query 张                  # → c_zhang（不要凭名字猜 id）
a2h brief get --to c_zhang --scenario bad_news
#   给张总汇报坏消息该怎么写：语气、≤3 行、不用表情、must/should 规则、
#   结构模板、会执行的检查，以及需要本人先过目

a2h draft check --to c_zhang --scenario bad_news --file examples/drafts/blocked.json
echo $?                                      # 22：被拦截，因为写了「一定」；看 evidence 和 suggestion
a2h draft check --to c_li --scenario ask_info --file examples/drafts/pass.json   # 0
```

更多见 [examples/README.md](../examples/README.md)。给 Agent 用时，安装 [skills/a2h-communicate](../skills/a2h-communicate/SKILL.md)：它教 Agent 走「找人 → 简报 → 写草稿 → 检查 → 交给本人」的流程。

随时可用：`a2h --help`、`a2h <noun> --help`、`a2h schema`。
