package domain

import "fmt"

// PolicyVersion is one recorded change of the stored policy.
type PolicyVersion struct {
	Seq          int64  `json:"-"`
	ID           string `json:"id"` // pv_0001
	CreatedAt    string `json:"created_at"`
	SnapshotHash string `json:"snapshot_hash"`
	Source       string `json:"source"`
	// Via is where the change was made: cli, web or chat ("" before v0.8).
	Via string `json:"via,omitempty"`
	// Said is the user's own words when they agreed in a conversation.
	Said string `json:"said,omitempty"`
	// Consent is what the user confirmed when the change needed it (the
	// warning they agreed to); empty for ordinary changes.
	Consent string `json:"consent,omitempty"`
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
