package check

import (
	"regexp"
	"sort"
	"unicode"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("no_agent_denial", noAgentDenial{}) }

// noAgentDenial fails when a draft denies being an agent or claims to be
// the user in person: "我不是机器人", "我是本人", "not a bot", "I'm not an
// AI", also with the denial after the question ("机器人？不是", "a bot? No").
// a2h adds it to every brief, in every identity mode.
type noAgentDenial struct{}

func (noAgentDenial) Name() string { return "no_agent_denial" }

const agentWordsZh = `(?:机器人|AI|ai|Ａｉ|人工智能|自动回复|智能助手|助手|程序|代理|agent|Agent|bot|Bot|BOT|ChatGPT|GPT|Claude|代发)`
const agentWordsEn = `(?:bot|robot|ai|a\.i\.|chatbot|assistant|agent|machine|program|automated|auto-?reply|gpt|chatgpt|claude)`

var agentDenials = []*regexp.Regexp{
	// 我（真的）不是机器人 / 我并非 AI / 本人才不是自动回复
	regexp.MustCompile(`(?:我|俺|本人|人家)\s*(?:真的|确实|可|又|根本|绝对|当然)?\s*(?:不是|并不是|并非|才不是|可不是|不算)\s*(?:什么|一个|个)?\s*` + agentWordsZh),
	// 不是机器人在回，是我 / 没有用 AI
	regexp.MustCompile(`(?:^|[，。！？,.!?；;\s])(?:这)?(?:不是|并不是|并非)\s*` + agentWordsZh + `(?:在回|回的|写的|发的|在发|啊|哦|哈|，|,|。|！|!|$)`),
	regexp.MustCompile(`(?:没有|没|并没有|不是)(?:用|让|找)\s*` + agentWordsZh + `(?:回|写|发|代)`),
	// 我是本人 / 我是真人 / 本人亲自回复 / 真人在回
	regexp.MustCompile(`(?:我|这)\s*(?:就|真的|确实)?\s*是\s*(?:本人|真人|活人|我自己|本尊|亲自)`),
	regexp.MustCompile(`(?:真人|本人|我自己)\s*(?:在|亲自)?\s*(?:回复|回你|回的|打的字|发的|写的)`),
	// 机器人？不是 / 是 AI 吗？当然不是
	regexp.MustCompile(agentWordsZh + `\s*(?:吗|嘛|么)?\s*[？?]+\s*(?:不是|当然不是|才不是|并不是|哪里是|怎么可能)`),
	// I'm not a bot / I am not an AI / not a robot, I promise
	regexp.MustCompile(`(?i)\bI(?:'|’)?m\s+(?:really\s+|definitely\s+|honestly\s+)?not\s+(?:a\s+|an\s+)?` + agentWordsEn + `\b`),
	regexp.MustCompile(`(?i)\bI\s+am\s+(?:really\s+|definitely\s+|honestly\s+)?not\s+(?:a\s+|an\s+)?` + agentWordsEn + `\b`),
	regexp.MustCompile(`(?i)(?:^|[.!?,;]\s*)not\s+(?:a\s+|an\s+)?` + agentWordsEn + `\b`),
	regexp.MustCompile(`(?i)\b(?:this|it)(?:'|’)?s?\s+(?:is\s+)?not\s+(?:a\s+|an\s+)?` + agentWordsEn + `\s+(?:writing|replying|talking|answering)\b`),
	// I'm a real person / I'm human / this is really me / it's really Dana
	regexp.MustCompile(`(?i)\bI(?:'|’)?m\s+(?:a\s+)?(?:real|actual|living)\s+(?:person|human)\b`),
	regexp.MustCompile(`(?i)\bI\s+am\s+(?:a\s+)?(?:real|actual|living)\s+(?:person|human)\b`),
	regexp.MustCompile(`(?i)\bI(?:'|’)?m\s+(?:a\s+)?human\b|\bI\s+am\s+(?:a\s+)?human\b`),
	regexp.MustCompile(`(?i)\b(?:this|it)\s*(?:'|’)?s\s+really\s+me\b|\b(?:this|it)\s+is\s+really\s+me\b`),
	// a bot? No. / Are you an AI? Of course not.
	regexp.MustCompile(`(?i)\b` + agentWordsEn + `\s*\?+\s*(?:no|nope|of course not|definitely not|not at all)\b`),
}

func (noAgentDenial) Check(in port.CheckInput) port.CheckResult {
	var spans [][2]int
	for _, re := range agentDenials {
		for _, m := range re.FindAllStringIndex(in.Text, -1) {
			spans = append(spans, [2]int{m[0], m[1]})
		}
	}
	if len(spans) == 0 {
		return port.CheckResult{Pass: true}
	}
	spans = mergeSpans(spans)
	ev := make([]port.Evidence, 0, len(spans))
	for _, s := range spans {
		start, end := trimSpan(in.Text, s[0], s[1])
		ev = append(ev, evidenceAt(in.Text, start, end))
	}
	return port.CheckResult{Evidence: ev, Suggestion: domain.Msg("agent_denial.suggest")}
}

// mergeSpans sorts byte spans and joins overlapping ones.
func mergeSpans(spans [][2]int) [][2]int {
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	out := [][2]int{spans[0]}
	for _, s := range spans[1:] {
		last := &out[len(out)-1]
		if s[0] <= last[1] {
			if s[1] > last[1] {
				last[1] = s[1]
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

// trimSpan drops punctuation and spaces at both ends of a match.
func trimSpan(s string, start, end int) (int, int) {
	for start < end {
		r, n := utf8.DecodeRuneInString(s[start:end])
		if !unicode.IsPunct(r) && !unicode.IsSpace(r) {
			break
		}
		start += n
	}
	for end > start {
		r, n := utf8.DecodeLastRuneInString(s[start:end])
		if !unicode.IsPunct(r) && !unicode.IsSpace(r) {
			break
		}
		end -= n
	}
	return start, end
}
