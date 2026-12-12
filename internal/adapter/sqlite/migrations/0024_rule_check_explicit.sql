-- 0024_rule_check_explicit: remember when a person chose a program check,
-- including one equal to the check inferred from the rule's old text.
ALTER TABLE rules ADD COLUMN check_explicit INTEGER NOT NULL DEFAULT 0;
