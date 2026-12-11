package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

type ackOut struct {
	Verdict  string
	Scenario *struct{ ID string }
	AckOnly  bool `json:"ack_only"`
	Warnings []string
	CheckID  string `json:"check_id"`
	Next     string
}

func TestDraftCheckWithoutScenario(t *testing.T) {
	home := groupHome(t)
	check := func(to, text string) (ackOut, int) {
		r := run(t, home, "draft", "check", "--to", to, "--file", writeFile(t, "r.json", `{"text": "`+text+`"}`))
		var o ackOut
		if r.stdout == "" {
			t.Fatalf("no output: %d %s", r.code, r.stderr)
		}
		decodeInto(t, r.stdout, &o)
		return o, r.code
	}
	o, code := check("c_zhang", "好的张总")
	if code != ExitUnjudged || o.Scenario != nil || !o.AckOnly || o.CheckID == "" || len(o.Warnings) != 0 {
		t.Fatalf("ack without scenario: %d %+v", code, o)
	}
	if strings.Contains(o.Next, "--scenario") {
		t.Errorf("next names a scenario: %s", o.Next)
	}
	// Agreeing to something with a date is not a bare acknowledgement.
	o, _ = check("c_li", "好的，周五给你")
	if o.AckOnly {
		t.Errorf("好的，周五给你 counted as ack_only")
	}
	// General and personal rules still apply: a promise is blocked.
	o, code = check("c_zhang", "好的，保证周五完成")
	if code != ExitBlocked || o.AckOnly {
		t.Errorf("promise without scenario: %d %+v", code, o)
	}
	// An older agent's --scenario is ignored: the same verdict, scenario
	// still null, and the warning scenario_ignored.
	plain, plainCode := check("c_li", "收到，谢谢")
	r := run(t, home, "draft", "check", "--to", "c_li", "--scenario", "ask_info", "--file", writeFile(t, "r.json", `{"text": "收到，谢谢"}`))
	var w ackOut
	decodeInto(t, r.stdout, &w)
	if r.code != plainCode || w.Verdict != plain.Verdict || w.Scenario != nil || !w.AckOnly || len(w.Warnings) != 1 || !strings.HasPrefix(w.Warnings[0], "scenario_ignored") {
		t.Errorf("with scenario: %d %+v", r.code, w)
	}
	// The check record logs without a scenario.
	var logged logOut
	ok(t, home, &logged, "message", "log", "add", "--check-id", o.CheckID, "--to", "c_zhang", "--text", "好的，保证周五完成", "--status", "sent", "--method", "api")
	if logged.Message.Scenario != "" {
		t.Errorf("logged scenario %q", logged.Message.Scenario)
	}
}

func TestAcknowledgementsFromPolicy(t *testing.T) {
	home := groupHome(t)
	pack := writeFile(t, "acks.yaml", "version: 3\nlocales:\n  zh-CN:\n    description: 中文职场的表达习惯\n    acknowledgements: [收到]\n")
	ok(t, home, nil, "policy", "apply", "--file", pack)
	var o ackOut
	r := run(t, home, "draft", "check", "--to", "c_li", "--file", writeFile(t, "r.json", `{"text": "好的"}`))
	decodeInto(t, r.stdout, &o)
	if o.AckOnly {
		t.Errorf("the policy list replaces the defaults: %+v", o)
	}
	r = run(t, home, "draft", "check", "--to", "c_li", "--file", writeFile(t, "r.json", `{"text": "收到"}`))
	decodeInto(t, r.stdout, &o)
	if !o.AckOnly {
		t.Errorf("policy word: %+v", o)
	}
	if !strings.Contains(run(t, home, "policy", "export").stdout, "acknowledgements:") {
		t.Error("export lost acknowledgements")
	}
}

func decodeInto(t *testing.T, s string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(s), v); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, s)
	}
}
