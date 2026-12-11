package check

import (
	"regexp"
	"sort"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

// Words that make a ghostwritten draft high-risk: it then needs the user's
// own approval.
var (
	MoneyTerms = []string{"钱", "价格", "报价", "预算", "费用", "付款", "打款", "转账", "工资", "薪资", "薪水", "奖金", "发票", "折扣", "退款", "万元", "￥", "¥",
		"price", "pricing", "budget", "payment", "invoice", "discount", "salary", "bonus", "refund", "fee", "quote", "$"}
	PersonnelTerms = []string{"离职", "辞职", "辞退", "裁员", "开除", "招聘", "录用", "晋升", "升职", "调岗", "绩效", "转正", "劝退", "降级",
		"resign", "layoff", "lay off", "fired", "firing", "hire", "hiring", "promotion", "promote", "performance review", "termination", "demotion"}
)

// What a ghostwritten text says that the user sees first, by content:
// bad news, push-back, an apology, a decision asked of the other side.
//
//   - Bad news counts unless negated shortly before in the same clause
//     ("没有延期", "不会推迟", "no delay").
//   - Push-back words carry their own "not" (没法, 做不了, can't): they
//     always count and are never read as a negation.
//   - An apology counts when it admits a fault: on its own (是我们的问题,
//     my bad) or as an apology word next to fault content (抱歉 + 搞错).
//     Courtesy apologies (抱歉打扰, sorry for the late reply) and a bare
//     "对不起我来晚了" do not: they admit nothing the other side would act on.
//   - A decision counts when the other side is asked to choose or approve,
//     not to pick a time or a place ("你定个时间吧").
var (
	BadNewsTerms = []string{"延期", "延后", "推迟", "往后推", "顺延", "跳票", "没赶上", "赶不上", "来不及", "超预算", "超支",
		"故障", "宕机", "挂了", "出问题", "出了问题", "出了点问题", "事故", "丢数据", "丢了数据", "数据丢失", "坏消息", "没通过", "失败了", "损失",
		"delay", "postpone", "slip", "outage", "incident", "downtime",
		"broken", "failed", "failure", "over budget", "overrun", "behind schedule", "data loss", "bad news",
		"miss the deadline", "missed the deadline", "missing the deadline", "setback"}
	PushBackTerms = []string{"没法", "做不了", "做不到", "修不了", "接不了", "接不下", "不能接", "排不上", "往后推", "得往后", "只能下周", "婉拒", "拒绝",
		"无法支持", "无法参加", "不能参加", "参加不了", "去不了", "来不了", "来不及", "帮不了", "抽不出", "先不做", "暂不考虑", "恕难",
		"can't", "can’t", "cannot", "can not", "won't be able", "won’t be able", "unable", "have to decline", "decline",
		"push back", "out of scope", "no capacity", "turn down", "have to say no", "not possible"}
	// ApologyTerms admit a fault on their own.
	ApologyTerms = []string{"是我们的问题", "是我的问题", "我们的失误", "我的失误", "是我的错", "是我们的错", "我的锅", "给您添麻烦", "给你添麻烦",
		"致歉", "深表歉意", "my fault", "our fault", "my mistake", "our mistake", "my bad", "we messed up", "i messed up"}
	// ApologyWords apologise; they count only next to FaultTerms.
	ApologyWords = []string{"抱歉", "对不起", "不好意思", "道歉", "歉意", "sorry", "apologize", "apologise", "apology", "apologies"}
	FaultTerms   = []string{"出错", "错了", "搞错", "弄错", "算错", "写错", "发错", "失误", "疏忽", "我们的问题", "我的问题", "出了问题", "出问题", "添麻烦", "影响到", "影响了", "造成",
		"mistake", "our error", "my error", "wrong", "fault", "inconvenience", "caused", "affected", "impact", "messed up"}
	// CourtesyApologies are apologies for nothing: they never count.
	CourtesyApologies = []string{"抱歉打扰", "不好意思打扰", "打扰了", "不好意思，刚看到", "不好意思刚看到", "抱歉，刚看到", "抱歉刚看到", "抱歉久等", "久等了",
		"抱歉回复晚了", "抱歉晚回复", "不好意思回复晚了", "sorry to bother", "sorry to trouble", "sorry for the late reply", "sorry for the delay in replying",
		"sorry for the slow reply", "sorry, just saw", "sorry just saw", "sorry to keep you waiting", "sorry for the wait"}
	DecisionTerms = []string{"您定", "你定", "您来定", "你来定", "您决定", "你决定", "需要您决定", "需要你决定", "请您决定", "请你决定", "您决策",
		"拍板", "你选", "您选", "选哪个", "选哪一个", "用哪个", "哪个方案", "批一下",
		"your call", "you decide", "need you to decide", "need your decision", "need a decision", "which option", "please decide",
		"please choose", "you choose", "you pick", "sign off on", "your sign-off", "decide between", "approve", "approval"}
	// SchedulingTerms make a decision term mean "pick a time or a place".
	SchedulingTerms = []string{"时间", "时候", "哪天", "几点", "日子", "地方", "地点", "在哪", "餐厅", "会议室",
		"time", "when", "where", "date", "place", "venue", "slot", "room"}

	contentNegations = []string{"没有", "没", "不会", "未", "并未", "不是", "无需", "不用", "不需要", "别", "不必",
		"no", "not", "without", "never", "isn't", "wasn't", "aren't", "won't", "didn't", "don't", "doesn't", "haven't", "hasn't", "nothing", "no need to"}

	// "push the launch to next week", "pushed it back": a slip, while
	// "push the code to main" is not.
	pushedOut = regexp.MustCompile(`(?i)\bpush(?:es|ed|ing)?\b(?:\s+[\w'’-]+){0,3}?\s+(?:back|out|to\s+(?:next|later|tomorrow|monday|tuesday|wednesday|thursday|friday|saturday|sunday|the\s+(?:next|following|end)|q[1-4]|\d))`)
	// "the server is down", not "is downloading".
	isDown = regexp.MustCompile(`(?i)\b(?:is|was|are|were|been|went|goes|go)\s+down\b`)
	// "can't wait", "can't find the doc": no push-back.
	notPushBack = regexp.MustCompile(`(?i)\b(?:can't|can’t|cannot|can not|unable to)\s+(?:wait|believe|find|see|thank|tell|remember|open|access|reach|stop)\b`)
)

// contentRisks are the content kinds, in the order they are reported.
var contentRisks = []struct {
	kind string
	says func(string) bool
}{{"bad_news", saysBadNews}, {"push_back", saysPushBack}, {"apology", saysApology}, {"decision", saysDecision}}

func saysBadNews(text string) bool {
	return saysUnnegated(text, BadNewsTerms) || pushedOut.MatchString(text) || isDown.MatchString(text)
}

func saysPushBack(text string) bool {
	return len(wordSpans(notPushBack.ReplaceAllString(text, " "), PushBackTerms, false)) > 0
}

func saysApology(text string) bool {
	if len(wordSpans(text, ApologyTerms, true)) > 0 {
		return true
	}
	rest := blank(text, wordSpans(text, CourtesyApologies, false))
	return len(wordSpans(rest, ApologyWords, false)) > 0 && len(wordSpans(rest, FaultTerms, false)) > 0
}

// saysDecision: a decision term in a sentence that is not about a time or
// a place.
func saysDecision(text string) bool {
	for _, sentence := range sentenceSplit.Split(text, -1) {
		if len(wordSpans(sentence, DecisionTerms, true)) > 0 && len(wordSpans(sentence, SchedulingTerms, true)) == 0 {
			return true
		}
	}
	return false
}

var sentenceSplit = regexp.MustCompile(`[。.!！?？;；\n]+`)

// blank replaces the spans with spaces, keeping offsets.
func blank(text string, spans [][2]int) string {
	b := []byte(text)
	for _, s := range spans {
		for i := s[0]; i < s[1]; i++ {
			b[i] = ' '
		}
	}
	return string(b)
}

// GhostwriteRisks names what makes a ghostwritten text need approval:
// "bad_news", "push_back", "apology", "decision", "commitment",
// "sensitive:<category id>", "money", "personnel".
// Promise words use the commitment checker with its built-in list and
// negations, so "can't guarantee" is no promise.
func GhostwriteRisks(text, locale string, cats []domain.Sensitivity) []string {
	var out []string
	for _, c := range contentRisks {
		if c.says(text) {
			out = append(out, c.kind)
		}
	}
	params := map[string]any{"negations": map[string]any{
		"zh": []any{"不能", "无法", "没法", "不敢", "不一定", "没办法", "难以"},
		"en": []any{"can't", "can’t", "cannot", "can not", "unable to", "not able to", "won't", "won’t", "don't", "don’t", "no way to"}}}
	if r := (commitmentTerms{}).Check(port.CheckInput{Text: text, Locale: locale, Params: params}); !r.Pass {
		out = append(out, "commitment")
	}
	for _, c := range cats {
		if len(findTerms(text, c.Terms)) > 0 {
			out = append(out, "sensitive:"+c.ID)
		}
	}
	if len(findTerms(text, MoneyTerms)) > 0 {
		out = append(out, "money")
	}
	if len(findTerms(text, PersonnelTerms)) > 0 {
		out = append(out, "personnel")
	}
	return out
}

// saysUnnegated reports whether text has one of terms with no negation
// shortly before it in the same clause. Latin terms match at a word start
// (so "delay" finds "delayed"), Latin negations as whole words.
func saysUnnegated(text string, terms []string) bool {
	negs := wordSpans(text, contentNegations, true)
	for _, t := range wordSpans(text, terms, false) {
		negated := false
		for _, n := range negs {
			if n[0] < t[0] && n[1] <= t[0] && closeEnough(text[n[1]:t[0]]) {
				negated = true
				break
			}
		}
		if !negated {
			return true
		}
	}
	return false
}

var asciiWord = regexp.MustCompile(`^[A-Za-z][A-Za-z '’-]*$`)

// wordSpans finds terms case-insensitively; Latin ones at word starts
// (and ends too when whole), others anywhere.
func wordSpans(text string, terms []string, whole bool) [][2]int {
	var out [][2]int
	for _, term := range terms {
		pat := "(?i)" + regexp.QuoteMeta(term)
		if asciiWord.MatchString(term) {
			pat = `(?i)\b` + regexp.QuoteMeta(term)
			if whole {
				pat += `\b`
			}
		}
		for _, m := range regexp.MustCompile(pat).FindAllStringIndex(text, -1) {
			out = append(out, [2]int{m[0], m[1]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}
