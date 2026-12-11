# a2h 示例

这里的人物、号码和 id 全部是虚构的。[English examples](README.md)

中文示例（`people.yaml`、`drafts/`）配合中文默认策略（`a2h init`）使用；英文示例在 `en/` 目录下，配合 `a2h init --lang en` 使用。

| 文件 | 内容 |
| --- | --- |
| `people.yaml` | 一份小通讯录：张总（老板；有手机号，以及微信（首选）、飞书、Slack 三个平台账号，个人篇幅限制、免打扰时段和一条个人规则）、王经理（上级；飞书）、李工（平级；飞书、微信、Slack；用 `disable_rules` 关掉了 `one_core_ask`）、小陈（下属；飞书）、周工（运维）、刘总（外部客户；两个微信加企业微信；A 类客户）；每个人都有熟悉程度、汇报对象和职责；支付项目 `g_pay`（谁在里面负责什么）和它的飞书对接群 `g_pay_chat`；自定义属性 `customer_tier`；渠道有飞书、微信和邮件 |
| `drafts/pass.json` | 发给李工，`ask_info`：退出码 21（硬规则都过了，语气还要判断），`draft judge` 之后为 0 |
| `drafts/revise.json` | 发给张总，`status_update`，退出码 20（行数太多） |
| `drafts/blocked.json` | 发给张总，`bad_news`，退出码 22（写了「一定」） |
| `judge-eval/cases.json` | 15 份标注好的草稿（中文 10 份、英文 5 份），给 `a2h judge eval` 用；见 `judge-eval/README.zh-CN.md` |

`internal/cli/examples_test.go` 保证这些结果始终成立。

## 逐条演示

```sh
export A2H_HOME=$(mktemp -d)      # 临时目录；不设置则使用 ~/.a2h

a2h init                                          # 默认角色、场景和规则（pv_0001）
a2h policy apply --file examples/people.yaml --dry-run   # 预览会改什么，退出码 10
a2h policy apply --file examples/people.yaml      # 创建人物（pv_0002）

a2h contact find --query 张                       # → c_zhang，附匹配理由
a2h contact find --role manager                   # 王经理，以及张总（boss 继承 manager）
a2h contact get --id c_zhang                      # 手机号打码：+86138****0000
a2h contact get --id c_zhang --reveal             # 显示原值

a2h contact reach --to c_zhang --platform wechat  # 在微信上找张总：wxid、备注名，不打码，还有免打扰时段
a2h contact reach --to c_liu --platform wechat    # 刘总有两个微信，用 label 区分
a2h contact find --account feishu.union_id=on_example_zhang   # 这个飞书账号是谁？c_zhang
a2h platform list                                 # 已知平台和各自的字段

a2h scenario list                                 # ask_info、status_update、bad_news……
a2h brief get --to c_zhang --scenario bad_news    # 正式度 4、不用表情、最多 3 行、需要审批
a2h brief get --to c_li --scenario bad_news       # 随意一些、可以用表情、不需要审批
a2h brief get --to c_zhang,c_li --scenario status_update   # 多个收件人：取最严
a2h brief get --to c_zhang --scenario bad_news --if-none-match be_...   # {"unchanged": true, ...}
a2h brief get --to c_zhang --plain                # 五到八句人话，每句写明来源

a2h draft check --to c_li --scenario ask_info --file examples/drafts/pass.json          # 退出码 21：交给 subagent 按 judge_prompt 判断
a2h draft judge --check-id ck_0001 --file answers.json                                   # 退出码 0
a2h draft check --to c_zhang --scenario status_update --file examples/drafts/revise.json # 退出码 20
a2h draft check --to c_zhang --scenario bad_news --file examples/drafts/blocked.json    # 退出码 22
echo $?

# 用自己的方式把通过检查的草稿发出去以后，记一笔（check_id 取自上面通过的那次检查）：
echo "实际发出的文本" > final.txt
a2h message log add --check-id ck_0001 --to c_li --platform wechat --account wechat.wxid=wxid_example_li \
  --method computer_use --status sent --text-file final.txt   # 标记 text_changed_after_check：和检查过的文本不一样
a2h message log list --flag text_changed
```

找人、在群里说、熟悉程度：

```sh
a2h contact find --about "通知支付项目的运维今晚要发版"   # 周工：在支付项目里的组内角色是运维；附汇报对象和对接群
a2h group get --id g_pay                                  # 成员、组内角色、关键成员、关联的群
a2h contact reach --to g_pay_chat --platform lark          # 群的 chat_id，以及关键成员（张总）的飞书账号，方便 @
a2h brief get --to g_pay_chat --scenario status_update --channel lark
                                                           # 群规 group_no_private；张总是关键成员，3 行上限也约束群消息
a2h brief get --to g_pay --scenario status_update          # 退出码 3：项目不能收消息，suggestion 给出对接群和成员
a2h contact update --id c_zhang --familiarity close --dry-run   # 只改熟悉程度：语气变，行数上限不变
a2h contact familiarity suggest --id c_li                  # 按发送记录给建议，不写入
a2h disclosure check --to c_xu --topic "今年年终奖怎么发"   # 实习生是公开级别：不允许，suggestion 给出婉拒方式
a2h brief get --to c_xu --scenario ask_info               # disclosure.withheld 列出不能提的类别
a2h attribute list                                         # customer_tier：说明、取值、谁在用
a2h contact update --id c_li --attr customerTier=B         # 退出码 2 unknown_attribute，提示 customer_tier
```

接下来可以试试：

- `a2h contact link --id c_li --identity phone:+86-139-0000-0000`，再把同一个号码关联到 `c_wang`：返回 5，并给出占用者。
- `a2h contact add --id c_zhang_dt --name 张总 --role boss --account dingtalk:user_id=dt_example_zhang`，然后 `a2h contact merge --id c_zhang_dt --into c_zhang --dry-run`。
- `a2h contact account set --id c_wang --platform wechat --field wxid=wxid_example_wang --primary`，再 `a2h contact reach --to c_wang`。
- `a2h policy export > mine.yaml`，改一条规则，再 `a2h policy apply --file mine.yaml --dry-run`。
