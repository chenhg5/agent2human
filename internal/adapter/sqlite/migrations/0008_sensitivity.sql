-- 0008_sensitivity: clearance and sensitivity categories (still policy
-- format 3). Clearance is a knob, stored with the other knobs; roles of the
-- default packs that set none get the default packs' clearance, as policy
-- packs in format 1 and 2 do when read. Sensitivity categories get their
-- own table; an upgraded store starts without any (see CHANGELOG).

CREATE TABLE sensitivity (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    level       TEXT NOT NULL CHECK (level IN ('internal', 'confidential', 'restricted')),
    terms_json  TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT ''
);

CREATE TEMP TABLE default_clearance (role_id TEXT PRIMARY KEY, level TEXT NOT NULL);
INSERT INTO default_clearance VALUES
    ('customer', 'public'), ('user', 'public'), ('partner', 'public'), ('intern', 'public'),
    ('peer', 'internal'), ('cross_team', 'internal'), ('report', 'internal'),
    ('manager', 'confidential'), ('boss', 'restricted');

UPDATE knobs SET knobs_json = json_set(knobs_json, '$.clearance',
        (SELECT level FROM default_clearance d WHERE d.role_id = knobs.scope_id))
    WHERE scope_type = 'role'
      AND scope_id IN (SELECT role_id FROM default_clearance)
      AND json_extract(knobs_json, '$.clearance') IS NULL;

INSERT INTO knobs(scope_type, scope_id, knobs_json)
    SELECT 'role', r.id, json_object('clearance', d.level)
    FROM roles r JOIN default_clearance d ON d.role_id = r.id
    WHERE NOT EXISTS (SELECT 1 FROM knobs k WHERE k.scope_type = 'role' AND k.scope_id = r.id);

DROP TABLE default_clearance;
