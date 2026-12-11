package policy

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"

	"github.com/chenhg5/agent2human/internal/domain"
	"gopkg.in/yaml.v3"
)

// legacyScenarios holds the built-in scenarios and scenario rules as they
// shipped before v0.11 (every version and language).
//
//go:embed legacy_scenarios.yaml
var legacyScenarios []byte

var (
	legacyOnce sync.Once
	legacySc   map[string]bool // canonical scenario JSON → built in
	legacyRule map[string]bool // canonical rule JSON → built in
)

func loadLegacy() {
	var doc struct {
		Variants []struct {
			Scenarios []domain.Scenario `yaml:"scenarios"`
			Rules     []domain.Rule     `yaml:"rules"`
		} `yaml:"variants"`
	}
	if err := yaml.Unmarshal(legacyScenarios, &doc); err != nil {
		panic(err)
	}
	legacySc, legacyRule = map[string]bool{}, map[string]bool{}
	for _, v := range doc.Variants {
		p := &domain.Policy{Scenarios: v.Scenarios, Rules: v.Rules}
		p.Normalize()
		for _, s := range p.Scenarios {
			legacySc[canonical(s)] = true
		}
		for _, r := range p.Rules {
			legacyRule[canonicalRule(r)] = true
		}
	}
}

// DropBuiltinScenarios removes from p the scenarios and scenario rules
// that are built-in ones as shipped, unchanged (scenarios were removed in
// v0.11). It returns their ids, and the ids of the scenarios it keeps: the
// user's own or changed ones, which no longer apply.
func DropBuiltinScenarios(p *domain.Policy) (removed, kept []string) {
	legacyOnce.Do(loadLegacy)
	var scs []domain.Scenario
	for _, s := range p.Scenarios {
		if legacySc[canonical(s)] {
			removed = append(removed, "scenario:"+s.ID)
			continue
		}
		scs = append(scs, s)
		kept = append(kept, s.ID)
	}
	var rules []domain.Rule
	for _, r := range p.Rules {
		if strings.HasPrefix(r.Scope, "scenario:") && legacyRule[canonicalRule(r)] {
			removed = append(removed, r.ID)
			continue
		}
		rules = append(rules, r)
	}
	p.Scenarios, p.Rules = scs, rules
	return removed, kept
}

// RetireScenarios applies the v0.11 change to a policy: built-in scenarios
// and scenario rules as shipped are dropped, the user's own kept (they no
// longer apply), and ghostwrite_risk checks lose their scenarios (risk is
// read from the text). It returns a warning saying what happened, or "".
func RetireScenarios(p *domain.Policy) string {
	for i := range p.Rules {
		if c := p.Rules[i].Check; c != nil && c["type"] == "ghostwrite_risk" {
			delete(c, "scenarios")
		}
	}
	removed, kept := DropBuiltinScenarios(p)
	if len(removed) == 0 && len(kept) == 0 {
		return ""
	}
	note := "scenarios_removed: scenarios were removed in a2h v0.11 (what a message looks like comes from its message format)"
	if len(removed) > 0 {
		note += "; built-in ones as shipped were dropped: " + strings.Join(removed, ", ")
	}
	if len(kept) > 0 {
		note += "; yours were kept but no longer apply: " + strings.Join(kept, ", ")
	}
	return note
}

// LegacyRiskScenarios are the scenarios the built-in as_user_high_risk rule
// listed before v0.11; risk is read from the text now.
var LegacyRiskScenarios = []string{"bad_news", "push_back", "apologize", "request_decision"}

func canonicalRule(r domain.Rule) string {
	r.Version = 0
	return canonical(r)
}

// canonical is v as JSON with empty values left out, so a value loaded
// from the database and one read from a file compare equal.
func canonical(v any) string {
	raw, _ := json.Marshal(v)
	var m any
	json.Unmarshal(raw, &m)
	out, _ := json.Marshal(prune(m))
	return string(out)
}

func prune(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, x := range t {
			if x = prune(x); x != nil {
				out[k] = x
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case []any:
		if len(t) == 0 {
			return nil
		}
		out := make([]any, 0, len(t))
		for _, x := range t {
			out = append(out, prune(x))
		}
		return out
	case string:
		if t == "" {
			return nil
		}
	case bool:
		if !t {
			return nil
		}
	case float64:
		if t == 0 {
			return nil
		}
	}
	return v
}
