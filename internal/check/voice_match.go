package check

import (
	"strings"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("voice_match", voiceMatch{}) }

// voiceMatch compares a ghostwritten draft with how the user writes: more
// than twice their average length, emoji from someone who never uses them,
// or not using the way they address this person. a2h adds it to as_user
// briefs as a hint: it never changes the verdict.
type voiceMatch struct{}

// clauseBreaks separate a message's clauses.
const clauseBreaks = "，,。.!！?？：:;；～~\n"

func clauses(s string) []string {
	var out []string
	for _, c := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(clauseBreaks, r) }) {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// edgeClause: d is the message's opening or closing, also right after a
// form of address ("张总，您好，…") or right before a sign-off.
func edgeClause(parts []string, d string) bool {
	n := len(parts)
	switch {
	case n == 0:
		return false
	case parts[0] == d || parts[n-1] == d:
		return true
	case n > 2 && (parts[1] == d && utf8.RuneCountInString(parts[0]) <= 8 || parts[n-2] == d && utf8.RuneCountInString(parts[n-1]) <= 8):
		return true
	}
	return false
}

func (voiceMatch) Name() string { return "voice_match" }

func (voiceMatch) Check(in port.CheckInput) port.CheckResult {
	var ev []port.Evidence
	var notes []string
	text := strings.TrimSpace(in.Text)
	if avg := intParam(in.Params, "avg_chars"); avg > 0 {
		n := 0
		for _, r := range text {
			if r != '\n' && r != '\r' {
				n++
			}
		}
		if n > 2*avg {
			e := evidenceAt(in.Text, 0, len(in.Text))
			if r := []rune(e.Snippet); len(r) > 20 {
				e.Snippet = string(r[:20]) + "…"
			}
			e.Note = domain.Msg("voice.long_note", n, avg)
			ev = append(ev, e)
			notes = append(notes, "length")
		}
	}
	if s, _ := in.Params["emoji"].(string); s == "never" {
		for i, r := range in.Text {
			if isEmoji(r) {
				e := evidenceAt(in.Text, i, i+utf8.RuneLen(r))
				e.Note = domain.Msg("voice.emoji_note")
				ev = append(ev, e)
				notes = append(notes, "emoji")
				break
			}
		}
	}
	if addr, _ := in.Params["address"].(string); addr != "" && !strings.Contains(strings.ToLower(in.Text), strings.ToLower(addr)) {
		end := 0
		for i := range text {
			if utf8.RuneCountInString(text[:i]) >= 10 {
				end = i
				break
			}
		}
		if end == 0 {
			end = len(text)
		}
		start := strings.Index(in.Text, text)
		e := evidenceAt(in.Text, start, start+end)
		e.Note = domain.Msg("voice.address_note", addr)
		ev = append(ev, e)
		notes = append(notes, "address")
	}
	// Habits from the user's corrections.
	for _, pair := range stringsParam(in.Params, "replaced") {
		from, to, ok := strings.Cut(pair, "=>")
		if !ok || from == "" {
			continue
		}
		if i := strings.Index(in.Text, from); i >= 0 && (to == "" || !strings.Contains(in.Text, to)) {
			e := evidenceAt(in.Text, i, i+len(from))
			e.Note = domain.Msg("voice.replaced_note", from, to)
			ev = append(ev, e)
		}
	}
	parts := clauses(text)
	for _, d := range stringsParam(in.Params, "dropped") {
		if d == "" {
			continue
		}
		i := strings.Index(in.Text, d)
		if i < 0 || !(edgeClause(parts, d) || strings.HasPrefix(text, d) || strings.HasSuffix(strings.TrimRight(text, clauseBreaks+" "), d)) {
			continue
		}
		e := evidenceAt(in.Text, i, i+len(d))
		e.Note = domain.Msg("voice.dropped_note", d)
		ev = append(ev, e)
	}
	if ua := intParam(in.Params, "user_avg_chars"); ua > 0 {
		n := utf8.RuneCountInString(strings.ReplaceAll(strings.ReplaceAll(text, "\n", ""), "\r", ""))
		if n*2 > ua*3 {
			e := evidenceAt(in.Text, 0, len(in.Text))
			if r := []rune(e.Snippet); len(r) > 20 {
				e.Snippet = string(r[:20]) + "…"
			}
			e.Note = domain.Msg("voice.shorter_note", n, ua)
			ev = append(ev, e)
		}
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{Evidence: ev, Suggestion: domain.Msg("voice.suggest")}
}
