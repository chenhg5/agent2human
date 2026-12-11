package app

import (
	"github.com/chenhg5/agent2human/internal/resolve"
)

// GuideView is what to keep in mind when writing to a person or group, in
// plain sentences with their sources.
type GuideView struct {
	Person *PersonRef `json:"person,omitempty"`
	Group  *GroupRef  `json:"group,omitempty"`
	// About and Abouts are kept for older clients: always null and empty
	// (scenarios were removed in v0.11).
	About    *resolve.Ref    `json:"about"`
	Abouts   []resolve.Ref   `json:"abouts"`
	Lines    []GuideLineView `json:"lines"`
	Warnings []string        `json:"warnings,omitempty"` // scenario_ignored when about was given
}

// GuideLineView is one sentence and its sources.
type GuideLineView struct {
	Text string         `json:"text"`
	Why  []GuideWhyView `json:"why"`
}

// GuideWhyView is one source of a sentence.
type GuideWhyView struct {
	Source Source `json:"source"`
	RuleID string `json:"rule_id,omitempty"`
	Knob   string `json:"knob,omitempty"`
}

// Guide builds the plain guide for a contact or group id. about (a
// scenario id from older callers) is ignored with a warning.
// Deterministic: templates in the brief's language, no model.
func (s *Service) Guide(id, about string) (*GuideView, error) {
	return s.GuideFor(id, about, nil)
}

// GuideFor is Guide for a message signed as asked (idr may be nil).
func (s *Service) GuideFor(id, about string, idr *IdentityRequest) (*GuideView, error) {
	b, err := s.BriefFor([]string{id}, about, "", idr)
	if err != nil {
		return nil, err
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	lang := policyLang(p)
	out := &GuideView{Abouts: []resolve.Ref{}, Lines: []GuideLineView{}}
	if c := p.Contact(id); c != nil {
		ref := s.personRef(s.guesses(), c)
		out.Person = &ref
	} else if g := p.Group(id); g != nil {
		out.Group = &GroupRef{ID: g.ID, Name: g.Name, Kind: g.Kind}
	}
	if about != "" {
		out.Warnings = []string{ScenarioIgnored}
	}
	for _, l := range resolve.Guide(p, b) {
		v := GuideLineView{Text: l.Text, Why: []GuideWhyView{}}
		for _, w := range l.Why {
			v.Why = append(v.Why, GuideWhyView{Source: sourceOf(p, w.From, lang), RuleID: w.RuleID, Knob: w.Knob})
		}
		out.Lines = append(out.Lines, v)
	}
	return out, nil
}
