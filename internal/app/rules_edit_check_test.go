package app

import (
	"errors"
	"testing"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/domain"
)

func TestUpdateRuleCheck(t *testing.T) {
	s := &Service{Home: t.TempDir(), Stores: sqlite.Factory{}, Via: domain.ViaChat, Said: "Use the new limit"}
	if _, err := s.Init(false, "en"); err != nil {
		t.Fatal(err)
	}
	str := func(v string) *string { return &v }
	invalidCheck := func(err error) bool {
		var e *Error
		return errors.As(err, &e) && e.Code == "invalid_check" && e.Kind == KindInvalid
	}
	add, err := s.AddRule(RuleInput{ID: "custom_limit", Scope: str("global"), Kind: str("must"), Text: str("Keep this concise")}, false)
	if err != nil || add.Rule.AutoCheck {
		t.Fatalf("add: %+v, %v", add, err)
	}
	check := func() *domain.Rule {
		t.Helper()
		p, err := s.load()
		if err != nil {
			t.Fatal(err)
		}
		return p.Rule("custom_limit")
	}
	update := func(in RuleInput, dry bool) *RuleResult {
		t.Helper()
		in.ID = "custom_limit"
		res, err := s.UpdateRule(in, dry)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	hasField := func(res *RuleResult, field string) bool {
		for _, c := range res.Changes {
			if c.Kind == "rule" && c.Target == "custom_limit" && domain.Contains(c.Fields, field) {
				return true
			}
		}
		return false
	}

	first := map[string]any{"type": "max_chars", "value": 280}
	res := update(RuleInput{CheckSet: true, Check: first}, false)
	if !res.Rule.AutoCheck || !hasField(res, "check") || !sameRuleCheck(check().Check, first) || check().Has("judge") {
		t.Fatalf("set check: %+v, stored %+v", res, check())
	}
	if res.PolicyVersion == nil || res.PolicyVersion.Via != "chat" || res.PolicyVersion.Said != "Use the new limit" {
		t.Fatalf("decision record: %+v", res.PolicyVersion)
	}

	replacement := map[string]any{"type": "question_max", "value": 2}
	res = update(RuleInput{CheckSet: true, Check: replacement}, true)
	if !res.DryRun || !hasField(res, "check") || !sameRuleCheck(check().Check, first) {
		t.Fatalf("dry run: %+v, stored %+v", res, check())
	}
	res = update(RuleInput{CheckSet: true, Check: replacement}, false)
	if !hasField(res, "check") || !sameRuleCheck(check().Check, replacement) {
		t.Fatalf("replace: %+v, stored %+v", res, check())
	}

	// A hand-set check survives an ordinary text edit with no inferred check.
	update(RuleInput{Text: str("Keep it concise and clear")}, false)
	if !sameRuleCheck(check().Check, replacement) {
		t.Fatalf("manual check lost on text edit: %+v", check())
	}
	// Equal inference does not erase the fact that this check was explicit.
	update(RuleInput{Text: str("At most 280 characters"), CheckSet: true, Check: first}, false)
	if !check().CheckExplicit {
		t.Fatalf("explicit origin was not stored: %+v", check())
	}
	update(RuleInput{Text: str("Keep it concise")}, false)
	if !sameRuleCheck(check().Check, first) || !check().CheckExplicit {
		t.Fatalf("equal inferred and explicit check lost on text edit: %+v", check())
	}
	// Explicit check wins when the same request also supplies inferable text.
	update(RuleInput{Text: str("At most 3 lines"), CheckSet: true, Check: first}, false)
	if !sameRuleCheck(check().Check, first) {
		t.Fatalf("explicit check lost to text: %+v", check())
	}
	// Without an explicit check, text inference continues to replace it.
	update(RuleInput{Text: str("At most 2 lines")}, false)
	if got := check().Check; !sameRuleCheck(got, map[string]any{"type": "max_lines", "value": 2}) {
		t.Fatalf("text inference: %+v", got)
	}
	if check().CheckExplicit {
		t.Fatalf("inferred check was marked explicit: %+v", check())
	}
	update(RuleInput{Text: str("Keep it short")}, false)
	if check().Check != nil || !check().Has("judge") {
		t.Fatalf("inferred check should disappear: %+v", check())
	}

	update(RuleInput{CheckSet: true, Check: first}, false)
	res = update(RuleInput{CheckSet: true}, false) // no --yes: the must rule remains on
	if res.Rule.ID != "custom_limit" || res.Rule.AutoCheck || !hasField(res, "check") || check().Check != nil || !check().Has("judge") || !check().IsEnabled() {
		t.Fatalf("remove check: %+v, stored %+v", res, check())
	}
	if _, err := s.UpdateRule(RuleInput{ID: "custom_limit", CheckSet: true, Check: map[string]any{"type": "unknown"}}, false); !invalidCheck(err) {
		t.Fatalf("unknown check: %v", err)
	}
	if _, err := s.UpdateRule(RuleInput{ID: "custom_limit", CheckSet: true, Check: map[string]any{"type": "max_chars", "value": -1}}, false); !invalidCheck(err) {
		t.Fatalf("bad value: %v", err)
	}
	update(RuleInput{Text: str("At most 3 lines"), CheckSet: true}, false)
	if check().Check != nil || !check().Has("judge") {
		t.Fatalf("explicit none should win over text inference: %+v", check())
	}

	for _, tc := range []struct {
		id, kind, text string
		judge          bool
	}{
		{"taboo_check", "no_topic", "Never mention Alpha", true},
		{"approval_check", "approve", "Show the budget first", false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			if _, err := s.AddRule(RuleInput{ID: tc.id, Scope: str("global"), Kind: str(tc.kind), Text: str(tc.text), Check: first}, false); err != nil {
				t.Fatal(err)
			}
			p, err := s.load()
			if err != nil {
				t.Fatal(err)
			}
			if p.Rule(tc.id).Has("judge") != tc.judge {
				t.Fatalf("check enforcement: %+v", p.Rule(tc.id))
			}
			if _, err := s.UpdateRule(RuleInput{ID: tc.id, CheckSet: true}, false); err != nil {
				t.Fatalf("check none should need no confirmation: %v", err)
			}
			p, err = s.load()
			if err != nil {
				t.Fatal(err)
			}
			r := p.Rule(tc.id)
			if r.Check != nil || r.Has("check") || r.Has("judge") != tc.judge || !r.IsEnabled() || (tc.kind == "approve" && !r.Has("approval")) {
				t.Fatalf("after check none: %+v", r)
			}
		})
	}
}
