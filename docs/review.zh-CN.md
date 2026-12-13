# 审核档位

新库的全局档位为 `all`。旧库升级后显示 `legacy`，继续使用原有审批规则和代笔风险判断，直到用户主动设置档位。用 `a2h review set --scope global|role:<role>|contact:<id> --level all|risky|sample|after` 设置。联系人优先于角色，角色优先于全局。角色继承取更具体的档位，同级角色和多个收件人取更严的档位。

- `all` 每条都先审。
- `risky` 复用代笔风险判断；有风险、需要修改或有待判断的草稿先审。
- `sample` 保留风险审核，并从普通草稿中抽查。抽查根据规整后的文本和收件人 ID 决定，重查同一稿件不会改变结果。
- `after` 将符合条件的已发消息列入事后评价。任何档位都要求草稿检查通过，并遵守要求先审的规则。

brief 和草稿检查返回 `review_required`、`review_level`、`review_scope`、`review_reason`。在 `risky` 和 `sample` 下，brief 可能提示 `evaluate_draft`，以检查结果为准。检查未通过不得发送。`approval request` 接受通过的草稿，原有审批字段与档位结论同步。

## 反馈

修改后批准时，原文和改后文字会按收件人保存为修改记录，附带渠道和审批编号。打回原因保留在审批记录。批准、打回或事后评价时，可用 `--make-rule "状态更新只写一句"` 生成一条 `should` 规则提议。`review proposals` 列出原文和作用范围，检查后用 `review confirm --id <proposal>` 确认生效。单个收件人的提议针对该联系人或群组，多个收件人的提议采用全局范围，确认前可看到范围。

用 `a2h review rate --message ml_0001 --good` 点赞，或用 `--bad --reason "<原因>"` 点踩。点踩可带 `--better-text-file <file>` 保存修改记录。每条已发消息接受一次评价，`review ratings` 可查看。摘要列出尚未评价的免审发送，以及检查时为 `after` 的已发消息。

## 放开与收紧

`review stats [--scope <scope>] [--since 7d]` 按全局、角色和联系人统计审批及评价。待审单独计数，不进入原样通过率。默认最近七天至少 20 条已决审批、至少 90% 原样通过且没有打回或点踩时，摘要建议放开一档。角色范围默认至少覆盖三位分别有审核记录的联系人，全局至少五位。群消息和多人共用的草稿不算独立覆盖。多个达标范围用的是同一批审核时，只建议最具体的范围。当前规矩本就要求审批的草稿不能作为放开依据，打回和点踩仍计入该范围的数据。用户决定是否运行 `review set`。

打回或点踩时，适用的已设置范围自动收紧一档，最严为 `all`。摘要和 brief 会提示原因。`review show` 可查看设置、生效档位、来源和调整记录，包括谁改的、为什么和当时的数据。用 `review configure --window-days 7 --min-count 20 --min-unchanged-percent 90 --max-rejected 0 --sample-percent 20` 修改门槛。可用 `--min-role-contacts <n>` 或 `--min-global-contacts <n>` 修改联系人覆盖门槛，省略时保留当前值。审核数据保存在数据库中，随备份保留。接口见[说明](api.md#review)。
