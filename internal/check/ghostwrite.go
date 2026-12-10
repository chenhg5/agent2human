package check

import (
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

// GhostwriteRisks names what makes a ghostwritten text need approval:
// "commitment", "sensitive:<category id>", "money", "personnel".
// Promise words use the commitment checker with its built-in list and
// negations, so "can't guarantee" is no promise.
func GhostwriteRisks(text, locale string, cats []domain.Sensitivity) []string {
	var out []string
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
