package cli

import (
	"strings"
	"testing"
)

func TestBriefEtagCache(t *testing.T) {
	home := groupHome(t)
	var b struct {
		BriefEtag string `json:"brief_etag"`
		Unchanged bool
	}
	ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", "status_update")
	etag := b.BriefEtag
	if !strings.HasPrefix(etag, "be_") {
		t.Fatalf("etag %q", etag)
	}
	ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", "status_update", "--if-none-match", etag)
	if !b.Unchanged || b.BriefEtag != etag {
		t.Fatalf("if-none-match unchanged: %+v", b)
	}
	// The older flag accepts an etag too.
	ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", "status_update", "--if-changed-since", etag)
	if !b.Unchanged || b.BriefEtag != etag {
		t.Fatalf("--if-changed-since with an etag: %+v", b)
	}
	// A change to someone else keeps it.
	ok(t, home, nil, "contact", "update", "--id", "c_chen", "--title", "SRE")
	b = struct {
		BriefEtag string `json:"brief_etag"`
		Unchanged bool
	}{}
	ok(t, home, &b, "brief", "get", "--to", "c_zhang", "--scenario", "status_update", "--if-none-match", etag)
	if !b.Unchanged {
		t.Fatal("unrelated change invalidated the brief")
	}
	// Compact is less than half.
	full := run(t, home, "brief", "get", "--to", "c_zhang", "--scenario", "status_update").stdout
	short := run(t, home, "brief", "get", "--to", "c_zhang", "--scenario", "status_update", "--compact").stdout
	if len(short)*2 > len(full) || !strings.Contains(short, etag) {
		t.Errorf("compact %d bytes vs full %d", len(short), len(full))
	}
	assertError(t, run(t, home, "brief", "get", "--to", "c_zhang", "--scenario", "status_update", "--if-none-match", etag, "--if-changed-since", "pv_0001"), ExitUsage, "conflicting_flags")

	// The boss's limit tightens: --if-none-match returns the full brief, and
	// draft check --brief warns brief_stale with just the change.
	ok(t, home, nil, "contact", "update", "--id", "c_zhang", "--familiarity", "close")
	r := run(t, home, "brief", "get", "--to", "c_zhang", "--scenario", "status_update", "--if-none-match", etag)
	if strings.Contains(r.stdout, `"unchanged"`) || !strings.Contains(r.stdout, `"must"`) {
		t.Fatalf("changed brief: %s", r.stdout)
	}
	var d struct {
		Warnings     []string
		BriefEtag    string `json:"brief_etag"`
		BriefChanges []struct {
			Field, Change, Source string
			RuleID                string `json:"rule_id"`
		} `json:"brief_changes"`
		Brief *struct{} `json:"brief"`
	}
	r = run(t, home, "draft", "check", "--to", "c_zhang", "--scenario", "status_update", "--brief", etag, "--file", writeFile(t, "d.json", `{"text": "张总，支付接口今晚 22:00 发版。"}`))
	decodeInto(t, r.stdout, &d)
	fields := map[string]bool{}
	for _, c := range d.BriefChanges {
		fields[c.Field+"/"+c.RuleID] = true
	}
	if !strings.Contains(strings.Join(d.Warnings, " "), "brief_stale") || !fields["knobs.formality/"] || !fields["should/familiarity_close_skip_pleasantries"] || d.Brief != nil || d.BriefEtag == etag {
		t.Fatalf("stale check: %s", r.stdout)
	}
	// The current etag: no warning, no changes.
	r = run(t, home, "draft", "check", "--to", "c_zhang", "--scenario", "status_update", "--brief", d.BriefEtag, "--file", writeFile(t, "d.json", `{"text": "收到"}`))
	if strings.Contains(r.stdout, "brief_stale") {
		t.Errorf("fresh etag warned: %s", r.stdout)
	}
	// An etag a2h never gave: stale, with the compact brief instead.
	r = run(t, home, "draft", "check", "--to", "c_zhang", "--brief", "be_0000000000000000", "--file", writeFile(t, "d.json", `{"text": "收到"}`))
	if !strings.Contains(r.stdout, "brief_stale") || !strings.Contains(r.stdout, `"brief": {`) {
		t.Errorf("unknown etag: %s", r.stdout)
	}
}
