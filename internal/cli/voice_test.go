package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

type voiceOut struct {
	ID, Contact, Group, Original, Text, Reason, Note, Kind, Source, Via, Said string
	MessageID                                                                 string `json:"message_id"`
	ApprovalID                                                                string `json:"approval_id"`
}

type voiceBrief struct {
	Voice struct {
		Corrections []struct{ Original, Text, Reason, Note, When string } `json:"corrections"`
	} `json:"voice"`
	Checks []struct {
		Type   string
		Params map[string]any
	} `json:"checks"`
}

func voiceList(t *testing.T, home string, args ...string) []voiceOut {
	t.Helper()
	var l []voiceOut
	ok(t, home, &l, append([]string{"voice", "list"}, args...)...)
	return l
}

func correct(t *testing.T, home, to, original, text string, extra ...string) voiceOut {
	t.Helper()
	var o struct{ Correction voiceOut }
	ok(t, home, &o, append([]string{"voice", "correct", "--to", to, "--original", original, "--text", text}, extra...)...)
	return o.Correction
}

// All four sources record corrections; the brief carries this person's
// latest voice corrections and the check hints at their habits.
func TestVoiceCorrections(t *testing.T) {
	home := ghostHome(t)
	enableAsUser(t, home, "c_wang")

	// 1. The user edits a ghostwritten draft before approving it.
	d := voiceDraftCheck(t, home, "王总，您好，项目要延期两天，测试环境出了故障，辛苦了。", "--to", "c_wang", "--scenario", "bad_news")
	var ap approvalOut
	ok(t, home, &ap, "approval", "request", "--check-id", d.CheckID)
	edited := "王总，项目延期两天，测试环境出故障了。"
	ok(t, home, nil, "approval", "approve", "--id", ap.ID, "--text-file", writeFile(t, "e.txt", edited), "--via", "chat", "--said", "这样写")
	l := voiceList(t, home, "--contact", "c_wang")
	if len(l) != 1 || l[0].Source != "approval_edit" || l[0].Kind != "voice" || l[0].ApprovalID != ap.ID || l[0].Text != edited ||
		!strings.Contains(l[0].Original, "辛苦了") || l[0].Via != "chat" || l[0].Said != "这样写" {
		t.Fatalf("approval edit: %+v", l)
	}
	// An agent-signed draft's edit is not recorded.
	d2 := voiceDraftCheck(t, home, "李工，项目要延期两天，测试环境出了故障。", "--to", "c_li", "--scenario", "bad_news")
	if d2.Gate.Approval == "required" {
		var ap2 approvalOut
		ok(t, home, &ap2, "approval", "request", "--check-id", d2.CheckID)
		ok(t, home, nil, "approval", "approve", "--id", ap2.ID, "--text-file", writeFile(t, "e2.txt", "李工，项目延期两天。"))
	}
	if l := voiceList(t, home, "--contact", "c_li"); len(l) != 0 {
		t.Fatalf("agent-signed edit recorded: %+v", l)
	}

	// 2. After sending: the message's text is the original.
	var m struct {
		Message struct{ ID string }
	}
	ok(t, home, &m, "message", "log", "add", "--to", "c_wang", "--method", "human", "--status", "sent", "--text", "王总，您好，周报已发到群里，辛苦了。")
	var o struct{ Correction voiceOut }
	ok(t, home, &o, "voice", "correct", "--message", m.Message.ID, "--text", "王总，周报发群里了。", "--reason", "too_formal", "--note", "不用客套", "--via", "chat", "--said", "太客气了")
	if c := o.Correction; c.Source != "after_send" || c.MessageID != m.Message.ID || c.Contact != "c_wang" || !strings.Contains(c.Original, "周报已发到群里") || c.Said != "太客气了" {
		t.Fatalf("after send: %+v", c)
	}
	assertError(t, run(t, home, "voice", "correct", "--message", "ml_9999", "--text", "x"), ExitNotFound, "message_not_found")

	// 3. From the conversation; a content correction stays out of the brief.
	correct(t, home, "c_wang", "王总，您好，接口文档下午发您，辛苦了。", "王总，接口文档下午发您。", "--via", "chat")
	content := correct(t, home, "c_wang", "王总，价格是 100 元。", "王总，价格是 120 元。", "--reason", "content")
	if content.Kind != "content" || content.Source != "chat" {
		t.Fatalf("content: %+v", content)
	}
	assertError(t, run(t, home, "voice", "correct", "--to", "c_wang", "--text", "x"), ExitUsage, "missing_original")
	assertError(t, run(t, home, "voice", "correct", "--to", "c_nobody", "--original", "a", "--text", "b"), ExitNotFound, "contact_not_found")
	assertError(t, run(t, home, "voice", "correct", "--to", "c_wang", "--original", "a", "--text", "b", "--reason", "bad"), ExitUsage, "invalid_flag_value")
	if r := run(t, home, "voice", "correct", "--to", "c_wang", "--original", "a", "--text", "b", "--dry-run"); r.code != ExitDryRun || len(voiceList(t, home, "--contact", "c_wang")) != 4 {
		t.Fatalf("dry run: %d %s", r.code, r.stderr)
	}
	// Someone else's correction never shows in 王总's brief.
	correct(t, home, "c_li", "李工，您好，这是只给李工的话。", "老李，只给你的话。")

	var b voiceBrief
	ok(t, home, &b, "brief", "get", "--to", "c_wang", "--scenario", "ask_info")
	cs := b.Voice.Corrections
	if len(cs) != 3 || cs[0].Text != "王总，接口文档下午发您。" || cs[1].Reason != "too_formal" || cs[1].Note != "不用客套" || cs[0].When == "" {
		t.Fatalf("brief corrections: %+v", cs)
	}
	for _, c := range cs {
		if strings.Contains(c.Text, "120") || strings.Contains(c.Text, "老李") {
			t.Fatalf("content or someone else's correction in the brief: %+v", cs)
		}
	}
	// Habits seen twice or more become hints of the check.
	var params map[string]any
	for _, c := range b.Checks {
		if c.Type == "voice_match" {
			params = c.Params
		}
	}
	if dropped, _ := params["dropped"].([]any); len(dropped) == 0 || !strings.Contains(strings.Join(toStrings(dropped), "|"), "辛苦了") {
		t.Fatalf("dropped habits: %+v", params)
	}
	d3 := voiceDraftCheck(t, home, "王总，周报发群里了，辛苦了！", "--to", "c_wang", "--scenario", "ask_info")
	if !strings.Contains(d3.raw, "你以前删掉过「辛苦了」") {
		t.Fatalf("draft check hint: %s", d3.raw)
	}
	// The check stays a hint: the verdict does not change.
	if d3.Verdict == "blocked" || d3.Verdict == "revise" {
		t.Fatalf("a hint changed the verdict: %s", d3.Verdict)
	}

	// 4. The user's own sent messages as examples, from a file.
	var imp struct {
		Added   []struct{ Contact, Text string }
		Skipped []struct {
			Line   int
			Reason string
		}
	}
	file := writeFile(t, "sent.txt", "好嘞\n\n"+strings.Repeat("长", 60)+"\n收到，马上弄")
	ok(t, home, &imp, "style", "example", "add", "--file", file, "--contact", "c_li")
	if len(imp.Added) != 2 || imp.Added[0].Contact != "c_li" || len(imp.Skipped) != 1 || imp.Skipped[0].Reason != "too_long" {
		t.Fatalf("import: %+v", imp)
	}
	ok(t, home, &imp, "style", "example", "add", "--file", writeFile(t, "s.json", `[{"contact":"c_wang","text":"王总，收到"},{"contact":"c_nobody","text":"x"}]`))
	if len(imp.Added) != 1 || imp.Added[0].Contact != "c_wang" || imp.Skipped[0].Reason != "contact_not_found" {
		t.Fatalf("json import: %+v", imp)
	}
	assertError(t, run(t, home, "style", "example", "add"), ExitUsage, "missing_flag")

	// None of it is in the policy export.
	if pack := run(t, home, "policy", "export").stdout; strings.Contains(pack, "周报发群里") || strings.Contains(pack, "voice_correction") || strings.Contains(pack, "好嘞") {
		t.Fatal("voice data in the policy export")
	}
}

func toStrings(l []any) []string {
	var out []string
	for _, v := range l {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out
}

// Update, remove, the brief's size limits and suggestions.
func TestVoiceManage(t *testing.T) {
	home := ghostHome(t)
	enableAsUser(t, home, "c_li")
	var first voiceOut
	for i := 0; i < 3; i++ {
		c := correct(t, home, "c_li", "李工，您好，第 "+string(rune('一'+i))+" 件事麻烦看下，辛苦了。", "老李，第 "+string(rune('一'+i))+" 件事看下。")
		if i == 0 {
			first = c
		}
	}
	// Three times the same habit: proposals.
	var sug []struct {
		Text, Kind, Scope string
		Count             int
		Evidence          []string
	}
	ok(t, home, &sug, "voice", "suggest", "--contact", "c_li")
	texts := ""
	for _, s := range sug {
		texts += s.Text + "|"
		if s.Kind != "should" || s.Scope != "contact:c_li" || s.Count < 3 || len(s.Evidence) < 3 {
			t.Errorf("suggestion: %+v", s)
		}
	}
	if !strings.Contains(texts, "对李工称呼用「老李」，不用「李工」") || !strings.Contains(texts, "不用「辛苦了」结尾") {
		t.Fatalf("suggestions: %s", texts)
	}
	// Twice is not enough.
	ok(t, home, nil, "voice", "remove", "--id", first.ID)
	ok(t, home, &sug, "voice", "suggest", "--contact", "c_li")
	if len(sug) != 0 {
		t.Fatalf("suggested from two: %+v", sug)
	}
	assertError(t, run(t, home, "voice", "remove", "--id", first.ID), ExitNotFound, "correction_not_found")

	// Update the kind; content leaves the brief.
	l := voiceList(t, home, "--contact", "c_li")
	var u struct{ Correction voiceOut }
	ok(t, home, &u, "voice", "update", "--id", l[0].ID, "--reason", "content")
	if u.Correction.Kind != "content" || u.Correction.Reason != "content" {
		t.Fatalf("update: %+v", u)
	}
	if l := voiceList(t, home, "--contact", "c_li", "--kind", "voice"); len(l) != 1 {
		t.Fatalf("voice kind: %+v", l)
	}
	assertError(t, run(t, home, "voice", "update", "--id", l[0].ID), ExitUsage, "nothing_to_update")

	// At most 5 in the brief, within about 1500 characters.
	long := strings.Repeat("这件事我们再看看吧，", 40)
	for i := 0; i < 6; i++ {
		correct(t, home, "c_li", "李工，"+long+string(rune('a'+i)), "老李，看下。")
	}
	var b voiceBrief
	ok(t, home, &b, "brief", "get", "--to", "c_li", "--scenario", "ask_info")
	total := 0
	for _, c := range b.Voice.Corrections {
		total += len([]rune(c.Original)) + len([]rune(c.Text))
	}
	if n := len(b.Voice.Corrections); n == 0 || n > 5 || total > 1500 {
		t.Fatalf("brief limits: %d corrections, %d characters", n, total)
	}

	// Removing all of a person's needs --yes.
	assertError(t, run(t, home, "voice", "remove", "--contact", "c_li", "--all"), ExitUsage, "confirmation_required")
	var rm struct{ Removed int }
	ok(t, home, &rm, "voice", "remove", "--contact", "c_li", "--all", "--yes")
	if rm.Removed != 8 || len(voiceList(t, home)) != 0 {
		t.Fatalf("remove all: %+v", rm)
	}
	assertError(t, run(t, home, "voice", "remove"), ExitUsage, "missing_target")
}

type voiceDraft struct {
	CheckID string `json:"check_id"`
	Verdict string
	Gate    struct{ Approval string }
	raw     string
}

func voiceDraftCheck(t *testing.T, home, text string, args ...string) voiceDraft {
	t.Helper()
	r := run(t, home, append([]string{"draft", "check", "--file", writeFile(t, "d.json", `{"text": "`+text+`"}`)}, args...)...)
	var d voiceDraft
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil {
		t.Fatalf("draft check: %d %s %s", r.code, r.stdout, r.stderr)
	}
	d.raw = r.stdout
	return d
}

// An opening removed right after a form of address the user kept is still
// recognised: a hint on the next draft and, after three times, a proposal.
func TestVoiceOpeningAfterAddress(t *testing.T) {
	home := ghostHome(t)
	enableAsUser(t, home, "c_wang")
	for _, c := range [][2]string{
		{"张总，您好，方案已经发到您邮箱。", "张总，方案发您邮箱了。"},
		{"张总，您好，下午三点的会改到四点。", "张总，会改到四点。"},
		{"张总，您好，合同签好了。", "张总，合同签好了。"},
	} {
		correct(t, home, "c_wang", c[0], c[1])
	}
	d := voiceDraftCheck(t, home, "张总，您好，报价单发您了。", "--to", "c_wang", "--scenario", "ask_info")
	if !strings.Contains(d.raw, "你以前删掉过「您好」") {
		t.Fatalf("hint: %s", d.raw)
	}
	var sug []struct{ Text string }
	ok(t, home, &sug, "voice", "suggest", "--contact", "c_wang")
	texts := ""
	for _, s := range sug {
		texts += s.Text + "|"
	}
	if !strings.Contains(texts, "不用「您好」开头") || strings.Contains(texts, "「张总」") {
		t.Fatalf("suggestions: %s", texts)
	}
}

// The coordinator's three corrections: reworded rest, a changed closing,
// one clause left. The hint and the proposal count them the same way.
func TestVoiceSuggestReworded(t *testing.T) {
	home := ghostHome(t)
	enableAsUser(t, home, "c_wang")
	for _, c := range [][2]string{
		{"张总，您好，下周的评审改到周三了。", "张总，评审改周三了。"},
		{"张总，您好，预算表已经更新，请查收。", "张总，预算表更新了，你看下。"},
		{"张总，您好，客户那边确认了上线时间。", "张总，客户确认上线时间了。"},
	} {
		correct(t, home, "c_wang", c[0], c[1], "--reason", "too_formal")
	}
	var sug []struct {
		Text  string
		Count int
	}
	ok(t, home, &sug, "voice", "suggest", "--contact", "c_wang")
	found := false
	for _, s := range sug {
		if strings.Contains(s.Text, "不用「您好」开头") && s.Count == 3 {
			found = true
		}
	}
	if !found {
		t.Fatalf("suggestions: %+v", sug)
	}
	d := voiceDraftCheck(t, home, "张总，您好，报价单发您了。", "--to", "c_wang", "--scenario", "ask_info")
	if !strings.Contains(d.raw, "你以前删掉过「您好」") {
		t.Fatalf("hint: %s", d.raw)
	}
}

// The same rewrite recorded twice (after sending, then in the
// conversation) is one correction, refreshed.
func TestVoiceCorrectMerges(t *testing.T) {
	home := ghostHome(t)
	enableAsUser(t, home, "c_wang")
	var m struct {
		Message struct{ ID string }
	}
	ok(t, home, &m, "message", "log", "add", "--to", "c_wang", "--method", "human", "--status", "sent", "--text", "王总，您好，周报已发。")
	var first, second struct {
		Correction voiceOut
		Merged     bool
	}
	ok(t, home, &first, "voice", "correct", "--message", m.Message.ID, "--text", "王总，周报发了。", "--reason", "too_formal", "--note", "客套")
	ok(t, home, &second, "voice", "correct", "--to", "c_wang", "--original", "王总，您好，周报已发。", "--text", "王总，周报发了。", "--via", "chat", "--said", "还是太客气")
	if first.Merged || !second.Merged || second.Correction.ID != first.Correction.ID || second.Correction.Via != "chat" || second.Correction.Said != "还是太客气" ||
		second.Correction.Reason != "too_formal" || second.Correction.Note != "客套" || second.Correction.MessageID != m.Message.ID {
		t.Fatalf("merge: %+v %+v", first, second)
	}
	if l := voiceList(t, home, "--contact", "c_wang"); len(l) != 1 {
		t.Fatalf("duplicates kept: %+v", l)
	}
	// The same pair for another person is its own correction.
	correct(t, home, "c_li", "王总，您好，周报已发。", "王总，周报发了。")
	if l := voiceList(t, home); len(l) != 2 {
		t.Fatalf("another person: %+v", l)
	}
	// A dry run says it would merge and writes nothing.
	r := run(t, home, "voice", "correct", "--to", "c_wang", "--original", "王总，您好，周报已发。", "--text", "王总，周报发了。", "--reason", "wording", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, `"merged": true`) || voiceList(t, home, "--contact", "c_wang")[0].Reason != "too_formal" {
		t.Fatalf("dry run: %d %s", r.code, r.stdout)
	}
}
