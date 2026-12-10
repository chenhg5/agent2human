-- 0010_brief_snapshots: what a brief said, by its brief_etag, so draft
-- check --brief <etag> can list what changed since the agent read it.
-- The JSON is the brief without policy_version; it holds no message text.

CREATE TABLE brief_snapshots (
    etag       TEXT PRIMARY KEY,
    created_at TEXT NOT NULL,
    brief_json TEXT NOT NULL
);
