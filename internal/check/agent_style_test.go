package check

import "testing"

func TestAgentStyle(t *testing.T) {
	runCases(t, "agent_style", map[string]any{}, []tcase{
		{"plain chat", "王总，接口周四才能上，回调签名有问题，今天修完我跟您说", true, nil},
		{"a dash inside a sentence", "周二-周四都行", true, nil},
		{"list items", "进度：\n- 接口延期\n- 今天修完", false, []string{"- ", "- "}},
		{"numbered", "1. 接口延期\n2. 今天修完", false, []string{"1. ", "2. "}},
		{"chinese numbering", "一、接口延期", false, []string{"一、"}},
		{"heading", "## 进度", false, []string{"## "}},
		{"bold", "接口**周四**上线", false, []string{"**周四**"}},
		{"stock phrase zh", "收到，我来处理。希望对你有帮助", false, []string{"收到，我来处理", "希望对你有帮助"}},
		{"stock phrase en", "Dana, the API ships Thursday. I hope this helps!", false, []string{"I hope this helps"}},
		{"english plain", "Dana, API's Thursday, not Tuesday. Fix lands today.", true, nil},
	})
}

func TestGhostwriteRiskCheck(t *testing.T) {
	cats := []any{map[string]any{"id": "pay", "name": "薪酬", "level": "confidential", "terms": []any{"工资"}}}
	runCases(t, "ghostwrite_risk", map[string]any{"categories": cats}, []tcase{
		{"nothing risky", "今晚八点联调", true, nil},
		{"a promise", "周四一定上线", false, []string{}},
		{"a sensitive category", "工资的事下周说", false, []string{}},
	})
}
