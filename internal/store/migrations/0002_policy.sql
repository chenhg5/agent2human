-- 0002_policy: the policy model. Rows are written by `a2h policy apply`
-- (and later by contact commands); a2h reads them to build briefs.

CREATE TABLE roles (
    id                  TEXT PRIMARY KEY,
    name                TEXT NOT NULL,
    parent_id           TEXT REFERENCES roles(id) DEFERRABLE INITIALLY DEFERRED,
    description         TEXT NOT NULL DEFAULT '',
    disabled_rules_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE scenarios (
    id                  TEXT PRIMARY KEY,
    name                TEXT NOT NULL,
    description         TEXT NOT NULL DEFAULT '',
    template_json       TEXT NOT NULL DEFAULT '[]',
    disabled_rules_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE channels (
    id                  TEXT PRIMARY KEY,
    name                TEXT NOT NULL,
    description         TEXT NOT NULL DEFAULT '',
    disabled_rules_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE contacts (
    id                  TEXT PRIMARY KEY,
    name                TEXT NOT NULL,
    org                 TEXT NOT NULL DEFAULT '',
    title               TEXT NOT NULL DEFAULT '',
    notes               TEXT NOT NULL DEFAULT '',
    tags_json           TEXT NOT NULL DEFAULT '[]',
    disabled_rules_json TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE contact_roles (
    contact_id TEXT NOT NULL REFERENCES contacts(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    role_id    TEXT NOT NULL REFERENCES roles(id) DEFERRABLE INITIALLY DEFERRED,
    is_primary INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0, 1)),
    position   INTEGER NOT NULL,
    PRIMARY KEY (contact_id, role_id)
);
CREATE UNIQUE INDEX contact_roles_one_primary ON contact_roles(contact_id) WHERE is_primary = 1;
CREATE INDEX contact_roles_role ON contact_roles(role_id);

-- One identity (kind + normalized value) belongs to at most one contact.
CREATE TABLE identities (
    kind       TEXT NOT NULL CHECK (kind IN ('phone', 'email', 'lark_open_id', 'lark_union_id', 'slack_user_id')),
    value      TEXT NOT NULL,
    contact_id TEXT NOT NULL REFERENCES contacts(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    PRIMARY KEY (kind, value)
);
CREATE INDEX identities_contact ON identities(contact_id);

-- Style knobs as JSON, one row per layer object (scope_id '' for global).
CREATE TABLE knobs (
    scope_type TEXT NOT NULL CHECK (scope_type IN ('global', 'role', 'scenario', 'channel', 'contact')),
    scope_id   TEXT NOT NULL DEFAULT '',
    knobs_json TEXT NOT NULL,
    PRIMARY KEY (scope_type, scope_id)
);

CREATE TABLE rules (
    id               TEXT PRIMARY KEY,
    scope_type       TEXT NOT NULL CHECK (scope_type IN ('global', 'role', 'scenario', 'channel', 'contact')),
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
CREATE INDEX rules_scope ON rules(scope_type, scope_id);

-- One row per apply that changed something; snapshot_hash identifies the
-- resulting policy.
CREATE TABLE policy_versions (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at    TEXT NOT NULL,
    snapshot_hash TEXT NOT NULL,
    source        TEXT NOT NULL,
    changes_json  TEXT NOT NULL
);
