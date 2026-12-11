-- 0018_decisions: where each decision was made. A policy version records
-- where the change was made (cli, web, chat), the user's own words when
-- they agreed in a conversation, and what they consented to when the
-- change needed their confirmation; an approval records the same for the
-- user's decision on a draft. This is a trail, not proof: an agent with a
-- shell can write anything.
ALTER TABLE policy_versions ADD COLUMN via TEXT NOT NULL DEFAULT '';
ALTER TABLE policy_versions ADD COLUMN said TEXT NOT NULL DEFAULT '';
ALTER TABLE policy_versions ADD COLUMN consent TEXT NOT NULL DEFAULT '';
ALTER TABLE approvals ADD COLUMN decided_via TEXT NOT NULL DEFAULT '';
ALTER TABLE approvals ADD COLUMN said TEXT NOT NULL DEFAULT '';
ALTER TABLE setup_sessions ADD COLUMN confirmed_at TEXT NOT NULL DEFAULT '';
ALTER TABLE setup_sessions ADD COLUMN confirmed_via TEXT NOT NULL DEFAULT '';
ALTER TABLE setup_sessions ADD COLUMN confirmed_said TEXT NOT NULL DEFAULT '';
