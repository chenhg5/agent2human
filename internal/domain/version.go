package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// PolicyVersion is one recorded change of the stored policy.
type PolicyVersion struct {
	Seq          int64  `json:"-"`
	ID           string `json:"id"` // pv_0001
	CreatedAt    string `json:"created_at"`
	SnapshotHash string `json:"snapshot_hash"`
	Source       string `json:"source"`
	// Changes is the structured policy diff recorded with this version.
	Changes json.RawMessage `json:"changes,omitempty"`
	// Via is where the change was made: cli, web or chat ("" before v0.8).
	Via string `json:"via,omitempty"`
	// Said is the user's own words when they agreed in a conversation.
	Said string `json:"said,omitempty"`
	// Consent is what the user confirmed when the change needed it (the
	// warning they agreed to); empty for ordinary changes.
	Consent string `json:"consent,omitempty"`
	// ConsentCode names what Consent is about (identity_as_user,
	// still_approve, ...), comma-separated; filled in when listed.
	ConsentCode string `json:"consent_code,omitempty"`
	Decision
}

// Decision is what a policy change did, for people to read: the action
// (rule_off, rule_add, pack_detach, ...; from the command), the rule it
// touched with its text at the time, the scope (who or which layer) and
// the pack. Fields are empty when the change has no such target.
type Decision struct {
	Action   string `json:"action,omitempty"`
	RuleID   string `json:"rule_id,omitempty"`
	RuleText string `json:"rule_text,omitempty"`
	Scope    string `json:"scope,omitempty"`
	PackID   string `json:"pack_id,omitempty"`
}

// Decision channels: where the user made a decision. This is a trail,
// not proof.
const (
	ViaCLI  = "cli"
	ViaWeb  = "web"
	ViaChat = "chat"
)

// DecisionVias are the places a decision can be recorded as made.
var DecisionVias = []string{ViaCLI, ViaWeb, ViaChat}

// PolicyVersionID formats a policy version sequence number as pv_0001.
func PolicyVersionID(seq int64) string { return fmt.Sprintf("pv_%04d", seq) }

// consentLine is "<code>: <text>", the form warnings are recorded in.
var consentLine = regexp.MustCompile(`^([a-z][a-z0-9_]*): (.*)$`)

// SplitConsent separates the codes from the words of a recorded consent:
// each line "<code>: <text>" gives its code and text; other lines stay.
func SplitConsent(consent string) (text, codes string) {
	var lines, cs []string
	for _, l := range strings.Split(consent, "\n") {
		if m := consentLine.FindStringSubmatch(l); m != nil {
			cs = append(cs, m[1])
			l = m[2]
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, "\n"), strings.Join(cs, ",")
}

// Readable returns the version with its consent split into words and codes.
func (v PolicyVersion) Readable() PolicyVersion {
	if v.Consent != "" {
		v.Consent, v.ConsentCode = SplitConsent(v.Consent)
	}
	return v
}
