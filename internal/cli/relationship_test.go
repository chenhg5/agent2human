package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
)

func TestRelationshipFlow(t *testing.T) {
	home := messageHome(t)
	var sent struct {
		Message      struct{ ID, Direction string }
		MemoryPrompt string `json:"memory_prompt"`
	}
	ok(t, home, &sent, "message", "log", "add", "--to", "c_li", "--method", "cli", "--status", "sent", "--text", "I will send the plan tomorrow. Please confirm the venue.")
	if sent.Message.Direction != "out" || !strings.Contains(sent.MemoryPrompt, "--expects-reply") || !strings.Contains(sent.MemoryPrompt, sent.Message.ID) {
		t.Fatalf("outgoing prompt: %+v", sent)
	}
	due := time.Now().UTC().Add(24 * time.Hour).Format("2006-01-02")
	proposal := `{"source":"` + sent.Message.ID + `","items":[{"kind":"promise","text":"Send the plan","owes":"me","due_at":"` + due + `"},{"kind":"interest","text":"Prefers a short plan"}]}`
	file := writeFile(t, "items.json", proposal)
	var proposed struct {
		Items []struct{ ID, Status, Source string }
	}
	ok(t, home, &proposed, "memory", "propose", "--contact", "c_li", "--file", file)
	if len(proposed.Items) != 2 || proposed.Items[0].Status != "confirmed" || proposed.Items[1].Status != "proposed" || proposed.Items[0].Source != sent.Message.ID {
		t.Fatalf("confirmation: %+v", proposed)
	}
	ok(t, home, nil, "memory", "confirm", "--id", proposed.Items[1].ID, "--via", "chat", "--said", "Yes, keep it")
	var outcome struct {
		ExpectsReply bool `json:"expects_reply"`
	}
	ok(t, home, &outcome, "message", "outcome", "set", "--id", sent.Message.ID, "--expects-reply")
	if !outcome.ExpectsReply {
		t.Fatal("expects_reply not saved")
	}
	var received struct {
		Message struct {
			ID, Direction string
			Text          *string
		}
		MemoryPrompt  string `json:"memory_prompt"`
		OutcomePrompt string `json:"outcome_prompt"`
	}
	ok(t, home, &received, "message", "log", "add", "--direction", "in", "--from", "c_li", "--reply-to", sent.Message.ID, "--text", "The venue is confirmed. Thank you.")
	if received.Message.Direction != "in" || received.Message.Text != nil || received.OutcomePrompt == "" || received.MemoryPrompt == "" {
		t.Fatalf("incoming text or prompts: %+v", received)
	}
	replyProposal := `{"source":"` + received.Message.ID + `","items":[{"kind":"interest","text":"Wants a Thursday review","source_note":"Reply about the review window"}]}`
	var fromReply struct {
		Items []struct {
			Status, Source string
			SourceNote     string `json:"source_note"`
		}
	}
	ok(t, home, &fromReply, "memory", "propose", "--contact", "c_li", "--file", writeFile(t, "reply-items.json", replyProposal))
	if len(fromReply.Items) != 1 || fromReply.Items[0].Status != "proposed" || fromReply.Items[0].Source != received.Message.ID || fromReply.Items[0].SourceNote == "" {
		t.Fatalf("reply provenance and confirmation: %+v", fromReply)
	}
	var answered struct {
		Result         string
		ReplyMessageID string `json:"reply_message_id"`
		LatencySeconds int64  `json:"latency_seconds"`
	}
	ok(t, home, &answered, "message", "outcome", "set", "--id", sent.Message.ID, "--result", "answered", "--tone", "same", "--tags", "short,clear")
	if answered.Result != "answered" || answered.ReplyMessageID != received.Message.ID {
		t.Fatalf("outcome: %+v", answered)
	}
	var brief struct {
		Relationship []struct {
			ContactID  string `json:"contact_id"`
			OwesMe     []any  `json:"owes_me"`
			CaresAbout []any  `json:"cares_about"`
		}
	}
	ok(t, home, &brief, "brief", "get", "--to", "c_li")
	if len(brief.Relationship) != 1 || len(brief.Relationship[0].OwesMe) != 1 || len(brief.Relationship[0].CaresAbout) != 1 {
		t.Fatalf("brief relationship: %+v", brief)
	}
	var digest struct {
		Due struct {
			Items []any `json:"items"`
		}
	}
	ok(t, home, &digest, "digest", "--no-link")
	if len(digest.Due.Items) != 1 {
		t.Fatalf("digest due: %+v", digest)
	}
	if pack := run(t, home, "policy", "export").stdout; strings.Contains(pack, "Send the plan") || strings.Contains(pack, "memory_kinds") || strings.Contains(pack, "outcomes:") {
		t.Fatal("relationship data leaked into the policy export")
	}
}

func TestRelationshipValidationAndNoReply(t *testing.T) {
	home := messageHome(t)
	assertError(t, run(t, home, "message", "log", "add", "--direction", "in", "--from", "c_li", "--text", "hi", "--status", "sent"), ExitUsage, "invalid_status")
	assertError(t, run(t, home, "message", "log", "add", "--direction", "out", "--to", "c_li", "--method", "cli", "--status", "received", "--text", "hi"), ExitUsage, "invalid_outbound_flags")
	assertError(t, run(t, home, "memory", "propose", "--contact", "c_li", "--file", writeFile(t, "bad.json", `{"source":"manual","items":[{"kind":"promise","text":"Send it"}]}`)), ExitUsage, "missing_due")
	var sent struct{ Message struct{ ID string } }
	ok(t, home, &sent, "message", "log", "add", "--to", "c_li", "--method", "cli", "--status", "sent", "--text", "Please answer")
	ok(t, home, nil, "message", "outcome", "set", "--id", sent.Message.ID, "--expects-reply")
	st, e := sqlite.Open(filepath.Join(home, "a2h.db"))
	if e != nil {
		t.Fatal(e)
	}
	_, e = st.DB.Exec(`UPDATE message_log SET created_at=? WHERE id=1`, time.Now().UTC().Add(-4*24*time.Hour).Format(time.RFC3339))
	st.Close()
	if e != nil {
		t.Fatal(e)
	}
	var outcomes []struct{ Result string }
	ok(t, home, &outcomes, "message", "outcome", "list", "--contact", "c_li")
	if len(outcomes) != 1 || outcomes[0].Result != "no_reply" {
		t.Fatalf("derived no_reply: %+v", outcomes)
	}
	var dry map[string]any
	r := run(t, home, "memory", "add", "--contact", "c_li", "--kind", "interest", "--text", "Example", "--dry-run")
	if r.code != ExitDryRun || json.Unmarshal([]byte(r.stdout), &dry) != nil || dry["dry_run"] != true {
		t.Fatalf("dry run: %+v", r)
	}
	var mode struct {
		InboundText string `json:"inbound_text"`
	}
	ok(t, home, &mode, "message", "inbound-text")
	if mode.InboundText != "none" {
		t.Fatalf("default: %+v", mode)
	}
	ok(t, home, &mode, "message", "inbound-text", "--mode", "summary")
	assertError(t, run(t, home, "message", "log", "add", "--direction", "in", "--from", "c_li", "--text", "raw"), ExitUsage, "missing_summary")
	assertError(t, run(t, home, "message", "log", "add", "--direction", "in", "--from", "c_li", "--text", "raw", "--account", "lark.user_id=x", "--summary", "short"), ExitUsage, "invalid_inbound_flags")
	var summarized struct{ Message struct{ Text *string } }
	ok(t, home, &summarized, "message", "log", "add", "--direction", "in", "--from", "c_li", "--text", "raw", "--summary", "short summary")
	if summarized.Message.Text == nil || *summarized.Message.Text != "short summary" {
		t.Fatalf("summary retention: %+v", summarized)
	}
	var custom struct {
		Items   []struct{ ID, Status string }
		NewKind struct{ Status string } `json:"new_kind"`
	}
	customFile := writeFile(t, "custom-kind.json", `{"source":"manual","new_kind":{"name":"milestone","about":"A project milestone"},"items":[{"kind":"milestone","text":"Pilot review"}]}`)
	ok(t, home, &custom, "memory", "propose", "--contact", "c_li", "--file", customFile)
	if custom.NewKind.Status != "proposed" || len(custom.Items) != 1 || custom.Items[0].Status != "proposed" {
		t.Fatalf("new kind proposal: %+v", custom)
	}
	assertError(t, run(t, home, "memory", "confirm", "--id", custom.Items[0].ID), ExitUsage, "invalid_kind")
	ok(t, home, nil, "memory", "kind", "update", "--name", "milestone", "--confirm")
	ok(t, home, nil, "memory", "confirm", "--id", custom.Items[0].ID)
	assertError(t, run(t, home, "memory", "kind", "remove", "--name", "milestone"), ExitConflict, "kind_in_use")
}

func TestOverdueRelationshipHintDoesNotBlock(t *testing.T) {
	home := messageHome(t)
	draft := writeFile(t, "draft.json", `{"text":"Could you send an update?"}`)
	before := run(t, home, "draft", "check", "--to", "c_li", "--file", draft)
	if before.code != ExitOK && before.code != ExitRevise && before.code != ExitUnjudged {
		t.Fatalf("baseline check: %+v", before)
	}
	yesterday := time.Now().UTC().Add(-24 * time.Hour).Format("2006-01-02")
	ok(t, home, nil, "memory", "add", "--contact", "c_li", "--kind", "awaiting", "--text", "Review the outline", "--due-at", yesterday)
	after := run(t, home, "draft", "check", "--to", "c_li", "--file", draft)
	var first, second struct {
		Verdict           string
		RelationshipHints []string `json:"relationship_hints"`
	}
	if json.Unmarshal([]byte(before.stdout), &first) != nil || json.Unmarshal([]byte(after.stdout), &second) != nil || after.code != before.code || second.Verdict != first.Verdict || len(second.RelationshipHints) != 1 {
		t.Fatalf("relationship hint changed verdict: before=%+v after=%+v", before, after)
	}
}
