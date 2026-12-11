# 消息记录

a2h 不发送消息。Agent 用自己的方式发（接口、命令行、在聊天软件里用 computer use，或者把文本交给本人），发完把结果记下来。这份记录就是「Agent 以本人名义对谁说过什么」，也能看出发出去的文本是不是检查过的那一版。[English](records.md)

## 流程

1. `a2h draft check ...`，记下输出里的 `check_id`（`ck_0001`）。a2h 会存下这次检查的文本哈希、结论（`ok`、`revise`、`blocked` 或 `unjudged`）、语气由谁判断（`judged_by`）、审批要求和策略版本。`unjudged` 的检查在 `a2h draft judge` 之后变成 `ok`、`revise` 或 `blocked`。
2. 简报要求审批时：`a2h approval request --check-id ck_0001` 把它放进审批队列；本人在网页或用 `a2h approval approve|reject` 处理，可以先改正文再通过（改过的会重新检查），也可以附一句原因退回；agent 用 `a2h approval wait` 等结果，通过后引用审批里的 `send_check_id`。
3. 用自己的方式发出去。
4. 记一笔，发送失败也要记（审批会根据检查自动关联：`approval_id`、`approved_by`、`approved_at`；只有在 a2h 之外得到的批准才需要写 `--approved-by`）：

```sh
a2h message log add --check-id ck_0001 --to c_zhang --platform wechat --account wechat.wxid=wxid_example_zhang \
  --method computer_use --status sent --text-file final.txt --approved-by 本人
```

`draft check` 通过时，输出的 `next` 里会给出这条命令，`check_id` 已经填好。

## 回复要不要走完整流程

不是每条回复都要重新取简报。skill 把回复分成三档：

1. **纯回应**（「好的」「收到」）可以直接发，前提是不是在答应对方的请求、没有新信息、也不是第一次联系这个人。`draft check` 对这类文本会给出 `ack_only: true`，这只是提示，不改变结论。
2. **简短回复**，以及这次对话里给同一个人、同一个场景的后续消息，都复用已经拿到的简报：`draft check --brief <brief_etag>` 按当前策略检查，简报变了就给出 `brief_stale` 警告，并且只列出变化的部分 `brief_changes`，agent 照着调整就行，不用整份重取。可以不带 `--scenario`，这时只检查通用规则和这个人自己的规则。简报负责写得好，检查负责安全，检查永远按当前策略跑。
3. **其余情况**走完整流程：取简报、写草稿、检查、需要时审批、发送、记录。

答应对方请求的「好的」（「好的，周五给你」）属于第三档，不是第一档。

## 一条记录的字段

| 字段 | 含义 |
|---|---|
| `id`、`created_at` | `ml_0001`；记录时间（UTC） |
| `actor` | 哪个 Agent 或者人发的（自由文本，`--actor`） |
| `to[]`、`platform`、`account` | 收件人、平台，以及用的哪个账号（`--account platform.field=value` 存成 `{platform, field, value}`） |
| `scenario`、`channel` | 默认取检查时的值 |
| `text`、`text_sha256` | 最终文本；加 `--no-text` 时只存哈希，`text` 为 `null` |
| `check_id`、`verdict`、`policy_version` | 发之前那次检查 |
| `approval`、`approved_by`、`approved_at` | `required` 或 `none`；谁审批的、什么时候（默认为记录时间） |
| `method` | `cli`、`api`、`computer_use`、`human` 或 `other` |
| `status`、`error` | `sent`、`failed`、`cancelled` 或 `scheduled`；失败原因 |
| `external_ref`、`in_reply_to`、`notes` | 平台上的消息 id、回复的是哪条、备注 |

## 标记

记录总会写入。以下三个标记提示需要人看一眼，输出里同时给出对应的 warning：

| 标记 | 什么时候出现 |
|---|---|
| `text_changed_after_check` | 最终文本的哈希和检查时不一致。换行符、行尾空格、首尾空行不算改动，其他任何修改都算 |
| `unchecked` | 没有 `--check-id`（比如本人直接发的） |
| `approval_missing` | 检查时的 gate 是 `required`，但 `--approved-by` 为空 |

```json
{
  "flags": ["text_changed_after_check", "approval_missing"],
  "warnings": [
    "text_changed_after_check: the text differs from the text checked in ck_0001; check the final text with a2h draft check before sending next time",
    "approval_missing: the brief requires approval and --approved-by is empty; tell your human"
  ]
}
```

其他 warning：检查时的收件人和记录的不同、检查没通过却发了、`--account` 不属于任何收件人、`status failed` 但没写 `--error`。

## 查看和清理

```sh
a2h message log list --to c_zhang --since 2026-05-01
a2h message log list --flag text_changed            # 还有 unchecked、approval_missing
a2h message log list --platform wechat --status failed
a2h message log get --id ml_0001
a2h message log prune --before 2026-01-01 --dry-run  # 看看会删多少
a2h message log prune --before 2026-01-01
```

`list` 按时间倒序，默认最多 50 条（`--limit 0` 列出全部）。`prune` 删除该日期之前的记录，以及没有被剩余记录引用的检查。

## 决定是在哪儿做的

每个决定都会记下是在哪儿做的；用户在和 agent 的对话里做决定时，还会记下用户的原话。这只是留痕，不能防伪造：agent 有 shell，什么都写得进去，所以它记的是 agent 报告的情况，不是签名。

- **审批。** `a2h approval approve|reject --via chat --said "发吧"` 会记下 `decided_via`（命令行默认 `cli`，网页是 `web`，对话里是 `chat`）和 `said`。引用这次检查记下的消息，在 `message log get` 里显示为 `approval_via` 和 `approval_said`。
- **风险改动。** 所有需要 `--yes` 的命令（关掉一定要遵守的规矩、代你发且不用审核、给外部的人代发、拿下或关掉含这类规矩的包）同样接受 `--via` 和 `--said`。那次策略版本会记下 `via`、`said` 和 `consent`（用户同意的那段提示）。其他策略版本也会记下 `via`。
- **导入确认。** `a2h setup confirm --via chat --said "……"`（或在网页上点“全部确认”，记为 `web`）会在导入会话上记下 `confirmed_at`、`confirmed_via` 和 `confirmed_said`。

`a2h policy history [--since 7d] [--limit n]` 列出带这些字段的策略版本（HTTP：`GET /api/policy/versions`）。`a2h digest [--since 7d] [--format text]` 给用户汇总一周：替他发了多少（署名 agent 和用他的口吻分开）、有问题的消息、等过目和已处理的草稿（以及在哪儿处理的）、待确认的人、他同意过的风险改动，再附一个去“待处理”的链接。a2h 不会自己发出去。

## 隐私

记录只存在本机的数据库里，文件权限是 0600（仅属主可读写）。用 `--no-text` 可以只存哈希，用 `prune` 删除旧记录。错误信息里 `--text` 的值回显为 `***`。
