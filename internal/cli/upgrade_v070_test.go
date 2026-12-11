package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// testdata/v0.7.0/a2h.db was written by a2h built from the v0.7.0 tag
// (schema 17, policy format 5; synthetic data):
//
//	a2h init --lang zh
//	a2h contact add --id c_li --name 李工 --role peer --familiarity acquaintance
//	a2h contact add --id c_zhang --name 张总 --role boss --familiarity familiar
//	a2h group add --id g_tw --name 公司推特 --kind public --platform twitter --audience-note "关注我们产品的开发者"
//	a2h group add --id g_xhs --name 公司小红书 --kind public --platform xiaohongshu --audience-note "潜在用户"
//	a2h channel update --id wechat_official --title-max-chars 30
//	a2h channel add --id mastodon --name Mastodon --max-chars 500 --public
//	a2h group add --id g_md --name 长毛象 --kind public --platform mastodon --audience-note "开源社区"
//	a2h rule add --scope channel:lark --kind should --text "飞书消息先写一句结论" --id lark_first_line
//	a2h knob set --scope channel:slack --set emoji=none
//
// testdata/v0.7.0/expected.json is what that a2h answered, on a copy of
// the database, for draft check of every draft in drafts.json and brief get
// for each target: the public places, 李工 on lark, slack, wechat_official
// and twitter, and 张总 (status_update for people).

type v070Check struct {
	Exit    int      `json:"exit"`
	Verdict string   `json:"verdict"`
	Failed  []string `json:"failed"` // failed check types
	Judge   []string `json:"judge"`
	Gate    string   `json:"gate"`
}

type v070Brief struct {
	Emoji    any      `json:"emoji"`
	MaxChars int      `json:"max_chars"`
	Should   []string `json:"should"`
}

var v070Targets = [][2]string{{"g_tw", ""}, {"g_xhs", ""}, {"g_md", ""}, {"c_li", ""}, {"c_li", "lark"}, {"c_li", "slack"},
	{"c_li", "wechat_official"}, {"c_li", "twitter"}, {"c_zhang", ""}}

// Platforms stop being configuration (v0.8): the preset platform nobody
// used or changed goes, every other limit becomes a must rule on
// platform:<name>, and every verdict, setting and rule stays what v0.7.0
// answered.
func TestUpgradeFromV070KeepsEveryVerdict(t *testing.T) {
	home := upgradedHome(t, "v0.7.0")
	var want struct {
		Checks map[string]v070Check `json:"checks"`
		Briefs map[string]v070Brief `json:"briefs"`
	}
	raw, err := os.ReadFile(filepath.Join("testdata", "v0.7.0", "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	var drafts map[string]map[string]string
	raw, _ = os.ReadFile(filepath.Join("testdata", "v0.7.0", "drafts.json"))
	if err := json.Unmarshal(raw, &drafts); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, tg := range v070Targets {
		to, ch := tg[0], tg[1]
		extra := []string{}
		if ch != "" {
			extra = append(extra, "--channel", ch)
		}
		if !strings.HasPrefix(to, "g_") {
			extra = append(extra, "--scenario", "status_update")
		}
		for name, d := range drafts {
			body, _ := json.Marshal(d)
			r := run(t, home, append([]string{"draft", "check", "--to", to, "--file", writeFile(t, "d.json", string(body))}, extra...)...)
			var o struct {
				Verdict string
				Checks  []struct {
					Type     string
					Pass     bool
					Strength string
				}
				Judge []struct {
					RuleID string `json:"rule_id"`
				}
				Gate struct{ Approval string }
			}
			if err := json.Unmarshal([]byte(r.stdout), &o); err != nil {
				t.Fatalf("%s %s %s: %d %s", to, ch, name, r.code, r.stderr)
			}
			got := v070Check{Exit: r.code, Verdict: o.Verdict, Gate: o.Gate.Approval, Failed: []string{}, Judge: []string{}}
			for _, c := range o.Checks {
				if !c.Pass && c.Strength != "hint" {
					got.Failed = append(got.Failed, c.Type)
				}
			}
			for _, j := range o.Judge {
				got.Judge = append(got.Judge, j.RuleID)
			}
			sort.Strings(got.Failed)
			sort.Strings(got.Judge)
			key := to + "|" + ch + "|" + name
			if w, ok := want.Checks[key]; !ok || !reflect.DeepEqual(got, w) {
				t.Errorf("draft check %s changed:\n got: %+v\nwant: %+v", key, got, w)
			}
			n++
		}
		var b struct {
			Knobs  map[string]struct{ Value any }
			Format struct {
				MaxChars int `json:"max_chars"`
			}
			Should []struct {
				RuleID string `json:"rule_id"`
			}
		}
		ok(t, home, &b, append([]string{"brief", "get", "--to", to}, extra...)...)
		got := v070Brief{Emoji: b.Knobs["emoji"].Value, MaxChars: b.Format.MaxChars, Should: []string{}}
		for _, s := range b.Should {
			got.Should = append(got.Should, s.RuleID)
		}
		sort.Strings(got.Should)
		if w := want.Briefs[to+"|"+ch]; !reflect.DeepEqual(normalizeJSON(t, got), normalizeJSON(t, w)) {
			t.Errorf("brief %s|%s changed:\n got: %+v\nwant: %+v", to, ch, got, w)
		}
	}
	if n != len(want.Checks) || n != 45 {
		t.Fatalf("%d checks, want %d", n, len(want.Checks))
	}

	// The limits are rules now; the untouched, unused preset is gone.
	var rules []struct {
		ID, Scope, Statement string
		Kind                 string
	}
	ok(t, home, &rules, "rule", "list")
	byID := map[string]string{}
	for _, r := range rules {
		byID[r.ID] = r.Scope + " " + r.Kind + " " + r.Statement
	}
	for id, w := range map[string]string{
		"twitter_max_chars":               "platform:twitter must 正文不超过 280 字",
		"xiaohongshu_max_chars":           "platform:xiaohongshu must 正文不超过 1000 字",
		"xiaohongshu_title_max_chars":     "platform:xiaohongshu must 标题不超过 20 字",
		"wechat_official_title_max_chars": "platform:wechat_official must 标题不超过 30 字",
		"mastodon_max_chars":              "platform:mastodon must 正文不超过 500 字",
		"lark_first_line":                 "platform:lark should 飞书消息先写一句结论",
	} {
		if byID[id] != w {
			t.Errorf("rule %s = %q, want %q", id, byID[id], w)
		}
	}
	for id, r := range byID {
		if strings.Contains(r, "wechat_moments") {
			t.Errorf("the unused preset wechat_moments left rule %s", id)
		}
	}
	export := run(t, home, "policy", "export").stdout
	if strings.Contains(export, "channels:") || strings.Contains(export, "wechat_moments") || !strings.Contains(export, "platforms:") || !strings.Contains(export, "name: slack") {
		t.Errorf("export:\n%s", export)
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
