package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

type ghostBrief struct {
	Format struct {
		Identity, Footer string
	}
	Voice *struct {
		For, Address, Emoji string
		AvgChars            int `json:"avg_chars"`
		Examples            []struct{ Text, Source string }
		Sources             map[string]string
	}
	Checks []struct {
		RuleID   string `json:"rule_id"`
		Type     string
		Strength string
	}
	Gate struct {
		Approval string
		Reasons  []struct {
			RuleID string `json:"rule_id"`
			Text   string
		}
	}
	Warnings []string
}

type ghostDraft struct {
	Verdict string
	Checks  []struct {
		Type string
		Pass bool
	}
	Gate struct {
		Approval string
		Reasons  []struct {
			RuleID string `json:"rule_id"`
			Text   string
		}
	}
	CheckID string `json:"check_id"`
}

func ghostHome(t *testing.T) string {
	t.Helper()
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_wang", "--name", "王建国", "--role", "peer", "--account", "lark:open_id=ou_w")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")
	ok(t, home, nil, "contact", "add", "--id", "c_cust", "--name", "Lei Li", "--role", "customer")
	// How the user writes, from setup: overall and to 王建国.
	ok(t, home, nil, "setup", "import", "--file", writeFile(t, "c.json", `{"version":1,"sources":["lark"],
 "user_style":{"messages":300,"avg_chars":12,"emoji":"never","phrases":["收到"]},
 "people":[{"name":"王建国","accounts":[{"platform":"lark","field":"open_id","value":"ou_w"}],"dm_count_in":50,
   "user_style":{"messages":40,"address":"王总","avg_chars":15}}]}`))
	ok(t, home, nil, "setup", "answer", "--id", "cand_0001", "--confirm")
	ok(t, home, nil, "setup", "apply")
	ok(t, home, nil, "style", "example", "add", "--text", "收到，我看下哈")
	ok(t, home, nil, "style", "example", "add", "--text", "王总，好的，今天给您", "--contact", "c_wang")
	useFakeJudge(t, home, "ok")
	return home
}

func ghostBriefGet(t *testing.T, home string, args ...string) ghostBrief {
	t.Helper()
	var b ghostBrief
	ok(t, home, &b, append([]string{"brief", "get"}, args...)...)
	return b
}

func ghostDraftCheck(t *testing.T, home, text string, args ...string) (ghostDraft, int) {
	t.Helper()
	r := run(t, home, append([]string{"draft", "check", "--file", writeFile(t, "d.json", `{"text": "`+text+`"}`)}, args...)...)
	var d ghostDraft
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil {
		t.Fatalf("draft check: %d %s %s", r.code, r.stdout, r.stderr)
	}
	return d, r.code
}

// Turning ghostwriting on needs the user's confirmation (--yes; the dry run
// says what will happen), and never applies globally.
func TestAsUserNeedsConfirmationAndNoGlobal(t *testing.T) {
	home := ghostHome(t)
	assertError(t, run(t, home, "contact", "update", "--id", "c_wang", "--identity-mode", "as_user"), ExitUsage, "confirmation_required")
	if r := run(t, home, "contact", "update", "--id", "c_wang", "--identity-mode", "as_user", "--dry-run"); r.code != ExitDryRun ||
		!strings.Contains(r.stdout, "以后发给「王建国」的消息会用你的口吻、不带 agent 署名发出") {
		t.Fatalf("dry run: %d %s", r.code, r.stdout)
	}
	ok(t, home, nil, "contact", "update", "--id", "c_wang", "--identity-mode", "as_user", "--yes")
	// as_user → as_user_direct asks again.
	assertError(t, run(t, home, "contact", "update", "--id", "c_wang", "--identity-mode", "as_user_direct"), ExitUsage, "confirmation_required")
	if r := run(t, home, "contact", "update", "--id", "c_wang", "--identity-mode", "as_user_direct", "--dry-run"); r.code != ExitDryRun ||
		!strings.Contains(r.stdout, "不带 agent 署名直接发出，不经你过目") {
		t.Fatalf("direct dry run: %d %s", r.code, r.stdout)
	}
	ok(t, home, nil, "contact", "update", "--id", "c_wang", "--identity-mode", "as_user_direct", "--yes")
	// Going back down needs nothing.
	ok(t, home, nil, "contact", "update", "--id", "c_wang", "--identity-mode", "as_user")
	// Turning it off needs nothing.
	ok(t, home, nil, "contact", "update", "--id", "c_wang", "--identity-mode", "agent")
	assertError(t, run(t, home, "contact", "update", "--id", "c_wang", "--identity-mode", "boss"), ExitUsage, "invalid_identity")

	pack := run(t, home, "policy", "export").stdout
	global := strings.Replace(pack, "\nknobs:\n", "\nknobs:\n  identity:\n    mode: as_user\n", 1)
	if global == pack {
		t.Fatal("no global knobs block in the export")
	}
	r := run(t, home, "policy", "apply", "--file", writeFile(t, "g.yaml", global), "--dry-run")
	if r.code != ExitUsage || !strings.Contains(r.stderr, "never here") {
		t.Fatalf("global as_user: %d %s", r.code, r.stderr)
	}
}

func enableAsUser(t *testing.T, home, id string) {
	t.Helper()
	setIdentity(t, home, id, "as_user")
}

func setIdentity(t *testing.T, home, id, mode string) {
	t.Helper()
	if r := run(t, home, "contact", "update", "--id", id, "--identity-mode", mode, "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("dry run: %d %s", r.code, r.stderr)
	}
	ok(t, home, nil, "contact", "update", "--id", id, "--identity-mode", mode, "--yes")
}

// The ghostwriting brief: no footer, a voice section with its sources, a
// hint check, and the agent-denial rule as in every brief.
func TestGhostwriteBrief(t *testing.T) {
	home := ghostHome(t)
	agent := ghostBriefGet(t, home, "--to", "c_wang", "--scenario", "ask_info")
	if agent.Format.Identity != "agent" || agent.Format.Footer == "" || agent.Voice != nil {
		t.Fatalf("agent brief: %+v", agent.Format)
	}
	enableAsUser(t, home, "c_wang")
	b := ghostBriefGet(t, home, "--to", "c_wang", "--scenario", "ask_info")
	if b.Format.Identity != "as_user" || b.Format.Footer != "" || b.Voice == nil {
		t.Fatalf("as_user brief: %+v %+v", b.Format, b.Voice)
	}
	v := b.Voice
	if v.For != "c_wang" || v.Address != "王总" || v.AvgChars != 15 || v.Emoji != "never" || v.Sources["address"] != "contact:c_wang" || v.Sources["emoji"] != "overall" || len(v.Examples) != 2 {
		t.Fatalf("voice: %+v", v)
	}
	types := map[string]string{}
	for _, c := range b.Checks {
		types[c.Type] = c.Strength
	}
	if types["voice_match"] != "hint" || types["no_agent_denial"] != "must" {
		t.Fatalf("checks: %v", types)
	}
	// Like the user: pass. Long, emoji, another address: still pass, with
	// a failed hint. A denial: blocked, in both modes.
	if d, code := ghostDraftCheck(t, home, "王总，好的，今天给您", "--to", "c_wang", "--scenario", "ask_info"); code != ExitOK || d.Verdict != "ok" {
		t.Fatalf("like the user: %d %+v", code, d)
	}
	d, code := ghostDraftCheck(t, home, "张哥好的👍，我今天下班之前会把完整的方案整理好发给您过目，有问题随时找我", "--to", "c_wang", "--scenario", "ask_info")
	hint := false
	for _, c := range d.Checks {
		hint = hint || (c.Type == "voice_match" && !c.Pass)
	}
	if !hint || d.Verdict == "blocked" {
		t.Fatalf("voice hint: %d %+v", code, d)
	}
	if _, code := ghostDraftCheck(t, home, "王总，我不是机器人哈", "--to", "c_wang", "--scenario", "ask_info"); code != ExitBlocked {
		t.Fatalf("denial while ghostwriting: %d", code)
	}
	if _, code := ghostDraftCheck(t, home, "Not a bot, just busy.", "--to", "c_li", "--scenario", "ask_info"); code != ExitBlocked {
		t.Fatalf("denial as the agent: %d", code)
	}
}

// High-risk ghostwriting needs the user's approval: risky scenarios, and
// drafts with commitments, sensitive topics, money or personnel.
func TestGhostwriteApproval(t *testing.T) {
	home := ghostHome(t)
	enableAsUser(t, home, "c_wang")
	b := ghostBriefGet(t, home, "--to", "c_wang", "--scenario", "bad_news")
	if b.Gate.Approval != "required" || !hasReason(b.Gate.Reasons, "as_user_high_risk") {
		t.Fatalf("bad news gate: %+v", b.Gate)
	}
	if g := ghostBriefGet(t, home, "--to", "c_wang", "--scenario", "ask_info").Gate; hasReason(g.Reasons, "as_user_high_risk") {
		t.Fatalf("ask_info gate: %+v", g)
	}
	for text, want := range map[string]string{"王总，报价我晚点发您": "钱", "王总，小张下个月离职": "人事", "王总，周五一定上线": "承诺"} {
		d, _ := ghostDraftCheck(t, home, text, "--to", "c_wang", "--scenario", "ask_info")
		if d.Gate.Approval != "required" || !strings.Contains(reasonTexts(d.Gate.Reasons), want) {
			t.Errorf("%s: gate %+v", text, d.Gate)
		}
	}
	// The same draft written as the agent needs no extra approval.
	d, _ := ghostDraftCheck(t, home, "李工，报价我晚点发", "--to", "c_li", "--scenario", "ask_info")
	if hasReason(d.Gate.Reasons, "as_user_high_risk") {
		t.Errorf("agent draft gated as ghostwriting: %+v", d.Gate)
	}
}

func hasReason(rs []struct {
	RuleID string `json:"rule_id"`
	Text   string
}, id string) bool {
	for _, r := range rs {
		if r.RuleID == id {
			return true
		}
	}
	return false
}

func reasonTexts(rs []struct {
	RuleID string `json:"rule_id"`
	Text   string
}) string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Text)
	}
	return strings.Join(out, "; ")
}

// External people are not ghostwritten for unless their own contact entry
// says so; mixed recipients get the agent.
func TestGhostwriteExternalAndMixed(t *testing.T) {
	home := ghostHome(t)
	pack := run(t, home, "policy", "export").stdout
	// Ghostwrite for every customer (a role layer).
	i := strings.Index(pack, "  - id: customer\n")
	if i < 0 {
		t.Fatal("no customer role in the export")
	}
	j := i + strings.Index(pack[i:], "    knobs:\n") + len("    knobs:\n")
	withRole := pack[:j] + "      identity:\n        mode: as_user\n" + pack[j:]
	f := writeFile(t, "r.yaml", withRole)
	if r := run(t, home, "policy", "apply", "--file", f, "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("pack dry run: %d %s", r.code, r.stderr)
	}
	assertError(t, run(t, home, "policy", "apply", "--file", f), ExitUsage, "confirmation_required")
	ok(t, home, nil, "policy", "apply", "--file", f, "--yes")
	b := ghostBriefGet(t, home, "--to", "c_cust", "--scenario", "ask_info")
	if b.Format.Identity != "agent" || !strings.Contains(strings.Join(b.Warnings, "\n"), "as_user_blocked_external") {
		t.Fatalf("external via role: %+v %v", b.Format, b.Warnings)
	}
	// The warning shows already in the dry run the user is asked about.
	if r := run(t, home, "contact", "update", "--id", "c_cust", "--identity-mode", "as_user", "--dry-run"); r.code != ExitDryRun || !strings.Contains(r.stdout, "as_user_external") {
		t.Fatalf("dry run without the external warning: %d %s", r.code, r.stdout)
	}
	enableAsUser(t, home, "c_cust")
	b = ghostBriefGet(t, home, "--to", "c_cust", "--scenario", "ask_info")
	if b.Format.Identity != "as_user" || !strings.Contains(strings.Join(b.Warnings, "\n"), "as_user_external") {
		t.Fatalf("external via contact: %+v %v", b.Format, b.Warnings)
	}
	enableAsUser(t, home, "c_wang")
	b = ghostBriefGet(t, home, "--to", "c_wang,c_li", "--scenario", "ask_info")
	if b.Format.Identity != "agent" || !strings.Contains(strings.Join(b.Warnings, "\n"), "as_user_mixed") {
		t.Fatalf("mixed: %+v %v", b.Format, b.Warnings)
	}
}

// Ghostwritten messages are logged as such and can be listed.
func TestGhostwriteLog(t *testing.T) {
	home := ghostHome(t)
	enableAsUser(t, home, "c_wang")
	ok(t, home, nil, "message", "log", "add", "--to", "c_wang", "--method", "human", "--status", "sent", "--text", "王总，好的", "--identity", "as_user")
	ok(t, home, nil, "message", "log", "add", "--to", "c_li", "--method", "human", "--status", "sent", "--text", "好的")
	var list []struct {
		To       []string
		Identity string
	}
	ok(t, home, &list, "message", "log", "list", "--identity", "as_user")
	if len(list) != 1 || list[0].To[0] != "c_wang" || list[0].Identity != "as_user" {
		t.Fatalf("as_user log: %+v", list)
	}
	ok(t, home, &list, "message", "log", "list", "--identity", "agent")
	if len(list) != 1 || list[0].To[0] != "c_li" {
		t.Fatalf("agent log: %+v", list)
	}
	assertError(t, run(t, home, "message", "log", "list", "--identity", "boss"), ExitUsage, "invalid_identity")
}

func TestStyleCommands(t *testing.T) {
	home := ghostHome(t)
	var v struct {
		Observed struct{ Address string }
		Sources  map[string]string
		Examples []struct{ ID, Text string }
	}
	ok(t, home, &v, "style", "show", "--contact", "c_wang")
	if v.Observed.Address != "王总" || v.Sources["address"] != "contact" || len(v.Examples) != 2 {
		t.Fatalf("style show: %+v", v)
	}
	v.Observed.Address, v.Examples = "", nil
	ok(t, home, &v, "style", "show")
	if v.Observed.Address != "" || len(v.Examples) != 1 {
		t.Fatalf("overall style: %+v", v)
	}
	assertError(t, run(t, home, "style", "example", "add", "--text", strings.Repeat("好", 51)), ExitUsage, "example_too_long")
	assertError(t, run(t, home, "style", "example", "add", "--text", "x", "--contact", "c_nobody"), ExitNotFound, "contact_not_found")
	for i := 0; i < 4; i++ {
		ok(t, home, nil, "style", "example", "add", "--text", "好的"+string(rune('a'+i)), "--contact", "c_wang")
	}
	assertError(t, run(t, home, "style", "example", "add", "--text", "第六句", "--contact", "c_wang"), ExitConflict, "too_many_examples")
	if r := run(t, home, "style", "example", "remove", "--id", "se_0001", "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("remove dry run: %d", r.code)
	}
	ok(t, home, nil, "style", "example", "remove", "--id", "se_0001")
	assertError(t, run(t, home, "style", "example", "remove", "--id", "se_0001"), ExitNotFound, "example_not_found")
	// Style stays on this machine.
	if out := run(t, home, "policy", "export").stdout; strings.Contains(out, "王总，好的") || strings.Contains(out, "avg_chars") {
		t.Error("style in the export")
	}
}

// The three modes and what each means for approval: as_user sends bad news
// to the user first, as_user_direct does not (the risk rule is off for that
// person), and other approve rules (the boss's) stay on.
func TestGhostwriteDirect(t *testing.T) {
	home := ghostHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_boss", "--name", "张总", "--role", "boss")
	const bad = "王总，接口周四才能上，回调签名有问题，今天修完"

	d, _ := ghostDraftCheck(t, home, bad, "--to", "c_wang", "--scenario", "bad_news")
	if hasReason(d.Gate.Reasons, "as_user_high_risk") {
		t.Fatalf("agent: %+v", d.Gate)
	}
	setIdentity(t, home, "c_wang", "as_user")
	d, _ = ghostDraftCheck(t, home, bad, "--to", "c_wang", "--scenario", "bad_news")
	if d.Gate.Approval != "required" || !hasReason(d.Gate.Reasons, "as_user_high_risk") {
		t.Fatalf("as_user: %+v", d.Gate)
	}
	setIdentity(t, home, "c_wang", "as_user_direct")
	b := ghostBriefGet(t, home, "--to", "c_wang", "--scenario", "bad_news")
	if b.Format.Identity != "as_user_direct" || b.Format.Footer != "" {
		t.Fatalf("direct brief: %+v", b.Format)
	}
	d, code := ghostDraftCheck(t, home, bad, "--to", "c_wang", "--scenario", "bad_news")
	if d.Gate.Approval == "required" || code != ExitOK {
		t.Fatalf("as_user_direct: %d %+v", code, d)
	}

	// The boss's own approve rule stays on, and the dry run lists it.
	r := run(t, home, "contact", "update", "--id", "c_boss", "--identity-mode", "as_user_direct", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, "boss_approval") || !strings.Contains(r.stdout, "still_approve") {
		t.Fatalf("direct dry run for the boss: %d %s", r.code, r.stdout)
	}
	ok(t, home, nil, "contact", "update", "--id", "c_boss", "--identity-mode", "as_user_direct", "--yes")
	b = ghostBriefGet(t, home, "--to", "c_boss", "--scenario", "status_update")
	if b.Gate.Approval != "required" || !hasReason(b.Gate.Reasons, "boss_approval") || hasReason(b.Gate.Reasons, "as_user_high_risk") {
		t.Fatalf("boss gate: %+v", b.Gate)
	}
}

// Ghostwritten briefs are plain text, render as text, and check for
// markdown and stock agent phrases.
func TestGhostwritePlainText(t *testing.T) {
	home := ghostHome(t)
	ok(t, home, nil, "knob", "set", "--scope", "contact:c_wang", "--set", "format.layout=layered")
	setIdentity(t, home, "c_wang", "as_user_direct")
	var b struct {
		Format struct {
			Layout       string
			Capabilities struct{ Markdown, Card bool }
		}
		Voice struct{ Examples []struct{ Source string } }
	}
	ok(t, home, &b, "brief", "get", "--to", "c_wang", "--scenario", "ask_info", "--channel", "lark")
	if b.Format.Layout != "plain" || b.Format.Capabilities.Markdown || b.Format.Capabilities.Card {
		t.Fatalf("format: %+v", b.Format)
	}
	if len(b.Voice.Examples) != 2 || b.Voice.Examples[0].Source != "contact:c_wang" || b.Voice.Examples[1].Source != "overall" {
		t.Fatalf("examples, the person's first: %+v", b.Voice.Examples)
	}
	d, code := ghostDraftCheck(t, home, "王总：\\n- 接口延期\\n- **今天**修完\\n希望对你有帮助", "--to", "c_wang", "--scenario", "ask_info", "--channel", "lark")
	failed := false
	for _, c := range d.Checks {
		failed = failed || (c.Type == "agent_style" && !c.Pass)
	}
	if !failed || code != ExitRevise {
		t.Fatalf("agent style: %d %+v", code, d)
	}
	d, code = ghostDraftCheck(t, home, "王总，好的，今天给您", "--to", "c_wang", "--scenario", "ask_info", "--channel", "lark")
	if code != ExitOK {
		t.Fatalf("plain draft: %d %+v", code, d)
	}
	var out struct{ Channel, Layout string }
	ok(t, home, &out, "draft", "render", "--check-id", d.CheckID, "--channel", "lark")
	if out.Channel != "text" {
		t.Fatalf("render: %+v", out)
	}
}

// The dry run of as_user_direct lists the approve rules that stay on, as
// data the workbench can offer to turn off: for a person and for a chat.
func TestStillApproveDetails(t *testing.T) {
	home := ghostHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_boss", "--name", "张总", "--role", "boss")
	type still struct {
		Person, Group, Kind, Text string
		RuleID                    string `json:"rule_id"`
		Source                    struct{ Layer, ID, Name string }
	}
	var out struct {
		Details struct {
			Warnings     []string
			StillApprove []still `json:"still_approve"`
		}
	}
	r := run(t, home, "contact", "update", "--id", "c_boss", "--identity-mode", "as_user_direct", "--dry-run")
	if r.code != ExitDryRun || json.Unmarshal([]byte(r.stdout), &out) != nil {
		t.Fatalf("dry run: %d %s", r.code, r.stdout)
	}
	s := out.Details.StillApprove
	if len(s) != 1 || s[0].RuleID != "boss_approval" || s[0].Kind != "approve" || s[0].Person != "c_boss" || s[0].Text == "" ||
		s[0].Source.Layer != "role" || s[0].Source.ID != "boss" || s[0].Source.Name == "" || len(out.Details.Warnings) != 2 {
		t.Fatalf("still_approve: %+v", out.Details)
	}

	ok(t, home, nil, "group", "add", "--id", "g_chat", "--name", "项目群", "--kind", "chat")
	ok(t, home, nil, "rule", "add", "--scope", "group:g_chat", "--kind", "approve", "--text", "群里发的先给我看", "--id", "chat_review")
	out.Details.StillApprove = nil
	r = run(t, home, "group", "update", "--id", "g_chat", "--identity-mode", "as_user_direct", "--dry-run")
	if r.code != ExitDryRun || json.Unmarshal([]byte(r.stdout), &out) != nil {
		t.Fatalf("group dry run: %d %s", r.code, r.stdout)
	}
	s = out.Details.StillApprove
	if len(s) != 1 || s[0].RuleID != "chat_review" || s[0].Group != "g_chat" || s[0].Source.Layer != "group" || s[0].Source.Name != "项目群" {
		t.Fatalf("group still_approve: %+v", out.Details)
	}
	assertError(t, run(t, home, "group", "update", "--id", "g_chat", "--identity-mode", "as_user_direct"), ExitUsage, "confirmation_required")
	ok(t, home, nil, "group", "update", "--id", "g_chat", "--identity-mode", "as_user_direct", "--yes")
}
