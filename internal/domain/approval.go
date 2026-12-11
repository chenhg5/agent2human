package domain

import "fmt"

// Approval is a draft the user looks at before it is sent: the agent
// requests it for a check whose gate requires approval, the user approves
// (possibly after editing the text, which is checked again) or rejects it
// with a reason.
type Approval struct {
	Seq          int64  `json:"-"`
	ID           string `json:"id"` // ap_0001
	CheckID      string `json:"check_id"`
	CreatedAt    string `json:"created_at"`
	Note         string `json:"note,omitempty"` // from the agent, for the user
	Text         string `json:"text"`           // the checked draft
	Status       string `json:"status"`         // pending | approved | rejected
	DecidedBy    string `json:"decided_by,omitempty"`
	DecidedAt    string `json:"decided_at,omitempty"`
	Reason       string `json:"reason,omitempty"`         // why it was rejected
	FinalText    string `json:"final_text,omitempty"`     // the text to send, when the user edited it
	FinalCheckID string `json:"final_check_id,omitempty"` // the check of the edited text
	DecidedVia   string `json:"decided_via,omitempty"`    // cli, web or chat
	Said         string `json:"said,omitempty"`           // the user's words, when they decided in a conversation
}

// ApprovalStatuses are the states of an approval.
var ApprovalStatuses = []string{"pending", "approved", "rejected"}

// ApprovalID formats a sequence number as ap_0001.
func ApprovalID(seq int64) string { return fmt.Sprintf("ap_%04d", seq) }
