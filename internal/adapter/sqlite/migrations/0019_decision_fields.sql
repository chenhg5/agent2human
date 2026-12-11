-- 0019_decision_fields: what a policy change did, as fields a page can
-- show: the action (rule_off, rule_add, pack_detach, ...), the rule it
-- touched and its text at the time, the scope (who or which layer) and
-- the pack. Empty for older versions and changes without such a target.
ALTER TABLE policy_versions ADD COLUMN action TEXT NOT NULL DEFAULT '';
ALTER TABLE policy_versions ADD COLUMN rule_id TEXT NOT NULL DEFAULT '';
ALTER TABLE policy_versions ADD COLUMN rule_text TEXT NOT NULL DEFAULT '';
ALTER TABLE policy_versions ADD COLUMN scope TEXT NOT NULL DEFAULT '';
ALTER TABLE policy_versions ADD COLUMN pack_id TEXT NOT NULL DEFAULT '';
