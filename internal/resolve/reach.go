package resolve

import (
	"github.com/chenhg5/agent2human/internal/domain"
)

// Reach tells an agent how to find one person on a platform: the account
// fields unmasked (that is the point), the preferred platform, how to
// address them, and when not to disturb them.
type Reach struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Honorific       string           `json:"honorific"` // as the brief resolves it; "" when no layer sets one (use the name)
	Locale          string           `json:"locale"`
	PrimaryPlatform string           `json:"primary_platform"` // the primary account's platform; "" when none is primary
	Platforms       []string         `json:"platforms"`        // every platform the contact has an account on, the primary one first
	Timezone        string           `json:"timezone,omitempty"`
	QuietHours      string           `json:"quiet_hours,omitempty"`
	Accounts        []domain.Account `json:"accounts"` // primary first; only Platform's when one was asked for
}

// NoAccountError reports that a contact has no account on a platform.
type NoAccountError struct {
	Contact   string
	Platform  string
	Platforms []string // the platforms the contact does have
}

func (e *NoAccountError) Error() string {
	return "contact " + e.Contact + " has no account on " + e.Platform
}

// ReachFor resolves Reach for contact id, optionally only on platform
// (aliases such as feishu are accepted). An unknown contact is a
// *NotFoundError; no account on platform is a *NoAccountError.
func ReachFor(p *domain.Policy, id, platform string) (*Reach, error) {
	c := p.Contact(id)
	if c == nil {
		return nil, &NotFoundError{"contact", id}
	}
	r := &Reach{ID: c.ID, Name: c.Name, Locale: p.EffectiveLocale(c), Platforms: []string{}, Accounts: []domain.Account{}}
	seen := map[string]bool{}
	for _, a := range domain.ByPreference(c.Accounts) {
		if a.Primary {
			r.PrimaryPlatform = a.Platform
		}
		if !seen[a.Platform] {
			seen[a.Platform] = true
			r.Platforms = append(r.Platforms, a.Platform)
		}
	}
	knobs := resolveKnobs(layersFor(p, c, nil, nil))
	str := func(path string) string { s, _ := knobs[path].Value.(string); return s }
	r.Honorific, r.Timezone, r.QuietHours = str("honorific"), str("timing.timezone"), str("timing.quiet_hours")
	if platform == "" {
		r.Accounts = append(r.Accounts, domain.ByPreference(c.Accounts)...)
		return r, nil
	}
	platform = domain.CanonicalPlatform(platform)
	r.Accounts = accountsOn(c, platform)
	if len(r.Accounts) == 0 {
		return nil, &NoAccountError{Contact: c.ID, Platform: platform, Platforms: r.Platforms}
	}
	return r, nil
}

// accountsOn returns the contact's accounts on platform, primary first.
func accountsOn(c *domain.Contact, platform string) []domain.Account {
	var out []domain.Account
	for _, a := range domain.ByPreference(c.Accounts) {
		if a.Platform == platform {
			out = append(out, a)
		}
	}
	return out
}
