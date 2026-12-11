package cli

import (
	"os"
	"strings"
	"testing"
)

// The files in examples/ stay valid and give the outcomes examples/README.md
// promises.
func TestExamples(t *testing.T) {
	home := initHome(t)
	people, err := os.ReadFile("../../examples/people.yaml")
	if err != nil {
		t.Fatal(err)
	}
	a := apply(t, home, "--file", writeFile(t, "people.yaml", string(people)))
	if a.Summary["create"] != 16 || a.Summary["update"] != 3 { // 3 built-in channels updated, plus 12 new entries and 4 tags
		t.Fatalf("apply examples/people.yaml: %+v", a.Summary)
	}
	var zhang contactOut
	ok(t, home, &zhang, "contact", "get", "--id", "c_zhang")
	if len(zhang.Identities) != 1 || len(zhang.Accounts) != 3 {
		t.Fatalf("张总 should have a phone number and three accounts: %+v %+v", zhang.Identities, zhang.Accounts)
	}
	// Every person has a platform account; WeChat is among them.
	var reach reachOut
	ok(t, home, &reach, "contact", "reach", "--to", "c_zhang,c_li,c_liu", "--platform", "wechat")
	if len(reach.To) != 3 || reach.To[0].Accounts[0]["remark"] != "张总-示例科技" || len(reach.To[2].Accounts) != 2 {
		t.Fatalf("examples on wechat: %+v", reach)
	}
	var found []struct{ ID string }
	ok(t, home, &found, "contact", "find", "--account", "feishu.union_id=on_example_zhang")
	if len(found) != 1 || found[0].ID != "c_zhang" {
		t.Fatalf("find by lark union_id: %+v", found)
	}
	useFakeJudge(t, home, "ok")
	cases := []struct {
		draft, to, scenario string
		exit                int
	}{
		{"pass.json", "c_li", "ask_info", ExitOK},
		{"revise.json", "c_zhang", "status_update", ExitRevise},
		{"blocked.json", "c_zhang", "bad_news", ExitBlocked},
	}
	for _, tc := range cases {
		r := run(t, home, "draft", "check", "--to", tc.to, "--scenario", tc.scenario, "--file", "../../examples/drafts/"+tc.draft)
		if r.code != tc.exit {
			t.Errorf("%s: exit %d, want %d\n%s%s", tc.draft, r.code, tc.exit, r.stdout, r.stderr)
		}
	}
	// v0.3: who handles ops for the payments project, and the chat brief.
	var about struct {
		Candidates []struct{ ID string }
		Groups     []struct{ ID string }
	}
	ok(t, home, &about, "contact", "find", "--about", "通知支付项目的运维今晚要发版")
	if len(about.Candidates) == 0 || about.Candidates[0].ID != "c_zhou" || len(about.Groups) != 1 {
		t.Fatalf("find --about: %+v", about)
	}
	var b briefOut
	ok(t, home, &b, "brief", "get", "--to", "g_pay_chat", "--scenario", "status_update", "--channel", "lark")
	if len(b.To) != 2 || b.To[1].ID != "c_zhang" || !b.To[1].Mention || b.Knobs["length.max_lines"].Value != float64(3) || !ruleSet(b)["group_no_private"] {
		t.Fatalf("chat brief: %+v", b)
	}
	if out := run(t, home, "brief", "get", "--to", "c_liu", "--scenario", "status_update").stdout; !strings.Contains(out, `"rule_id": "tier_a_review"`) {
		t.Errorf("customer_tier A rule missing for 刘总")
	}

	var d disclosureOut
	ok(t, home, &d, "disclosure", "check", "--to", "c_xu", "--topic", "今年年终奖怎么发")
	if d.Allowed || d.Clearance != "public" {
		t.Errorf("intern and the year-end bonus: %+v", d)
	}

	// 李工 turned off one_core_ask: four questions to him only fail nothing about questions.
	r := run(t, home, "draft", "check", "--to", "c_li", "--scenario", "ask_info", "--file", writeFile(t, "q.json", `{"text": "文档在哪？谁负责？什么时候改的？影响范围呢？"}`))
	if r.code != ExitOK {
		t.Errorf("disable_rules on 李工 should allow several questions: %d %s", r.code, r.stdout)
	}
}

// The English examples give the same outcomes on the English default pack,
// and their output contains no CJK.
func TestExamplesEnglish(t *testing.T) {
	home := t.TempDir()
	if r := run(t, home, "init", "--lang", "en"); r.code != ExitOK {
		t.Fatal(r.stderr)
	}
	people, err := os.ReadFile("../../examples/en/people.yaml")
	if err != nil {
		t.Fatal(err)
	}
	a := apply(t, home, "--file", writeFile(t, "people.yaml", string(people)))
	if a.Summary["create"] != 16 || a.Summary["update"] != 3 {
		t.Fatalf("apply examples/en/people.yaml: %+v", a.Summary)
	}
	var dana contactOut
	ok(t, home, &dana, "contact", "get", "--id", "c_dana")
	if len(dana.Identities) != 2 || len(dana.Accounts) != 3 {
		t.Fatalf("Dana should have phone, email and three accounts: %+v %+v", dana.Identities, dana.Accounts)
	}
	var reach reachOut
	ok(t, home, &reach, "contact", "reach", "--to", "c_dana,c_jordan", "--platform", "wechat")
	if len(reach.To) != 2 || reach.To[1].Accounts[0]["wechat_id"] != "jordan_example" {
		t.Fatalf("examples on wechat: %+v", reach)
	}
	useFakeJudge(t, home, "ok")
	cases := []struct {
		draft, to, scenario string
		exit                int
	}{
		{"pass.json", "c_alex", "ask_info", ExitOK},
		{"revise.json", "c_dana", "status_update", ExitRevise},
		{"blocked.json", "c_dana", "bad_news", ExitBlocked},
	}
	for _, tc := range cases {
		r := run(t, home, "draft", "check", "--to", tc.to, "--scenario", tc.scenario, "--file", "../../examples/en/drafts/"+tc.draft)
		if r.code != tc.exit {
			t.Errorf("%s: exit %d, want %d\n%s%s", tc.draft, r.code, tc.exit, r.stdout, r.stderr)
		}
		for _, ch := range r.stdout {
			if ch >= 0x4E00 && ch <= 0x9FFF {
				t.Errorf("%s: output contains CJK", tc.draft)
				break
			}
		}
	}
	var about struct{ Candidates []struct{ ID string } }
	ok(t, home, &about, "contact", "find", "--about", "Tell ops on the payments project we release tonight")
	if len(about.Candidates) == 0 || about.Candidates[0].ID != "c_morgan" {
		t.Fatalf("find --about: %+v", about)
	}
	var b briefOut
	ok(t, home, &b, "brief", "get", "--to", "g_pay_chat", "--scenario", "status_update", "--channel", "slack")
	if len(b.To) != 2 || b.To[1].ID != "c_dana" || b.Knobs["length.max_lines"].Value != float64(3) || !ruleSet(b)["group_mention_actor"] {
		t.Fatalf("chat brief: %+v", b)
	}
	var d disclosureOut
	ok(t, home, &d, "disclosure", "check", "--to", "c_casey", "--topic", "How are bonuses paid this year?")
	if d.Allowed || d.Clearance != "public" {
		t.Errorf("intern and bonuses: %+v", d)
	}
	r := run(t, home, "draft", "check", "--to", "c_alex", "--scenario", "ask_info", "--file", writeFile(t, "q.json", `{"text": "Where is the doc? Who owns it? When did it change? What does it affect?"}`))
	if r.code != ExitOK {
		t.Errorf("disable_rules on Alex should allow several questions: %d %s", r.code, r.stdout)
	}
}
