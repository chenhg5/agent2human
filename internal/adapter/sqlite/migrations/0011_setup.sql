-- 0011_setup: guided setup. A session holds the candidate people and
-- groups an agent collected (names, account ids, counts, dates and short
-- conclusions; never message text), a2h's guesses with evidence, the
-- user's answers, and what apply wrote. The exclude list is kept across
-- sessions. guess_marks remembers which values setup wrote from a guess
-- rather than from the user. style_observed holds statistics of how the
-- user writes (never message text); style_examples holds sentences the
-- user chose as typical of them. None of these are in exported packs.

CREATE TABLE setup_sessions (
    id              TEXT PRIMARY KEY,
    status          TEXT NOT NULL CHECK (status IN ('collecting', 'interviewing', 'applied', 'confirmed')),
    sources_json    TEXT NOT NULL DEFAULT '[]',
    exclude_json    TEXT NOT NULL DEFAULT '[]',
    style_json      TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    applied_version TEXT NOT NULL DEFAULT ''
);

CREATE TABLE setup_candidates (
    session_id TEXT NOT NULL REFERENCES setup_sessions(id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('person', 'group')),
    status     TEXT NOT NULL CHECK (status IN ('pending', 'guessed', 'confirmed', 'skipped', 'merged')),
    position   INTEGER NOT NULL,
    contact_id TEXT NOT NULL DEFAULT '',
    group_id   TEXT NOT NULL DEFAULT '',
    data_json  TEXT NOT NULL,
    PRIMARY KEY (session_id, id)
);

CREATE TABLE guess_marks (
    kind          TEXT NOT NULL CHECK (kind IN ('contact', 'group')),
    id            TEXT NOT NULL,
    fields_json   TEXT NOT NULL,
    evidence_json TEXT NOT NULL DEFAULT '[]',
    candidate     TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (kind, id)
);

-- scope '' is the user's overall style; otherwise a contact id.
CREATE TABLE style_observed (
    scope      TEXT PRIMARY KEY,
    data_json  TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE style_examples (
    id         TEXT PRIMARY KEY,
    contact_id TEXT NOT NULL DEFAULT '',
    text       TEXT NOT NULL,
    created_at TEXT NOT NULL
);
