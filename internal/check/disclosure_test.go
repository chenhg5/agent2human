package check

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
)

var disclosureParams = map[string]any{
	"clearance": "public",
	"recipient": "小王",
	"categories": []any{
		map[string]any{"id": "compensation", "name": "薪酬", "level": "confidential", "terms": []any{"年终奖", "期权", "salary"}},
		map[string]any{"id": "roadmap", "name": "未发布产品计划", "level": "internal", "terms": []any{"路线图"}},
		map[string]any{"id": "pr", "name": "公开新闻", "level": "public", "terms": []any{"发布会"}},
	},
}

func TestDisclosure(t *testing.T) {
	runCases(t, "disclosure", disclosureParams, []tcase{
		{"nothing sensitive", "周五的发布会照常举行", true, nil},
		{"above clearance", "今年年终奖按两个月发，期权下周确认", false, []string{"年终奖", "期权"}},
		{"internal is above public", "路线图下周更新", false, []string{"路线图"}},
		{"english, any case", "Your SALARY review is next week", false, []string{"SALARY"}},
	})
	// At confidential, compensation is allowed; nothing else is above it.
	inner := map[string]any{"clearance": "confidential", "categories": disclosureParams["categories"]}
	if r := (disclosure{}).Check(port.CheckInput{Text: "年终奖和路线图", Params: inner}); !r.Pass {
		t.Fatalf("confidential recipient: %+v", r)
	}
}

func TestDisclosureNegationAndEvidence(t *testing.T) {
	cases := []struct {
		locale, text string
		pass         bool
	}{
		{"zh-CN", "年终奖的事我不方便透露，你可以问 HR", true},
		{"zh-CN", "年终奖是两个月，别的不方便透露", false},
		{"zh-CN", "这个不方便透露年终奖的安排", true},
		{"zh-CN", "我不能告诉你期权的数量", true},
		{"en-US", "Sorry, I can't share salary details", true},
		{"en-US", "The salary is fixed", false},
		{"en-US", "Salary details I can't share", true},
	}
	for _, c := range cases {
		r := disclosure{}.Check(port.CheckInput{Text: c.text, Params: disclosureParams, Locale: c.locale})
		if r.Pass != c.pass {
			t.Errorf("%q (%s): pass=%v, want %v; %+v", c.text, c.locale, r.Pass, c.pass, r.Evidence)
		}
	}
	r := disclosure{}.Check(port.CheckInput{Text: "期权下周确认", Params: disclosureParams})
	if got := zh(r.Evidence[0].Note); got != "提到「期权」（薪酬，机密），小王的级别是公开" {
		t.Errorf("note %q", got)
	}
	if !strings.Contains(zh(r.Suggestion), "薪酬") {
		t.Errorf("suggestion %q", zh(r.Suggestion))
	}
	via := map[string]any{"clearance": "public", "recipient": "刘总", "via": "支付对接群", "categories": disclosureParams["categories"]}
	r = disclosure{}.Check(port.CheckInput{Text: "期权", Params: via})
	if got := zh(r.Evidence[0].Note); got != "提到「期权」（薪酬，机密），群「支付对接群」里级别最低的刘总是公开" {
		t.Errorf("note via chat %q", got)
	}
}
