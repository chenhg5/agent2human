# Review levels

A new home starts at global `all`. An upgraded home shows `legacy` until you select a level. Legacy keeps the original approval and ghostwriting checks. Set levels with `a2h review set --scope global|role:<role>|contact:<id> --level all|risky|sample|after`. A contact setting overrides its role setting, which overrides global. A more specific inherited role wins. Ties and multiple recipients use the stricter setting.

- `all` asks for review before every send.
- `risky` asks for review on risks identified by the existing ghostwriting risk detector or a draft that needs revision or judgment.
- `sample` reviews those risks and also samples routine drafts. Normalized draft text and recipient IDs determine the sample, so rechecking the same draft does not change it.
- `after` sends eligible messages to the post-send feedback list. New drafts still have to pass checks and satisfy policy rules requiring approval, at every level.

Read `review_required`, `review_level`, `review_scope` and `review_reason` in brief and draft output. For `risky` and `sample`, the brief may say `evaluate_draft`. The check makes the final decision. A blocked or otherwise nonpassing draft must not be sent. `approval request` accepts a passing check, and the existing approval gate mirrors the review decision.

## Feedback

Edited approvals automatically save the original and edited text as corrections for each recipient, with channel and approval ID. Rejection reasons stay on the approval record. Use `--make-rule "Use one sentence for the status"` on `approval approve`, `approval reject` or `review rate` to propose an explicit `should` rule. `review proposals` shows the proposed scope and text. Use `review confirm --id <proposal>` after reviewing it. A single recipient sets the proposal scope to that contact or group. Multiple recipients suggest global scope, which is visible before confirmation.

`a2h review rate --message ml_0001 --good` records positive feedback. Use `--bad --reason "<why>"` for negative feedback and optionally `--better-text-file <file>` to save a correction. One rating is accepted per sent message. `review ratings` lists them. The digest shows unrated sends without prior approval and sends checked at `after`.

## Loosening and tightening

`review stats [--scope <scope>] [--since 7d]` counts decisions and ratings for the global setting, roles and contacts. Pending approvals are listed separately and excluded from the unchanged rate. The digest suggests the next less restrictive level after at least 20 decisions in the past seven days, at least 90% approved unchanged, zero rejections and no negative ratings. Role suggestions need at least three contacts with separate reviewed drafts. Global suggestions need at least five. Group and shared drafts do not establish contact coverage. If two eligible scopes use the same batch, the more specific scope gets the suggestion. Drafts that the current policy always requires approval for cannot supply evidence for loosening. Rejections and negative ratings still count against the scope. Suggestions are advisory. The user applies a change with `review set`.

A rejection or negative rating moves the applicable configured scope one level stricter, down to `all`. The digest and brief show the change and reason. `review show` lists settings, effective levels and sources, and the audit trail of level changes, including who, why and the counts. Replace thresholds with `review configure --window-days 7 --min-count 20 --min-unchanged-percent 90 --max-rejected 0 --sample-percent 20`. Pass `--min-role-contacts <n>` or `--min-global-contacts <n>` to change the coverage thresholds. Omission keeps their current values. Review state lives in the database and is included in backups. See [HTTP endpoints](api.md#review).
