# a2h 示例

这里的人物、号码和 id 全部是虚构的。[English examples](README.md)

中文示例（`people.yaml`、`drafts/`）配合中文默认策略（`a2h init`）使用；英文示例在 `en/` 目录下，配合 `a2h init --lang en` 使用。

| 文件 | 内容 |
| --- | --- |
| `people.yaml` | 一份小通讯录：张总（老板；有手机、飞书、Slack 三种身份，个人篇幅限制、免打扰时段和一条个人规则）、王经理（上级）、李工（平级；用 `disable_rules` 关掉了 `one_core_ask`）、小陈（下属）、刘总（外部客户）；渠道有飞书和邮件 |
| `drafts/pass.json` | 发给李工，`ask_info`，退出码 0 |
| `drafts/revise.json` | 发给张总，`status_update`，退出码 20（行数太多） |
| `drafts/blocked.json` | 发给张总，`bad_news`，退出码 22（写了「一定」） |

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

a2h scenario list                                 # ask_info、status_update、bad_news……
a2h brief get --to c_zhang --scenario bad_news    # 正式度 4、不用表情、最多 3 行、需要审批
a2h brief get --to c_li --scenario bad_news       # 随意一些、可以用表情、不需要审批
a2h brief get --to c_zhang,c_li --scenario status_update   # 多个收件人：取最严
a2h brief get --to c_zhang --scenario bad_news --if-changed-since pv_0002   # {"unchanged": true, ...}

a2h draft check --to c_li --scenario ask_info --file examples/drafts/pass.json          # 退出码 0
a2h draft check --to c_zhang --scenario status_update --file examples/drafts/revise.json # 退出码 20
a2h draft check --to c_zhang --scenario bad_news --file examples/drafts/blocked.json    # 退出码 22
echo $?
```

接下来可以试试：

- `a2h contact link --id c_li --identity phone:+86-139-0000-0000`，再把同一个号码关联到 `c_wang`：返回 5，并给出占用者。
- `a2h contact add --id c_zhang_lark --name 张总 --role boss --identity lark_open_id:ou_example`，然后 `a2h contact merge --id c_zhang_lark --into c_zhang --dry-run`。
- `a2h policy export > mine.yaml`，改一条规则，再 `a2h policy apply --file mine.yaml --dry-run`。
