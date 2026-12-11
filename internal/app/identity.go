package app

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
)

// setIdentityMode sets a layer's identity.mode: agent, as_user,
// as_user_direct, or "" to fall back to the layers above.
func setIdentityMode(k **domain.Knobs, mode string) error {
	m := strings.TrimSpace(mode)
	if m != "" && !domain.Contains(domain.IdentityModes, m) {
		return Invalid("invalid_identity", "use agent, as_user (in your voice; important ones wait for you), as_user_direct (in your voice, sent without your review) or \"\" to clear", "unknown identity mode %q", m)
	}
	if *k == nil {
		*k = &domain.Knobs{}
	}
	kn := *k
	if m == "" {
		if kn.Identity != nil {
			kn.Identity.Mode = nil
			if kn.Identity.Footer == nil {
				kn.Identity = nil
			}
		}
	} else {
		if kn.Identity == nil {
			kn.Identity = &domain.IdentityFormat{}
		}
		kn.Identity.Mode = &m
	}
	if kn.IsZero() {
		*k = nil
	}
	return nil
}
