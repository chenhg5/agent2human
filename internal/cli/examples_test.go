package cli

import (
	"os"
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
	if a.Summary["create"] != 9 { // 3 channels, 5 contacts, 1 rule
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
	if a.Summary["create"] != 9 {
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
	r := run(t, home, "draft", "check", "--to", "c_alex", "--scenario", "ask_info", "--file", writeFile(t, "q.json", `{"text": "Where is the doc? Who owns it? When did it change? What does it affect?"}`))
	if r.code != ExitOK {
		t.Errorf("disable_rules on Alex should allow several questions: %d %s", r.code, r.stdout)
	}
}
