package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/chenhg5/agent2human/internal/domain"
)

// loadGroups reads groups, members, links, chat accounts and familiarity
// layers into p.
func loadGroups(ctx context.Context, q querier, p *domain.Policy, knobs map[string]*domain.Knobs) error {
	err := each(ctx, q, `SELECT id, name, kind, purpose, locale, aliases_json, disabled_rules_json, is_public, platform, audience_note FROM groups ORDER BY id`, func(rows *sql.Rows) error {
		var g domain.Group
		var aliases, dis string
		var public bool
		if err := rows.Scan(&g.ID, &g.Name, &g.Kind, &g.Purpose, &g.Locale, &aliases, &dis, &public, &g.Platform, &g.AudienceNote); err != nil {
			return err
		}
		if public {
			g.Kind = domain.GroupPublic // stored as chat; see migration 0017
		}
		g.Aliases = strList(aliases)
		g.DisableRules = strList(dis)
		g.Knobs = knobs["group:"+g.ID]
		p.Groups = append(p.Groups, g)
		return nil
	})
	if err != nil {
		return err
	}
	groups := map[string]*domain.Group{}
	for i := range p.Groups {
		groups[p.Groups[i].ID] = &p.Groups[i]
	}
	err = each(ctx, q, `SELECT group_id, contact_id, role, is_key FROM group_members ORDER BY group_id, position`, func(rows *sql.Rows) error {
		var gid string
		var m domain.GroupMember
		if err := rows.Scan(&gid, &m.Contact, &m.Role, &m.Key); err != nil {
			return err
		}
		if g := groups[gid]; g != nil {
			g.Members = append(g.Members, m)
		}
		return nil
	})
	if err != nil {
		return err
	}
	err = each(ctx, q, `SELECT group_id, linked_id FROM group_links ORDER BY group_id, linked_id`, func(rows *sql.Rows) error {
		var gid, l string
		if err := rows.Scan(&gid, &l); err != nil {
			return err
		}
		if g := groups[gid]; g != nil {
			g.Links = append(g.Links, l)
		}
		return nil
	})
	if err != nil {
		return err
	}
	err = each(ctx, q, `SELECT group_id, platform, label, is_primary FROM group_accounts ORDER BY group_id, platform, label`, func(rows *sql.Rows) error {
		var gid string
		a := domain.Account{Fields: map[string]string{}}
		if err := rows.Scan(&gid, &a.Platform, &a.Label, &a.Primary); err != nil {
			return err
		}
		if g := groups[gid]; g != nil {
			g.Accounts = append(g.Accounts, a)
		}
		return nil
	})
	if err != nil {
		return err
	}
	accounts := map[string]*domain.Account{}
	for _, g := range groups {
		for i := range g.Accounts {
			accounts[g.ID+"\x00"+g.Accounts[i].Key()] = &g.Accounts[i]
		}
	}
	err = each(ctx, q, `SELECT group_id, platform, label, field, value FROM group_account_fields`, func(rows *sql.Rows) error {
		var gid, field, value string
		var a domain.Account
		if err := rows.Scan(&gid, &a.Platform, &a.Label, &field, &value); err != nil {
			return err
		}
		if acc := accounts[gid+"\x00"+a.Key()]; acc != nil {
			acc.Fields[field] = value
		}
		return nil
	})
	if err != nil {
		return err
	}
	return each(ctx, q, `SELECT level, description, adjust_json, disabled_rules_json FROM familiarity_layers ORDER BY level`, func(rows *sql.Rows) error {
		var level, adj, dis string
		l := &domain.FamiliarityLayer{}
		if err := rows.Scan(&level, &l.Description, &adj, &dis); err != nil {
			return err
		}
		var a domain.Adjust
		if err := json.Unmarshal([]byte(adj), &a); err != nil {
			return err
		}
		if !a.IsZero() {
			l.Adjust = &a
		}
		l.DisableRules = strList(dis)
		if p.Familiarity == nil {
			p.Familiarity = map[string]*domain.FamiliarityLayer{}
		}
		p.Familiarity[level] = l
		return nil
	})
}

// loadAttributes reads attribute definitions and the values on contacts
// and groups into p.
func loadAttributes(ctx context.Context, q querier, p *domain.Policy, contacts map[string]*domain.Contact) error {
	err := each(ctx, q, `SELECT name, type, values_json, description, applies_to, searchable, layers_json FROM attribute_defs ORDER BY name`, func(rows *sql.Rows) error {
		var d domain.AttributeDef
		var vals, layers string
		if err := rows.Scan(&d.Name, &d.Type, &vals, &d.Description, &d.AppliesTo, &d.Searchable, &layers); err != nil {
			return err
		}
		d.Values = strList(vals)
		if err := json.Unmarshal([]byte(layers), &d.Layers); err != nil {
			return err
		}
		if len(d.Layers) == 0 {
			d.Layers = nil
		}
		p.Attributes = append(p.Attributes, d)
		return nil
	})
	if err != nil {
		return err
	}
	err = each(ctx, q, `SELECT id, name, level, terms_json, description FROM sensitivity ORDER BY id`, func(rows *sql.Rows) error {
		var c domain.Sensitivity
		var terms string
		if err := rows.Scan(&c.ID, &c.Name, &c.Level, &terms, &c.Description); err != nil {
			return err
		}
		c.Terms = strList(terms)
		p.Sensitivity = append(p.Sensitivity, c)
		return nil
	})
	if err != nil {
		return err
	}
	groups := map[string]*domain.Group{}
	for i := range p.Groups {
		groups[p.Groups[i].ID] = &p.Groups[i]
	}
	return each(ctx, q, `SELECT owner_type, owner_id, name, value FROM attribute_values ORDER BY owner_type, owner_id, name`, func(rows *sql.Rows) error {
		var typ, id, name, value string
		if err := rows.Scan(&typ, &id, &name, &value); err != nil {
			return err
		}
		var attrs *map[string]string
		switch {
		case typ == "contact" && contacts[id] != nil:
			attrs = &contacts[id].Attrs
		case typ == "group" && groups[id] != nil:
			attrs = &groups[id].Attrs
		default:
			return nil
		}
		if *attrs == nil {
			*attrs = map[string]string{}
		}
		(*attrs)[name] = value
		return nil
	})
}

func writeGroups(ctx context.Context, tx *sql.Tx, p *domain.Policy) error {
	exec := func(q string, args ...any) error {
		_, err := tx.ExecContext(ctx, q, args...)
		return err
	}
	for _, g := range p.Groups {
		kind, public := g.Kind, g.Kind == domain.GroupPublic
		if public {
			kind = domain.GroupChat // the kind's CHECK predates public; see migration 0017
		}
		if err := exec(`INSERT INTO groups(id, name, kind, purpose, locale, aliases_json, disabled_rules_json, is_public, platform, audience_note) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			g.ID, g.Name, kind, g.Purpose, g.Locale, jsonList(g.Aliases), jsonList(g.DisableRules), public, g.Platform, g.AudienceNote); err != nil {
			return fmt.Errorf("group %s: %w", g.ID, err)
		}
		for i, m := range g.Members {
			if err := exec(`INSERT INTO group_members(group_id, contact_id, role, is_key, position) VALUES (?, ?, ?, ?, ?)`,
				g.ID, m.Contact, m.Role, m.Key, i); err != nil {
				return fmt.Errorf("group %s member %s: %w", g.ID, m.Contact, err)
			}
		}
		for _, l := range g.Links {
			if err := exec(`INSERT INTO group_links(group_id, linked_id) VALUES (?, ?)`, g.ID, l); err != nil {
				return fmt.Errorf("group %s link %s: %w", g.ID, l, err)
			}
		}
		for _, a := range g.Accounts {
			if err := exec(`INSERT INTO group_accounts(group_id, platform, label, is_primary) VALUES (?, ?, ?, ?)`, g.ID, a.Platform, a.Label, a.Primary); err != nil {
				return fmt.Errorf("group %s account %s: %w", g.ID, a.Key(), err)
			}
			for _, k := range a.FieldNames() {
				if err := exec(`INSERT INTO group_account_fields(group_id, platform, label, field, value, is_id) VALUES (?, ?, ?, ?, ?, ?)`,
					g.ID, a.Platform, a.Label, k, a.Fields[k], domain.IsIDField(a.Platform, k)); err != nil {
					// The message names the field, never its value.
					return fmt.Errorf("group %s account %s field %s: %w", g.ID, a.Key(), k, err)
				}
			}
		}
		if !g.Knobs.IsZero() {
			if err := exec(`INSERT INTO knobs(scope_type, scope_id, knobs_json) VALUES ('group', ?, ?)`, g.ID, jsonStr(g.Knobs)); err != nil {
				return err
			}
		}
	}
	for level, l := range p.Familiarity {
		if l == nil {
			continue
		}
		adj := "{}"
		if l.Adjust != nil {
			adj = jsonStr(l.Adjust)
		}
		if err := exec(`INSERT INTO familiarity_layers(level, description, adjust_json, disabled_rules_json) VALUES (?, ?, ?, ?)`,
			level, l.Description, adj, jsonList(l.DisableRules)); err != nil {
			return fmt.Errorf("familiarity %s: %w", level, err)
		}
	}
	return nil
}

func writeAttributes(ctx context.Context, tx *sql.Tx, p *domain.Policy) error {
	exec := func(q string, args ...any) error {
		_, err := tx.ExecContext(ctx, q, args...)
		return err
	}
	for _, d := range p.Attributes {
		layers := "{}"
		if len(d.Layers) > 0 {
			layers = jsonStr(d.Layers)
		}
		appliesTo := d.AppliesTo
		if appliesTo == "" {
			appliesTo = "contact"
		}
		if err := exec(`INSERT INTO attribute_defs(name, type, values_json, description, applies_to, searchable, layers_json) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			d.Name, d.Type, jsonList(d.Values), d.Description, appliesTo, d.Searchable, layers); err != nil {
			return fmt.Errorf("attribute %s: %w", d.Name, err)
		}
	}
	for _, c := range p.Sensitivity {
		if err := exec(`INSERT INTO sensitivity(id, name, level, terms_json, description) VALUES (?, ?, ?, ?, ?)`,
			c.ID, c.Name, c.Level, jsonList(c.Terms), c.Description); err != nil {
			return fmt.Errorf("sensitivity %s: %w", c.ID, err)
		}
	}
	put := func(typ, id string, attrs map[string]string) error {
		for name, v := range attrs {
			if err := exec(`INSERT INTO attribute_values(owner_type, owner_id, name, value) VALUES (?, ?, ?, ?)`, typ, id, name, v); err != nil {
				return fmt.Errorf("%s %s attribute %s: %w", typ, id, name, err)
			}
		}
		return nil
	}
	for _, c := range p.Contacts {
		if err := put("contact", c.ID, c.Attrs); err != nil {
			return err
		}
	}
	for _, g := range p.Groups {
		if err := put("group", g.ID, g.Attrs); err != nil {
			return err
		}
	}
	return nil
}
