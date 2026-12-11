package app

import (
	"sort"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// asUserGuard is what turning on ghostwriting means: a warning per layer
// and, for people set to as_user_direct, the approve rules still on them.
type asUserGuard struct {
	warnings     []string
	stillApprove []ApproveRule
	// raised are the layers whose ghostwriting goes up, with the new mode.
	raised map[string]string
}

// guardAsUser lets a change turn ghostwriting on for a layer (agent →
// as_user or as_user_direct, or as_user → as_user_direct) only with the
// user's confirmation: a dry run returns what will happen, the real change
// needs confirm (CLI --yes, HTTP ?confirm=1). Turning it down needs nothing.
func guardAsUser(cur, next *domain.Policy, dryRun, confirm bool) (asUserGuard, error) {
	var g asUserGuard
	before, after := cur.AsUserModes(), next.AsUserModes()
	var raised []string
	for layer, mode := range after {
		if was := before[layer]; was == "" || was == "as_user" && mode == "as_user_direct" {
			raised = append(raised, layer)
		}
	}
	if len(raised) == 0 {
		return g, nil
	}
	sort.Strings(raised)
	g.raised = map[string]string{}
	for _, l := range raised {
		g.raised[l] = after[l]
	}
	lang := policyLang(next)
	for _, layer := range raised {
		src := sourceOf(next, layer, lang)
		g.warnings = append(g.warnings, "identity_"+after[layer]+": "+i18n.T(lang, "identity.warn_"+after[layer], src.Name))
		if after[layer] != "as_user_direct" {
			continue
		}
		g.stillApprove = append(g.stillApprove, approveRulesOn(next, layer, lang)...)
	}
	if len(g.stillApprove) > 0 {
		var names []string
		for _, a := range g.stillApprove {
			names = append(names, a.RuleID+" ("+a.Text+")")
		}
		g.warnings = append(g.warnings, "still_approve: "+i18n.T(lang, "identity.still_approve", strings.Join(names, "; ")))
	}
	if dryRun || confirm {
		return g, nil
	}
	e := Invalid("confirmation_required",
		"show the user what changes (run with --dry-run: warnings) and get their consent to ghostwriting, then repeat with confirm (CLI --yes, HTTP ?confirm=1)",
		"turning on ghostwriting for %s needs the user's confirmation", strings.Join(raised, ", "))
	e.Details = map[string]any{"layers": raised, "warnings": g.warnings}
	return g, e
}

// approveRulesOn lists the approve rules, other than ghostwriting's own,
// that apply to a contact or chat layer.
func approveRulesOn(p *domain.Policy, layer, lang string) []ApproveRule {
	var out []ApproveRule
	add := func(r *domain.Rule, person, group string) {
		if r == nil || r.Kind() != "approve" || r.Check != nil && r.Check["type"] == "ghostwrite_risk" {
			return
		}
		for _, a := range out {
			if a.RuleID == r.ID {
				return
			}
		}
		out = append(out, ApproveRule{Person: person, Group: group, RuleID: r.ID, Text: r.Statement, Kind: r.Kind(), Source: sourceOf(p, r.Scope, lang)})
	}
	t, id, _ := strings.Cut(layer, ":")
	switch t {
	case "contact":
		e, err := resolve.Explain(p, id)
		if err != nil {
			return nil
		}
		for _, st := range e.Rules {
			if st.Status == "active" && st.OnlyIn == "" {
				add(st.Rule, id, "")
			}
		}
	case "group":
		b, err := resolve.Resolve(p, resolve.Input{To: []string{id}})
		if err != nil {
			return nil
		}
		for _, r := range b.Gate.Reasons {
			add(p.Rule(r.RuleID), "", id)
		}
	}
	return out
}

// decision says what a confirmed change that raised ghostwriting did: the
// action identity_as_user or identity_as_user_direct on the (first) layer.
func (g asUserGuard) decision(d domain.Decision) domain.Decision {
	if len(g.raised) == 0 {
		return d
	}
	var layers []string
	for l := range g.raised {
		layers = append(layers, l)
	}
	sort.Strings(layers)
	d.Action, d.Scope = "identity_"+g.raised[layers[0]], layers[0]
	return d
}
