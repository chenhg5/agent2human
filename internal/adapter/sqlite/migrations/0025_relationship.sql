-- 0025_relationship: inbound message metadata and relationship records.
-- Rebuild message_log to extend its status CHECK without changing old rows.
CREATE TEMP TABLE message_to_saved AS SELECT message_id, contact_id FROM message_to;
DROP TABLE message_to;
ALTER TABLE message_log RENAME TO message_log_old;
CREATE TABLE message_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at TEXT NOT NULL,
    actor TEXT NOT NULL DEFAULT '',
    to_json TEXT NOT NULL,
    platform TEXT NOT NULL DEFAULT '',
    account_json TEXT,
    scenario TEXT NOT NULL DEFAULT '',
    channel TEXT NOT NULL DEFAULT '',
    text TEXT,
    text_sha256 TEXT NOT NULL,
    check_id INTEGER REFERENCES checks(id),
    verdict TEXT NOT NULL DEFAULT '',
    policy_version TEXT NOT NULL DEFAULT '',
    approval TEXT NOT NULL CHECK (approval IN ('required', 'none')),
    approved_by TEXT NOT NULL DEFAULT '',
    approved_at TEXT NOT NULL DEFAULT '',
    method TEXT NOT NULL CHECK (method IN ('cli', 'api', 'computer_use', 'human', 'other')),
    status TEXT NOT NULL CHECK (status IN ('sent', 'failed', 'cancelled', 'scheduled', 'received')),
    error TEXT NOT NULL DEFAULT '',
    external_ref TEXT NOT NULL DEFAULT '',
    in_reply_to TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    text_changed_after_check INTEGER NOT NULL CHECK (text_changed_after_check IN (0, 1)),
    unchecked INTEGER NOT NULL CHECK (unchecked IN (0, 1)),
    approval_missing INTEGER NOT NULL CHECK (approval_missing IN (0, 1)),
    layout TEXT NOT NULL DEFAULT '',
    identity TEXT NOT NULL DEFAULT '',
    approval_id INTEGER REFERENCES approvals(id),
    identity_override TEXT NOT NULL DEFAULT '',
    direction TEXT NOT NULL DEFAULT 'out' CHECK (direction IN ('out', 'in')),
    from_id TEXT NOT NULL DEFAULT ''
);
INSERT INTO message_log (id, created_at, actor, to_json, platform, account_json, scenario, channel, text, text_sha256,
    check_id, verdict, policy_version, approval, approved_by, approved_at, method, status, error, external_ref, in_reply_to, notes,
    text_changed_after_check, unchecked, approval_missing, layout, identity, approval_id, identity_override)
SELECT id, created_at, actor, to_json, platform, account_json, scenario, channel, text, text_sha256,
    check_id, verdict, policy_version, approval, approved_by, approved_at, method, status, error, external_ref, in_reply_to, notes,
    text_changed_after_check, unchecked, approval_missing, layout, identity, approval_id, identity_override FROM message_log_old;
DROP TABLE message_log_old;
CREATE INDEX message_log_created ON message_log(created_at);
CREATE TABLE message_to (
    message_id INTEGER NOT NULL REFERENCES message_log(id) ON DELETE CASCADE,
    contact_id TEXT NOT NULL,
    PRIMARY KEY (message_id, contact_id)
);
INSERT INTO message_to SELECT message_id, contact_id FROM message_to_saved;
DROP TABLE message_to_saved;
CREATE INDEX message_to_contact ON message_to(contact_id);

CREATE TABLE memory_kinds (
    name TEXT PRIMARY KEY,
    about TEXT NOT NULL,
    default_owes TEXT NOT NULL DEFAULT '' CHECK (default_owes IN ('', 'me', 'them')),
    needs_due INTEGER NOT NULL DEFAULT 0 CHECK (needs_due IN (0, 1)),
    default_repeat TEXT NOT NULL DEFAULT '' CHECK (default_repeat IN ('', 'yearly', 'monthly', 'weekly')),
    auto_confirm TEXT NOT NULL DEFAULT 'none' CHECK (auto_confirm IN ('none', 'own_outbound', 'always')),
    built_in_starter INTEGER NOT NULL DEFAULT 0 CHECK (built_in_starter IN (0, 1)),
    status TEXT NOT NULL DEFAULT 'confirmed' CHECK (status IN ('proposed', 'confirmed'))
);
INSERT INTO memory_kinds(name, about, default_owes, needs_due, default_repeat, auto_confirm, built_in_starter) VALUES
 ('need', 'memory.kind.need.about', '', 0, '', 'none', 1),
 ('interest', 'memory.kind.interest.about', '', 0, '', 'none', 1),
 ('promise', 'memory.kind.promise.about', 'me', 1, '', 'own_outbound', 1),
 ('awaiting', 'memory.kind.awaiting.about', 'them', 0, '', 'none', 1),
 ('date', 'memory.kind.date.about', '', 1, 'yearly', 'none', 1),
 ('preference', 'memory.kind.preference.about', '', 0, '', 'none', 1);

CREATE TABLE memories (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    contact_id TEXT NOT NULL,
    kind TEXT NOT NULL REFERENCES memory_kinds(name) ON DELETE RESTRICT,
    text TEXT NOT NULL,
    owes TEXT NOT NULL DEFAULT '' CHECK (owes IN ('', 'me', 'them')),
    due_at TEXT NOT NULL DEFAULT '',
    repeat TEXT NOT NULL DEFAULT '' CHECK (repeat IN ('', 'yearly', 'monthly', 'weekly')),
    status TEXT NOT NULL CHECK (status IN ('proposed', 'confirmed', 'done', 'dismissed')),
    source TEXT NOT NULL,
    source_note TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    done_at TEXT NOT NULL DEFAULT '',
    via TEXT NOT NULL DEFAULT '',
    said TEXT NOT NULL DEFAULT ''
);
CREATE INDEX memories_contact_status ON memories(contact_id, status, due_at);

CREATE TABLE outcomes (
    message_id INTEGER PRIMARY KEY REFERENCES message_log(id) ON DELETE CASCADE,
    expects_reply INTEGER NOT NULL DEFAULT 0 CHECK (expects_reply IN (0, 1)),
    result TEXT NOT NULL DEFAULT '' CHECK (result IN ('', 'answered', 'agreed', 'declined', 'partial', 'no_reply')),
    latency_seconds INTEGER NOT NULL DEFAULT 0,
    tone TEXT NOT NULL DEFAULT '' CHECK (tone IN ('', 'warmer', 'same', 'colder')),
    tags_json TEXT NOT NULL DEFAULT '[]',
    reply_message_id INTEGER REFERENCES message_log(id) ON DELETE SET NULL,
    set_by TEXT NOT NULL DEFAULT 'auto' CHECK (set_by IN ('model', 'user', 'auto'))
);

-- Phase 2 may use this field for interval reminders; no reminder runs now.
CREATE TABLE relationship_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
INSERT INTO relationship_settings(key, value) VALUES ('inbound_text', 'none'), ('keep_in_touch_days', '');
