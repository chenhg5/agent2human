package resolve

import "github.com/chenhg5/agent2human/internal/domain"

// Relationship is observed communication context for one addressee.
type Relationship struct {
	ContactID          string             `json:"contact_id"`
	CaresAbout         []domain.Memory    `json:"cares_about"`
	UserOwes           []MemoryDue        `json:"user_owes"`
	TheyOwe            []MemoryDue        `json:"they_owe"`
	Dates              []RelationshipDate `json:"dates"`
	LastContactAt      string             `json:"last_contact_at,omitempty"`
	ReplyRate          *float64           `json:"reply_rate,omitempty"`
	MedianReplySeconds *int64             `json:"median_reply_seconds,omitempty"`
	MedianReplyDays    *float64           `json:"median_reply_days,omitempty"`
	UnansweredInbound  int                `json:"unanswered_inbound"`
}

type RelationshipDate struct {
	domain.Memory
	NextAt    string `json:"next_at,omitempty"`
	DaysUntil *int   `json:"days_until,omitempty"`
}

type MemoryDue struct {
	domain.Memory
	DaysUntilDue *int `json:"days_until_due,omitempty"`
	WaitingDays  *int `json:"waiting_days,omitempty"`
}
