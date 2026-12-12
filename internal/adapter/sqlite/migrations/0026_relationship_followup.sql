ALTER TABLE message_log ADD COLUMN needs_reply INTEGER CHECK (direction = 'in' AND needs_reply IN (0, 1) OR needs_reply IS NULL);
ALTER TABLE memories ADD COLUMN resolved_by TEXT NOT NULL DEFAULT '';

-- Match the complete original starter row so edited settings stay intact.
UPDATE memory_kinds SET auto_confirm = 'own_outbound'
WHERE name = 'awaiting' AND built_in_starter = 1 AND status = 'confirmed'
  AND about = 'memory.kind.awaiting.about' AND default_owes = 'them'
  AND needs_due = 0 AND default_repeat = '' AND auto_confirm = 'none';
