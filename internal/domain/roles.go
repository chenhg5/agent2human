package domain

// RoleChain returns the role and its ancestors, root first:
// RoleChain(p, "boss") = [manager boss]. Unknown roles give nil; cycles stop.
func (p *Policy) RoleChain(id string) []string {
	byID := map[string]*Role{}
	for i := range p.Roles {
		byID[p.Roles[i].ID] = &p.Roles[i]
	}
	var chain []string
	seen := map[string]bool{}
	for cur := byID[id]; cur != nil && !seen[cur.ID]; cur = byID[cur.Extends] {
		seen[cur.ID] = true
		chain = append([]string{cur.ID}, chain...)
	}
	return chain
}

// HasRole reports whether role id is the role itself or one of its
// ancestors, i.e. whether a contact with role `of` counts as `id`.
func (p *Policy) HasRole(of, id string) bool {
	for _, r := range p.RoleChain(of) {
		if r == id {
			return true
		}
	}
	return false
}

// Contact returns the contact with id, or nil.
func (p *Policy) Contact(id string) *Contact {
	for i := range p.Contacts {
		if p.Contacts[i].ID == id {
			return &p.Contacts[i]
		}
	}
	return nil
}

// Role returns the role with id, or nil.
func (p *Policy) Role(id string) *Role {
	for i := range p.Roles {
		if p.Roles[i].ID == id {
			return &p.Roles[i]
		}
	}
	return nil
}

// Scenario returns the scenario with id, or nil.
func (p *Policy) Scenario(id string) *Scenario {
	for i := range p.Scenarios {
		if p.Scenarios[i].ID == id {
			return &p.Scenarios[i]
		}
	}
	return nil
}

// Rule returns the rule with id, or nil.
func (p *Policy) Rule(id string) *Rule {
	for i := range p.Rules {
		if p.Rules[i].ID == id {
			return &p.Rules[i]
		}
	}
	return nil
}

// IdentityOwner returns the id of the contact that has identity, or "".
// A v0.1 kind (lark_open_id, ...) is looked up among platform accounts.
func (p *Policy) IdentityOwner(id Identity) string {
	if platform, field, ok := LegacyAccountField(id.Kind); ok {
		if owner := p.AccountOwner(AccountRef{platform, field, id.Value}); owner != "" {
			return owner
		}
	}
	for _, c := range p.Contacts {
		for _, ci := range c.Identities {
			if ci == id {
				return c.ID
			}
		}
	}
	return ""
}

// Platform returns the layer of the platform name, or nil (a platform
// without settings has no layer entry).
func (p *Policy) Platform(name string) *PlatformLayer {
	name = CanonicalPlatform(name)
	for i := range p.Platforms {
		if p.Platforms[i].Name == name {
			return &p.Platforms[i]
		}
	}
	return nil
}
