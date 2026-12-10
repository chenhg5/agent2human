package domain

import (
	"encoding/json"
	"fmt"
	"sort"
)

// Conflict is a field both contacts set to different values during a merge;
// the target's value is kept.
type Conflict struct {
	Field   string `json:"field"`
	Kept    any    `json:"kept"`
	Dropped any    `json:"dropped"`
}

// MergeContacts merges contact `from` into `into` and returns the result.
// Accounts on the same platform and label are merged field by field; other
// accounts are added. Identities, roles, tags, aliases, responsibilities
// and disable_rules are unioned; knobs and attrs are merged field by field;
// profile fields (org, title, notes, familiarity, reports_to) fill gaps in
// `into`.
// Wherever both set a different value, `into` wins and the difference is
// returned as a conflict. `into`'s primary role stays; if it has none,
// `from`'s primary becomes primary.
func MergeContacts(from, into Contact) (Contact, []Conflict) {
	out := into
	var conflicts []Conflict
	fill := func(field string, dst *string, src string) {
		switch {
		case *dst == "":
			*dst = src
		case src != "" && src != *dst:
			conflicts = append(conflicts, Conflict{Field: field, Kept: *dst, Dropped: src})
		}
	}
	fill("org", &out.Org, from.Org)
	fill("title", &out.Title, from.Title)
	fill("notes", &out.Notes, from.Notes)
	fill("familiarity", &out.Familiarity, from.Familiarity)
	fill("reports_to", &out.ReportsTo, from.ReportsTo)
	if out.ReportsTo == into.ID || out.ReportsTo == from.ID {
		out.ReportsTo = ""
	}
	out.Aliases = uniqStrings(append(append([]string{}, into.Aliases...), from.Aliases...))
	out.Responsibilities = uniqStrings(append(append([]string{}, into.Responsibilities...), from.Responsibilities...))
	if len(from.Attrs) > 0 {
		out.Attrs = map[string]string{}
		for k, v := range into.Attrs {
			out.Attrs[k] = v
		}
		for _, k := range sortedKeys(from.Attrs) {
			v := out.Attrs[k]
			fill("attrs."+k, &v, from.Attrs[k])
			out.Attrs[k] = v
		}
	}
	if from.Name != into.Name {
		conflicts = append(conflicts, Conflict{Field: "name", Kept: into.Name, Dropped: from.Name})
	}

	out.Identities = append(append([]Identity{}, into.Identities...), from.Identities...)
	out.Identities = uniqIdentities(out.Identities)
	out.Accounts, conflicts = mergeAccounts(from.Accounts, into.Accounts, conflicts)

	hasPrimary := into.PrimaryRole() != ""
	out.Roles = append([]ContactRole{}, into.Roles...)
	have := map[string]bool{}
	for _, r := range out.Roles {
		have[r.Role] = true
	}
	for _, r := range from.Roles {
		if have[r.Role] {
			continue
		}
		have[r.Role] = true
		out.Roles = append(out.Roles, ContactRole{Role: r.Role, Primary: r.Primary && !hasPrimary})
	}
	if hasPrimary && from.PrimaryRole() != "" && from.PrimaryRole() != into.PrimaryRole() {
		conflicts = append(conflicts, Conflict{Field: "primary_role", Kept: into.PrimaryRole(), Dropped: from.PrimaryRole()})
	}

	out.Tags = uniqStrings(append(append([]string{}, into.Tags...), from.Tags...))
	out.DisableRules = uniqStrings(append(append([]string{}, into.DisableRules...), from.DisableRules...))

	knobs, kc := MergeKnobs(from.Knobs, into.Knobs)
	out.Knobs = knobs
	conflicts = append(conflicts, kc...)
	return out, conflicts
}

// MergeKnobs overlays `into` on `from`: every knob set in either is kept;
// where both set a knob to different values, `into` wins and the
// difference is reported as a conflict with field "knobs.<path>".
func MergeKnobs(from, into *Knobs) (*Knobs, []Conflict) {
	if from.IsZero() {
		return into, nil
	}
	if into.IsZero() {
		return from, nil
	}
	a, b := toMap(from), toMap(into)
	var conflicts []Conflict
	merged := overlay(a, b, "knobs", &conflicts)
	raw, _ := json.Marshal(merged)
	var k Knobs
	if err := json.Unmarshal(raw, &k); err != nil {
		panic(fmt.Sprintf("domain: merging knobs: %v", err))
	}
	sort.Slice(conflicts, func(i, j int) bool { return conflicts[i].Field < conflicts[j].Field })
	return &k, conflicts
}

func toMap(k *Knobs) map[string]any {
	raw, _ := json.Marshal(k)
	var m map[string]any
	json.Unmarshal(raw, &m)
	return m
}

func overlay(base, top map[string]any, path string, conflicts *[]Conflict) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range top {
		bv, ok := out[k]
		if !ok {
			out[k] = v
			continue
		}
		bm, bIsMap := bv.(map[string]any)
		tm, tIsMap := v.(map[string]any)
		if bIsMap && tIsMap {
			out[k] = overlay(bm, tm, path+"."+k, conflicts)
			continue
		}
		if fmt.Sprint(bv) != fmt.Sprint(v) {
			*conflicts = append(*conflicts, Conflict{Field: path + "." + k, Kept: v, Dropped: bv})
		}
		out[k] = v
	}
	return out
}

func uniqIdentities(in []Identity) []Identity {
	seen := map[Identity]bool{}
	var out []Identity
	for _, id := range in {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

func uniqStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// MergeEvent records a merge, link or unlink of contacts and identities,
// with a snapshot of the state before, so it can be undone later.
type MergeEvent struct {
	Seq           int64           `json:"-"`
	ID            string          `json:"id"`   // me_0001
	Kind          string          `json:"kind"` // merge | link | unlink
	ContactIDs    []string        `json:"contact_ids"`
	Identities    []Identity      `json:"identities,omitempty"`
	Snapshot      json.RawMessage `json:"snapshot"`
	Actor         string          `json:"actor"`
	CreatedAt     string          `json:"created_at"`
	PolicyVersion string          `json:"policy_version,omitempty"`
}

// MergeEventID formats a merge event sequence number as me_0001.
func MergeEventID(seq int64) string { return fmt.Sprintf("me_%04d", seq) }

// mergeAccounts adds from's accounts to into's. Accounts with the same key
// (platform and label) are merged field by field, into winning; into keeps
// its primary account if it has one.
func mergeAccounts(from, into Accounts, conflicts []Conflict) (Accounts, []Conflict) {
	out := make(Accounts, 0, len(into)+len(from))
	hasPrimary := false
	for _, a := range into {
		out = append(out, a.Clone())
		hasPrimary = hasPrimary || a.Primary
	}
	for _, a := range from {
		var dst *Account
		for i := range out {
			if out[i].Key() == a.Key() {
				dst = &out[i]
			}
		}
		if dst == nil {
			b := a.Clone()
			b.Primary = a.Primary && !hasPrimary
			out = append(out, b)
			continue
		}
		for _, k := range a.FieldNames() {
			switch cur, ok := dst.Fields[k]; {
			case !ok:
				dst.Fields[k] = a.Fields[k]
			case cur != a.Fields[k]:
				conflicts = append(conflicts, Conflict{Field: "accounts." + a.Key() + "." + k,
					Kept: MaskField(a.Platform, k, cur), Dropped: MaskField(a.Platform, k, a.Fields[k])})
			}
		}
	}
	SortAccounts(out)
	if len(out) == 0 {
		out = nil
	}
	return out, conflicts
}
