-- 0009_acknowledgements: a locale layer can replace the default list of
-- acknowledgement words draft check uses for ack_only (policy format 3).

ALTER TABLE locales ADD COLUMN acknowledgements_json TEXT NOT NULL DEFAULT '[]';
