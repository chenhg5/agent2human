package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type setupImportOut struct {
	Session struct{ ID, Status string }
	Stats   struct{ People, Merged, Matched, Excluded, Groups, Kept int }
	Plan    setupPlanOut
}

type setupPlanOut struct {
	Questions []struct {
		ID, Name, Text   string
		Options          []string
		ClearanceOptions []string `json:"clearance_options"`
		Evidence         []string
		Ask              []string
		Suggest          []string
	}
	Open                         []string
	Guessed, Deferred, Remaining int
}

type setupStatusOut struct {
	Session  struct{ Status string }
	Done     bool
	Progress struct{ Total, Pending, Guessed, Confirmed, Skipped, Merged int }
	Plan     setupPlanOut
	TimedOut bool `json:"timed_out"`
}

type setupContactOut struct {
	Name, Familiarity string
	Aliases           []string
	Roles             []struct{ Role string }
	Accounts          []struct{ Platform string }
	Identities        []struct{ Kind string }
	ConfirmedByUser   bool              `json:"confirmed_by_user"`
	Guessed           map[string]string `json:"guessed"`
	Evidence          []string
	StyleObserved     *struct{ Address string } `json:"style_observed"`
}

func setupHome(t *testing.T) string {
	t.Helper()
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张伟", "--role", "peer", "--account", "lark:open_id=ou_example_zhang")
	return home
}

const candidatesFile = "../../examples/setup/candidates.json"

// Acceptance 1 and 2: three platforms, one person; the existing contact is
// matched, not duplicated; a2h guesses what it can and asks only about the
// rest: no role clue, contradicting clues, external clearance, possible
// duplicates (asked once per pair); the excluded family group is left out.
func TestSetupImport(t *testing.T) {
	home := setupHome(t)
	r := run(t, home, "setup", "import", "--file", candidatesFile, "--dry-run")
	if r.code != ExitDryRun {
		t.Fatalf("dry run: %d %s", r.code, r.stderr)
	}
	assertError(t, run(t, home, "setup", "status"), ExitNotFound, "no_setup")

	var out setupImportOut
	ok(t, home, &out, "setup", "import", "--file", candidatesFile)
	if out.Stats.People != 22 || out.Stats.Merged != 2 || out.Stats.Matched != 1 || out.Stats.Excluded != 1 || out.Stats.Groups != 2 {
		t.Fatalf("stats %+v", out.Stats)
	}
	pl := out.Plan
	if pl.Guessed != 17 || pl.Remaining != 5 || len(pl.Questions) != 4 || len(pl.Open) != 3 || pl.Deferred != 0 {
		t.Fatalf("plan: %+v", pl)
	}
	asked := map[string][]string{}
	for _, q := range pl.Questions {
		asked[q.Name] = q.Ask
		if len(q.Evidence) == 0 || q.Options[len(q.Options)-1] != "skip" || q.Text == "" {
			t.Errorf("question without evidence or skip: %+v", q)
		}
	}
	if strings.Join(asked["Lei Li"], ",") != "role,clearance" || strings.Join(asked["刘洋"], ",") != "role,same_person" || strings.Join(asked["同事12"], ",") != "role" {
		t.Fatalf("asked: %v", asked)
	}
	for _, q := range pl.Questions {
		if q.Name == "同事12" && !strings.Contains(strings.Join(q.Evidence, " "), "矛盾") {
			t.Errorf("conflict without evidence: %v", q.Evidence)
		}
		if q.Name == "Lei Li" && (q.Options[0] != "customer" || len(q.ClearanceOptions) == 0 || q.ClearanceOptions[0] != "public") {
			t.Errorf("Lei Li: options %v, clearance options %v", q.Options, q.ClearanceOptions)
		}
		if q.Name == "刘洋" && !strings.Contains(q.Text, "同一个人") {
			t.Errorf("duplicate not asked: %s", q.Text)
		}
	}
	if _, ok := asked["张伟"]; ok {
		t.Error("an existing contact with a role is asked about")
	}
	// Unanswered candidates are not written, and apply says so.
	r = run(t, home, "setup", "apply", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, "pending_not_written") {
		t.Errorf("apply does not warn about pending candidates: %s", r.stdout)
	}
}

func setupAnswers(t *testing.T) string {
	return writeFile(t, "answers.json", `{"answers":[
 {"id":"cand_0001","role":"manager","familiarity":"familiar","aliases":["王总"]},
 {"id":"cand_0006","role":"peer"},
 {"id":"cand_0014","merge_into":"cand_0006"},
 {"id":"cand_0007","role":"peer","familiarity":"acquaintance"},
 {"id":"cand_0017","skip":true},
 {"id":"cand_0021","group_kind":"chat","key_members":["cand_0001"],"purpose":"支付项目日常同步"}],
 "add":[{"name":"Li Zong","role":"boss","familiarity":"acquaintance","email":"li.zong@example.com"}]}`)
}

// Acceptance 3 and 4: answers in several rounds, status resumes, apply
// writes the guesses marked as such and the answers as confirmed; export
// and apply round-trip; the brief warns about guesses until confirmed.
func TestSetupAnswerApply(t *testing.T) {
	home := setupHome(t)
	ok(t, home, nil, "setup", "import", "--file", candidatesFile)
	// Round one, then an interruption: status says what is left.
	ok(t, home, nil, "setup", "answer", "--id", "cand_0005", "--role", "customer", "--clearance", "public")
	var st setupStatusOut
	ok(t, home, &st, "setup", "status")
	if st.Session.Status != "interviewing" || st.Progress.Confirmed != 1 || st.Progress.Guessed != 17 || st.Plan.Remaining != 4 {
		t.Fatalf("status after one answer: %+v", st)
	}
	for _, q := range st.Plan.Questions {
		if q.ID == "cand_0005" {
			t.Fatal("an answered candidate is asked again")
		}
	}
	ok(t, home, nil, "setup", "answer", "--file", setupAnswers(t))
	assertError(t, run(t, home, "setup", "answer", "--id", "cand_0099", "--role", "peer"), ExitNotFound, "candidate_not_found")
	assertError(t, run(t, home, "setup", "answer", "--id", "cand_0008", "--role", "ceo"), ExitUsage, "invalid_answer")
	assertError(t, run(t, home, "setup", "answer"), ExitUsage, "missing_flag")
	assertError(t, run(t, home, "setup", "answer", "--file", writeFile(t, "a.json", `{"answers":[],"comment":"x"}`)), ExitUsage, "invalid_answers")
	ok(t, home, &st, "setup", "status")
	if st.Progress.Pending != 0 || st.Progress.Merged != 1 || st.Progress.Skipped != 1 {
		t.Fatalf("status after answers: %+v", st.Progress)
	}

	r := run(t, home, "setup", "apply", "--dry-run")
	if r.code != ExitDryRun || run(t, home, "contact", "get", "--id", "c_s0001").code != ExitNotFound {
		t.Fatalf("apply dry run wrote: %d", r.code)
	}
	var a struct {
		Created, Updated []string
		Skipped, Pending int
		PolicyVersion    struct{ Source string } `json:"policy_version"`
	}
	ok(t, home, &a, "setup", "apply")
	if a.PolicyVersion.Source != "setup" || !contains(a.Updated, "c_zhang") || a.Skipped != 1 || a.Pending != 0 {
		t.Fatalf("apply: %+v", a)
	}
	// The same person from three platforms: one contact, every account;
	// answered, so confirmed by the user; their style kept read-only.
	var c setupContactOut
	ok(t, home, &c, "contact", "get", "--id", "c_s0001")
	if c.Name != "王建国" || c.Familiarity != "familiar" || c.Roles[0].Role != "manager" || len(c.Accounts) != 2 || len(c.Identities) != 1 ||
		strings.Join(c.Aliases, ",") != "王总" || !c.ConfirmedByUser || c.StyleObserved == nil || c.StyleObserved.Address != "王总" {
		t.Fatalf("merged contact: %+v", c)
	}
	// 张伟 existed with a role: kept; familiarity guessed and marked.
	c = setupContactOut{}
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	if len(c.Roles) != 1 || c.Familiarity != "acquaintance" || c.ConfirmedByUser || c.Guessed["familiarity"] != "acquaintance" || c.Guessed["role"] != "" || len(c.Evidence) == 0 {
		t.Fatalf("existing contact: %+v", c)
	}
	var list []struct {
		ID, Name        string
		ConfirmedByUser bool `json:"confirmed_by_user"`
	}
	ok(t, home, &list, "contact", "list")
	names, guessed := map[string]int{}, 0
	for _, x := range list {
		names[x.Name]++
		if !x.ConfirmedByUser {
			guessed++
		}
	}
	if names["张伟"] != 1 || names["刘洋"] != 1 || names["王建国"] != 1 || names["Li Zong"] != 1 || names["Sam Rivera"] != 0 || guessed == 0 {
		t.Fatalf("contacts after apply: %v (%d guessed)", names, guessed)
	}
	var g struct {
		Kind    string
		Members []struct {
			Contact string
			Key     bool
		}
		Accounts []struct{ Platform string }
	}
	ok(t, home, &g, "group", "get", "--id", "g_s0021")
	if g.Kind != "chat" || len(g.Accounts) != 1 || len(g.Members) != 4 || g.Members[0].Contact != "c_s0001" || !g.Members[0].Key {
		t.Fatalf("group: %+v", g)
	}
	// The brief warns about guessed values, without blocking.
	var scenarios []struct{ ID string }
	ok(t, home, &scenarios, "scenario", "list")
	var b struct{ Warnings []string }
	ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", scenarios[0].ID)
	if !strings.Contains(strings.Join(b.Warnings, "\n"), "guessed_values: 对张伟的熟悉程度是 setup 推测的") {
		t.Fatalf("brief warnings: %v", b.Warnings)
	}
	// export → apply --prune changes nothing.
	pack := writeFile(t, "export.yaml", run(t, home, "policy", "export").stdout)
	var ap applyOut
	ok(t, home, &ap, "policy", "apply", "--file", pack, "--prune")
	if ap.Changed {
		t.Errorf("export round trip changed: %+v", ap)
	}
	// Applying again creates nothing and keeps the marks.
	ok(t, home, &a, "setup", "apply")
	c = setupContactOut{}
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	if len(a.Created) != 0 || c.ConfirmedByUser {
		t.Errorf("second apply: created %v, c_zhang confirmed %v", a.Created, c.ConfirmedByUser)
	}
	// Confirming the guesses makes them the user's.
	ok(t, home, nil, "setup", "answer", "--id", "cand_0004", "--confirm")
	ok(t, home, nil, "setup", "apply")
	c = setupContactOut{}
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", scenarios[0].ID)
	if !c.ConfirmedByUser || c.Familiarity != "acquaintance" || strings.Contains(strings.Join(b.Warnings, "\n"), "guessed_values") {
		t.Fatalf("after confirm: %+v %v", c, b.Warnings)
	}
	ok(t, home, &st, "setup", "status")
	if st.Session.Status != "applied" || st.Done {
		t.Fatalf("status after apply: %+v", st)
	}
	ok(t, home, &st, "setup", "status", "--wait", "1")
	if !st.TimedOut || st.Done {
		t.Errorf("wait without confirmation: %+v", st)
	}
	if r := run(t, home, "setup", "reset", "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("reset dry run: %d", r.code)
	}
	ok(t, home, nil, "setup", "reset")
	assertError(t, run(t, home, "setup", "status"), ExitNotFound, "no_setup")
	if run(t, home, "contact", "get", "--id", "c_s0001").code != ExitOK {
		t.Error("reset removed written contacts")
	}
}

// Acceptance 6: no message text gets in. A file carrying message text, or
// a hint that quotes a message, is refused without echoing it; nothing of
// it reaches the database or any output.
func TestSetupPrivacy(t *testing.T) {
	home := setupHome(t)
	const marker = "MSGBODY-7f3a-SECRET"
	withMessages := `{"version":1,"sources":["lark"],"people":[{"name":"A","accounts":[{"platform":"lark","field":"open_id","value":"ou_a"}],"messages":[{"text":"` + marker + `"}]}]}`
	e := assertError(t, run(t, home, "setup", "import", "--file", writeFile(t, "m.json", withMessages)), ExitUsage, "invalid_candidates")
	if strings.Contains(e["message"].(string)+e["suggestion"].(string), marker) {
		t.Fatal("error repeats message text")
	}
	longHint := `{"version":1,"sources":["lark"],"people":[{"name":"A","accounts":[{"platform":"lark","field":"open_id","value":"ou_a"}],"hints":["他说：` + marker + strings.Repeat("今天下午三点开会讨论接口的事情", 6) + `"]}]}`
	r := run(t, home, "setup", "import", "--file", writeFile(t, "h.json", longHint))
	if r.code != ExitUsage || strings.Contains(r.stderr, marker) || strings.Contains(r.stdout, marker) {
		t.Fatalf("long hint: %d %s", r.code, r.stderr)
	}
	longPhrase := `{"version":1,"sources":["lark"],"user_style":{"messages":3,"phrases":["` + marker + `今天下午开会"]},"people":[{"name":"A","accounts":[{"platform":"lark","field":"open_id","value":"ou_a"}]}]}`
	r = run(t, home, "setup", "import", "--file", writeFile(t, "s.json", longPhrase))
	if r.code != ExitUsage || strings.Contains(r.stderr, marker) || !strings.Contains(r.stderr, "user_style.phrases[0]") {
		t.Fatalf("long style phrase: %d %s", r.code, r.stderr)
	}
	samples := `{"version":1,"sources":["lark"],"people":[{"name":"A","accounts":[{"platform":"lark","field":"open_id","value":"ou_a"}],"user_style":{"messages":3,"samples":["` + marker + `"]}}]}`
	r = run(t, home, "setup", "import", "--file", writeFile(t, "s2.json", samples))
	if r.code != ExitUsage || strings.Contains(r.stderr, marker) {
		t.Fatalf("style samples: %d %s", r.code, r.stderr)
	}
	// A valid import and the whole flow: the marker is nowhere.
	ok(t, home, nil, "setup", "import", "--file", candidatesFile)
	ok(t, home, nil, "setup", "answer", "--file", setupAnswers(t))
	ok(t, home, nil, "setup", "apply")
	var outputs []string
	for _, args := range [][]string{{"setup", "status"}, {"policy", "export"}, {"contact", "list", "--reveal"}} {
		outputs = append(outputs, run(t, home, args...).stdout)
	}
	db, err := os.ReadFile(filepath.Join(home, "a2h.db"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(db), marker) || strings.Contains(strings.Join(outputs, ""), marker) {
		t.Fatal("message text reached the database or an output")
	}
	// Identifiers are masked in status output.
	if strings.Contains(outputs[0], "ou_example_wang") || strings.Contains(outputs[0], "wang.jianguo@example.com") {
		t.Error("setup status shows identifiers unmasked")
	}
}

func TestSetupSourcesAndSchema(t *testing.T) {
	home := initHome(t)
	var src []struct {
		Platform  string
		FoundCLIs []string `json:"found_clis"`
	}
	ok(t, home, &src, "setup", "sources")
	if len(src) != 3 || src[0].Platform != "lark" || src[0].FoundCLIs == nil {
		t.Fatalf("sources: %+v", src)
	}
	if r := run(t, home, "setup", "schema"); r.code != ExitOK || !strings.Contains(r.stdout, "never message text") {
		t.Fatalf("schema: %s", r.stdout)
	}
	assertError(t, run(t, home, "ui", "--page", "nope"), ExitUsage, "invalid_page")
	// The numbers INSTALL.md promises for the example on a fresh store.
	r := run(t, home, "setup", "import", "--file", candidatesFile, "--dry-run")
	var dr struct{ Details setupImportOut }
	if err := json.Unmarshal([]byte(r.stdout), &dr); err != nil || r.code != ExitDryRun || dr.Details.Stats.People != 22 || dr.Details.Stats.Merged != 2 ||
		dr.Details.Plan.Guessed != 16 || len(dr.Details.Plan.Questions) != 5 {
		t.Fatalf("INSTALL example numbers changed: %d %+v (update INSTALL.md and INSTALL.zh-CN.md)", r.code, dr.Details)
	}
}
