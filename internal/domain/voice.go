package domain

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// VoiceCorrection is one pair "what the agent wrote" → "what the user
// would say", for writing in the user's voice. It lives only in the local
// database: never in policy packs, never sent anywhere.
type VoiceCorrection struct {
	Seq        int64  `json:"-"`
	ID         string `json:"id"` // vc_0001
	Contact    string `json:"contact,omitempty"`
	Group      string `json:"group,omitempty"`
	MessageID  string `json:"message_id,omitempty"`
	ApprovalID string `json:"approval_id,omitempty"`
	Scenario   string `json:"scenario,omitempty"`
	Channel    string `json:"channel,omitempty"`
	Original   string `json:"original"` // what the agent wrote
	Text       string `json:"text"`     // the user's version
	Reason     string `json:"reason,omitempty"`
	Note       string `json:"note,omitempty"`
	Kind       string `json:"kind"`   // voice | content
	Source     string `json:"source"` // approval_edit | after_send | chat
	Via        string `json:"via,omitempty"`
	Said       string `json:"said,omitempty"`
	CreatedAt  string `json:"created_at"`
}

// Voice correction values.
var (
	VoiceReasons = []string{"too_formal", "too_long", "too_short", "not_me", "address", "wording", "content", "other"}
	VoiceKinds   = []string{"voice", "content"}
	VoiceSources = []string{"approval_edit", "after_send", "chat"}
)

// MaxVoicePerTarget is how many corrections a2h keeps per contact or
// group; older ones go first.
const MaxVoicePerTarget = 200

// VoiceKindFor is the kind a reason implies: content for content, voice
// for everything else.
func VoiceKindFor(reason string) string {
	if reason == "content" {
		return "content"
	}
	return "voice"
}

// Target is "contact:<id>" or "group:<id>".
func (v VoiceCorrection) Target() string {
	if v.Group != "" {
		return "group:" + v.Group
	}
	return "contact:" + v.Contact
}

// VoicePattern is a habit the user's corrections show again and again.
type VoicePattern struct {
	// Kind: address (they changed From into To), drop_opening and
	// drop_closing (they removed From), shorter (their versions are much
	// shorter than the agent's).
	Kind     string   `json:"kind"`
	From     string   `json:"from,omitempty"`
	To       string   `json:"to,omitempty"`
	Count    int      `json:"count"`
	Evidence []string `json:"evidence"` // vc ids
	// UserAvg and AgentAvg are the average lengths (characters) of the
	// user's and the agent's versions (shorter only).
	UserAvg  int `json:"user_avg,omitempty"`
	AgentAvg int `json:"agent_avg,omitempty"`
}

// clauseBreaks end an opening or start a closing.
const clauseBreaks = "，,。.!！?？：:;；\n"

func firstClause(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, clauseBreaks); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func lastClause(s string) string {
	s = strings.TrimRight(strings.TrimSpace(s), clauseBreaks+" ")
	if i := strings.LastIndexAny(s, clauseBreaks); i >= 0 {
		_, size := utf8.DecodeRuneInString(s[i:])
		s = s[i+size:]
	}
	return strings.TrimSpace(s)
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

// short openings and closings: a greeting or a sign-off, not a sentence.
const (
	maxOpening = 8
	maxAddress = 6
)

// VoicePatterns finds the habits in a person's voice corrections (content
// corrections are ignored): forms of address changed the same way, the
// same opening or closing removed, and much shorter versions. Each pattern
// counts the corrections that show it; callers pick their own threshold.
func VoicePatterns(cs []VoiceCorrection) []VoicePattern {
	type key struct{ kind, from, to string }
	found := map[key]*VoicePattern{}
	var order []key
	add := func(k key, id string) {
		p := found[k]
		if p == nil {
			p = &VoicePattern{Kind: k.kind, From: k.from, To: k.to, Evidence: []string{}}
			found[k] = p
			order = append(order, k)
		}
		if !Contains(p.Evidence, id) {
			p.Evidence = append(p.Evidence, id)
			p.Count++
		}
	}
	var userChars, agentChars, n int
	var shortIDs []string
	for _, c := range cs {
		if c.Kind == "content" {
			continue
		}
		o, t := strings.TrimSpace(c.Original), strings.TrimSpace(c.Text)
		if o == "" || t == "" {
			continue
		}
		n++
		userChars += runeLen(t)
		agentChars += runeLen(o)
		if runeLen(t)*10 <= runeLen(o)*7 {
			shortIDs = append(shortIDs, c.ID)
		}
		of, tf := firstClause(o), firstClause(t)
		if of != "" && of != o && runeLen(of) <= maxOpening && of != tf && !strings.Contains(t, of) {
			if tf != "" && tf != t && runeLen(tf) <= maxAddress && runeLen(of) <= maxAddress && !strings.Contains(o, tf) {
				add(key{"address", of, tf}, c.ID)
			} else {
				add(key{"drop_opening", of, ""}, c.ID)
			}
		}
		if ol := lastClause(o); ol != "" && ol != of && runeLen(ol) <= maxOpening && !strings.Contains(t, ol) {
			add(key{"drop_closing", ol, ""}, c.ID)
		}
		switch {
		case strings.Contains(o, "您") && !strings.Contains(t, "您") && strings.Contains(t, "你"):
			add(key{"address", "您", "你"}, c.ID)
		case strings.Contains(t, "您") && !strings.Contains(o, "您") && strings.Contains(o, "你"):
			add(key{"address", "你", "您"}, c.ID)
		}
	}
	var out []VoicePattern
	for _, k := range order {
		out = append(out, *found[k])
	}
	// Shorter: on average the user's versions are at least 30% shorter.
	if n > 0 && userChars*10 <= agentChars*7 {
		out = append(out, VoicePattern{Kind: "shorter", Count: len(shortIDs), Evidence: append([]string{}, shortIDs...),
			UserAvg: userChars / n, AgentAvg: agentChars / n})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}

// VoiceFilter selects voice corrections: one id, or those of a contact or
// group, of a kind; Limit 0 is no limit. An empty filter is all of them.
type VoiceFilter struct {
	ID      string
	Contact string
	Group   string
	Kind    string
	Limit   int
}

// VoiceCorrectionID formats a correction's id.
func VoiceCorrectionID(seq int64) string { return fmt.Sprintf("vc_%04d", seq) }
