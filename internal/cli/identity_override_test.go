package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

type overrideBrief struct {
	Format struct {
		Identity           string
		Footer             string
		IdentityFrom       string `json:"identity_from"`
		IdentityConfigured *struct {
			Mode, From string
		} `json:"identity_configured"`
		Template     *struct{ ID string }
		TemplateNote string `json:"template_note"`
	}
	Voice *struct{ Address string }
	Must  []struct {
		RuleID string `json:"rule_id"`
	}
	Should []struct {
		RuleID string `json:"rule_id"`
	}
	Gate struct {
		Reasons []struct {
			RuleID string `json:"rule_id"`
		}
	}
	Warnings  []string
	BriefEtag string `json:"brief_etag"`
}

func (b overrideBrief) hasRule(id string) bool {
	for _, r := range append(b.Must, b.Should...) {
		if r.RuleID == id {
			return true
		}
	}
	return false
}

type overrideCheck struct {
	Verdict          string
	CheckID          string `json:"check_id"`
	IdentityOverride *struct {
		Mode, Configured, Said, Via string
		ConfiguredFrom              string `json:"configured_from"`
	} `json:"identity_override"`
	Gate struct {
		Approval string
		Reasons  []struct {
			RuleID string `json:"rule_id"`
		}
	}
	Warnings []string
}

func overrideCheckRun(t *testing.T, home, text string, args ...string) (overrideCheck, result) {
	t.Helper()
	r := run(t, home, append([]string{"draft", "check", "--file", writeFile(t, "d.json", `{"text": "`+text+`"}`)}, args...)...)
	var d overrideCheck
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil {
		t.Fatalf("draft check: %d %s %s", r.code, r.stdout, r.stderr)
	}
	return d, r
}

// A signature asked for one message: agent → as_user needs the user's
// words and then ghostwrites in full; as_user_direct is never asked for.
func TestIdentityOverrideToAsUser(t *testing.T) {
	home := ghostHome(t)
	ok(t, home, nil, "knob", "set", "--scope", "contact:c_wang", "--set", "format.template=weekly_report")
	var plain overrideBrief
	ok(t, home, &plain, "brief", "get", "--to", "c_wang")
	if plain.Format.Identity != "agent" || plain.Format.IdentityFrom != "" || plain.Format.IdentityConfigured != nil || plain.Format.Template == nil {
		t.Fatalf("without a request: %+v", plain.Format)
	}

	assertError(t, run(t, home, "brief", "get", "--to", "c_wang", "--identity", "as_user"), ExitUsage, "said_required")
	assertError(t, run(t, home, "brief", "get", "--to", "c_wang", "--identity", "as_user_direct", "--said", "直接发"), ExitUsage, "identity_override_limit")
	assertError(t, run(t, home, "brief", "get", "--to", "c_wang", "--identity", "boss"), ExitUsage, "invalid_identity")

	said := []string{"--identity", "as_user", "--said", "这条用我的口吻发"}
	var b overrideBrief
	ok(t, home, &b, append([]string{"brief", "get", "--to", "c_wang"}, said...)...)
	f := b.Format
	if f.Identity != "as_user" || f.IdentityFrom != "request" || f.IdentityConfigured == nil || f.IdentityConfigured.Mode != "agent" || f.Footer != "" {
		t.Fatalf("as_user brief: %+v", f)
	}
	if b.Voice == nil || b.Voice.Address != "王总" || f.Template != nil || f.TemplateNote == "" {
		t.Fatalf("voice or template: %+v %+v", b.Voice, f)
	}
	if !b.hasRule("as_user_sounds_like_you") || plain.hasRule("as_user_sounds_like_you") {
		t.Fatalf("ghostwriting rules: %+v", b.Must)
	}
	if !strings.Contains(strings.Join(b.Warnings, "\n"), "identity_override") || b.BriefEtag == plain.BriefEtag {
		t.Fatalf("warnings or etag: %v %s", b.Warnings, b.BriefEtag)
	}
	g := run(t, home, append([]string{"brief", "get", "--to", "c_wang", "--plain"}, said...)...)
	if g.code != ExitOK || !strings.Contains(g.stdout, "这次按你指定的方式：代笔（原本是由 agent 署名）") {
		t.Fatalf("plain: %s %s", g.stdout, g.stderr)
	}

	// The check: needs the words too, keeps the request, risky text still
	// goes to the user first.
	assertError(t, run(t, home, "draft", "check", "--file", writeFile(t, "d0.json", `{"text": "王总，好的"}`), "--to", "c_wang", "--identity", "as_user"), ExitUsage, "said_required")
	d, r := overrideCheckRun(t, home, "王总，报价我晚点发您", append([]string{"--to", "c_wang", "--brief", b.BriefEtag}, said...)...)
	o := d.IdentityOverride
	if o == nil || o.Mode != "as_user" || o.Configured != "agent" || o.ConfiguredFrom != "default" || o.Said != "这条用我的口吻发" || o.Via != "cli" {
		t.Fatalf("override: %s", r.stdout)
	}
	if d.Gate.Approval != "required" || strings.Contains(r.stdout, "brief_stale") {
		t.Fatalf("risk or stale: %s", r.stdout)
	}

	// The approval's re-check of an edited text keeps the request.
	var a struct{ ID string }
	ok(t, home, &a, "approval", "request", "--check-id", d.CheckID)
	// The approval says the draft was asked for in the user's voice.
	var av struct {
		IdentityOverride *struct{ Mode, Configured, Via string } `json:"identity_override"`
	}
	ok(t, home, &av, "approval", "get", "--id", a.ID)
	if av.IdentityOverride == nil || av.IdentityOverride.Mode != "as_user" || av.IdentityOverride.Configured != "agent" || av.IdentityOverride.Via != "cli" {
		t.Fatalf("approval view lost the override: %+v", av.IdentityOverride)
	}
	var ap struct {
		FinalCheckID string `json:"final_check_id"`
	}
	ok(t, home, &ap, "approval", "approve", "--id", a.ID, "--text-file", writeFile(t, "e.txt", "王总，报价明天发您"), "--by", "我")
	var rd struct{ Identity, Footer string }
	ok(t, home, &rd, "draft", "render", "--check-id", ap.FinalCheckID)
	if rd.Identity != "as_user" || rd.Footer != "" {
		t.Fatalf("re-checked edit lost the request: %+v", rd)
	}

	// The log inherits it; a different identity is pointed out.
	var lr struct {
		Message struct {
			Identity         string
			IdentityOverride *struct{ Mode string } `json:"identity_override"`
		}
		Warnings []string
	}
	ok(t, home, &lr, "message", "log", "add", "--to", "c_wang", "--check-id", ap.FinalCheckID, "--method", "human", "--status", "sent", "--text", "王总，报价明天发您", "--approved-by", "我")
	if lr.Message.Identity != "as_user" || lr.Message.IdentityOverride == nil || lr.Message.IdentityOverride.Mode != "as_user" {
		t.Fatalf("log: %+v", lr)
	}
	ok(t, home, &lr, "message", "log", "add", "--to", "c_wang", "--check-id", ap.FinalCheckID, "--method", "human", "--status", "sent", "--text", "王总，报价明天发您", "--approved-by", "我", "--identity", "agent")
	if !strings.Contains(strings.Join(lr.Warnings, "\n"), "identity_differs_from_check") {
		t.Fatalf("no identity warning: %v", lr.Warnings)
	}
	var list []struct {
		IdentityOverride *struct{ Said string } `json:"identity_override"`
	}
	ok(t, home, &list, "message", "log", "list")
	if len(list) == 0 || list[0].IdentityOverride == nil || list[0].IdentityOverride.Said != "这条用我的口吻发" {
		t.Fatalf("log list: %+v", list)
	}

	// The digest lists it in words.
	var dg struct {
		IdentityOverrides []struct{ Mode, Configured, Said, Summary string } `json:"identity_overrides"`
		Text              string
	}
	ok(t, home, &dg, "digest")
	if len(dg.IdentityOverrides) != 2 || dg.IdentityOverrides[0].Configured != "agent" || !strings.Contains(dg.Text, "王建国") || !strings.Contains(dg.Text, "临时改了署名：代笔（原本是由 agent 署名）") || !strings.Contains(dg.Text, "这条用我的口吻发") {
		t.Fatalf("digest: %+v", dg)
	}
}

// as_user → agent needs no words; the footer and formats come back.
// Already ghostwritten: as_user needs no words either.
func TestIdentityOverrideToAgent(t *testing.T) {
	home := ghostHome(t)
	enableAsUser(t, home, "c_wang")
	ok(t, home, nil, "knob", "set", "--scope", "contact:c_wang", "--set", "format.template=weekly_report")
	var b overrideBrief
	ok(t, home, &b, "brief", "get", "--to", "c_wang", "--identity", "agent")
	if b.Format.Identity != "agent" || b.Format.Footer == "" || b.Format.Template == nil || b.Format.IdentityConfigured == nil || b.Format.IdentityConfigured.Mode != "as_user" || b.Format.IdentityConfigured.From != "contact:c_wang" {
		t.Fatalf("agent brief: %+v", b.Format)
	}
	if b.Voice != nil || b.hasRule("as_user_sounds_like_you") {
		t.Fatalf("still ghostwriting: %+v", b)
	}
	d, r := overrideCheckRun(t, home, "王总，好的", "--to", "c_wang", "--identity", "agent")
	if d.IdentityOverride == nil || d.IdentityOverride.Said != "" || d.IdentityOverride.Configured != "as_user" {
		t.Fatalf("agent check: %s %s", r.stdout, r.stderr)
	}
	ok(t, home, &b, "brief", "get", "--to", "c_wang", "--identity", "as_user")
	if b.Format.Identity != "as_user" {
		t.Fatalf("as_user again without words: %+v", b.Format)
	}
	// as_user_direct turns into as_user: the user sees important ones again.
	setIdentity(t, home, "c_wang", "as_user_direct")
	d, _ = overrideCheckRun(t, home, "王总，周五一定上线", "--to", "c_wang", "--identity", "as_user")
	if d.Gate.Approval != "required" {
		t.Fatalf("direct → as_user must ask the user: %+v", d.Gate)
	}
}

// External people keep their warning; mixed recipients follow the request.
func TestIdentityOverrideExternalAndMixed(t *testing.T) {
	home := ghostHome(t)
	said := []string{"--identity", "as_user", "--said", "这条你用我的名义回"}
	var b overrideBrief
	ok(t, home, &b, append([]string{"brief", "get", "--to", "c_cust"}, said...)...)
	w := strings.Join(b.Warnings, "\n")
	if b.Format.Identity != "as_user" || !strings.Contains(w, "as_user_external: c_cust") || strings.Contains(w, "as_user_blocked_external") {
		t.Fatalf("external: %+v %v", b.Format, b.Warnings)
	}
	enableAsUser(t, home, "c_wang")
	ok(t, home, &b, append([]string{"brief", "get", "--to", "c_wang,c_li"}, said...)...)
	w = strings.Join(b.Warnings, "\n")
	if b.Format.Identity != "as_user" || strings.Contains(w, "as_user_mixed") || !strings.Contains(w, "identity_override") {
		t.Fatalf("mixed as_user: %+v %v", b.Format, b.Warnings)
	}
	ok(t, home, &b, "brief", "get", "--to", "c_wang,c_li", "--identity", "agent")
	if b.Format.Identity != "agent" || strings.Contains(strings.Join(b.Warnings, "\n"), "as_user_mixed") {
		t.Fatalf("mixed agent: %+v %v", b.Format, b.Warnings)
	}
}

// The approval page shows why: the reasons the check found in the text
// (money here), not only those of the brief; also for a message switched to
// as_user for itself. --via web is the page's own and not for agents.
func TestApprovalShowsTheCheckReasons(t *testing.T) {
	home := ghostHome(t)
	enableAsUser(t, home, "c_wang")
	reasons := func(checkID string) string {
		var a struct{ ID string }
		ok(t, home, &a, "approval", "request", "--check-id", checkID)
		var v struct {
			Reasons []struct {
				RuleID string `json:"rule_id"`
				Text   string
			}
		}
		ok(t, home, &v, "approval", "get", "--id", a.ID)
		var out []string
		for _, r := range v.Reasons {
			out = append(out, r.RuleID+":"+r.Text)
		}
		return strings.Join(out, "\n")
	}
	d, r := overrideCheckRun(t, home, "王总，报价我晚点发您", "--to", "c_wang")
	if d.Gate.Approval != "required" {
		t.Fatalf("not gated: %s", r.stdout)
	}
	if got := reasons(d.CheckID); !strings.Contains(got, "as_user_high_risk:") || !strings.Contains(got, "钱") {
		t.Fatalf("configured as_user: %s", got)
	}
	d, r = overrideCheckRun(t, home, "李工，上线要延期一周", "--to", "c_li", "--identity", "as_user", "--said", "这条用我的口吻发")
	if d.Gate.Approval != "required" {
		t.Fatalf("not gated: %s", r.stdout)
	}
	if got := reasons(d.CheckID); !strings.Contains(got, "坏消息") {
		t.Fatalf("requested as_user: %q", got)
	}
	assertError(t, run(t, home, "brief", "get", "--to", "c_li", "--identity", "as_user", "--via", "web"), ExitUsage, "invalid_flag_value")
}
