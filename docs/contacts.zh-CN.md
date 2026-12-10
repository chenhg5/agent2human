# 联系人、组与平台账号

a2h 管「人是谁、怎么说、说了什么」，不管「怎么发」。有的 Agent 调接口发，有的用 computer use 在聊天软件里点，有的把文本交给本人去发。不管用哪种方式，都要先在对应的平台上找到对的人，平台账号就是为这个准备的。[English](contacts.md)

## 联系人里有什么

| 部分 | 例子 | 用途 |
|---|---|---|
| `identities` | `phone:+8613800000000`、`email:zhang@example.com` | 跨平台通用的标识 |
| `accounts` | `{platform: wechat, wxid: wxid_example_zhang, remark: 张总-示例科技}` | 这个人在某个平台上是谁 |
| 角色、标签、风格设置、规则 | `boss`、`只看结论` | 怎么给他写（见 [policy.md](policy.md)） |
| 事实 | `aliases`、`responsibilities`、`familiarity`、`reports_to` | 他和你的关系、他负责什么、找不到他时找谁 |
| `attrs` | `customer_tier: A` | 你自己定义的属性 |
| 所在的组 | 在 `g_pay` 里是 `运维` | 他在哪些项目、团队和群里，担任什么 |

一个联系人可以有任意多个账号，同一平台也可以有多个（用 `label` 区分），其中一个可以设为 `primary`，也就是没有特别说明时优先使用的平台。

## 字段

账号里的每个字段要么是**标识字段**，要么是**描述字段**：

| 类别 | 例子 | 行为 |
|---|---|---|
| 标识字段 | `open_id`、`union_id`、`user_id`、`wxid`、`wechat_id`、`email`、`phone` | 规范化（邮箱转小写、手机号转 E.164、Slack 的 `user_id` 转大写）；同一平台内在所有联系人之间唯一；可以反查；`contact get` 里默认打码 |
| 描述字段 | `name`、`nickname`、`remark`、`display_name`、`handle`、`workspace` | 不要求唯一，`contact find --query` 会搜索，不打码；就是在软件搜索框里要输入的内容 |

`a2h platform list` 列出已知平台和各自的字段。已知平台：`lark`（别名 `feishu`）、`slack`、`wechat`、`wecom`、`dingtalk`、`teams`、`telegram`、`whatsapp`、`discord`。其他平台也可以直接写：未登记的平台上，字段名是 `id`、`email`、`phone` 或以 `_id` 结尾的算标识字段，其余都是描述字段。

## 添加账号

```sh
a2h contact account set --id c_zhang --platform wechat --field wxid=wxid_example_zhang --field remark=张总-示例科技 --primary
a2h contact account set --id c_zhang --platform feishu --field open_id=ou_example_zhang --field name=张三
a2h contact account set --id c_liu --platform wechat --label 私人 --field wxid=wxid_example_liu   # 第二个微信
a2h contact add --id c_zhou --name 周工 --role peer --account "lark:open_id=ou_example_zhou,name=周八"
a2h contact account remove --id c_liu --platform wechat --label 私人
```

`set` 会把给出的字段合并进这个账号，值留空表示删除该字段。标识字段已经属于别的联系人时退出码 5（`identity_conflict`），错误里写明归属人，值会打码。策略包里怎么写账号，见 [policy.md](policy.md#accounts)。

## 定位：`contact reach`

```sh
a2h contact reach --to c_zhang --platform wechat
```

```json
{
  "platform": "wechat",
  "to": [
    {
      "id": "c_zhang",
      "name": "张总",
      "honorific": "张总",
      "locale": "zh-CN",
      "primary_platform": "wechat",
      "platforms": ["wechat", "lark", "slack"],
      "timezone": "Asia/Shanghai",
      "quiet_hours": "21:00-10:00",
      "accounts": [
        {"platform": "wechat", "primary": true, "wxid": "wxid_example_zhang", "nickname": "张三", "remark": "张总-示例科技"}
      ]
    }
  ]
}
```

- 这里的账号**不打码**：这个命令的用途就是定位。
- `primary_platform` 是首选账号所在的平台，`platforms` 里也排在第一个；这两个字段总会出现（没有设置时为空）。
- `honorific`、`timezone`、`quiet_hours` 来自这个人最终生效的设置，Agent 发之前就知道怎么称呼、现在发合不合适。
- 不加 `--platform` 时列出全部账号，首选的排在最前面。
- 这个平台上没有账号：退出码 3（`account_not_found`），`details.platforms` 和 suggestion 里列出这个人有哪些平台。
- 多个收件人：`--to c_zhang,c_li`。

`a2h brief get --channel <id>` 的渠道 id 是平台名（`wechat`、`lark` 等）时，简报的 `to[].reach` 里也会带上这些账号。

## 这是谁发来的？`contact find --account`

收到某个平台账号发来的消息，先查出对方是谁再回复：

```sh
a2h contact find --account wechat.wxid=wxid_example_zhang
a2h contact find --account feishu.union_id=on_example_zhang   # feishu 就是 lark
a2h contact find --query 示例科技                              # 也会匹配备注名和昵称
```

`--account` 只接受标识字段，规范化以后精确匹配。查不到时返回空列表，这时去问本人这是谁。

## 录事实，不录偏好

只记录关于这个人的事实，怎么写交给策略去算：

| 字段 | 参数 | 例子 |
|---|---|---|
| `aliases` | `--alias` | `老张`；`contact find --query` 和 `--about` 都会搜 |
| `responsibilities` | `--responsibility` | `运维`、`支付接口`；`contact find --about` 在组内角色之后最先看它 |
| `familiarity` | `--familiarity` | `stranger`、`acquaintance`、`familiar`、`close`；在角色的基础上调整语气，不改任何上限 |
| `reports_to` | `--reports-to` | `c_wang`；`contact get` 会列出直接下属，`find --about` 把汇报对象作为替补 |

`contact update` 还支持 `--remove-alias` 和 `--remove-responsibility`；`--familiarity ""`、`--reports-to ""` 表示清除。汇报关系不能成环。`a2h contact familiarity suggest --id c_li` 根据发送记录给出建议，不写入；它只会建议往上走一档，也从不建议 `close`，这一档只能由本人来定。

联系人没有设置熟悉程度时，简报会给出 warning，提醒 agent 去问用户。同一个老板，设成 `close` 和 `stranger`，简报只在正式程度、温度和熟悉程度规则上不同，行数和字数上限不变。

## 组

组分三种：`chat`（平台上的群聊）、`team`（团队）、`project`（项目）：

```sh
a2h group add --id g_pay --name 支付项目 --kind project --purpose 支付接口重构 --alias 支付
a2h group add --id g_pay_chat --name 支付项目对接群 --kind chat --link g_pay
a2h group member add --id g_pay --contact c_zhou --role 运维            # 在这个项目里的角色
a2h group member add --id g_pay_chat --contact c_zhang --key            # 群里的关键成员
a2h group account set --id g_pay_chat --platform lark --field chat_id=oc_example_pay
```

成员的 `role` 是他在这个组里的角色，用自由文本；他本人的职能写在 `responsibilities` 里。只有聊天群能收消息、能有账号；群标识字段（`chat_id`、`chatroom_id`、`channel_id`、`open_conversation_id`、`group_id`）和个人的标识字段一样：在所有组之间唯一，`group get` 默认打码，加 `--reveal` 显示。`--to` 填项目或团队时退出码 3（`not_a_chat`），suggestion 里给出它关联的群和成员。

往群里写：`contact reach --to g_pay_chat` 返回群的账号和每个关键成员的账号（方便 @）；`brief get --to g_pay_chat` 先解析群本身（global → locale → `group_kind:chat` → 场景 → 渠道 → `group:g_pay_chat`），再单独解析每个关键成员，然后按多收件人的规则合并。`to[]` 里先是群，再是带 `mention: true` 的关键成员。其他成员不参与解析，大群不会把限制收得太紧。`draft check` 和 `message log add` 也接受群 id。

## 这件事该找谁：`contact find --about`

```sh
a2h contact find --about "通知支付项目的运维今晚要发版"
```

确定性匹配，不调用大模型。先看问题里有没有提到某个组的名字、别名或用途里的短语，在命中的组里，组内角色出现在问题里的成员得分最高（100）；然后依次是职责（60）、命中组里的其他成员（30）、职位（25）、组织（20）、名字和别名（15）、可搜索的自定义属性（10）、备注（5）。含中日韩文字的词按子串匹配，其余按整词匹配。每个候选人带 `score`、按策略语言写的 `reasons`、结构化的 `matched` 和替补 `fallback`（他的汇报对象）。命中项目时，`groups` 里会列出它的群。没有命中时返回空列表、退出码 0，`suggestion` 建议去问用户，并把答案记下来。

## 自定义属性

```sh
a2h attribute define --name customer_tier --type enum --values A,B,C --description "客户等级，A 最重要" --searchable --dry-run
a2h attribute list
a2h contact update --id c_liu --attr customer_tier=A
```

类型有 `text`、`enum`、`number`、`date`；每个属性都必须写说明，agent 设置之前先看说明就知道它是什么意思。写入未定义的属性时退出码 2（`unknown_attribute`），并提示最接近的已有属性（`customerTier` 会提示 `customer_tier`）。属性可以用在联系人、组或两者上，最多定义 50 个，还在使用的属性不能删除（退出码 5）。规则可以用 `attr:customer_tier=A` 作为作用范围，策略包里枚举值还可以带风格设置和 `disable_rules`（见 [policy.md](policy.md)）。

## 知悉级别：能告诉谁什么

每个人有一个 `clearance`：`public` < `internal` < `confidential` < `restricted`（公开、内部、机密、绝密）。默认值来自角色（实习生和外部的人是公开，平级是内部，上级是机密，老板是绝密），`contact update --clearance` 可以单独设置。熟悉程度和自定义属性都不能改变它：再熟也不等于有授权。提升级别会给出 warning `clearance_raised`，agent 只有在用户明确确认后才能写入。

敏感类别（`a2h sensitivity list`）规定每类信息需要什么级别：薪酬、融资与估值、人事变动、合同金额与商务条款、未公开财务数据、未发布产品计划。每份简报都带 `disclosure`：收件人中最低的级别、由谁决定、哪些类别不能提。草稿里提到不能提的类别会被拦截，证据例如「提到「年终奖」（薪酬，机密），小王的级别是公开」。回答别人的问题之前，先执行 `a2h disclosure check --to <id> --topic "<他的问题>"`；不允许时按 `suggestion` 得体地婉拒，不透露也不暗示细节。

从 v0.2 升级上来的库没有任何敏感类别，执行 `a2h sensitivity add --defaults` 之后才有；在那之前，简报和检查都会带 `no_sensitivity_categories` 警告。

群的级别取全部成员中最低的，不只是关键成员：群里有一个外部客户，整个群就是公开。成员没录全的群可以设 `--clearance public`。

## 打码

`contact get` 和 `contact list` 会给标识字段打码（`wxid_example_zhang` 显示为 `wxi***ng`），并在账号的 `masked` 里列出；加 `--reveal` 显示原值。描述字段原样显示。`contact reach` 和 `brief get --channel` 不打码。错误信息不会重复标识字段的值，`--account`、`--field` 的值回显为 `***`。

## 从 v0.1 升级

旧版本把飞书和 Slack 的 ID 存成身份（`lark_open_id`、`lark_union_id`、`slack_user_id`）。数据库迁移会把它们移到账号里（`lark.open_id`、`lark.union_id`、`slack.user_id`）；读取格式 1 的策略包时也按同样方式转换。`--identity lark_open_id:...` 仍然可用，但会给出弃用提示，建议改用 `--account`。
