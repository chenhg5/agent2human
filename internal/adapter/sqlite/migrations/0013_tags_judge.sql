-- 0013_tags_judge: v0.5 (policy format 4). Rules and knobs can hang on a
-- tag (scope tag:<name>); rules carry an optional why; tags get a layer of
-- their own (description, disable_rules; knobs live in knobs). Draft checks
-- get the verdicts ok | revise | blocked | unjudged (pass becomes ok), who
-- judged the semantic items, and their answers; model judgments are cached.

CREATE TABLE rules_v13 (
    id               TEXT PRIMARY KEY,
    scope_type       TEXT NOT NULL CHECK (scope_type IN ('global', 'locale', 'role', 'familiarity', 'attr', 'group_kind', 'tag', 'scenario', 'channel', 'group', 'contact')),
    scope_id         TEXT NOT NULL DEFAULT '',
    category         TEXT NOT NULL CHECK (category IN ('tone', 'structure', 'content', 'taboo', 'timing', 'approval', 'format')),
    statement        TEXT NOT NULL,
    strength         TEXT NOT NULL CHECK (strength IN ('must', 'should', 'avoid')),
    enforcement_json TEXT NOT NULL,
    check_spec_json  TEXT,
    rubric_json      TEXT,
    overridable      INTEGER NOT NULL CHECK (overridable IN (0, 1)),
    examples_json    TEXT,
    enabled          INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    source           TEXT NOT NULL DEFAULT 'manual',
    version          INTEGER NOT NULL DEFAULT 1,
    why              TEXT NOT NULL DEFAULT '',
    CHECK (strength <> 'must' OR overridable = 0)
);
INSERT INTO rules_v13(id, scope_type, scope_id, category, statement, strength, enforcement_json, check_spec_json,
        rubric_json, overridable, examples_json, enabled, source, version)
    SELECT id, scope_type, scope_id, category, statement, strength, enforcement_json, check_spec_json,
        rubric_json, overridable, examples_json, enabled, source, version FROM rules;
DROP TABLE rules;
ALTER TABLE rules_v13 RENAME TO rules;
-- should and avoid rules can now be turned off for one person by default.
UPDATE rules SET overridable = 1 WHERE strength <> 'must';
CREATE INDEX rules_scope ON rules(scope_type, scope_id);

CREATE TABLE knobs_v13 (
    scope_type TEXT NOT NULL CHECK (scope_type IN ('global', 'locale', 'role', 'tag', 'scenario', 'channel', 'contact', 'group')),
    scope_id   TEXT NOT NULL DEFAULT '',
    knobs_json TEXT NOT NULL,
    PRIMARY KEY (scope_type, scope_id)
);
INSERT INTO knobs_v13 SELECT * FROM knobs;
DROP TABLE knobs;
ALTER TABLE knobs_v13 RENAME TO knobs;

CREATE TABLE tags (
    name                TEXT PRIMARY KEY,
    description         TEXT NOT NULL DEFAULT '',
    disabled_rules_json TEXT NOT NULL DEFAULT '[]'
);
-- Every tag a contact carries gets a record: a tag lives until tag remove.
INSERT OR IGNORE INTO tags(name) SELECT DISTINCT j.value FROM contacts c, json_each(c.tags_json) j WHERE j.value <> '';

-- checks is referenced by message_log, so it is extended rather than
-- rebuilt: verdict keeps the programmatic checks' result (pass | revise |
-- blocked) and outcome holds the verdict draft check reports.
ALTER TABLE checks ADD COLUMN outcome TEXT NOT NULL DEFAULT 'unjudged' CHECK (outcome IN ('ok', 'revise', 'blocked', 'unjudged'));
ALTER TABLE checks ADD COLUMN judged_by TEXT NOT NULL DEFAULT 'none';
ALTER TABLE checks ADD COLUMN judge_json TEXT NOT NULL DEFAULT '[]';
UPDATE checks SET outcome = CASE verdict WHEN 'pass' THEN 'unjudged' ELSE verdict END;

UPDATE message_log SET verdict = 'unjudged' WHERE verdict = 'pass';

CREATE TABLE judge_cache (
    key        TEXT PRIMARY KEY,
    created_at TEXT NOT NULL,
    judged_by  TEXT NOT NULL,
    answers    TEXT NOT NULL
);
