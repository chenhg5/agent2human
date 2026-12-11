package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
)

// The workbench asks without the judge first, so it can show the hard rules at once.
func TestDraftCheckWithoutJudge(t *testing.T) {
	entry, base, _ := startTestServer(t)
	client := testClient(t)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	var report struct {
		Verdict    string `json:"verdict"`
		JudgeError struct {
			Code string `json:"code"`
		} `json:"judge_error"`
	}
	for _, tc := range []struct{ body, verdict, code string }{
		{`{"to":["c_li"],"scenario":"status_update","draft":{"text":"李工，支付联调完成 80%。"},"judge":false}`, "unjudged", "judge_deferred"},
		{`{"to":["c_li"],"scenario":"status_update","draft":{"text":"李工，支付联调完成 80%。"}}`, "unjudged", "judge_not_configured"},
		{`{"to":["c_li"],"scenario":"status_update","draft":{"text":"李工，这事全怪后端那帮蠢货。"},"judge":false}`, "blocked", "skipped_blocked"},
	} {
		_, body := do(t, client, "POST", base+"/api/draft/check", base, "", tc.body, http.StatusOK)
		if err := json.Unmarshal([]byte(body), &report); err != nil || report.Verdict != tc.verdict || report.JudgeError.Code != tc.code {
			t.Fatalf("%s: %s", tc.body, body)
		}
	}
}
