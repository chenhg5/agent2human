package resolve

import (
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

func TestGuide(t *testing.T) {
	p := base()
	p.Contacts[0].Tags = []string{"vip"}
	p.Contacts[0].Knobs.Honorific = sp("王总")
	p.Contacts[0].Knobs.Timing.QuietHours = sp("22:00-08:00")
	nt := rule("no_salary", "tag:vip", "must")
	nt.Category, nt.Statement = "taboo", "薪酬"
	appr := rule("boss_ok", "role:boss", "must", "approval")
	mine := rule("weekend", "contact:c_boss", "should")
	mine.Statement = "周末不发非紧急消息"
	emoji := rule("no_emoji_rule", "role:boss", "should", "check")
	emoji.Check = map[string]any{"type": "emoji_max", "value": 0}
	p.Rules = []domain.Rule{nt, appr, mine, emoji, rule("g1", "global", "should"), rule("g2", "global", "avoid")}
	b := mustResolve(t, p, Input{To: []string{"c_boss"}, Scenario: "s"})
	lines := Guide(p, b)
	if len(lines) < 5 || len(lines) > 8 {
		t.Fatalf("%d lines", len(lines))
	}
	var texts []string
	for _, l := range lines {
		texts = append(texts, l.Text)
		if len(l.Why) == 0 {
			t.Errorf("no why: %q", l.Text)
		}
	}
	all := strings.Join(texts, "\n")
	for _, want := range []string{"称呼：「王总」", "先说结论", "最多 3 行", "不用表情", "先过目", "不能谈：「薪酬」", "22:00-08:00", "最好：周末不发非紧急消息"} {
		if !strings.Contains(all, want) {
			t.Errorf("guide lacks %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "no_emoji_rule") || strings.Count(all, "表情") != 1 {
		t.Errorf("the emoji rule restates the emoji setting:\n%s", all)
	}
	// Deterministic.
	again := Guide(p, mustResolve(t, p, Input{To: []string{"c_boss"}, Scenario: "s"}))
	for i := range lines {
		if again[i].Text != lines[i].Text {
			t.Fatal("guide is not deterministic")
		}
	}
	if lines[0].Why[0].From != "contact:c_boss" {
		t.Errorf("address from %+v", lines[0].Why)
	}
}

// What the message is about adds that scenario's rules, ahead of the person's own.
func TestGuideSaysWhatTheMessageIsAbout(t *testing.T) {
	p := base()
	early := rule("early", "scenario:s", "must", "guide", "judge")
	early.Statement = "坏消息开门见山"
	mine := rule("weekend", "contact:c_boss", "should")
	mine.Statement = "周末不发非紧急消息"
	p.Rules = []domain.Rule{early, mine}
	text := func(scenario string) string {
		var texts []string
		for _, l := range Guide(p, mustResolve(t, p, Input{To: []string{"c_boss"}, Scenario: scenario})) {
			texts = append(texts, l.Text)
		}
		return strings.Join(texts, "\n")
	}
	with, without := text("s"), text("")
	if !strings.Contains(with, "坏消息开门见山") || strings.Index(with, "坏消息开门见山") > strings.Index(with, "周末不发非紧急消息") {
		t.Errorf("the scenario's rule should come before the person's:\n%s", with)
	}
	if strings.Contains(without, "坏消息开门见山") {
		t.Errorf("a scenario rule without the scenario:\n%s", without)
	}
}

func TestGuideLinesStartWithACapital(t *testing.T) {
	for in, want := range map[string]string{"no emoji": "No emoji", "Lead": "Lead", "": "", "称呼": "称呼"} {
		if got := capitalize(in); got != want {
			t.Errorf("capitalize(%q) = %q, want %q", in, got, want)
		}
	}
}

// In a group chat the approval line speaks of the group, not of "them".
func TestGuideGroupWording(t *testing.T) {
	p := v3()
	p.Rules = append(p.Rules, rule("boss_ok", "role:boss", "must", "approval"))
	b := mustResolve(t, p, Input{To: []string{"g_chat"}, Scenario: "s"})
	all := ""
	for _, l := range Guide(p, b) {
		all += l.Text + "\n"
	}
	if !strings.Contains(all, "在这个群里发的消息：发出去之前要你先过目") || strings.Contains(all, "给 TA") {
		t.Fatalf("group guide:\n%s", all)
	}
	// One to one it stays "to them".
	b = mustResolve(t, p, Input{To: []string{"c_boss"}, Scenario: "s"})
	all = ""
	for _, l := range Guide(p, b) {
		all += l.Text + "\n"
	}
	if !strings.Contains(all, "给 TA 的消息") {
		t.Fatalf("person guide:\n%s", all)
	}
}
