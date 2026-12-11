package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// testdata/v0.6.0/a2h.db was written by a2h built from the v0.6.0 tag
// (schema 15, policy format 4; synthetic data):
//
//	a2h init --lang zh
//	a2h contact add --id c_zhang --name 张总 --role boss --familiarity familiar
//	a2h contact add --id c_li --name 李工 --role peer --familiarity acquaintance --tag 加急
//	a2h contact add --id c_wang --name 王五 --role customer --familiarity stranger
//	a2h contact add --id c_zhao --name 赵六 --role report --familiarity close
//	a2h sensitivity add --defaults
//	a2h rule add --scope tag:加急 --kind should --text "一个工作日内回复" --id urgent_reply
//	a2h rule add --scope global --kind should --text "数字用阿拉伯数字" --id my_numbers
//	a2h rule remove --id concise
//	a2h rule off --id conclusion_first --for c_zhao
//	a2h policy apply --file tagoff.yaml   # tags: [{name: 加急, disable_rules: [no_commitment]}]
//	a2h knob set --scope contact:c_wang --set emoji=none
//	a2h group add --id g_pay --name 支付项目群 --kind chat
//	a2h group member add --id g_pay --contact c_li --key
//	a2h group member add --id g_pay --contact c_zhang
//
// testdata/v0.6.0/expected.json is what that a2h answered, on a copy of
// the database, for contact rules of every contact and draft check of
// every draft in drafts.json to every contact and the chat, without a
// scenario and in status_update and bad_news.

type upgradeSnapshot struct {
	Rules  map[string]upgradeRules `json:"rules"`
	Checks map[string]upgradeCheck `json:"checks"`
}

type upgradeRules struct {
	Rules [][2]string    `json:"rules"`
	Knobs map[string]any `json:"knobs"`
}

type upgradeCheck struct {
	Exit    int      `json:"exit"`
	Verdict string   `json:"verdict"`
	Failed  []string `json:"failed"`
	Judge   []string `json:"judge"`
	Gate    string   `json:"gate"`
	Reasons []string `json:"reasons"`
}

// Moving work habits into pack work (v0.7) changes nothing for anyone the
// user already writes to: every rule's status, every setting's value and
// every draft check's verdict, failed checks, judged items and approvals
// are what v0.6.0 answered.
func TestUpgradeFromV060KeepsEveryVerdict(t *testing.T) {
	home := upgradedHome(t, "v0.6.0")
	var want upgradeSnapshot
	raw, err := os.ReadFile(filepath.Join("testdata", "v0.6.0", "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	var drafts map[string]string
	raw, _ = os.ReadFile(filepath.Join("testdata", "v0.6.0", "drafts.json"))
	if err := json.Unmarshal(raw, &drafts); err != nil {
		t.Fatal(err)
	}
	got := upgradeSnapshot{Rules: map[string]upgradeRules{}, Checks: map[string]upgradeCheck{}}
	for _, c := range []string{"c_zhang", "c_li", "c_wang", "c_zhao"} {
		var pr struct {
			Rules []struct {
				Rule   struct{ ID string }
				Status string
			}
			Knobs []struct {
				Path  string
				Value any
			}
		}
		ok(t, home, &pr, "contact", "rules", "--id", c)
		ur := upgradeRules{Knobs: map[string]any{}}
		for _, r := range pr.Rules {
			ur.Rules = append(ur.Rules, [2]string{r.Rule.ID, r.Status})
		}
		sort.Slice(ur.Rules, func(i, j int) bool {
			return ur.Rules[i][0] < ur.Rules[j][0] || ur.Rules[i][0] == ur.Rules[j][0] && ur.Rules[i][1] < ur.Rules[j][1]
		})
		for _, k := range pr.Knobs {
			ur.Knobs[k.Path] = k.Value
		}
		got.Rules[c] = ur
	}
	for _, to := range []string{"c_zhang", "c_li", "c_wang", "c_zhao", "g_pay"} {
		for _, sc := range []string{"", "status_update", "bad_news"} {
			for name, text := range drafts {
				body, _ := json.Marshal(map[string]string{"text": text})
				args := []string{"draft", "check", "--to", to, "--file", writeFile(t, "d.json", string(body))}
				if sc != "" {
					args = append(args, "--scenario", sc)
				}
				r := run(t, home, args...)
				var o struct {
					Verdict string
					Checks  []struct {
						RuleID   string `json:"rule_id"`
						Pass     bool
						Strength string
					}
					Judge []struct {
						RuleID string `json:"rule_id"`
					}
					Gate struct {
						Approval string
						Reasons  []struct {
							RuleID string `json:"rule_id"`
						}
					}
				}
				if err := json.Unmarshal([]byte(r.stdout), &o); err != nil {
					t.Fatalf("%s %s %s: %d %s", to, sc, name, r.code, r.stderr)
				}
				uc := upgradeCheck{Exit: r.code, Verdict: o.Verdict, Gate: o.Gate.Approval, Failed: []string{}, Judge: []string{}, Reasons: []string{}}
				for _, c := range o.Checks {
					if !c.Pass && c.Strength != "hint" {
						uc.Failed = append(uc.Failed, c.RuleID)
					}
				}
				for _, j := range o.Judge {
					uc.Judge = append(uc.Judge, j.RuleID)
				}
				for _, g := range o.Gate.Reasons {
					uc.Reasons = append(uc.Reasons, g.RuleID)
				}
				sort.Strings(uc.Failed)
				sort.Strings(uc.Judge)
				sort.Strings(uc.Reasons)
				got.Checks[to+"|"+sc+"|"+name] = uc
			}
		}
	}
	if len(got.Checks) != len(want.Checks) || len(got.Checks) != 105 {
		t.Fatalf("%d checks, want %d", len(got.Checks), len(want.Checks))
	}
	for k, w := range want.Rules {
		if g := got.Rules[k]; !reflect.DeepEqual(normalizeJSON(t, g), normalizeJSON(t, w)) {
			t.Errorf("contact rules %s changed:\n got: %+v\nwant: %+v", k, g, w)
		}
	}
	// The built-in scenario rules (bad_news_early, ...) were removed in v0.11
	// with the scenarios; everything else must be exactly as before.
	retired := map[string]bool{"bad_news_early": true, "follow_up_reference": true, "push_back_alternative": true, "apologize_no_excuses": true}
	drop := func(ids []string) []string {
		out := []string{}
		for _, id := range ids {
			if !retired[id] {
				out = append(out, id)
			}
		}
		return out
	}
	for k, w := range want.Checks {
		w.Failed, w.Judge, w.Reasons = drop(w.Failed), drop(w.Judge), drop(w.Reasons)
		if g := got.Checks[k]; !reflect.DeepEqual(g, w) {
			t.Errorf("draft check %s changed:\n got: %+v\nwant: %+v", k, g, w)
		}
	}

	// The work habits moved into pack work; the user's own global rule
	// stayed, the removed default stayed removed.
	var global, work []struct{ ID string }
	ok(t, home, &global, "rule", "list", "--scope", "global")
	ok(t, home, &work, "rule", "list", "--scope", "pack:work")
	ids := func(rs []struct{ ID string }) map[string]bool {
		out := map[string]bool{}
		for _, r := range rs {
			out[r.ID] = true
		}
		return out
	}
	g, w := ids(global), ids(work)
	if !g["my_numbers"] || g["conclusion_first"] || !w["conclusion_first"] || w["concise"] || g["concise"] || len(w) != 7 {
		t.Fatalf("after upgrade: global %v, pack work %v", g, w)
	}
	// Opening again changes nothing.
	db := filepath.Join(home, "a2h.db")
	before := sqlValue(t, db, "SELECT count(*) FROM policy_versions")
	ok(t, home, nil, "rule", "list")
	if after := sqlValue(t, db, "SELECT count(*) FROM policy_versions"); after != before {
		t.Fatalf("reopening wrote a policy version: %s -> %s", before, after)
	}
	if src := sqlValue(t, db, "SELECT source FROM policy_versions ORDER BY id DESC LIMIT 1"); src != "migration" {
		t.Fatalf("last policy version source %q", src)
	}
}

func normalizeJSON(t *testing.T, v any) any {
	t.Helper()
	raw, _ := json.Marshal(v)
	var out any
	json.Unmarshal(raw, &out)
	return out
}
