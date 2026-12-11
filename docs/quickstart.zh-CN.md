# 5 分钟上手 a2h

用虚构人物，从零走到一次草稿检查。[English](quickstart.md)

```sh
make build && export PATH=$PWD/bin:$PATH     # 或者：go install ./cmd/a2h
export A2H_HOME=$(mktemp -d)                 # 在临时目录里试用（默认 ~/.a2h）

a2h init                                     # 中文默认角色、场景和规则
a2h policy apply --file examples/people.yaml # 虚构人物：张总、王经理、李工、小陈、刘总

a2h contact find --query 张                  # → c_zhang（不要凭名字猜 id）
a2h brief get --to c_zhang --scenario bad_news
#   给张总汇报坏消息该怎么写：语气、最多 3 行、不用表情、must/should 规则、
#   结构模板、会执行的检查，以及需要本人先过目

a2h draft check --to c_zhang --scenario bad_news --file examples/drafts/blocked.json
echo $?                                      # 22：被拦截，因为写了「一定」；看 evidence 和 suggestion
a2h draft check --to c_li --scenario ask_info --file examples/drafts/pass.json   # 0
```

需要时打开工作台（agent 会在后台启动它，只给你一个链接）：

```sh
a2h ui ensure --page todo                    # {url, login_url, ...}：login_url 打开一次即可，之后这个浏览器保持登录
a2h digest --format text                     # 用几行话回看这一周，有问题的放前面
a2h ui stop
```

更多见 [examples/README.zh-CN.md](../examples/README.zh-CN.md)。给 Agent 用时，安装 [skills/a2h-communicate](../skills/a2h-communicate/SKILL.md)：它教 Agent 走「找人、拿简报、写草稿、检查、交给本人」的流程。

给 Agent 装上 Skill，并让 a2h 保持最新（Skill 会一起更新）：

```sh
a2h skills install --target claude           # 也可以是 codex，或一个目录
a2h self-update --check                      # 有新版本吗？a2h 每天也会在后台查一次
a2h self-update                              # 按发布的校验和核对后原地替换
```

随时可用：`a2h --help`、`a2h <noun> --help`、`a2h schema`。
