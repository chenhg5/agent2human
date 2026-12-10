-- 0006_message_log: draft checks and the message log. a2h does not send
-- messages; agents record what they sent (by any means) so a2h knows what
-- was said to whom on someone's behalf, and whether it was the checked text.

CREATE TABLE checks (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at     TEXT NOT NULL,
    to_json        TEXT NOT NULL,
    scenario       TEXT NOT NULL,
    channel        TEXT NOT NULL DEFAULT '',
    text_sha256    TEXT NOT NULL,
    verdict        TEXT NOT NULL CHECK (verdict IN ('pass', 'revise', 'blocked')),
    approval       TEXT NOT NULL CHECK (approval IN ('required', 'none')),
    policy_version TEXT NOT NULL DEFAULT ''
);
CREATE INDEX checks_created ON checks(created_at);

CREATE TABLE message_log (
    id                       INTEGER PRIMARY KEY AUTOINCREMENT,
    created_at               TEXT NOT NULL,
    actor                    TEXT NOT NULL DEFAULT '',
    to_json                  TEXT NOT NULL,
    platform                 TEXT NOT NULL DEFAULT '',
    account_json             TEXT,
    scenario                 TEXT NOT NULL DEFAULT '',
    channel                  TEXT NOT NULL DEFAULT '',
    text                     TEXT,              -- NULL when recorded with --no-text
    text_sha256              TEXT NOT NULL,
    check_id                 INTEGER REFERENCES checks(id),
    verdict                  TEXT NOT NULL DEFAULT '',
    policy_version           TEXT NOT NULL DEFAULT '',
    approval                 TEXT NOT NULL CHECK (approval IN ('required', 'none')),
    approved_by              TEXT NOT NULL DEFAULT '',
    approved_at              TEXT NOT NULL DEFAULT '',
    method                   TEXT NOT NULL CHECK (method IN ('cli', 'api', 'computer_use', 'human', 'other')),
    status                   TEXT NOT NULL CHECK (status IN ('sent', 'failed', 'cancelled', 'scheduled')),
    error                    TEXT NOT NULL DEFAULT '',
    external_ref             TEXT NOT NULL DEFAULT '',
    in_reply_to              TEXT NOT NULL DEFAULT '',
    notes                    TEXT NOT NULL DEFAULT '',
    text_changed_after_check INTEGER NOT NULL CHECK (text_changed_after_check IN (0, 1)),
    unchecked                INTEGER NOT NULL CHECK (unchecked IN (0, 1)),
    approval_missing         INTEGER NOT NULL CHECK (approval_missing IN (0, 1))
);
CREATE INDEX message_log_created ON message_log(created_at);

-- Recipients of each entry, for filtering by contact.
CREATE TABLE message_to (
    message_id INTEGER NOT NULL REFERENCES message_log(id) ON DELETE CASCADE,
    contact_id TEXT NOT NULL,
    PRIMARY KEY (message_id, contact_id)
);
CREATE INDEX message_to_contact ON message_to(contact_id);
