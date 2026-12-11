-- 0023_check_gate_reasons: why a checked draft needs the user's look, as
-- the check said it ([{rule_id, text, from}] JSON), so the approval page
-- shows the reasons that come from the text (money, bad news, ...) too.
-- Empty for older checks: their approval rebuilds the reasons from a brief.
ALTER TABLE checks ADD COLUMN gate_reasons_json TEXT NOT NULL DEFAULT '';
