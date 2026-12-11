-- 0020_voice_corrections: pairs of "what the agent wrote" and "what the
-- user would say", for writing in the user's voice. Local only: never in
-- policy packs, never sent anywhere. At most 200 per contact or group.
CREATE TABLE voice_corrections (
  seq         INTEGER PRIMARY KEY AUTOINCREMENT,
  contact_id  TEXT NOT NULL DEFAULT '',
  group_id    TEXT NOT NULL DEFAULT '',
  message_id  TEXT NOT NULL DEFAULT '',
  approval_id TEXT NOT NULL DEFAULT '',
  scenario    TEXT NOT NULL DEFAULT '',
  channel     TEXT NOT NULL DEFAULT '',
  original    TEXT NOT NULL,
  text        TEXT NOT NULL,
  reason      TEXT NOT NULL DEFAULT '',
  note        TEXT NOT NULL DEFAULT '',
  kind        TEXT NOT NULL,
  source      TEXT NOT NULL,
  via         TEXT NOT NULL DEFAULT '',
  said        TEXT NOT NULL DEFAULT '',
  created_at  TEXT NOT NULL
);
CREATE INDEX voice_corrections_contact ON voice_corrections(contact_id, seq);
CREATE INDEX voice_corrections_group ON voice_corrections(group_id, seq);
