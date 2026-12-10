package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type setupImportOut struct {
	Details *setupImportOut `json:"details"` // dry run
	Session struct{ ID, Status string }
	Stats   struct{ People, Merged, Matched, Excluded, Groups, Kept int }
	Plan    struct {
		Individual []struct {
			ID, Name, Text string
			Options        []string
			Ask            []string
			Suggest        []string
		}
		Batch struct {
			IDs   []string
			Count int
		}
		Groups    []struct{ ID, Name string }
		Open      []string
		Remaining int
	}
}

type setupStatusOut struct {
	Session  struct{ Status string }
	Done     bool
	Progress struct{ Total, Pending, Confirmed, Skipped, Merged int }
	Plan     struct {
		Remaining  int
		Individual []struct{ ID string }
	}
	TimedOut bool `json:"timed_out"`
}

func setupHome(t *testing.T) string {
	t.Helper()
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_zhang", "--name", "张伟", "--role", "peer", "--account", "lark:open_id=ou_example_zhang")
	return home
}

const candidatesFile = "../../examples/setup/candidates.json"

// Acceptance 1 and 2: three platforms, one person; existing contact
// updated, not duplicated; 15 asked one by one, the rest in a batch,
// groups apart; the excluded family group never imported.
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
	if len(out.Plan.Individual) != 15 || out.Plan.Batch.Count != 5 || len(out.Plan.Groups) != 2 || len(out.Plan.Open) != 3 {
		t.Fatalf("plan: %d individual, %d batch, %d groups", len(out.Plan.Individual), out.Plan.Batch.Count, len(out.Plan.Groups))
	}
	first := out.Plan.Individual[0]
	if first.Name != "王建国" || !strings.Contains(first.Text, "email/lark/slack") || first.Options[0] != "manager" || first.Options[len(first.Options)-1] != "skip" {
		t.Fatalf("first question: %+v", first)
	}
	// Same name in a shared group: a suggestion, not a merge.
	suggested := false
	for _, q := range out.Plan.Individual {
		if q.Name == "刘洋" && len(q.Suggest) == 1 {
			suggested = true
		}
	}
	if !suggested {
		t.Error("刘洋 on Lark and Slack should be suggested as the same person")
	}
	for _, g := range out.Plan.Groups {
		if g.Name == "家人群" {
			t.Error("excluded group imported")
		}
	}
}

func setupAnswers(t *testing.T) string {
	return writeFile(t, "answers.json", `{"answers":[
 {"id":"cand_0001","role":"manager","familiarity":"familiar","aliases":["王总"]},
 {"id":"cand_0002","role":"peer","familiarity":"close"},
 {"id":"cand_0004","role":"cross_team"},
 {"id":"cand_0005","role":"customer","clearance":"public"},
 {"id":"cand_0006","skip":true},
 {"id":"cand_0021","group_kind":"chat","key_members":["cand_0001"],"purpose":"支付项目日常同步"}],
 "batch":{"ids":["cand_0016","cand_0017"],"role":"peer","familiarity":"acquaintance"},
 "add":[{"name":"Li Zong","role":"boss","familiarity":"acquaintance","email":"li.zong@example.com"}]}`)
}

// Acceptance 3 and 4: answers in several rounds, status resumes, apply
// writes only confirmed answers; export and apply round-trip.
func TestSetupAnswerApply(t *testing.T) {
	home := setupHome(t)
	ok(t, home, nil, "setup", "import", "--file", candidatesFile)
	// Round one, then an interruption: status says what is left.
	ok(t, home, nil, "setup", "answer", "--id", "cand_0003", "--role", "report", "--familiarity", "familiar")
	var st setupStatusOut
	ok(t, home, &st, "setup", "status")
	if st.Session.Status != "interviewing" || st.Progress.Confirmed != 1 || st.Plan.Individual[0].ID != "cand_0001" || st.Plan.Remaining != 21 {
		t.Fatalf("status after one answer: %+v", st)
	}
	for _, ind := range st.Plan.Individual {
		if ind.ID == "cand_0003" {
			t.Fatal("an answered candidate is asked again")
		}
	}
	ok(t, home, nil, "setup", "answer", "--file", setupAnswers(t))
	assertError(t, run(t, home, "setup", "answer", "--id", "cand_0099", "--role", "peer"), ExitNotFound, "candidate_not_found")
	assertError(t, run(t, home, "setup", "answer", "--id", "cand_0007", "--role", "ceo"), ExitUsage, "invalid_answer")
	assertError(t, run(t, home, "setup", "answer"), ExitUsage, "missing_flag")
	assertError(t, run(t, home, "setup", "answer", "--file", writeFile(t, "a.json", `{"answers":[],"comment":"x"}`)), ExitUsage, "invalid_answers")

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
	if a.PolicyVersion.Source != "setup" || strings.Join(a.Updated, ",") != "c_zhang" || a.Skipped != 1 || a.Pending == 0 {
		t.Fatalf("apply: %+v", a)
	}
	// The same person from three platforms: one contact, every account.
	var c struct {
		Name, Familiarity string
		Aliases           []string
		Roles             []struct{ Role string }
		Accounts          []struct{ Platform string }
		Identities        []struct{ Kind string }
	}
	ok(t, home, &c, "contact", "get", "--id", "c_s0001")
	if c.Name != "王建国" || c.Familiarity != "familiar" || c.Roles[0].Role != "manager" || len(c.Accounts) != 2 || len(c.Identities) != 1 || strings.Join(c.Aliases, ",") != "王总" {
		t.Fatalf("merged contact: %+v", c)
	}
	// Only answered values are written: 张伟 was asked about role only.
	c.Familiarity = ""
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	if c.Familiarity != "" {
		t.Errorf("a guess was written: familiarity %q", c.Familiarity)
	}
	var list []struct{ ID, Name string }
	ok(t, home, &list, "contact", "list")
	names := map[string]int{}
	for _, x := range list {
		names[x.Name]++
	}
	if names["张伟"] != 1 || names["刘洋"] != 0 || names["王建国"] != 1 || names["Li Zong"] != 1 {
		t.Fatalf("contacts after apply: %v", names)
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
	if g.Kind != "chat" || len(g.Accounts) != 1 || len(g.Members) != 3 || g.Members[0].Contact != "c_s0001" || !g.Members[0].Key {
		t.Fatalf("group: %+v", g)
	}
	// export → apply --prune changes nothing.
	pack := writeFile(t, "export.yaml", run(t, home, "policy", "export").stdout)
	var ap applyOut
	ok(t, home, &ap, "policy", "apply", "--file", pack, "--prune")
	if ap.Changed {
		t.Errorf("export round trip changed: %+v", ap)
	}
	// Applying again changes nothing either.
	ok(t, home, &a, "setup", "apply")
	if len(a.Created) != 0 {
		t.Errorf("second apply created %v", a.Created)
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
}
