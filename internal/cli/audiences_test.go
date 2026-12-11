package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

type audienceDraft struct {
	Audience string
	Verdict  string
	Checks   []struct {
		RuleID   string `json:"rule_id"`
		Type     string
		Pass     bool
		Evidence []struct{ Snippet string }
	}
	Gate struct {
		Approval string
		Reasons  []struct {
			RuleID string `json:"rule_id"`
		}
	}
}

func checkDraft(t *testing.T, home, to string, draft map[string]string, extra ...string) (audienceDraft, int) {
	t.Helper()
	body, _ := json.Marshal(draft)
	r := run(t, home, append([]string{"draft", "check", "--to", to, "--file", writeFile(t, "d.json", string(body))}, extra...)...)
	var d audienceDraft
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil {
		t.Fatalf("draft check %s: %d %s %s", to, r.code, r.stdout, r.stderr)
	}
	return d, r.code
}

func failedSnippets(d audienceDraft, rule string) []string {
	var out []string
	for _, c := range d.Checks {
		if c.RuleID == rule && !c.Pass {
			for _, e := range c.Evidence {
				out = append(out, e.Snippet)
			}
			if len(c.Evidence) == 0 {
				out = append(out, "")
			}
		}
	}
	return out
}

// A public place: written as the user, only public information, the
// platform's limits, and deterministic checks for names and internal links.
func TestPublicAudience(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "contact", "add", "--id", "c_wang", "--name", "王建国", "--role", "peer", "--alias", "老王")
	ok(t, home, nil, "group", "add", "--id", "g_dev", "--name", "研发群", "--kind", "chat")
	ok(t, home, nil, "group", "add", "--id", "p_twitter", "--name", "我的推特", "--kind", "public", "--platform", "twitter", "--audience-note", "关注者，多是开发者")
	// The platform's limit is an ordinary rule on platform:twitter.
	ok(t, home, nil, "rule", "add", "--scope", "platform:twitter", "--kind", "must", "--text", "正文不超过 280 字", "--check", "max_chars:280", "--id", "twitter_limit")
	assertError(t, run(t, home, "group", "add", "--id", "p_bad", "--name", "x", "--kind", "public"), ExitUsage, "invalid_input")
	assertError(t, run(t, home, "group", "update", "--id", "p_twitter", "--clearance", "confidential"), ExitUsage, "invalid_input")

	var b struct {
		Audience string
		Format   struct {
			Identity string
			Layout   string
			MaxChars int `json:"max_chars"`
		}
		To      []struct{ Clearance string }
		Channel struct{ ID string }
	}
	ok(t, home, &b, "brief", "get", "--to", "p_twitter")
	if b.Audience != "public" || b.Format.Identity != "as_user" || b.To[0].Clearance != "public" || b.Channel.ID != "twitter" || b.Format.MaxChars != 280 || b.Format.Layout != "plain" {
		t.Fatalf("public brief: %+v", b)
	}
	ok(t, home, &b, "brief", "get", "--to", "c_wang", "--scenario", "status_update")
	if b.Audience != "dm" {
		t.Fatalf("dm brief: %+v", b)
	}
	ok(t, home, &b, "brief", "get", "--to", "g_dev", "--scenario", "status_update")
	if b.Audience != "group" {
		t.Fatalf("group brief: %+v", b)
	}
	assertError(t, run(t, home, "brief", "get", "--to", "p_twitter,c_wang", "--scenario", "status_update"), ExitUsage, "public_alone")

	text := "新版本发布了！感谢老王帮忙测试，文档在 https://example.feishu.cn/docx/AbC123 ，演示 http://10.0.0.5:8080/demo 。" + strings.Repeat("这次主要改进了性能和稳定性。", 20)
	d, code := checkDraft(t, home, "p_twitter", map[string]string{"text": text})
	if code != ExitBlocked || d.Audience != "public" {
		t.Fatalf("public draft: %d %+v", code, d)
	}
	if got := strings.Join(failedSnippets(d, "public_no_names"), "|"); got != "老王" {
		t.Errorf("names: %q", got)
	}
	if got := strings.Join(failedSnippets(d, "public_no_internal_links"), "|"); got != "https://example.feishu.cn/docx/AbC123|http://10.0.0.5:8080/demo" {
		t.Errorf("links: %q", got)
	}
	if len(failedSnippets(d, "twitter_limit")) != 1 {
		t.Errorf("length: %+v", d.Checks)
	}
	if d.Gate.Approval != "required" || d.Gate.Reasons[0].RuleID != "public_review" {
		t.Errorf("gate: %+v", d.Gate)
	}
	// A clean post passes the checks and waits for the user.
	d, code = checkDraft(t, home, "p_twitter", map[string]string{"text": "新版本发布了，性能更好，欢迎试用 https://example.com/release"})
	if len(failedSnippets(d, "public_no_names"))+len(failedSnippets(d, "public_no_internal_links"))+len(failedSnippets(d, "twitter_limit")) != 0 || d.Gate.Approval != "required" {
		t.Fatalf("clean post: %d %+v", code, d)
	}
	// The same names in a DM are fine: public_post is attached to public only.
	d, _ = checkDraft(t, home, "c_wang", map[string]string{"text": "老王，文档在 https://example.feishu.cn/docx/AbC123"})
	if len(failedSnippets(d, "public_no_names"))+len(failedSnippets(d, "public_no_internal_links")) != 0 {
		t.Fatalf("dm checked as public: %+v", d.Checks)
	}

	// Review can be turned off for this place, with confirmation.
	assertError(t, run(t, home, "rule", "off", "--id", "public_review", "--scope", "group:p_twitter"), ExitUsage, "confirmation_required")
	ok(t, home, nil, "rule", "off", "--id", "public_review", "--scope", "group:p_twitter", "--yes")
	d, _ = checkDraft(t, home, "p_twitter", map[string]string{"text": "新版本发布了，欢迎试用"})
	if d.Gate.Approval == "required" {
		t.Fatalf("review still on: %+v", d.Gate)
	}

	// 小红书 (any name): a title of at most 20 characters, as a rule.
	ok(t, home, nil, "group", "add", "--id", "p_xhs", "--name", "我的小红书", "--kind", "public", "--platform", "小红书")
	ok(t, home, nil, "rule", "add", "--scope", "platform:小红书", "--kind", "must", "--text", "标题不超过 20 字", "--check", "title_max_chars:20", "--id", "xhs_title")
	d, code = checkDraft(t, home, "p_xhs", map[string]string{"title": "这是一个特别特别特别特别特别长的小红书标题啊", "text": "正文"})
	if len(failedSnippets(d, "xhs_title")) != 1 || code != ExitBlocked {
		t.Fatalf("title limit: %d %+v", code, d.Checks)
	}
	d, code = checkDraft(t, home, "p_xhs", map[string]string{"title": "短标题", "text": "正文"})
	if len(failedSnippets(d, "xhs_title")) != 0 {
		t.Fatalf("short title: %d %+v", code, d.Checks)
	}
}

// Packs: work habits are pack work on dm and group; a pack can be added,
// filled, attached, detached (with confirmation for rules that must hold),
// turned off, removed and restored.
func TestPacks(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "tag", "add", "--name", "大客户")
	ok(t, home, nil, "contact", "add", "--id", "c_liu", "--name", "刘总", "--role", "customer", "--tag", "大客户")
	var packs []struct {
		ID     string
		Scopes []struct{ Scope string }
		Rules  []struct{ ID string }
	}
	ok(t, home, &packs, "pack", "list")
	if len(packs) != 2 || packs[0].ID != "public_post" || packs[1].ID != "work" || len(packs[1].Rules) != 8 || len(packs[1].Scopes) != 2 {
		t.Fatalf("default packs: %+v", packs)
	}
	var pr struct {
		Rules []struct {
			Rule   struct{ ID string }
			Status string
			Pack   string
			Via    *struct{ Scope string }
		}
	}
	ok(t, home, &pr, "contact", "rules", "--id", "c_liu")
	found := false
	for _, r := range pr.Rules {
		found = found || (r.Rule.ID == "conclusion_first" && r.Pack == "work" && r.Via != nil && r.Via.Scope == "audience:dm")
	}
	if !found {
		t.Fatalf("contact rules without pack/via: %+v", pr)
	}

	ok(t, home, nil, "pack", "add", "--id", "customer_rules", "--name", "客户守则")
	var added struct {
		MaybeConflicts []struct {
			RuleID string `json:"rule_id"`
		} `json:"maybe_conflicts"`
	}
	ok(t, home, &added, "rule", "add", "--pack", "customer_rules", "--kind", "must", "--text", "报价先给我看", "--id", "quote_review")
	assertError(t, run(t, home, "rule", "add", "--pack", "customer_rules", "--scope", "global", "--kind", "should", "--text", "x"), ExitUsage, "conflicting_flags")
	var res struct {
		Affects int
		People  []struct{ ID string }
	}
	r := run(t, home, "pack", "attach", "--id", "customer_rules", "--scope", "tag:大客户", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, `"c_liu"`) {
		t.Fatalf("attach dry run: %d %s", r.code, r.stdout)
	}
	ok(t, home, &res, "pack", "attach", "--id", "customer_rules", "--scope", "tag:大客户")
	if res.Affects != 1 || res.People[0].ID != "c_liu" {
		t.Fatalf("attach: %+v", res)
	}
	ok(t, home, &pr, "contact", "rules", "--id", "c_liu")
	found = false
	for _, r := range pr.Rules {
		found = found || (r.Rule.ID == "quote_review" && r.Pack == "customer_rules" && r.Via != nil && r.Via.Scope == "tag:大客户" && r.Status == "active")
	}
	if !found {
		t.Fatalf("pack rule not on the tagged contact: %+v", pr)
	}
	// Detaching or turning off a pack with a must rule needs --yes.
	assertError(t, run(t, home, "pack", "detach", "--id", "customer_rules", "--scope", "tag:大客户"), ExitUsage, "confirmation_required")
	r = run(t, home, "pack", "detach", "--id", "customer_rules", "--scope", "tag:大客户", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, "quote_review") || !strings.Contains(r.stdout, `"c_liu"`) {
		t.Fatalf("detach dry run: %d %s", r.code, r.stdout)
	}
	assertError(t, run(t, home, "pack", "update", "--id", "customer_rules", "--off"), ExitUsage, "confirmation_required")
	ok(t, home, nil, "pack", "update", "--id", "customer_rules", "--off", "--yes")
	ok(t, home, &pr, "contact", "rules", "--id", "c_liu")
	for _, r := range pr.Rules {
		if r.Rule.ID == "quote_review" {
			t.Fatalf("rule of a pack turned off still applies: %+v", r)
		}
	}
	ok(t, home, nil, "pack", "update", "--id", "customer_rules", "--on")
	ok(t, home, nil, "pack", "detach", "--id", "customer_rules", "--scope", "tag:大客户", "--yes")
	ok(t, home, nil, "pack", "remove", "--id", "customer_rules", "--yes")

	// Settings on a pack apply where it is attached.
	ok(t, home, nil, "knob", "set", "--scope", "pack:work", "--set", "length.max_chars=500")
	var b struct {
		Knobs map[string]struct {
			Value any
			From  string
		}
	}
	ok(t, home, &b, "brief", "get", "--to", "c_liu", "--scenario", "status_update")
	if k := b.Knobs["length.max_chars"]; k.From != "audience:dm" {
		t.Fatalf("pack knob: %+v", k)
	}

	// Restoring a removed default pack brings its rules back.
	assertError(t, run(t, home, "pack", "remove", "--id", "public_post"), ExitUsage, "confirmation_required")
	ok(t, home, nil, "pack", "remove", "--id", "public_post", "--yes")
	var missing []struct{ ID, Scope string }
	ok(t, home, &missing, "rule", "restore", "--list")
	if len(missing) != 4 || missing[0].Scope != "pack:public_post" {
		t.Fatalf("missing after removing public_post: %+v", missing)
	}
	ok(t, home, nil, "rule", "restore", "--id", "public_post")
	ok(t, home, &packs, "pack", "list")
	if len(packs) != 2 || packs[0].ID != "public_post" || len(packs[0].Rules) != 4 {
		t.Fatalf("restored: %+v", packs)
	}
}

func TestAnyPlatformName(t *testing.T) {
	home := initHome(t)
	// No platform is preset and none needs adding: any name works.
	if r := run(t, home, "channel", "list"); r.code != ExitUsage {
		t.Fatalf("channel list still exists: %d", r.code)
	}
	ok(t, home, nil, "group", "add", "--id", "p_m", "--name", "我的长毛象", "--kind", "public", "--platform", "Mastodon")
	ok(t, home, nil, "rule", "add", "--scope", "channel:mastodon", "--kind", "must", "--text", "At most 500 characters", "--check", "max_chars:500", "--id", "md_limit")
	var r struct{ Scope string }
	ok(t, home, &r, "rule", "get", "--id", "md_limit")
	if r.Scope != "platform:mastodon" {
		t.Fatalf("channel: is an alias of platform: %+v", r)
	}
	d, _ := checkDraft(t, home, "p_m", map[string]string{"text": strings.Repeat("好", 501)})
	if len(failedSnippets(d, "md_limit")) != 1 {
		t.Fatalf("mastodon limit: %+v", d.Checks)
	}
	// The same rule reaches a contact's draft sent on that platform.
	ok(t, home, nil, "contact", "add", "--id", "c_li", "--name", "李工", "--role", "peer", "--account", "mastodon:handle=@li@example.com")
	d, _ = checkDraft(t, home, "c_li", map[string]string{"text": strings.Repeat("好", 501)}, "--channel", "mastodon")
	if len(failedSnippets(d, "md_limit")) != 1 {
		t.Fatalf("contact on mastodon: %+v", d.Checks)
	}
	d, _ = checkDraft(t, home, "c_li", map[string]string{"text": strings.Repeat("好", 501)}, "--channel", "推特")
	if len(failedSnippets(d, "md_limit")) != 0 {
		t.Fatalf("mastodon rule on 推特: %+v", d.Checks)
	}
	// Settings and turned-off rules on a platform layer; packs attach to it.
	ok(t, home, nil, "knob", "set", "--scope", "platform:推特", "--set", "emoji=none")
	var b struct {
		Knobs map[string]struct{ Value any }
	}
	ok(t, home, &b, "brief", "get", "--to", "c_li", "--scenario", "status_update", "--channel", "推特")
	if b.Knobs["emoji"].Value != "none" {
		t.Fatalf("platform knob: %+v", b.Knobs["emoji"])
	}
	ok(t, home, nil, "pack", "add", "--id", "short_posts", "--name", "短帖", "--scope", "platform:推特")
	// Bad names and bad checks are refused.
	assertError(t, run(t, home, "rule", "add", "--scope", "platform:a b", "--kind", "must", "--text", "x"), ExitUsage, "invalid_scope")
	assertError(t, run(t, home, "rule", "add", "--scope", "platform:x", "--kind", "must", "--text", "x", "--check", "max_chars:many"), ExitUsage, "invalid_check")
	assertError(t, run(t, home, "rule", "add", "--scope", "platform:x", "--kind", "must", "--text", "x", "--check", "nope:1"), ExitUsage, "invalid_check")
}

// A pack's rule can be turned off where the pack is attached: review off
// for every public place, with confirmation.
func TestPackRuleOffAtAttachedLayer(t *testing.T) {
	home := initHome(t)
	ok(t, home, nil, "group", "add", "--id", "p_twitter", "--name", "我的推特", "--kind", "public", "--platform", "twitter")
	assertError(t, run(t, home, "rule", "off", "--id", "public_review", "--scope", "audience:public"), ExitUsage, "confirmation_required")
	ok(t, home, nil, "rule", "off", "--id", "public_review", "--scope", "audience:public", "--yes")
	d, _ := checkDraft(t, home, "p_twitter", map[string]string{"text": "新版本发布了，欢迎试用"})
	if d.Gate.Approval == "required" {
		t.Fatalf("review still on: %+v", d.Gate)
	}
	ok(t, home, nil, "rule", "on", "--id", "public_review", "--scope", "audience:public")
	d, _ = checkDraft(t, home, "p_twitter", map[string]string{"text": "新版本发布了，欢迎试用"})
	if d.Gate.Approval != "required" {
		t.Fatalf("review not back: %+v", d.Gate)
	}
	// Still not for a layer the pack is not attached to and that is not narrower.
	assertError(t, run(t, home, "rule", "off", "--id", "public_review", "--scope", "audience:dm", "--yes"), ExitUsage, "invalid_scope")
}
