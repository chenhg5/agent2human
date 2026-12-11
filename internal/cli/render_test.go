package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func saveRenderCheck(t *testing.T, home, contents string, want int) string {
	t.Helper()
	r := run(t, home, "draft", "check", "--to", "c_zhang", "--scenario", "status_update", "--file", writeFile(t, "render-draft.json", contents))
	var report struct {
		ID string `json:"check_id"`
	}
	if err := jsonUnmarshal(r.stdout, &report); r.code != want || err != nil || report.ID == "" {
		t.Fatalf("check exit %d, want %d; decode: %v\n%s%s", r.code, want, err, r.stdout, r.stderr)
	}
	return report.ID
}

// Feishu Card JSON 2.0 uses body.elements, a collapsible_panel with expanded
// false, and header.title. https://open.feishu.cn/document/feishu-cards/card-json-v2-components/containers/collapsible-panel
// The footer uses markdown.text_align and markdown.text_size (notation).
// https://open.feishu.cn/document/feishu-cards/card-json-v2-components/content-components/rich-text
// Slack section.text is a text object, context.elements holds the footer, and
// the caller supplies thread_ts after posting the parent.
// https://docs.slack.dev/reference/block-kit/blocks/section-block/
// https://docs.slack.dev/reference/block-kit/blocks/context-block/
// https://docs.slack.dev/reference/methods/chat.postMessage/
func TestDraftRenderGolden(t *testing.T) {
	home := draftHome(t)
	useFakeJudge(t, home, "ok")
	apply(t, home, "--file", writeFile(t, "format.yaml", "version: 3\nknobs:\n  format: {layout: layered, details_max_lines: 3}\n  identity: {mode: agent, footer: Reply By Agent}\n"))
	id := saveRenderCheck(t, home, `{"summary":"验收已完成。","points":["回归覆盖了两种配置。"],"ask":{"question":"请确认是否归档。"}}`, ExitOK)
	apply(t, home, "--file", writeFile(t, "changed.yaml", "version: 3\nknobs:\n  identity: {footer: Changed after check}\n"))
	for _, channel := range []string{"lark", "slack", "text"} {
		t.Run(channel, func(t *testing.T) {
			r := run(t, home, "draft", "render", "--check-id", id, "--channel", channel)
			if r.code != ExitOK || !strings.Contains(r.stdout, "Reply By Agent") {
				t.Fatalf("render exit %d\n%s%s", r.code, r.stdout, r.stderr)
			}
			path := filepath.Join("testdata", "golden", "draft_render_"+channel+".json")
			if *update {
				if err := os.WriteFile(path, []byte(r.stdout), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil || r.stdout != string(want) {
				t.Fatalf("render differs from %s (run with -update): %v\n%s", path, err, r.stdout)
			}
		})
	}
	for _, tc := range []struct {
		draft   string
		verdict int
	}{
		{`{"summary":"交付进度正常。","points":["保证周四搞定。"]}`, ExitBlocked},
		{`{"summary":"交付进度正常 😀"}`, ExitRevise},
	} {
		id := saveRenderCheck(t, home, tc.draft, tc.verdict)
		r := run(t, home, "draft", "render", "--check-id", id)
		if r.code != ExitBlocked || !strings.Contains(r.stderr, "check_not_passed") || r.stdout != "" {
			t.Fatalf("expected check_not_passed, got %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	}
}

func TestLayeredLengthsAndLog(t *testing.T) {
	home := draftHome(t)
	useFakeJudge(t, home, "ok")
	apply(t, home, "--file", writeFile(t, "limits.yaml", "version: 3\nknobs:\n  length: {max_lines: 2, max_chars: 30}\n  format: {layout: layered, details_max_lines: 2}\n  identity: {footer: ''}\n"))
	id := saveRenderCheck(t, home, `{"summary":"已完成验收。","points":["回归验证覆盖了所有配置和多个独立的测试环境，合计完成了十轮检查。","可以归档。"]}`, ExitOK)
	var rendered struct {
		Text   string
		Footer string
	}
	ok(t, home, &rendered, "draft", "render", "--check-id", id, "--channel", "text")
	if rendered.Footer != "" || !strings.Contains(rendered.Text, "详情：") {
		t.Fatalf("unexpected rendered text: %+v", rendered)
	}
	var log struct {
		Message struct{ ID, Layout, Identity string }
		Flags   []string
	}
	ok(t, home, &log, "message", "log", "add", "--check-id", id, "--to", "c_zhang", "--platform", "lark",
		"--method", "api", "--status", "sent", "--approved-by", "owner", "--text-file", writeFile(t, "sent.txt", rendered.Text))
	if log.Message.Layout != "layered" || log.Message.Identity != "agent" || len(log.Flags) != 0 {
		t.Fatalf("incorrect render metadata: %+v", log)
	}
	var persisted struct{ Layout, Identity string }
	ok(t, home, &persisted, "message", "log", "get", "--id", log.Message.ID)
	if persisted.Layout != "layered" || persisted.Identity != "agent" {
		t.Fatalf("incorrect saved metadata: %+v", persisted)
	}
	for _, tc := range []struct {
		draft, section, kind string
		exit                 int
	}{
		{`{"summary":"甲\n乙\n丙","points":["细节。"]}`, "conclusion", "max_lines", ExitRevise},
		{`{"summary":"本次回归测试已经覆盖所有配置和多个独立测试环境并全部验证完成可以归档。"}`, "conclusion", "max_chars", ExitRevise},
		{`{"summary":"完成。","points":["第一项。","第二项。"],"facts":[{"text":"私下记录。","source":"确认"}]}`, "details", "max_lines", ExitBlocked},
	} {
		r := run(t, home, "draft", "check", "--to", "c_zhang", "--scenario", "status_update", "--file", writeFile(t, "over.json", tc.draft))
		var checked struct {
			Checks []struct {
				Type     string
				Pass     bool
				Evidence []struct{ Section string }
			}
		}
		if err := jsonUnmarshal(r.stdout, &checked); err != nil || r.code != tc.exit {
			t.Fatalf("wrong length verdict: %d %v\n%s%s", r.code, err, r.stdout, r.stderr)
		}
		found := false
		for _, c := range checked.Checks {
			found = found || (!c.Pass && c.Type == tc.kind && len(c.Evidence) > 0 && c.Evidence[0].Section == tc.section)
		}
		if !found {
			t.Fatalf("missing %s evidence on %s: %s", tc.kind, tc.section, r.stdout)
		}
	}
}

func TestFormatPolicyRoundTripAndBriefEtag(t *testing.T) {
	home := draftHome(t)
	args := []string{"brief", "get", "--to", "c_zhang", "--scenario", "status_update", "--channel", "lark", "--compact"}
	type brief struct {
		Etag   string `json:"brief_etag"`
		Format struct {
			Layout, Footer string
			Capabilities   struct{ Card, Markdown bool }
		}
	}
	var before, after brief
	ok(t, home, &before, args...)
	file := writeFile(t, "format.yaml", "version: 3\nknobs:\n  format: {layout: layered}\n  identity: {mode: agent, footer: ''}\nchannels:\n  - id: lark\n    name: Lark\n    capabilities: {markdown: true}\n")
	apply(t, home, "--file", file)
	ok(t, home, &after, args...)
	// A v0.3 pack's channel capabilities are read but no longer configure
	// anything: what lark can render is a2h's own default.
	if before.Etag == after.Etag || after.Format.Layout != "layered" || after.Format.Footer != "" ||
		!after.Format.Capabilities.Card || !after.Format.Capabilities.Markdown {
		t.Fatalf("unexpected format after applying policy: %+v (before %+v)", after, before)
	}

	exp := run(t, home, "policy", "export")
	fresh := initHome(t)
	apply(t, fresh, "--file", writeFile(t, "roundtrip.yaml", exp.stdout), "--prune")
	if actual := run(t, fresh, "policy", "export").stdout; exp.code != ExitOK || actual != exp.stdout {
		t.Fatal("message format policy did not round-trip")
	}
	unsupported := writeFile(t, "mode.yaml", "version: 3\nknobs:\n  identity: {mode: as_user}\n")
	result := run(t, home, "policy", "apply", "--file", unsupported)
	if result.code != ExitUsage || !strings.Contains(result.stderr, "never here") {
		t.Fatalf("global as_user must be refused: %d %s", result.code, result.stderr)
	}
}
