package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// LoadPolicy reads the whole policy from the database, sorted by id.
func (s *Store) LoadPolicy(ctx context.Context) (*domain.Policy, error) {
	return loadPolicy(ctx, s.DB)
}

func loadPolicy(ctx context.Context, q querier) (*domain.Policy, error) {
	p := &domain.Policy{Version: domain.PolicyFormat}
	knobs := map[string]*domain.Knobs{}
	err := each(ctx, q, `SELECT scope_type, scope_id, knobs_json FROM knobs`, func(rows *sql.Rows) error {
		var t, id, raw string
		if err := rows.Scan(&t, &id, &raw); err != nil {
			return err
		}
		var k domain.Knobs
		if err := json.Unmarshal([]byte(raw), &k); err != nil {
			return err
		}
		knobs[t+":"+id] = &k
		return nil
	})
	if err != nil {
		return nil, err
	}
	p.Knobs = knobs["global:"]
	err = each(ctx, q, `SELECT value FROM policy_settings WHERE key = 'locale'`, func(rows *sql.Rows) error {
		return rows.Scan(&p.Locale)
	})
	if err != nil {
		return nil, err
	}
	err = each(ctx, q, `SELECT tag, description, disabled_rules_json, acknowledgements_json FROM locales ORDER BY tag`, func(rows *sql.Rows) error {
		var tag, dis, acks string
		l := &domain.LocaleLayer{}
		if err := rows.Scan(&tag, &l.Description, &dis, &acks); err != nil {
			return err
		}
		l.Acknowledgements = strList(acks)
		l.Knobs = knobs["locale:"+tag]
		l.DisableRules = strList(dis)
		if p.Locales == nil {
			p.Locales = map[string]*domain.LocaleLayer{}
		}
		p.Locales[tag] = l
		return nil
	})
	if err != nil {
		return nil, err
	}

	err = each(ctx, q, `SELECT id, name, COALESCE(parent_id, ''), description, disabled_rules_json FROM roles ORDER BY id`, func(rows *sql.Rows) error {
		var r domain.Role
		var dis string
		if err := rows.Scan(&r.ID, &r.Name, &r.Extends, &r.Description, &dis); err != nil {
			return err
		}
		r.Knobs = knobs["role:"+r.ID]
		r.DisableRules = strList(dis)
		p.Roles = append(p.Roles, r)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = each(ctx, q, `SELECT id, name, description, template_json, disabled_rules_json FROM scenarios ORDER BY id`, func(rows *sql.Rows) error {
		var sc domain.Scenario
		var tmpl, dis string
		if err := rows.Scan(&sc.ID, &sc.Name, &sc.Description, &tmpl, &dis); err != nil {
			return err
		}
		sc.Template = strList(tmpl)
		sc.Knobs = knobs["scenario:"+sc.ID]
		sc.DisableRules = strList(dis)
		p.Scenarios = append(p.Scenarios, sc)
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Platform layers live in the channels table (its name since v0.1).
	// A row still holding v0.7 capabilities is also returned as a legacy
	// channel, for the one-time upgrade that turns its limits into rules.
	err = each(ctx, q, `SELECT id, name, description, disabled_rules_json, capabilities_json FROM channels ORDER BY id`, func(rows *sql.Rows) error {
		var c domain.PlatformLayer
		var name, dis, capabilities string
		if err := rows.Scan(&c.Name, &name, &c.Description, &dis, &capabilities); err != nil {
			return err
		}
		c.Knobs = knobs["channel:"+c.Name]
		c.DisableRules = strList(dis)
		p.Platforms = append(p.Platforms, c)
		var caps *domain.LegacyCapabilities
		if err := json.Unmarshal([]byte(capabilities), &caps); err != nil {
			return err
		}
		if caps != nil {
			p.LegacyChannels = append(p.LegacyChannels, domain.LegacyChannel{ID: c.Name, Name: name, Description: c.Description,
				Knobs: c.Knobs, DisableRules: c.DisableRules, Capabilities: caps})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	contacts := map[string]*domain.Contact{}
	err = each(ctx, q, `SELECT id, name, locale, org, title, notes, tags_json, disabled_rules_json,
		aliases_json, responsibilities_json, familiarity, reports_to FROM contacts ORDER BY id`, func(rows *sql.Rows) error {
		var c domain.Contact
		var tags, dis, aliases, resp string
		if err := rows.Scan(&c.ID, &c.Name, &c.Locale, &c.Org, &c.Title, &c.Notes, &tags, &dis, &aliases, &resp, &c.Familiarity, &c.ReportsTo); err != nil {
			return err
		}
		c.Tags = strList(tags)
		c.Aliases = strList(aliases)
		c.Responsibilities = strList(resp)
		c.Knobs = knobs["contact:"+c.ID]
		c.DisableRules = strList(dis)
		p.Contacts = append(p.Contacts, c)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range p.Contacts {
		contacts[p.Contacts[i].ID] = &p.Contacts[i]
	}
	err = each(ctx, q, `SELECT contact_id, role_id, is_primary FROM contact_roles ORDER BY contact_id, position`, func(rows *sql.Rows) error {
		var cid string
		var cr domain.ContactRole
		if err := rows.Scan(&cid, &cr.Role, &cr.Primary); err != nil {
			return err
		}
		if c := contacts[cid]; c != nil {
			c.Roles = append(c.Roles, cr)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = each(ctx, q, `SELECT contact_id, kind, value FROM identities ORDER BY contact_id, kind, value`, func(rows *sql.Rows) error {
		var cid string
		var id domain.Identity
		if err := rows.Scan(&cid, &id.Kind, &id.Value); err != nil {
			return err
		}
		if c := contacts[cid]; c != nil {
			c.Identities = append(c.Identities, id)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	accounts := map[string]*domain.Account{}
	err = each(ctx, q, `SELECT contact_id, platform, label, is_primary FROM accounts ORDER BY contact_id, platform, label`, func(rows *sql.Rows) error {
		var cid string
		var a domain.Account
		if err := rows.Scan(&cid, &a.Platform, &a.Label, &a.Primary); err != nil {
			return err
		}
		if c := contacts[cid]; c != nil {
			a.Fields = map[string]string{}
			c.Accounts = append(c.Accounts, a)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, c := range contacts {
		for i := range c.Accounts {
			accounts[c.ID+"\x00"+c.Accounts[i].Key()] = &c.Accounts[i]
		}
	}
	err = each(ctx, q, `SELECT contact_id, platform, label, field, value FROM account_fields`, func(rows *sql.Rows) error {
		var cid, field, value string
		var a domain.Account
		if err := rows.Scan(&cid, &a.Platform, &a.Label, &field, &value); err != nil {
			return err
		}
		if acc := accounts[cid+"\x00"+a.Key()]; acc != nil {
			acc.Fields[field] = value
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := loadGroups(ctx, q, p, knobs); err != nil {
		return nil, err
	}
	if err := loadAttributes(ctx, q, p, contacts); err != nil {
		return nil, err
	}
	err = each(ctx, q, `SELECT name, description, disabled_rules_json FROM tags ORDER BY name`, func(rows *sql.Rows) error {
		var t domain.TagLayer
		var dis string
		if err := rows.Scan(&t.Name, &t.Description, &dis); err != nil {
			return err
		}
		t.DisableRules = strList(dis)
		t.Knobs = knobs["tag:"+t.Name]
		p.Tags = append(p.Tags, t)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = each(ctx, q, `SELECT kind, description, disabled_rules_json FROM audiences ORDER BY kind`, func(rows *sql.Rows) error {
		var kind, dis string
		l := &domain.AudienceLayer{}
		if err := rows.Scan(&kind, &l.Description, &dis); err != nil {
			return err
		}
		l.DisableRules = strList(dis)
		l.Knobs = knobs["audience:"+kind]
		if p.Audiences == nil {
			p.Audiences = map[string]*domain.AudienceLayer{}
		}
		p.Audiences[kind] = l
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = each(ctx, q, `SELECT def_json FROM formats ORDER BY id`, func(rows *sql.Rows) error {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return err
		}
		var f domain.FormatDef
		if err := json.Unmarshal([]byte(raw), &f); err != nil {
			return err
		}
		p.Formats = append(p.Formats, f)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = each(ctx, q, `SELECT id, name, description, scopes_json, off FROM packs ORDER BY id`, func(rows *sql.Rows) error {
		var pk domain.Pack
		var scopes string
		if err := rows.Scan(&pk.ID, &pk.Name, &pk.Description, &scopes, &pk.Off); err != nil {
			return err
		}
		pk.Scopes = strList(scopes)
		pk.Knobs = knobs["pack:"+pk.ID]
		p.Packs = append(p.Packs, pk)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = each(ctx, q, `SELECT id, scope_type, scope_id, category, statement, strength, enforcement_json,
		COALESCE(check_spec_json, ''), COALESCE(rubric_json, ''), overridable, COALESCE(examples_json, ''), enabled, version, why, when_identity, exception_of, check_explicit
		FROM rules ORDER BY id`, func(rows *sql.Rows) error {
		var r domain.Rule
		var st, sid, enf, chk, rub, ex string
		var over, enabled bool
		if err := rows.Scan(&r.ID, &st, &sid, &r.Category, &r.Statement, &r.Strength, &enf, &chk, &rub, &over, &ex, &enabled, &r.Version, &r.Why, &r.When, &r.ExceptionOf, &r.CheckExplicit); err != nil {
			return err
		}
		r.Scope = st
		if st == "channel" {
			r.Scope = "platform" // stored under the column's old name
		}
		if sid != "" {
			r.Scope += ":" + sid
		}
		r.Enforcement = strList(enf)
		r.Overridable, r.Enabled = &over, &enabled
		if chk != "" {
			json.Unmarshal([]byte(chk), &r.Check)
		}
		if rub != "" {
			json.Unmarshal([]byte(rub), &r.Rubric)
		}
		if ex != "" {
			r.Examples = &domain.Examples{}
			json.Unmarshal([]byte(ex), r.Examples)
		}
		p.Rules = append(p.Rules, r)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// SavePolicy replaces the stored policy with p in one transaction and, when
// rec.Changes is non-nil, records a policy version (and rec.Event).
func (s *Store) SavePolicy(ctx context.Context, p *domain.Policy, rec port.PolicyRecord) (*domain.PolicyVersion, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return nil, err
	}
	if err := writePolicy(ctx, tx, p); err != nil {
		return nil, err
	}
	var pv *domain.PolicyVersion
	if rec.Changes != nil {
		raw, _ := json.Marshal(rec.Changes)
		now := time.Now().UTC().Format(time.RFC3339)
		res, err := tx.ExecContext(ctx, `INSERT INTO policy_versions(created_at, snapshot_hash, source, changes_json, via, said, consent, action, rule_id, rule_text, scope, pack_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			now, rec.Hash, rec.Source, string(raw), rec.Via, rec.Said, rec.Consent, rec.Action, rec.RuleID, rec.RuleText, rec.Scope, rec.PackID)
		if err != nil {
			return nil, err
		}
		id, _ := res.LastInsertId()
		pv = &domain.PolicyVersion{Seq: id, ID: domain.PolicyVersionID(id), CreatedAt: now, SnapshotHash: rec.Hash, Source: rec.Source, Changes: raw, Via: rec.Via, Said: rec.Said, Consent: rec.Consent, Decision: rec.Decision}
		if ev := rec.Event; ev != nil {
			res, err := tx.ExecContext(ctx, `INSERT INTO merge_events(kind, contact_ids_json, identities_json, snapshot_json, actor, created_at, policy_version_id)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, ev.Kind, jsonList(ev.ContactIDs), jsonStr(nonNil(ev.Identities)), string(ev.Snapshot), ev.Actor, now, id)
			if err != nil {
				return nil, fmt.Errorf("merge event: %w", err)
			}
			ev.Seq, _ = res.LastInsertId()
			ev.ID = domain.MergeEventID(ev.Seq)
			ev.CreatedAt = now
			ev.PolicyVersion = pv.ID
		}
	}
	return pv, tx.Commit()
}

// MergeEvents returns recorded merge/link/unlink events, oldest first.
func (s *Store) MergeEvents(ctx context.Context) ([]domain.MergeEvent, error) {
	var out []domain.MergeEvent
	err := each(ctx, s.DB, `SELECT e.id, e.kind, e.contact_ids_json, e.identities_json, e.snapshot_json, e.actor, e.created_at, COALESCE(e.policy_version_id, 0)
		FROM merge_events e ORDER BY e.id`, func(rows *sql.Rows) error {
		var ev domain.MergeEvent
		var ids, idents, snap string
		var pv int64
		if err := rows.Scan(&ev.Seq, &ev.Kind, &ids, &idents, &snap, &ev.Actor, &ev.CreatedAt, &pv); err != nil {
			return err
		}
		ev.ID = domain.MergeEventID(ev.Seq)
		ev.ContactIDs = strList(ids)
		json.Unmarshal([]byte(idents), &ev.Identities)
		ev.Snapshot = json.RawMessage(snap)
		if pv > 0 {
			ev.PolicyVersion = domain.PolicyVersionID(pv)
		}
		out = append(out, ev)
		return nil
	})
	return out, err
}

func nonNil(ids []domain.Identity) []domain.Identity {
	if ids == nil {
		return []domain.Identity{}
	}
	return ids
}

func writePolicy(ctx context.Context, tx *sql.Tx, p *domain.Policy) error {
	for _, t := range []string{"formats", "audiences", "packs", "tags", "sensitivity", "attribute_values", "attribute_defs", "familiarity_layers", "group_account_fields", "group_accounts", "group_links", "group_members", "groups",
		"account_fields", "accounts", "identities", "contact_roles", "knobs", "rules", "contacts", "channels", "scenarios", "roles", "locales", "policy_settings"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+t); err != nil {
			return err
		}
	}
	exec := func(q string, args ...any) error {
		_, err := tx.ExecContext(ctx, q, args...)
		return err
	}
	putKnobs := func(scopeType, id string, k *domain.Knobs) error {
		if k.IsZero() {
			return nil
		}
		return exec(`INSERT INTO knobs(scope_type, scope_id, knobs_json) VALUES (?, ?, ?)`, scopeType, id, jsonStr(k))
	}
	if err := putKnobs("global", "", p.Knobs); err != nil {
		return err
	}
	if p.Locale != "" {
		if err := exec(`INSERT INTO policy_settings(key, value) VALUES ('locale', ?)`, p.Locale); err != nil {
			return err
		}
	}
	for tag, l := range p.Locales {
		if l == nil {
			continue
		}
		if err := exec(`INSERT INTO locales(tag, description, disabled_rules_json, acknowledgements_json) VALUES (?, ?, ?, ?)`, tag, l.Description, jsonList(l.DisableRules), jsonList(l.Acknowledgements)); err != nil {
			return fmt.Errorf("locale %s: %w", tag, err)
		}
		if err := putKnobs("locale", tag, l.Knobs); err != nil {
			return err
		}
	}
	for _, r := range p.Roles {
		var parent any
		if r.Extends != "" {
			parent = r.Extends
		}
		if err := exec(`INSERT INTO roles(id, name, parent_id, description, disabled_rules_json) VALUES (?, ?, ?, ?, ?)`,
			r.ID, r.Name, parent, r.Description, jsonList(r.DisableRules)); err != nil {
			return fmt.Errorf("role %s: %w", r.ID, err)
		}
		if err := putKnobs("role", r.ID, r.Knobs); err != nil {
			return err
		}
	}
	for _, sc := range p.Scenarios {
		if err := exec(`INSERT INTO scenarios(id, name, description, template_json, disabled_rules_json) VALUES (?, ?, ?, ?, ?)`,
			sc.ID, sc.Name, sc.Description, jsonList(sc.Template), jsonList(sc.DisableRules)); err != nil {
			return fmt.Errorf("scenario %s: %w", sc.ID, err)
		}
		if err := putKnobs("scenario", sc.ID, sc.Knobs); err != nil {
			return err
		}
	}
	for _, c := range p.Platforms {
		if err := exec(`INSERT INTO channels(id, name, description, disabled_rules_json, capabilities_json) VALUES (?, ?, ?, ?, 'null')`,
			c.Name, c.Name, c.Description, jsonList(c.DisableRules)); err != nil {
			return fmt.Errorf("platform %s: %w", c.Name, err)
		}
		if err := putKnobs("channel", c.Name, c.Knobs); err != nil {
			return err
		}
	}
	for _, c := range p.Contacts {
		if err := putContact(ctx, tx, c); err != nil {
			return err
		}
	}
	if err := writeGroups(ctx, tx, p); err != nil {
		return err
	}
	if err := writeAttributes(ctx, tx, p); err != nil {
		return err
	}
	for _, t := range p.Tags {
		if err := exec(`INSERT INTO tags(name, description, disabled_rules_json) VALUES (?, ?, ?)`, t.Name, t.Description, jsonList(t.DisableRules)); err != nil {
			return fmt.Errorf("tag %s: %w", t.Name, err)
		}
		if err := putKnobs("tag", t.Name, t.Knobs); err != nil {
			return err
		}
	}
	for _, k := range []string{"dm", "group", "public"} {
		l := p.Audiences[k]
		if l == nil {
			continue
		}
		if err := exec(`INSERT INTO audiences(kind, description, disabled_rules_json) VALUES (?, ?, ?)`, k, l.Description, jsonList(l.DisableRules)); err != nil {
			return fmt.Errorf("audience %s: %w", k, err)
		}
		if err := putKnobs("audience", k, l.Knobs); err != nil {
			return err
		}
	}
	for _, f := range p.Formats {
		raw, err := json.Marshal(f)
		if err != nil {
			return err
		}
		if err := exec(`INSERT INTO formats(id, def_json) VALUES (?, ?)`, f.ID, string(raw)); err != nil {
			return fmt.Errorf("format %s: %w", f.ID, err)
		}
	}
	for _, pk := range p.Packs {
		if err := exec(`INSERT INTO packs(id, name, description, scopes_json, off) VALUES (?, ?, ?, ?, ?)`, pk.ID, pk.Name, pk.Description, jsonList(pk.Scopes), pk.Off); err != nil {
			return fmt.Errorf("pack %s: %w", pk.ID, err)
		}
		if err := putKnobs("pack", pk.ID, pk.Knobs); err != nil {
			return err
		}
	}
	for _, r := range p.Rules {
		var chk, rub, ex any
		if r.Check != nil {
			chk = jsonStr(r.Check)
		}
		if r.Rubric != nil {
			rub = jsonStr(r.Rubric)
		}
		if r.Examples != nil {
			ex = jsonStr(r.Examples)
		}
		version := r.Version
		if version == 0 {
			version = 1
		}
		if err := exec(`INSERT INTO rules(id, scope_type, scope_id, category, statement, strength, enforcement_json,
			check_spec_json, rubric_json, overridable, examples_json, enabled, version, why, when_identity, exception_of, check_explicit) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.ID, storedScopeType(r.ScopeType()), r.ScopeID(), r.Category, r.Statement, r.Strength, jsonList(r.Enforcement),
			chk, rub, r.IsOverridable(), ex, r.IsEnabled(), version, r.Why, r.When, r.ExceptionOf, r.CheckExplicit); err != nil {
			return fmt.Errorf("rule %s: %w", r.ID, err)
		}
	}
	return nil
}

func putContact(ctx context.Context, tx *sql.Tx, c domain.Contact) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO contacts(id, name, locale, org, title, notes, tags_json, disabled_rules_json,
		aliases_json, responsibilities_json, familiarity, reports_to) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Name, c.Locale, c.Org, c.Title, c.Notes, jsonList(c.Tags), jsonList(c.DisableRules),
		jsonList(c.Aliases), jsonList(c.Responsibilities), c.Familiarity, c.ReportsTo); err != nil {
		return fmt.Errorf("contact %s: %w", c.ID, err)
	}
	for i, r := range c.Roles {
		if _, err := tx.ExecContext(ctx, `INSERT INTO contact_roles(contact_id, role_id, is_primary, position) VALUES (?, ?, ?, ?)`,
			c.ID, r.Role, r.Primary, i); err != nil {
			return fmt.Errorf("contact %s role %s: %w", c.ID, r.Role, err)
		}
	}
	for _, id := range c.Identities {
		if _, err := tx.ExecContext(ctx, `INSERT INTO identities(kind, value, contact_id) VALUES (?, ?, ?)`, id.Kind, id.Value, c.ID); err != nil {
			return fmt.Errorf("contact %s identity %s: %w", c.ID, id, err)
		}
	}
	for _, a := range c.Accounts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO accounts(contact_id, platform, label, is_primary) VALUES (?, ?, ?, ?)`,
			c.ID, a.Platform, a.Label, a.Primary); err != nil {
			return fmt.Errorf("contact %s account %s: %w", c.ID, a.Key(), err)
		}
		for _, k := range a.FieldNames() {
			if _, err := tx.ExecContext(ctx, `INSERT INTO account_fields(contact_id, platform, label, field, value, is_id) VALUES (?, ?, ?, ?, ?, ?)`,
				c.ID, a.Platform, a.Label, k, a.Fields[k], domain.IsIDField(a.Platform, k)); err != nil {
				// The message names the field, never its value (personal data).
				return fmt.Errorf("contact %s account %s field %s: %w", c.ID, a.Key(), k, err)
			}
		}
	}
	if !c.Knobs.IsZero() {
		if _, err := tx.ExecContext(ctx, `INSERT INTO knobs(scope_type, scope_id, knobs_json) VALUES ('contact', ?, ?)`, c.ID, jsonStr(c.Knobs)); err != nil {
			return err
		}
	}
	return nil
}

// LatestPolicyVersion returns the newest policy version, or nil if none.
func (s *Store) LatestPolicyVersion(ctx context.Context) (*domain.PolicyVersion, error) {
	var pv domain.PolicyVersion
	var changes string
	err := s.DB.QueryRowContext(ctx, `SELECT `+versionColumns+` FROM policy_versions ORDER BY id DESC LIMIT 1`).
		Scan(&pv.Seq, &pv.CreatedAt, &pv.SnapshotHash, &pv.Source, &changes, &pv.Via, &pv.Said, &pv.Consent, &pv.Action, &pv.RuleID, &pv.RuleText, &pv.Scope, &pv.PackID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pv.ID = domain.PolicyVersionID(pv.Seq)
	pv.Changes = json.RawMessage(changes)
	return &pv, nil
}

// GetPolicyVersion returns the policy version with this id (pv_0001), or nil.
func (s *Store) GetPolicyVersion(ctx context.Context, id string) (*domain.PolicyVersion, error) {
	var seq int64
	if _, err := fmt.Sscanf(id, "pv_%d", &seq); err != nil || domain.PolicyVersionID(seq) != id {
		return nil, nil
	}
	var pv domain.PolicyVersion
	var changes string
	err := s.DB.QueryRowContext(ctx, `SELECT `+versionColumns+` FROM policy_versions WHERE id = ?`, seq).
		Scan(&pv.Seq, &pv.CreatedAt, &pv.SnapshotHash, &pv.Source, &changes, &pv.Via, &pv.Said, &pv.Consent, &pv.Action, &pv.RuleID, &pv.RuleText, &pv.Scope, &pv.PackID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pv.ID = domain.PolicyVersionID(pv.Seq)
	pv.Changes = json.RawMessage(changes)
	return &pv, nil
}

func each(ctx context.Context, q querier, query string, fn func(*sql.Rows) error, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func jsonStr(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func jsonList(list []string) string {
	if list == nil {
		list = []string{}
	}
	return jsonStr(list)
}

func strList(raw string) []string {
	var out []string
	json.Unmarshal([]byte(raw), &out)
	if len(out) == 0 {
		return nil
	}
	return out
}

// ContactByAccount returns the id of the contact owning the identifier
// field value ref, or "" if none.
func (s *Store) ContactByAccount(ctx context.Context, ref domain.AccountRef) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT contact_id FROM account_fields WHERE platform = ? AND field = ? AND value = ? AND is_id = 1`,
		ref.Platform, ref.Field, ref.Value).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}

// storedScopeType is the scope_type column value: platform scopes are
// stored as channel, the column's name from before v0.8.
func storedScopeType(t string) string {
	if t == "platform" {
		return "channel"
	}
	return t
}

const versionColumns = `id, created_at, snapshot_hash, source, changes_json, via, said, consent, action, rule_id, rule_text, scope, pack_id`

// ListPolicyVersions returns the policy versions made at or after since
// (RFC 3339; "" for all), newest first, at most limit (0: all).
func (s *Store) ListPolicyVersions(ctx context.Context, since string, limit int) ([]domain.PolicyVersion, error) {
	q := `SELECT ` + versionColumns + ` FROM policy_versions WHERE created_at >= ? ORDER BY id DESC`
	args := []any{since}
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	out := []domain.PolicyVersion{}
	err := each(ctx, s.DB, q, func(rows *sql.Rows) error {
		var pv domain.PolicyVersion
		var changes string
		if err := rows.Scan(&pv.Seq, &pv.CreatedAt, &pv.SnapshotHash, &pv.Source, &changes, &pv.Via, &pv.Said, &pv.Consent, &pv.Action, &pv.RuleID, &pv.RuleText, &pv.Scope, &pv.PackID); err != nil {
			return err
		}
		pv.ID = domain.PolicyVersionID(pv.Seq)
		pv.Changes = json.RawMessage(changes)
		out = append(out, pv)
		return nil
	}, args...)
	return out, err
}
