-- 0021_formats: message formats (policy format 7). Each row holds one
-- format definition (slots, look, example) as JSON.
CREATE TABLE formats (
  id       TEXT PRIMARY KEY,
  def_json TEXT NOT NULL
);
