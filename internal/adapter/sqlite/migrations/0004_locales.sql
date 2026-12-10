-- 0004_locales: locale as a policy dimension. Contacts get a BCP 47 locale,
-- locales get their own layer (knobs, rules, disable_rules), and the
-- policy has a default locale. rules and knobs are rebuilt because SQLite
-- cannot change a CHECK constraint in place; their data is copied.

ALTER TABLE contacts ADD COLUMN locale TEXT NOT NULL DEFAULT '';

CREATE TABLE locales (
    tag                 TEXT PRIMARY KEY,
    description         TEXT NOT NULL DEFAULT '',
    disabled_rules_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE policy_settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE rules_v4 (
    id               TEXT PRIMARY KEY,
    scope_type       TEXT NOT NULL CHECK (scope_type IN ('global', 'locale', 'role', 'scenario', 'channel', 'contact')),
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
    CHECK (strength <> 'must' OR overridable = 0)
);
INSERT INTO rules_v4 SELECT * FROM rules;
DROP TABLE rules;
ALTER TABLE rules_v4 RENAME TO rules;
CREATE INDEX rules_scope ON rules(scope_type, scope_id);

CREATE TABLE knobs_v4 (
    scope_type TEXT NOT NULL CHECK (scope_type IN ('global', 'locale', 'role', 'scenario', 'channel', 'contact')),
    scope_id   TEXT NOT NULL DEFAULT '',
    knobs_json TEXT NOT NULL,
    PRIMARY KEY (scope_type, scope_id)
);
INSERT INTO knobs_v4 SELECT * FROM knobs;
DROP TABLE knobs;
ALTER TABLE knobs_v4 RENAME TO knobs;
