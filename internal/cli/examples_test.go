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
	if a.Summary["create"] != 8 { // 2 channels, 5 contacts, 1 rule
		t.Fatalf("apply examples/people.yaml: %+v", a.Summary)
	}
	var zhang contactOut
	ok(t, home, &zhang, "contact", "get", "--id", "c_zhang")
	if len(zhang.Identities) != 3 {
		t.Fatalf("张总 should have three identities: %+v", zhang.Identities)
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
