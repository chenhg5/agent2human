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
// A term right after a negation in the same clause does not count
// ("没有延期", "no delay", "不用道歉").
var (
	BadNewsTerms = []string{"延期", "延后", "推迟上线", "跳票", "故障", "宕机", "挂了", "出问题", "出了问题", "出了点问题", "超预算", "超支", "事故",
		"数据丢失", "赶不上", "来不及", "坏消息", "没通过", "失败了", "损失",
		"delay", "slipped", "slipping", "outage", "incident", "downtime", "went down", "is down", "broken", "failed", "failure",
		"over budget", "overrun", "behind schedule", "data loss", "bad news", "missed the deadline", "setback"}
	PushBackTerms = []string{"做不了", "做不到", "接不了", "接不下", "没法接", "不能接", "排不上", "往后推", "得往后", "只能下周", "婉拒", "拒绝", "无法支持",
		"帮不了", "抽不出", "先不做", "暂不考虑", "恕难",
		"can't take", "cannot take", "can't do", "cannot do", "won't be able", "have to decline", "decline", "push back", "postpone",
		"out of scope", "no capacity", "bandwidth", "turn down", "have to say no", "not possible"}
	ApologyTerms = []string{"抱歉", "对不起", "不好意思", "是我们的问题", "是我的问题", "我们的失误", "我的失误", "添麻烦", "致歉", "道歉", "歉意",
		"sorry", "apologize", "apologise", "apology", "apologies", "my fault", "our fault", "my mistake", "our mistake", "my bad"}
	DecisionTerms = []string{"您定", "你定", "您来定", "你来定", "需要您决定", "需要你决定", "请您决定", "请你决定", "您决策", "拍板", "选哪个", "选哪一个",
		"哪个方案", "定一下",
		"your call", "you decide", "need you to decide", "need your decision", "need a decision", "which option", "please decide",
		"please choose", "sign off on", "your sign-off", "decide between"}

	contentNegations = []string{"没有", "没", "不会", "未", "并未", "不是", "无需", "不用", "不需要", "别", "不必",
		"no", "not", "without", "never", "isn't", "wasn't", "aren't", "won't", "didn't", "don't", "doesn't", "haven't", "hasn't", "nothing", "no need to"}
)

// contentRisks are the content kinds, in the order they are reported.
var contentRisks = []struct {
	kind  string
	terms *[]string
}{{"bad_news", &BadNewsTerms}, {"push_back", &PushBackTerms}, {"apology", &ApologyTerms}, {"decision", &DecisionTerms}}

// GhostwriteRisks names what makes a ghostwritten text need approval:
// "bad_news", "push_back", "apology", "decision", "commitment",
// "sensitive:<category id>", "money", "personnel".
// Promise words use the commitment checker with its built-in list and
// negations, so "can't guarantee" is no promise.
func GhostwriteRisks(text, locale string, cats []domain.Sensitivity) []string {
	var out []string
	for _, c := range contentRisks {
		if saysUnnegated(text, *c.terms) {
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
