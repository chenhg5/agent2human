package domain

import "fmt"

// Relationship values are structural. Interpreting message meaning belongs
// to the caller's model or to the user, never to a language-specific parser.
var (
	MemoryOwes       = []string{"", "me", "them"}
	MemoryRepeats    = []string{"", "yearly", "monthly", "weekly"}
	MemoryStatuses   = []string{"proposed", "confirmed", "done", "dismissed"}
	AutoConfirmModes = []string{"none", "own_outbound", "always"}
	OutcomeResults   = []string{"", "answered", "agreed", "declined", "partial", "no_reply"}
	OutcomeTones     = []string{"", "warmer", "same", "colder"}
	InboundTextModes = []string{"none", "summary", "text"}
)

type MemoryKind struct {
	Name           string `json:"name"`
	DisplayName    string `json:"display_name,omitempty"`
	About          string `json:"about"`
	DisplayAbout   string `json:"display_about,omitempty"`
	DefaultOwes    string `json:"default_owes,omitempty"`
	NeedsDue       bool   `json:"needs_due"`
	DefaultRepeat  string `json:"default_repeat,omitempty"`
	AutoConfirm    string `json:"auto_confirm"`
	BuiltInStarter bool   `json:"built_in_starter"`
	Status         string `json:"status"`
}

type Memory struct {
	Seq        int64  `json:"-"`
	ID         string `json:"id"`
	ContactID  string `json:"contact_id"`
	Kind       string `json:"kind"`
	Text       string `json:"text"`
	Owes       string `json:"owes,omitempty"`
	DueAt      string `json:"due_at,omitempty"`
	Repeat     string `json:"repeat,omitempty"`
	Status     string `json:"status"`
	Source     string `json:"source"`
	SourceNote string `json:"source_note,omitempty"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
	ResolvedBy string `json:"resolved_by,omitempty"`
	DoneAt     string `json:"done_at,omitempty"`
	Via        string `json:"via,omitempty"`
	Said       string `json:"said,omitempty"`
}

type MemoryFilter struct {
	OpenOnly  bool
	Contact   string
	Status    string
	Kind      string
	DueBefore string
}

type Outcome struct {
	MessageID      string   `json:"message_id"`
	ExpectsReply   bool     `json:"expects_reply"`
	Result         string   `json:"result,omitempty"`
	LatencySeconds int64    `json:"latency_seconds,omitempty"`
	Tone           string   `json:"tone,omitempty"`
	Tags           []string `json:"tags"`
	ReplyMessageID string   `json:"reply_message_id,omitempty"`
	SetBy          string   `json:"set_by"`
}

func MemoryID(seq int64) string { return fmt.Sprintf("mem_%04d", seq) }
