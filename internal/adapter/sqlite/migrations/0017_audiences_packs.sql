-- 0017_audiences_packs: v0.7 (policy format 5). Who a text is for: rules
-- and knobs hang on an audience (scope audience:dm|group|public) and on
-- packs (scope pack:<id>), named sets of rules and knobs attached to scopes.
-- A public place is a group of kind public; it is stored with kind 'chat'
-- and is_public = 1 (the kind's CHECK cannot change without rebuilding
-- groups, whose members and links would cascade away).

CREATE TABLE rules_v17 (
    id               TEXT PRIMARY KEY,
    scope_type       TEXT NOT NULL CHECK (scope_type IN ('global', 'audience', 'locale', 'role', 'familiarity', 'attr', 'group_kind', 'tag', 'scenario', 'channel', 'group', 'contact', 'pack')),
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
    when_identity    TEXT NOT NULL DEFAULT '' CHECK (when_identity IN ('', 'as_user')),
    exception_of     TEXT NOT NULL DEFAULT '',
    CHECK (strength <> 'must' OR overridable = 0)
);
INSERT INTO rules_v17 SELECT id, scope_type, scope_id, category, statement, strength, enforcement_json, check_spec_json,
    rubric_json, overridable, examples_json, enabled, source, version, why, when_identity, exception_of FROM rules;
DROP TABLE rules;
ALTER TABLE rules_v17 RENAME TO rules;

CREATE TABLE knobs_v17 (
    scope_type TEXT NOT NULL CHECK (scope_type IN ('global', 'audience', 'locale', 'role', 'tag', 'scenario', 'channel', 'contact', 'group', 'pack')),
    scope_id   TEXT NOT NULL DEFAULT '',
    knobs_json TEXT NOT NULL,
    PRIMARY KEY (scope_type, scope_id)
);
INSERT INTO knobs_v17 SELECT * FROM knobs;
DROP TABLE knobs;
ALTER TABLE knobs_v17 RENAME TO knobs;

CREATE TABLE audiences (
    kind                TEXT PRIMARY KEY CHECK (kind IN ('dm', 'group', 'public')),
    description         TEXT NOT NULL DEFAULT '',
    disabled_rules_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE packs (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    scopes_json TEXT NOT NULL DEFAULT '[]',
    off         INTEGER NOT NULL DEFAULT 0 CHECK (off IN (0, 1))
);

ALTER TABLE groups ADD COLUMN is_public INTEGER NOT NULL DEFAULT 0 CHECK (is_public IN (0, 1));
ALTER TABLE groups ADD COLUMN platform TEXT NOT NULL DEFAULT '';
ALTER TABLE groups ADD COLUMN audience_note TEXT NOT NULL DEFAULT '';
