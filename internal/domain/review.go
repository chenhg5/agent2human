package domain

// ReviewLevels is ordered from most to least restrictive.
var ReviewLevels = []string{"all", "risky", "sample", "after"}

type ReviewDecision struct {
	Sampled   bool           `json:"review_sampled,omitempty"`
	Required  bool           `json:"review_required"`
	Level     string         `json:"review_level"`
	Scope     string         `json:"review_scope"`
	Reason    string         `json:"review_reason"`
	Risks     []string       `json:"review_risks,omitempty"`
	Tightened []ReviewChange `json:"review_tightened,omitempty"`
}

type ReviewSettings struct {
	MinGlobalContacts   int `json:"min_global_contacts"`
	MinRoleContacts     int `json:"min_role_contacts"`
	WindowDays          int `json:"window_days"`
	MinCount            int `json:"min_count"`
	MinUnchangedPercent int `json:"min_unchanged_percent"`
	MaxRejected         int `json:"max_rejected"`
	SamplePercent       int `json:"sample_percent"`
}

// WithCoverageDefaults also fills settings saved before coverage was tracked.
func (s ReviewSettings) WithCoverageDefaults() ReviewSettings {
	if s.MinGlobalContacts == 0 {
		s.MinGlobalContacts = 5
	}
	if s.MinRoleContacts == 0 {
		s.MinRoleContacts = 3
	}
	return s
}

type ReviewCounts struct {
	Approvals     int     `json:"approvals"`
	Pending       int     `json:"pending"`
	Unchanged     int     `json:"unchanged"`
	Edited        int     `json:"edited"`
	Rejected      int     `json:"rejected"`
	Good          int     `json:"good"`
	Bad           int     `json:"bad"`
	UnchangedRate float64 `json:"unchanged_rate"`
}

type ReviewChange struct {
	Scope  string       `json:"scope"`
	From   string       `json:"from"`
	To     string       `json:"to"`
	By     string       `json:"by"`
	Via    string       `json:"via"`
	Reason string       `json:"reason"`
	At     string       `json:"at"`
	Source string       `json:"source,omitempty"`
	Counts ReviewCounts `json:"counts"`
}

type ReviewRating struct {
	MessageID string   `json:"message_id"`
	To        []string `json:"to"`
	Good      bool     `json:"good"`
	Reason    string   `json:"reason,omitempty"`
	At        string   `json:"at"`
	By        string   `json:"by"`
	Via       string   `json:"via"`
}

type ReviewProposal struct {
	ID     string `json:"id"`
	Scope  string `json:"scope"`
	Text   string `json:"text"`
	Kind   string `json:"kind"`
	Source string `json:"source"`
	Status string `json:"status"`
	At     string `json:"at"`
	RuleID string `json:"rule_id,omitempty"`
}

type ReviewState struct {
	Settings  ReviewSettings            `json:"settings"`
	Levels    map[string]string         `json:"levels"`
	History   []ReviewChange            `json:"history"`
	Ratings   map[string]ReviewRating   `json:"ratings"`
	Proposals map[string]ReviewProposal `json:"proposals"`
}
