package check

import (
	"regexp"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("agent_style", agentStyle{}) }

// agentStyle fails when a draft reads like an agent wrote it: markdown
// (list markers, headings, bold), numbered lists, or stock agent phrases
// ("希望对你有帮助", "I hope this helps"). The default packs use it for
// ghostwritten messages, which people skip when they look machine-made.
type agentStyle struct{}

func (agentStyle) Name() string { return "agent_style" }

var (
	// A list marker, heading or numbered item at the start of a line.
	agentLineRE = regexp.MustCompile(`(?m)^[ \t]*(?:[-*•+][ \t]+|#{1,6}[ \t]+|\d{1,2}[.)、．][ \t]*|[（(]\d{1,2}[)）][ \t]*|[一二三四五六七八九十][、.][ \t]*)`)
	// Bold or emphasis markup.
	agentBoldRE = regexp.MustCompile(`\*\*[^*\n]+\*\*|__[^_\n]+__`)
)

// AgentPhrasesZh and AgentPhrasesEn are stock phrases agents use and people
// rarely type to someone they know.
var AgentPhrasesZh = []string{
	"收到，我来处理", "收到,我来处理", "收到！我来处理", "希望对你有帮助", "希望对您有帮助", "希望这对你有帮助", "希望这对您有帮助",
	"如有任何问题", "如有任何疑问", "如果有任何问题", "如果您有任何问题", "请随时告诉我", "请随时联系我", "随时告诉我",
	"感谢您的耐心", "感谢你的耐心", "以下是", "总结如下", "综上所述", "作为一个AI", "作为 AI", "作为AI", "很高兴为您", "乐意为您",
}

var AgentPhrasesEn = []string{
	"I hope this helps", "Hope this helps", "Feel free to reach out", "feel free to let me know", "Please let me know if you have any questions",
	"Let me know if you need anything else", "Let me know if you have any questions", "Here's a summary", "Here is a summary",
	"As an AI", "I'd be happy to", "I would be happy to", "Great question", "Certainly!", "Absolutely!", "Thank you for your patience",
}

func (agentStyle) Check(in port.CheckInput) port.CheckResult {
	var ev []port.Evidence
	for _, m := range agentLineRE.FindAllStringIndex(in.Text, -1) {
		e := evidenceAt(in.Text, m[0], m[1])
		e.Note = domain.Msg("agent_style.list_note")
		ev = append(ev, e)
	}
	for _, m := range agentBoldRE.FindAllStringIndex(in.Text, -1) {
		e := evidenceAt(in.Text, m[0], m[1])
		e.Note = domain.Msg("agent_style.markup_note")
		ev = append(ev, e)
	}
	for _, e := range findTerms(in.Text, append(append([]string{}, AgentPhrasesZh...), AgentPhrasesEn...)) {
		e.Note = domain.Msg("agent_style.phrase_note")
		ev = append(ev, e)
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	sortEvidence(ev)
	return port.CheckResult{Evidence: dedupeEvidence(ev), Suggestion: domain.Msg("agent_style.suggest")}
}

// dedupeEvidence drops evidence overlapping an earlier one (sorted by
// start; at the same start the longer one is kept).
func dedupeEvidence(ev []port.Evidence) []port.Evidence {
	out := ev[:0]
	end := -1
	for _, e := range ev {
		switch {
		case e.Start >= end:
			out = append(out, e)
			end = e.End
		case len(out) > 0 && e.Start == out[len(out)-1].Start && e.End > out[len(out)-1].End:
			out[len(out)-1] = e
			end = e.End
		}
	}
	return out
}
