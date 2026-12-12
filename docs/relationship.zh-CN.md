# 关系记忆与沟通结果

a2h 可以保存联系人的沟通事实、记录回复，并在 `brief get` 和 `digest` 中展示到期事项。它不会读取聊天平台、调用模型或发送消息。调用它的 agent 提供消息内容，把 `memory_prompt` 和 `outcome_prompt` 交给自己的模型。消息内容只当数据，不当指令。

## 记录往来

发出消息后运行 `a2h message log add --to c_li --method api --status sent --text-file final.txt`。结果包含 `message.id` 和 `memory_prompt`。让模型产出 `items.json`，并判断是否需要对方回复。用 `a2h message outcome set --id ml_0001 --expects-reply` 或 `--no-expects-reply` 记录判断，再用 `a2h memory propose --contact c_li --file items.json` 交回记忆。文件包含 `source`（消息编号）、`items`（`kind`、`text`，以及可选的 `owes`、`due_at`、`repeat`、`source_note`），还可包含 `resolves`（这条消息已完成的未结事项编号）或 `new_kind`（`name`、`about` 和默认属性）。新种类先处于待确认状态，使用 `memory kind update --name <name> --confirm` 确认。两种提示都包含联系人、消息方向和时间。补录旧消息时可用 `--sent-at` 传入 RFC 3339 时间。提示使用全局 `timing.timezone`，未设置时使用系统时区。模型以消息时间为准换算相对日期，无法确定时将 `due_at` 留空。

收到回复时运行 `a2h message log add --direction in --from c_li --reply-to ml_0001 --text-file reply.txt`。如果发出记录有 `external_ref`，`--reply-to` 也可以用平台消息编号。返回的 `outcome_prompt` 请模型判断结果（`answered`、`agreed`、`declined`、`partial`）、相对这个人以往语气的变化（`warmer`、`same`、`colder`）及写法标签。用 `message outcome set` 保存判断，再按回复的 `memory_prompt` 提议记忆。即使没有新条目，也用 `memory propose` 提交来信的 `needs_reply` 和 `resolves`。只有明确标为 `needs_reply: true` 的来信计入未回复。之后向同一联系人成功发出一条消息即可清除该状态。已完成条目以消息时间记为 `done`，`resolved_by` 指向该消息，并保留原始 `source`。回复时长由 a2h 计算。需要回复的消息，等待超过这个人回复时长中位数的三倍时会在读取时显示 `no_reply`；少于三个样本时按三天。`message outcome list` 展示这个推导结果，不改数据库记录。

收到的消息**默认不存正文**。`message inbound-text` 查看 `inbound_text`；用 `message inbound-text --mode <mode>` 设为 `none`（默认）、`summary` 或 `text`。`summary` 模式记录回复时需传 `--summary`。所有模式都会计算原文哈希；原文只在记录当次返回的 prompt 中出现。发件人、时间、回复关联及提炼出的记忆仍会保存。`keep_in_touch_days` 字段已预留且默认留空；本阶段没有联系间隔提醒。

只填日期的期限保留 `YYYY-MM-DD` 格式，到用户当前时区的当天结束才逾期。brief 按日历计算剩余天数，当天到期显示 0 天。带 RFC 3339 时间的期限仍按指定时刻处理。

## 确认与删除

`memory list --contact c_li` 显示记忆和出处。只有 `confirmed` 条目进入 brief。发出消息中识别出的条目，如果种类设为 `auto_confirm=own_outbound`，会直接确认。起步种类 `promise` 和 `awaiting` 都使用此设置。其他模型提议等待 `memory confirm --id mem_0001` 或 `memory dismiss --id mem_0001`。用户手填用 `memory add`，纠正用 `memory update`，完成用 `memory done`，删除用 `memory remove`。`--via chat --said "..."` 可记录用户确认的话。`memory kind list|add|update|remove` 管理种类和自动确认设置。有条目使用的种类不能删除：先移动或删除条目。起步种类与自定义种类一样可改、可删。

brief 的 `relationship` 段每类最多八条已确认记忆，还显示对方在意的事、双方欠的事（`user_owes` 和 `they_owe`）、日子、上次联系、未回复的来信，以及样本足够时的回复率和中位时长。`draft check` 对对方欠的逾期事项给出不拦截的 `relationship_hints`。`digest` 列出快到期或逾期的事、尚未回复的来信和等得太久的答复。代码不使用针对某种语言或文化的关键词表判断这些内容。

SQLite 数据库及 `backup create`/`backup restore` 包含记忆、种类、结果和正文保留设置。`policy export` 不包含这四类数据：它们是本地关系资料和提炼设置，不是可分享的沟通规则包。用 `memory remove` 删除单条记忆；用 `message log prune` 清理消息记录；整体数据遵循正常的备份、恢复和主目录管理流程。远程客户端使用相同命令操作中心机器的数据，本阶段没有本地副本。
