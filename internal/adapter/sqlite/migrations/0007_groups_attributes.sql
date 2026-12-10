-- 0007_groups_attributes: policy format 3. Contacts get aliases,
-- responsibilities, familiarity and reports_to; groups (chats, teams,
-- projects) with members, links and chat accounts; familiarity layers;
-- custom attribute definitions and values. rules and knobs are rebuilt
-- because SQLite cannot change a CHECK constraint in place; their data is
-- copied.

ALTER TABLE contacts ADD COLUMN aliases_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE contacts ADD COLUMN responsibilities_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE contacts ADD COLUMN familiarity TEXT NOT NULL DEFAULT ''
    CHECK (familiarity IN ('', 'stranger', 'acquaintance', 'familiar', 'close'));
ALTER TABLE contacts ADD COLUMN reports_to TEXT NOT NULL DEFAULT '';

CREATE TABLE groups (
    id                  TEXT PRIMARY KEY,
    name                TEXT NOT NULL,
    kind                TEXT NOT NULL CHECK (kind IN ('chat', 'team', 'project')),
    purpose             TEXT NOT NULL DEFAULT '',
    locale              TEXT NOT NULL DEFAULT '',
    aliases_json        TEXT NOT NULL DEFAULT '[]',
    disabled_rules_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE group_members (
    group_id   TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    contact_id TEXT NOT NULL REFERENCES contacts(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    role       TEXT NOT NULL DEFAULT '',
    is_key     INTEGER NOT NULL DEFAULT 0 CHECK (is_key IN (0, 1)),
    position   INTEGER NOT NULL,
    PRIMARY KEY (group_id, contact_id)
);
CREATE INDEX group_members_contact ON group_members(contact_id);

CREATE TABLE group_links (
    group_id  TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    linked_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    PRIMARY KEY (group_id, linked_id)
);

-- A chat's platform accounts, shaped like accounts/account_fields.
CREATE TABLE group_accounts (
    group_id   TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    platform   TEXT NOT NULL,
    label      TEXT NOT NULL DEFAULT '',
    is_primary INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0, 1)),
    PRIMARY KEY (group_id, platform, label)
);
CREATE UNIQUE INDEX group_accounts_one_primary ON group_accounts(group_id) WHERE is_primary = 1;

CREATE TABLE group_account_fields (
    group_id TEXT NOT NULL,
    platform TEXT NOT NULL,
    label    TEXT NOT NULL DEFAULT '',
    field    TEXT NOT NULL,
    value    TEXT NOT NULL,
    is_id    INTEGER NOT NULL CHECK (is_id IN (0, 1)),
    PRIMARY KEY (group_id, platform, label, field),
    FOREIGN KEY (group_id, platform, label) REFERENCES group_accounts(group_id, platform, label) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED
);
CREATE UNIQUE INDEX group_account_ids ON group_account_fields(platform, field, value) WHERE is_id = 1;

CREATE TABLE familiarity_layers (
    level               TEXT PRIMARY KEY CHECK (level IN ('stranger', 'acquaintance', 'familiar', 'close')),
    description         TEXT NOT NULL DEFAULT '',
    adjust_json         TEXT NOT NULL DEFAULT '{}',
    disabled_rules_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE attribute_defs (
    name        TEXT PRIMARY KEY,
    type        TEXT NOT NULL CHECK (type IN ('text', 'enum', 'number', 'date')),
    values_json TEXT NOT NULL DEFAULT '[]',
    description TEXT NOT NULL,
    applies_to  TEXT NOT NULL DEFAULT 'contact' CHECK (applies_to IN ('contact', 'group', 'both')),
    searchable  INTEGER NOT NULL DEFAULT 0 CHECK (searchable IN (0, 1)),
    layers_json TEXT NOT NULL DEFAULT '{}' -- enum value → {knobs, disable_rules}
);

CREATE TABLE attribute_values (
    owner_type TEXT NOT NULL CHECK (owner_type IN ('contact', 'group')),
    owner_id   TEXT NOT NULL,
    name       TEXT NOT NULL REFERENCES attribute_defs(name) DEFERRABLE INITIALLY DEFERRED,
    value      TEXT NOT NULL,
    PRIMARY KEY (owner_type, owner_id, name)
);
CREATE INDEX attribute_values_name ON attribute_values(name, value);

CREATE TABLE rules_v7 (
    id               TEXT PRIMARY KEY,
    scope_type       TEXT NOT NULL CHECK (scope_type IN ('global', 'locale', 'role', 'familiarity', 'attr', 'group_kind', 'scenario', 'channel', 'group', 'contact')),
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
INSERT INTO rules_v7 SELECT * FROM rules;
DROP TABLE rules;
ALTER TABLE rules_v7 RENAME TO rules;
CREATE INDEX rules_scope ON rules(scope_type, scope_id);

CREATE TABLE knobs_v7 (
    scope_type TEXT NOT NULL CHECK (scope_type IN ('global', 'locale', 'role', 'scenario', 'channel', 'contact', 'group')),
    scope_id   TEXT NOT NULL DEFAULT '',
    knobs_json TEXT NOT NULL,
    PRIMARY KEY (scope_type, scope_id)
);
INSERT INTO knobs_v7 SELECT * FROM knobs;
DROP TABLE knobs;
ALTER TABLE knobs_v7 RENAME TO knobs;
