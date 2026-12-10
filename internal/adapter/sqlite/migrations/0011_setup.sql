-- 0011_setup: guided setup sessions. A session holds the candidate people
-- and groups an agent collected (names, account ids, counts, dates and
-- short conclusions; never message text), a2h's guesses with evidence,
-- the user's answers, and what apply wrote. The exclude list is kept
-- across sessions.

CREATE TABLE setup_sessions (
    id              TEXT PRIMARY KEY,
    status          TEXT NOT NULL CHECK (status IN ('collecting', 'interviewing', 'applied', 'confirmed')),
    sources_json    TEXT NOT NULL DEFAULT '[]',
    exclude_json    TEXT NOT NULL DEFAULT '[]',
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    applied_version TEXT NOT NULL DEFAULT ''
);

CREATE TABLE setup_candidates (
    session_id TEXT NOT NULL REFERENCES setup_sessions(id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('person', 'group')),
    status     TEXT NOT NULL CHECK (status IN ('pending', 'confirmed', 'skipped', 'merged')),
    position   INTEGER NOT NULL,
    contact_id TEXT NOT NULL DEFAULT '',
    group_id   TEXT NOT NULL DEFAULT '',
    data_json  TEXT NOT NULL,
    PRIMARY KEY (session_id, id)
);
