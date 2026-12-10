-- 0003_merge_events: audit of contact merges and identity link/unlink,
-- with a snapshot of the state before each event (for unmerge in M1).
CREATE TABLE merge_events (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    kind              TEXT NOT NULL CHECK (kind IN ('merge', 'unmerge', 'link', 'unlink')),
    contact_ids_json  TEXT NOT NULL,
    identities_json   TEXT NOT NULL DEFAULT '[]',
    snapshot_json     TEXT NOT NULL,
    actor             TEXT NOT NULL,
    created_at        TEXT NOT NULL,
    policy_version_id INTEGER REFERENCES policy_versions(id)
);
