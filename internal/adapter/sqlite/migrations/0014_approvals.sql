-- 0014_approvals: the approval queue. A draft check whose gate requires
-- the user's look gets one approval (pending → approved | rejected); the
-- user may edit the text before approving, which is checked again
-- (final_check_id). Message log entries link to their approval.

CREATE TABLE approvals (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    check_id       INTEGER NOT NULL UNIQUE REFERENCES checks(id),
    created_at     TEXT NOT NULL,
    note           TEXT NOT NULL DEFAULT '',
    text           TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    decided_by     TEXT NOT NULL DEFAULT '',
    decided_at     TEXT NOT NULL DEFAULT '',
    reason         TEXT NOT NULL DEFAULT '',
    final_text     TEXT NOT NULL DEFAULT '',
    final_check_id INTEGER REFERENCES checks(id)
);
CREATE INDEX approvals_status ON approvals(status, created_at);

ALTER TABLE message_log ADD COLUMN approval_id INTEGER REFERENCES approvals(id);
