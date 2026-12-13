package resolve

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"

	"github.com/chenhg5/agent2human/internal/domain"
)

// Etag hashes what a brief says: everything except policy_version and the
// etag itself. A policy change that does not touch these recipients,
// scenario and channel leaves it as it was.
func Etag(b *Brief) string {
	raw, _ := json.Marshal(Snapshot(b))
	sum := sha256.Sum256(raw)
	return "be_" + hex.EncodeToString(sum[:8])
}

// Snapshot returns a copy of b without policy_version and etag, the form
// stored for later comparison.
func Snapshot(b *Brief) *Brief {
	cp := *b
	cp.PolicyVersion, cp.BriefEtag = "", ""
	return &cp
}

// CompactBrief is the short form of a brief for an agent's context:
// values, must rules in one sentence each, what not to mention, the gate
// and the etag. Sources, templates, checks and judge items are left out.
type CompactBrief struct {
	*domain.ReviewDecision
	Format        MessageFormat      `json:"format"`
	Voice         *Voice             `json:"voice,omitempty"` // ghostwriting only
	To            []CompactRecipient `json:"to"`
	Locale        string             `json:"locale"`
	Scenario      string             `json:"scenario,omitempty"`
	Channel       string             `json:"channel,omitempty"`
	Knobs         map[string]any     `json:"knobs"`
	Must          []string           `json:"must"`
	Avoid         []string           `json:"avoid,omitempty"`
	Withheld      []string           `json:"withheld,omitempty"`
	Approval      string             `json:"approval"`
	Warnings      []string           `json:"warnings,omitempty"`
	BriefEtag     string             `json:"brief_etag"`
	PolicyVersion string             `json:"policy_version"`
	Relationship  []Relationship     `json:"relationship,omitempty"`
}

// CompactRecipient is a recipient in a compact brief.
type CompactRecipient struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Honorific string `json:"honorific,omitempty"`
	Clearance string `json:"clearance"`
	Mention   bool   `json:"mention,omitempty"`
}

// Compact shortens b.
func Compact(b *Brief) *CompactBrief {
	c := &CompactBrief{ReviewDecision: b.ReviewDecision, Format: b.Format, Voice: b.Voice, Locale: b.Locale, Scenario: b.Scenario.ID, Knobs: map[string]any{}, Must: []string{},
		Approval: b.Gate.Approval, Warnings: b.Warnings, BriefEtag: b.BriefEtag, PolicyVersion: b.PolicyVersion, Relationship: b.Relationship}
	if b.Channel != nil {
		c.Channel = b.Channel.ID
	}
	for _, r := range b.To {
		c.To = append(c.To, CompactRecipient{ID: r.ID, Name: r.Name, Honorific: r.Honorific, Clearance: r.Clearance, Mention: r.Mention})
	}
	for path, k := range b.Knobs {
		c.Knobs[path] = k.Value
	}
	for _, it := range b.Must {
		c.Must = append(c.Must, it.Text)
	}
	for _, it := range b.Avoid {
		c.Avoid = append(c.Avoid, it.Text)
	}
	for _, w := range b.Disclosure.Withheld {
		c.Withheld = append(c.Withheld, w.Name)
	}
	return c
}

// BriefChange is one difference between a brief an agent read and the
// current one.
type BriefChange struct {
	Field  string `json:"field"`            // knobs.length.max_lines, must, should, avoid, disclosure.withheld, disclosure.clearance, gate.approval, to
	Change string `json:"change"`           // changed | added | removed
	From   any    `json:"from,omitempty"`   // old value (changed, removed)
	To     any    `json:"to,omitempty"`     // new value (changed, added)
	Source string `json:"source,omitempty"` // the layer the new value or rule comes from
	RuleID string `json:"rule_id,omitempty"`
}

// Changes lists what differs from old to cur, in a stable order: knobs by
// path, then rules, disclosure, gate and recipients.
func Changes(old, cur *Brief) []BriefChange {
	out := []BriefChange{}
	if !reflect.DeepEqual(old.ReviewDecision, cur.ReviewDecision) {
		out = append(out, BriefChange{Field: "review", Change: "changed", From: old.ReviewDecision, To: cur.ReviewDecision})
	}
	if old.Format != cur.Format {
		out = append(out, BriefChange{Field: "format", Change: "changed", From: old.Format, To: cur.Format})
	}
	paths := map[string]bool{}
	for p := range old.Knobs {
		paths[p] = true
	}
	for p := range cur.Knobs {
		paths[p] = true
	}
	keys := make([]string, 0, len(paths))
	for p := range paths {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, p := range keys {
		o, had := old.Knobs[p]
		n, has := cur.Knobs[p]
		switch {
		case had && has && fmt.Sprint(o.Value) != fmt.Sprint(n.Value):
			out = append(out, BriefChange{Field: "knobs." + p, Change: "changed", From: o.Value, To: n.Value, Source: n.From})
		case had && !has:
			out = append(out, BriefChange{Field: "knobs." + p, Change: "removed", From: o.Value})
		case !had && has:
			out = append(out, BriefChange{Field: "knobs." + p, Change: "added", To: n.Value, Source: n.From})
		}
	}
	items := func(field string, a, b []Item) {
		olds := map[string]Item{}
		for _, it := range a {
			olds[it.RuleID] = it
		}
		news := map[string]bool{}
		for _, it := range b {
			news[it.RuleID] = true
			prev, ok := olds[it.RuleID]
			switch {
			case !ok:
				out = append(out, BriefChange{Field: field, Change: "added", RuleID: it.RuleID, To: it.Text, Source: it.From})
			case prev.Text != it.Text:
				out = append(out, BriefChange{Field: field, Change: "changed", RuleID: it.RuleID, From: prev.Text, To: it.Text, Source: it.From})
			}
		}
		for _, it := range a {
			if !news[it.RuleID] {
				out = append(out, BriefChange{Field: field, Change: "removed", RuleID: it.RuleID, From: it.Text})
			}
		}
	}
	items("must", old.Must, cur.Must)
	items("should", old.Should, cur.Should)
	items("avoid", old.Avoid, cur.Avoid)
	withheld := func(ws []Withheld) map[string]string {
		m := map[string]string{}
		for _, w := range ws {
			m[w.ID] = w.Name
		}
		return m
	}
	ow, nw := withheld(old.Disclosure.Withheld), withheld(cur.Disclosure.Withheld)
	for _, w := range cur.Disclosure.Withheld {
		if _, ok := ow[w.ID]; !ok {
			out = append(out, BriefChange{Field: "disclosure.withheld", Change: "added", To: w.ID})
		}
	}
	for _, w := range old.Disclosure.Withheld {
		if _, ok := nw[w.ID]; !ok {
			out = append(out, BriefChange{Field: "disclosure.withheld", Change: "removed", From: w.ID})
		}
	}
	if old.Disclosure.Clearance != cur.Disclosure.Clearance {
		out = append(out, BriefChange{Field: "disclosure.clearance", Change: "changed", From: old.Disclosure.Clearance, To: cur.Disclosure.Clearance})
	}
	if old.Gate.Approval != cur.Gate.Approval {
		out = append(out, BriefChange{Field: "gate.approval", Change: "changed", From: old.Gate.Approval, To: cur.Gate.Approval})
	}
	recip := func(rs []Recipient) map[string]Recipient {
		m := map[string]Recipient{}
		for _, r := range rs {
			m[r.ID] = r
		}
		return m
	}
	or, nr := recip(old.To), recip(cur.To)
	for _, r := range cur.To {
		p, ok := or[r.ID]
		switch {
		case !ok:
			out = append(out, BriefChange{Field: "to", Change: "added", To: r.ID})
		case p.Honorific != r.Honorific:
			out = append(out, BriefChange{Field: "to." + r.ID + ".honorific", Change: "changed", From: p.Honorific, To: r.Honorific})
		}
	}
	for _, r := range old.To {
		if _, ok := nr[r.ID]; !ok {
			out = append(out, BriefChange{Field: "to", Change: "removed", From: r.ID})
		}
	}
	return out
}
