-- 0015_rule_when: a rule can apply only to ghostwritten messages
-- (when = 'as_user'); '' applies always.
ALTER TABLE rules ADD COLUMN when_identity TEXT NOT NULL DEFAULT '' CHECK (when_identity IN ('', 'as_user'));
