-- 0005_accounts: platform accounts (policy format 2). A contact has any
-- number of accounts, at most one per (platform, label), at most one
-- primary. Identifier fields are unique per (platform, field, value);
-- descriptive fields (name, remark, ...) are not.
--
-- The v0.1 identity kinds lark_open_id, lark_union_id and slack_user_id
-- move into accounts: the n-th value of a kind (by value) goes to the
-- account labelled '' (n = 1) or 'migrated_<n>', so a contact's first
-- open_id and first union_id share one lark account. Phone and email stay
-- identities.

CREATE TABLE accounts (
    contact_id TEXT NOT NULL REFERENCES contacts(id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    platform   TEXT NOT NULL,
    label      TEXT NOT NULL DEFAULT '',
    is_primary INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0, 1)),
    PRIMARY KEY (contact_id, platform, label)
);
CREATE UNIQUE INDEX accounts_one_primary ON accounts(contact_id) WHERE is_primary = 1;

CREATE TABLE account_fields (
    contact_id TEXT NOT NULL,
    platform   TEXT NOT NULL,
    label      TEXT NOT NULL DEFAULT '',
    field      TEXT NOT NULL,
    value      TEXT NOT NULL,
    is_id      INTEGER NOT NULL CHECK (is_id IN (0, 1)),
    PRIMARY KEY (contact_id, platform, label, field),
    FOREIGN KEY (contact_id, platform, label) REFERENCES accounts(contact_id, platform, label) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED
);
-- One identifier value belongs to one contact; also the reverse lookup.
CREATE UNIQUE INDEX account_ids ON account_fields(platform, field, value) WHERE is_id = 1;

INSERT INTO accounts(contact_id, platform, label)
WITH legacy AS (
    SELECT contact_id,
           CASE kind WHEN 'slack_user_id' THEN 'slack' ELSE 'lark' END AS platform,
           ROW_NUMBER() OVER (PARTITION BY contact_id, kind ORDER BY value) AS n
    FROM identities WHERE kind IN ('lark_open_id', 'lark_union_id', 'slack_user_id')
)
SELECT DISTINCT contact_id, platform, CASE WHEN n = 1 THEN '' ELSE 'migrated_' || n END FROM legacy;

INSERT INTO account_fields(contact_id, platform, label, field, value, is_id)
WITH legacy AS (
    SELECT contact_id, kind, value,
           ROW_NUMBER() OVER (PARTITION BY contact_id, kind ORDER BY value) AS n
    FROM identities WHERE kind IN ('lark_open_id', 'lark_union_id', 'slack_user_id')
)
SELECT contact_id,
       CASE kind WHEN 'slack_user_id' THEN 'slack' ELSE 'lark' END,
       CASE WHEN n = 1 THEN '' ELSE 'migrated_' || n END,
       CASE kind WHEN 'lark_open_id' THEN 'open_id' WHEN 'lark_union_id' THEN 'union_id' ELSE 'user_id' END,
       value, 1
FROM legacy;

DELETE FROM identities WHERE kind IN ('lark_open_id', 'lark_union_id', 'slack_user_id');
