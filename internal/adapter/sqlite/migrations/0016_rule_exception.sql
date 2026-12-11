-- 0016_rule_exception: a rule can say which wider rule it is an exception
-- to (exception_of); writing it turns that rule off in the rule's layer.
ALTER TABLE rules ADD COLUMN exception_of TEXT NOT NULL DEFAULT '';
