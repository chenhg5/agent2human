# 联系人与平台账号

a2h 管「人是谁、怎么说、说了什么」，不管「怎么发」。有的 Agent 调接口发，有的用 computer use 在聊天软件里点，有的把文本交给本人去发。不管用哪种方式，都要先在对应的平台上找到对的人，平台账号就是为这个准备的。[English](contacts.md)

## 联系人里有什么

| 部分 | 例子 | 用途 |
|---|---|---|
| `identities` | `phone:+8613800000000`、`email:zhang@example.com` | 跨平台通用的标识 |
| `accounts` | `{platform: wechat, wxid: wxid_example_zhang, remark: 张总-示例科技}` | 这个人在某个平台上是谁 |
| 角色、标签、风格设置、规则 | `boss`、`只看结论` | 怎么给他写（见 [policy.md](policy.md)） |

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

## 打码

`contact get` 和 `contact list` 会给标识字段打码（`wxid_example_zhang` 显示为 `wxi***ng`），并在账号的 `masked` 里列出；加 `--reveal` 显示原值。描述字段原样显示。`contact reach` 和 `brief get --channel` 不打码。错误信息不会重复标识字段的值，`--account`、`--field` 的值回显为 `***`。

## 从 v0.1 升级

旧版本把飞书和 Slack 的 ID 存成身份（`lark_open_id`、`lark_union_id`、`slack_user_id`）。数据库迁移会把它们移到账号里（`lark.open_id`、`lark.union_id`、`slack.user_id`）；读取格式 1 的策略包时也按同样方式转换。`--identity lark_open_id:...` 仍然可用，但会给出弃用提示，建议改用 `--account`。
