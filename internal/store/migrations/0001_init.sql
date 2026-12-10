-- 0001_init: key/value metadata about this a2h home.
-- Policy tables (roles, contacts, identities, rules, ...) arrive in T2.
CREATE TABLE meta (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
