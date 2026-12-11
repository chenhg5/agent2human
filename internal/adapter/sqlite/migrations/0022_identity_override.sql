-- 0022_identity_override: a signature given for one message (draft check
-- --identity), with what was configured and the user's words. JSON, or
-- empty when the message used the configured signature.
ALTER TABLE checks ADD COLUMN identity_override TEXT NOT NULL DEFAULT '';
ALTER TABLE message_log ADD COLUMN identity_override TEXT NOT NULL DEFAULT '';
