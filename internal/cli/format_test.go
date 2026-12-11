package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/check"
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

type formatOut struct {
	domain.FormatDef
	UsedBy []string `json:"used_by"`
}

type renderOut struct {
	Channel, Layout, Format, Text string
	Payload                       map[string]any
}

// cardOK runs card_valid on a rendered payload, with the format.
func cardOK(t *testing.T, platform string, payload any, f *domain.FormatDef) port.CheckResult {
	t.Helper()
	c, _ := check.Lookup("card_valid")
	return c.Check(port.CheckInput{Params: map[string]any{"card": map[string]any{"platform": platform, "payload": payload}, "format": f}})
}

// Every built-in format, in both languages, renders its example as a Lark
// card and Slack blocks that pass card_valid, and as plain text.
func TestBuiltinFormatsRender(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		home := t.TempDir()
		if r := run(t, home, "init", "--lang", lang); r.code != ExitOK {
			t.Fatal(r.stderr)
		}
		var list []formatOut
		ok(t, home, &list, "format", "list")
		ids := []string{}
		for _, f := range list {
			ids = append(ids, f.ID)
		}
		if strings.Join(ids, ",") != "announcement,decision,incident,meeting_notes,plain,weekly_report" {
			t.Fatalf("%s built-in formats: %v", lang, ids)
		}
		for _, f := range list {
			for _, platform := range []string{"lark", "slack"} {
				var r renderOut
				ok(t, home, &r, "format", "preview", "--id", f.ID, "--platform", platform)
				if r.Channel != platform || r.Format != f.ID {
					t.Fatalf("%s %s %s: %+v", lang, f.ID, platform, r)
				}
				def := f.FormatDef
				if res := cardOK(t, platform, r.Payload, &def); !res.Pass {
					t.Errorf("%s %s on %s does not pass card_valid: %+v\n%v", lang, f.ID, platform, res.Evidence, r.Payload)
				}
			}
			var txt renderOut
			ok(t, home, &txt, "format", "preview", "--id", f.ID, "--platform", "text")
			if txt.Channel != "text" || txt.Text == "" {
				t.Errorf("%s %s text: %+v", lang, f.ID, txt)
			}
		}
	}
	// Lark: header with the title and color, folded risks, links as buttons.
	home := initHome(t)
	var r renderOut
	ok(t, home, &r, "format", "preview", "--id", "weekly_report", "--platform", "lark")
	raw, _ := json.Marshal(r.Payload)
	for _, want := range []string{`"schema":"2.0"`, `"template":"blue"`, `"collapsible_panel"`, `"tag":"button"`, `"open_url"`, "支付组周报"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("lark card lacks %s: %s", want, raw)
		}
	}
	// The folded panel's title is the label; the panel does not repeat it.
	if strings.Contains(string(raw), `**风险**`) || !strings.Contains(string(raw), `"content":"风险"`) {
		t.Errorf("folded label repeated: %s", raw)
	}
	if !strings.Contains(string(raw), `**本周进展**`) {
		t.Errorf("unfolded slot lost its label: %s", raw)
	}
	// Slack mrkdwn has no lists: items get a bullet, not "- ".
	var sr renderOut
	ok(t, home, &sr, "format", "preview", "--id", "weekly_report", "--platform", "slack")
	raw, _ = json.Marshal(sr.Payload)
	if !strings.Contains(string(raw), `• `) || strings.Contains(string(raw), `\n- `) {
		t.Errorf("slack list items: %s", raw)
	}
}

// With a format, the length knobs give way to the slots' own limits; a
// character limit written in a rule still checks the text as shown.
func TestFormatLength(t *testing.T) {
	home := judgeHome(t)
	useFakeJudge(t, home, "ok")
	ok(t, home, nil, "knob", "set", "--scope", "contact:c_zhang", "--set", "length.max_lines=3")
	report := `{"slots": {"title": "支付组周报", "progress": ["回调重试上线", "对账脚本提速一倍", "灰度到 30%"], "next": ["全量上线", "补监控"], "ask": {"question": "周四前确认是否全量"}}}`
	var before fdraft
	before = fcheck(t, home, "c_zhang", `{"text": "第一行\n第二行\n第三行\n第四行\n第五行"}`)
	if failed, _ := before.failed("max_lines"); !failed {
		t.Fatalf("without a format the line limit applies: %s", before.raw)
	}
	ok(t, home, nil, "knob", "set", "--scope", "contact:c_zhang", "--set", "format.template=weekly_report")
	var b struct {
		Format struct {
			MaxLines int `json:"max_lines"`
			Template *struct {
				LengthNote string `json:"length_note"`
			}
		}
		Checks []struct{ RuleID, Type string }
	}
	ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", "ask_info")
	if b.Format.Template == nil || !strings.Contains(b.Format.Template.LengthNote, "length.max_lines") || b.Format.MaxLines != 0 {
		t.Fatalf("brief: %+v", b.Format)
	}
	for _, c := range b.Checks {
		if strings.HasPrefix(c.RuleID, "knob:length.") {
			t.Fatalf("length knob still checked: %+v", b.Checks)
		}
	}
	if g := run(t, home, "brief", "get", "--to", "c_zhang", "--scenario", "ask_info", "--plain"); g.code != 0 || !strings.Contains(g.stdout, "让位") {
		t.Errorf("guide does not say the length knobs give way: %s", g.stdout)
	}
	d := fcheck(t, home, "c_zhang", report)
	if d.Verdict != "ok" {
		t.Fatalf("a valid weekly report to a three-line boss: %s", d.raw)
	}
	// A character limit written in a rule still applies, to the text as shown.
	ok(t, home, nil, "rule", "add", "--scope", "contact:c_zhang", "--kind", "should", "--text", "不超过 40 字", "--check", "max_chars:40", "--id", "zhang_short")
	d = fcheck(t, home, "c_zhang", report)
	if failed, _ := d.failed("max_chars"); d.Verdict != "revise" || !failed {
		t.Fatalf("rule limit: %s", d.raw)
	}
	// policy validate warns when the required slots alone pass that limit.
	ok(t, home, nil, "rule", "add", "--scope", "contact:c_zhang", "--kind", "should", "--text", "不超过 10 字", "--check", "max_chars:10", "--id", "zhang_tiny")
	exported := run(t, home, "policy", "export")
	var v struct{ Warnings []string }
	ok(t, home, &v, "policy", "validate", "--file", writeFile(t, "p.yaml", exported.stdout))
	found := false
	for _, w := range v.Warnings {
		found = found || strings.Contains(w, "format weekly_report") && strings.Contains(w, "zhang_tiny")
	}
	if !found {
		t.Fatalf("no fit warning: %v", v.Warnings)
	}
}

// Where a format applies: the most specific layer wins; writing in the
// user's voice never uses one.
func TestFormatMounting(t *testing.T) {
	home := judgeHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")
	ok(t, home, nil, "knob", "set", "--scope", "global", "--set", "format.template=announcement")
	ok(t, home, nil, "knob", "set", "--scope", "contact:c_li", "--set", "format.template=weekly_report")
	type tb struct {
		Format struct {
			Template *struct {
				ID, From string
				Slots    []struct{ ID string }
				How      string
			}
			TemplateNote string `json:"template_note"`
		}
		Checks []struct{ Type, Strength string }
	}
	var b tb
	ok(t, home, &b, "brief", "get", "--to", "c_li", "--scenario", "ask_info")
	if b.Format.Template == nil || b.Format.Template.ID != "weekly_report" || b.Format.Template.From != "contact:c_li" || b.Format.Template.How == "" {
		t.Fatalf("contact layer: %+v", b.Format)
	}
	hasCheck := false
	for _, c := range b.Checks {
		hasCheck = hasCheck || c.Type == "format_slots" && c.Strength == "should"
	}
	if !hasCheck {
		t.Fatal("no format_slots check")
	}
	ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", "ask_info")
	if b.Format.Template == nil || b.Format.Template.ID != "announcement" || b.Format.Template.From != "global" {
		t.Fatalf("global: %+v", b.Format)
	}
	// An unknown format is refused.
	assertError(t, run(t, home, "knob", "set", "--scope", "contact:c_li", "--set", "format.template=nope"), ExitUsage, "invalid_input")
	// In the user's voice: no format, and why.
	ok(t, home, nil, "contact", "update", "--id", "c_li", "--identity-mode", "as_user", "--yes")
	b = tb{}
	ok(t, home, &b, "brief", "get", "--to", "c_li", "--scenario", "ask_info")
	if b.Format.Template != nil || !strings.Contains(b.Format.TemplateNote, "口吻") {
		t.Fatalf("as_user: %+v", b.Format)
	}
	r := run(t, home, "draft", "check", "--to", "c_li", "--scenario", "ask_info", "--file", writeFile(t, "s.json", `{"slots": {"title": "x"}}`))
	assertError(t, r, ExitUsage, "no_format")
}

type fdraft struct {
	Verdict string
	CheckID string `json:"check_id"`
	Checks  []struct {
		RuleID, Type, Strength, Suggestion string
		Pass                               bool
		Evidence                           []struct{ Snippet, Note, In string }
	}
	raw string
}

func fcheck(t *testing.T, home, to, draft string) fdraft {
	t.Helper()
	r := run(t, home, "draft", "check", "--to", to, "--scenario", "ask_info", "--file", writeFile(t, "d.json", draft))
	var d fdraft
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil {
		t.Fatalf("draft check: %d %s %s", r.code, r.stdout, r.stderr)
	}
	d.raw = r.stdout
	return d
}

func (d fdraft) failed(typ string) (bool, string) {
	for _, c := range d.Checks {
		if c.Type == typ && !c.Pass {
			notes := c.Suggestion
			for _, e := range c.Evidence {
				notes += "|" + e.Note
			}
			return true, notes
		}
	}
	return false, ""
}

const weekly = `{"slots": {"title": "支付组周报", "progress": ["回调重试上线", "对账报表每日生成"], "risks": ["测试环境停机半天"], "links": [{"title": "周报", "url": "https://docs.example.com/w"}]}}`

// Drafts in a format: checked slot by slot, and as text by the other
// rules; plain text where a format is asked for is revised; rendered as a
// Lark card, Slack blocks or text.
func TestFormatDrafts(t *testing.T) {
	home := judgeHome(t)
	useFakeJudge(t, home, "ok")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")
	ok(t, home, nil, "knob", "set", "--scope", "contact:c_li", "--set", "format.template=weekly_report")

	d := fcheck(t, home, "c_li", weekly)
	if d.Verdict != "ok" || d.CheckID == "" {
		t.Fatalf("good slots: %s", d.raw)
	}
	for _, ch := range []string{"lark", "slack", "text"} {
		var r renderOut
		ok(t, home, &r, "draft", "render", "--check-id", d.CheckID, "--channel", ch)
		if r.Channel != ch || r.Format != "weekly_report" || !strings.Contains(r.Text, "支付组周报") || !strings.Contains(r.Text, "由 agent 代发") {
			t.Fatalf("render %s: %+v", ch, r)
		}
		if ch != "text" {
			if res := cardOK(t, ch, r.Payload, nil); !res.Pass {
				t.Errorf("rendered %s card invalid: %+v", ch, res.Evidence)
			}
		}
	}

	// Missing and too long: a format problem, so revise, said slot by slot.
	d = fcheck(t, home, "c_li", `{"slots": {"title": "`+strings.Repeat("长", 31)+`", "risks": ["x"]}}`)
	failed, notes := d.failed("format_slots")
	if d.Verdict != "revise" || !failed || !strings.Contains(notes, "缺少「本周进展」") || !strings.Contains(notes, "「标题」有 31 字，最多 30 字") {
		t.Fatalf("bad slots: %s", d.raw)
	}
	// Plain text where the format is asked for: revise, with the format named.
	d = fcheck(t, home, "c_li", `{"text": "这周一切正常"}`)
	failed, notes = d.failed("format_slots")
	if d.Verdict != "revise" || !failed || !strings.Contains(notes, "「周报」格式") {
		t.Fatalf("text only: %s", d.raw)
	}
	// The slots' text goes through the other rules; content is still blocked.
	d = fcheck(t, home, "c_li", `{"slots": {"title": "周报", "progress": ["测试库密码是 hunter2hunter2，token=ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"]}}`)
	if failed, _ := d.failed("secret_patterns"); d.Verdict != "blocked" || !failed || strings.Contains(d.raw, "ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") {
		t.Fatalf("secret in a slot: %s", d.raw)
	}
}

// Cards the agent wrote: checked for structure and the format's required
// slots, and their text by the other rules.
func TestOwnCards(t *testing.T) {
	home := judgeHome(t)
	useFakeJudge(t, home, "ok")
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")
	ok(t, home, nil, "knob", "set", "--scope", "contact:c_li", "--set", "format.template=weekly_report")
	larkCard := func(body string) string {
		return `{"card": {"platform": "lark", "payload": {"schema": "2.0", "header": {"title": {"tag": "plain_text", "content": "支付组周报"}}, "body": {"elements": [` + body + `]}}}}`
	}
	good := larkCard(`{"tag": "markdown", "content": "**本周进展**\n- 回调重试上线"}`)
	d := fcheck(t, home, "c_li", good)
	if d.Verdict != "ok" {
		t.Fatalf("good card: %s", d.raw)
	}
	var r renderOut
	ok(t, home, &r, "draft", "render", "--check-id", d.CheckID, "--channel", "lark")
	if r.Channel != "lark" || r.Layout != "card" || !strings.Contains(mustJSON(r.Payload), "回调重试上线") || !strings.Contains(mustJSON(r.Payload), "由 agent 代发") {
		t.Fatalf("card render: %+v", r)
	}
	// Unknown element: revise (the agent fixes the card).
	d = fcheck(t, home, "c_li", larkCard(`{"tag": "marquee", "content": "**本周进展** x"}`))
	if failed, notes := d.failed("card_valid"); d.Verdict != "revise" || !failed || !strings.Contains(notes, "marquee") {
		t.Fatalf("unknown element: %s", d.raw)
	}
	// A required slot not in the card.
	d = fcheck(t, home, "c_li", larkCard(`{"tag": "markdown", "content": "一切正常"}`))
	if failed, notes := d.failed("card_valid"); !failed || !strings.Contains(notes, "本周进展") {
		t.Fatalf("missing slot: %s", d.raw)
	}
	// Slack: too many blocks.
	var blocks []string
	for i := 0; i < 51; i++ {
		blocks = append(blocks, `{"type": "divider"}`)
	}
	d = fcheck(t, home, "c_zhang", `{"card": {"platform": "slack", "payload": {"blocks": [`+strings.Join(blocks, ",")+`]}}}`)
	if failed, notes := d.failed("card_valid"); !failed || !strings.Contains(notes, "51") {
		t.Fatalf("slack blocks: %s", d.raw)
	}
	// The card's text goes through the other rules (a sensitive word).
	ok(t, home, nil, "sensitivity", "add", "--id", "salary", "--name", "薪资", "--level", "confidential", "--term", "工资")
	d = fcheck(t, home, "c_li", larkCard(`{"tag": "markdown", "content": "**本周进展**\n- 李四的工资调了"}`))
	if failed, _ := d.failed("disclosure"); !failed {
		t.Fatalf("card text not checked: %s", d.raw)
	}
	// In the user's voice, a card is revised.
	ok(t, home, nil, "contact", "update", "--id", "c_li", "--identity-mode", "as_user", "--yes")
	d = fcheck(t, home, "c_li", good)
	if failed, notes := d.failed("card_valid"); !failed || !strings.Contains(notes, "纯文本") {
		t.Fatalf("as_user card: %s", d.raw)
	}
}

func mustJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

// Formats are managed like other policy objects and survive export/apply.
func TestFormatCommands(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer")
	def := writeFile(t, "f.yaml", `id: release_note
name: 发版说明
slots:
  - {id: title, label: 标题, kind: line, required: true}
  - {id: changes, label: 改了什么, kind: list, required: true}
look:
  lark: {header_color: green}
example:
  title: v1.2
  changes: [支付回调重试]
`)
	if r := run(t, home, "format", "add", "--file", def, "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("dry run: %d %s", r.code, r.stderr)
	}
	ok(t, home, nil, "format", "add", "--file", def)
	assertError(t, run(t, home, "format", "add", "--file", def), ExitConflict, "format_exists")
	bad := writeFile(t, "b.yaml", "id: x\nname: X\nslots:\n  - {id: a, label: A, kind: table}\n")
	assertError(t, run(t, home, "format", "add", "--file", bad), ExitUsage, "invalid_input")
	ok(t, home, nil, "format", "copy", "--id", "release_note", "--to", "hotfix_note", "--name", "热修复说明")
	var f formatOut
	ok(t, home, &f, "format", "show", "--id", "hotfix_note")
	if f.Name != "热修复说明" || len(f.Slots) != 2 || f.Look["lark"].HeaderColor != "green" {
		t.Fatalf("copy: %+v", f)
	}
	ok(t, home, nil, "format", "update", "--id", "hotfix_note", "--description", "紧急修复")
	ok(t, home, nil, "knob", "set", "--scope", "contact:c_li", "--set", "format.template=hotfix_note")
	ok(t, home, &f, "format", "show", "--id", "hotfix_note")
	if f.Description != "紧急修复" || len(f.UsedBy) != 1 || f.UsedBy[0] != "contact:c_li" {
		t.Fatalf("used_by: %+v", f)
	}

	// Export and apply round-trip with formats and the setting.
	export := run(t, home, "policy", "export").stdout
	if !strings.HasPrefix(export, "version: 7\n") || !strings.Contains(export, "formats:") || !strings.Contains(export, "template: hotfix_note") {
		t.Fatalf("export:\n%.200s", export)
	}
	var a applyOut
	ok(t, home, &a, "policy", "apply", "--file", writeFile(t, "e.yaml", export), "--prune")
	if a.Changed {
		t.Fatalf("re-apply changed: %+v", a)
	}
	other := initHome(t)
	ok(t, other, nil, "policy", "apply", "--file", writeFile(t, "e2.yaml", export), "--prune")
	if got := run(t, other, "policy", "export").stdout; got != export {
		t.Fatalf("fresh apply differs")
	}

	// Removing a format in use lists the layers and needs --yes.
	e := assertError(t, run(t, home, "format", "remove", "--id", "hotfix_note"), ExitUsage, "confirmation_required")
	if !strings.Contains(mustJSON(e["details"]), "contact:c_li") {
		t.Fatalf("remove error: %v", e)
	}
	ok(t, home, nil, "format", "remove", "--id", "hotfix_note", "--yes")
	assertError(t, run(t, home, "format", "show", "--id", "hotfix_note"), ExitNotFound, "format_not_found")
	if strings.Contains(run(t, home, "policy", "export").stdout, "hotfix_note") {
		t.Fatal("the layer still names the removed format")
	}
	// Preview a draft's slots from a file.
	var r renderOut
	ok(t, home, &r, "format", "preview", "--id", "release_note", "--platform", "slack", "--file", writeFile(t, "p.json", `{"slots": {"title": "v2", "changes": ["退款"]}}`))
	if !strings.Contains(mustJSON(r.Payload), "退款") || !strings.Contains(mustJSON(r.Payload), `"header"`) {
		t.Fatalf("preview: %+v", r)
	}
}
