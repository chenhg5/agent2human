package app

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// AccountInput is the input of SetAccount: Fields are merged into the
// contact's account on Platform with Label (created if missing); an empty
// value removes that field.
type AccountInput struct {
	Contact  string
	Platform string
	Label    string
	Fields   map[string]string
	Primary  bool // make this the contact's only primary account
}

// SetAccount creates or updates one platform account of a contact.
func (s *Service) SetAccount(in AccountInput, dryRun bool) (*ContactResult, error) {
	res, p, err := s.mutate("contact account set", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		c := p.Contact(in.Contact)
		if c == nil {
			return nil, contactNotFound(in.Contact)
		}
		platform := domain.CanonicalPlatform(in.Platform)
		var acc *domain.Account
		for i := range c.Accounts {
			if c.Accounts[i].Platform == platform && c.Accounts[i].Label == in.Label {
				acc = &c.Accounts[i]
			}
		}
		if acc == nil {
			c.Accounts = append(c.Accounts, domain.Account{Platform: platform, Label: in.Label, Fields: map[string]string{}})
			acc = &c.Accounts[len(c.Accounts)-1]
		}
		for k, v := range in.Fields {
			if strings.TrimSpace(v) == "" {
				delete(acc.Fields, k)
				continue
			}
			acc.Fields[k] = v
		}
		if in.Primary {
			for i := range c.Accounts {
				c.Accounts[i].Primary = false
			}
			acc.Primary = true
		}
		n, err := domain.NormalizeAccount(*acc)
		if err != nil {
			return nil, Invalid("invalid_account", "see the platform's fields with a2h platform list; write --field name=value", "%s", err.Error())
		}
		if err := checkAccountOwners(p, c.ID, n); err != nil {
			return nil, err
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return s.contactResult(res, p, in.Contact), nil
}

// RemoveAccount removes a contact's account on platform with label.
func (s *Service) RemoveAccount(contactID, platform, label string, dryRun bool) (*ContactResult, error) {
	res, p, err := s.mutate("contact account remove", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		c := p.Contact(contactID)
		if c == nil {
			return nil, contactNotFound(contactID)
		}
		platform = domain.CanonicalPlatform(platform)
		kept := filter(c.Accounts, func(a domain.Account) bool { return a.Platform != platform || a.Label != label })
		if len(kept) == len(c.Accounts) {
			return nil, NotFound("account_not_found", "see the contact's accounts with a2h contact get --id "+contactID+accountKeysHint(c),
				"contact %q has no %s account", contactID, domain.Account{Platform: platform, Label: label}.Key())
		}
		c.Accounts = kept
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return s.contactResult(res, p, contactID), nil
}

func accountKeysHint(c *domain.Contact) string {
	if len(c.Accounts) == 0 {
		return "; it has no accounts"
	}
	var keys []string
	for _, a := range c.Accounts {
		keys = append(keys, a.Key())
	}
	return "; it has: " + strings.Join(keys, ", ")
}

// parseAccounts parses --account values (platform:field=value,...).
func parseAccounts(specs []string) ([]domain.Account, error) {
	var out []domain.Account
	for _, raw := range specs {
		a, err := domain.ParseAccountSpec(raw)
		if err != nil {
			return nil, Invalid("invalid_account", "write --account platform:field=value[,field=value], e.g. wechat:wxid=wxid_xxx,remark=张总", "%s", err.Error())
		}
		out = append(out, a)
	}
	return out, nil
}

// addAccounts merges parsed accounts into c (same platform and label:
// fields merged) and checks identifier fields against other contacts.
func addAccounts(p *domain.Policy, c *domain.Contact, accounts []domain.Account) error {
	for _, a := range accounts {
		n, err := domain.NormalizeAccount(a)
		if err != nil {
			return Invalid("invalid_account", "see the platform's fields with a2h platform list", "%s", err.Error())
		}
		if err := checkAccountOwners(p, c.ID, n); err != nil {
			return err
		}
		merged := false
		for i := range c.Accounts {
			if domain.CanonicalPlatform(c.Accounts[i].Platform) == n.Platform && c.Accounts[i].Label == n.Label {
				for k, v := range n.Fields {
					c.Accounts[i].Fields[k] = v
				}
				c.Accounts[i].Primary = c.Accounts[i].Primary || n.Primary
				merged = true
			}
		}
		if !merged {
			c.Accounts = append(c.Accounts, n)
		}
		if n.Primary {
			for i := range c.Accounts {
				c.Accounts[i].Primary = domain.CanonicalPlatform(c.Accounts[i].Platform) == n.Platform && c.Accounts[i].Label == n.Label
			}
		}
	}
	return nil
}

// checkAccountOwners fails with identity_conflict when another contact
// than self has one of a's identifier field values.
func checkAccountOwners(p *domain.Policy, self string, a domain.Account) error {
	for _, ref := range a.IDRefs() {
		for _, c := range p.Contacts {
			if c.ID == self {
				continue
			}
			for _, b := range c.Accounts {
				if domain.CanonicalPlatform(b.Platform) == ref.Platform && b.Fields[ref.Field] == ref.Value {
					return identityConflict(domain.Identity{Kind: ref.Platform + "." + ref.Field, Value: ref.Value}, []string{c.ID})
				}
			}
		}
	}
	return nil
}

// legacyWarnings returns deprecation notices for v0.1 identity kinds.
func legacyWarnings(raws []string) []string {
	var out []string
	for _, raw := range raws {
		kind, _, _ := strings.Cut(strings.TrimSpace(raw), ":")
		kind = strings.ToLower(kind)
		if platform, field, ok := domain.LegacyAccountField(kind); ok {
			out = append(out, "deprecated: identity kind "+kind+" is now the account field "+platform+"."+field+
				"; use --account "+platform+":"+field+"=<value> (or a2h contact account set)")
		}
	}
	return out
}

// ReachResult is the answer of Reach.
type ReachResult struct {
	Platform string          `json:"platform,omitempty"`
	To       []resolve.Reach `json:"to"`
}

// Reach tells how to find each contact in to, optionally on one platform.
func (s *Service) Reach(to []string, platform string) (*ReachResult, error) {
	if len(to) == 0 {
		return nil, Invalid("missing_recipient", "pass --to <contact id>[,<contact id>] or a chat id", "contact reach needs --to")
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	for _, id := range to {
		if err := checkRecipient(p, id); err != nil {
			return nil, err
		}
	}
	out := &ReachResult{To: []resolve.Reach{}, Platform: domain.CanonicalPlatform(platform)}
	seen := map[string]bool{}
	for _, id := range to {
		if seen[id] {
			continue
		}
		seen[id] = true
		r, err := resolve.ReachFor(p, id, platform)
		var nf *resolve.NotFoundError
		var na *resolve.NoAccountError
		switch {
		case errors.As(err, &nf):
			return nil, contactNotFound(id)
		case errors.As(err, &na):
			cmd := "contact"
			if p.Group(id) != nil {
				cmd = "group"
			}
			hint := "it has no platform accounts; add one with a2h " + cmd + " account set --id " + id + " --platform " + na.Platform + " --field ..."
			if len(na.Platforms) > 0 {
				hint = "it has accounts on: " + strings.Join(na.Platforms, ", ") + "; pick one of those with --platform, or add one with a2h " + cmd + " account set"
			}
			e := NotFound("account_not_found", hint, "%s", na.Error())
			e.Details = map[string]any{"contact_id": id, "platform": na.Platform, "platforms": na.Platforms}
			return nil, e
		case err != nil:
			return nil, Internal(err, "")
		}
		out.To = append(out.To, *r)
	}
	return out, nil
}

// PlatformInfo is one entry of Platforms.
type PlatformInfo struct {
	ID       string      `json:"id"`
	Aliases  []string    `json:"aliases,omitempty"`
	Name     string      `json:"name"`
	IDFields []FieldInfo `json:"id_fields"`
	Fields   []FieldInfo `json:"descriptive_fields"`
	// GroupFields identify a group chat (a2h group account set).
	GroupFields []FieldInfo `json:"group_fields"`
}

// FieldInfo describes one platform field in one language.
type FieldInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Platforms lists the platform registry with descriptions in lang (zh or
// en; default: the policy's language).
func (s *Service) Platforms(lang string) ([]PlatformInfo, error) {
	if lang == "" {
		lang = "en"
		if p, err := s.load(); err == nil && strings.HasPrefix(p.Locale, "zh") {
			lang = "zh"
		}
	}
	if lang != "zh" && lang != "en" {
		return nil, Invalid("invalid_language", "use --lang zh or --lang en", "unknown language %q", lang)
	}
	out := []PlatformInfo{}
	for _, pl := range domain.KnownPlatforms {
		pi := PlatformInfo{ID: pl.ID, Aliases: pl.Aliases, Name: pl.Name[lang], IDFields: []FieldInfo{}, Fields: []FieldInfo{}, GroupFields: []FieldInfo{}}
		for _, f := range pl.Fields {
			fi := FieldInfo{Name: f.Name, Description: f.Desc[lang]}
			if f.Group {
				pi.GroupFields = append(pi.GroupFields, fi)
			} else if f.ID {
				pi.IDFields = append(pi.IDFields, fi)
			} else {
				pi.Fields = append(pi.Fields, fi)
			}
		}
		out = append(out, pi)
	}
	return out, nil
}

// contactByAccount finds the owner of an identifier field value.
func (s *Service) contactByAccount(ref domain.AccountRef) (string, error) {
	st, err := s.open()
	if err != nil {
		return "", err
	}
	defer st.Close()
	id, err := st.ContactByAccount(context.Background(), ref)
	if err != nil {
		return "", Internal(err, "")
	}
	return id, nil
}

// accountMatches returns reasons for descriptive account fields containing q.
func accountMatches(c *domain.Contact, q, query string) []string {
	var out []string
	for _, a := range c.Accounts {
		for _, k := range a.FieldNames() {
			if domain.IsIDField(a.Platform, k) {
				continue
			}
			if strings.Contains(strings.ToLower(a.Fields[k]), q) {
				out = append(out, a.Platform+"."+k+" contains \""+query+"\"")
			}
		}
	}
	sort.Strings(out)
	return out
}
