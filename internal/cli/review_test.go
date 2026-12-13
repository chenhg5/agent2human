package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

func useLegacyReview(t *testing.T, home string) {
	t.Helper()
	st, err := sqlite.Open(filepath.Join(home, "a2h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.DB.Exec(`UPDATE review_state SET data=json_set(data,'$.levels',json('{}'),'$.history',json('[]'))`); err != nil {
		t.Fatal(err)
	}
}

func TestReviewDefaultAndUpgrade(t *testing.T) {
	var b domain.ReviewDecision
	fresh := initHome(t)
	ok(t, fresh, nil, "contact", "add", "--id", "c_alex", "--name", "Alex Example", "--role", "peer")
	ok(t, fresh, &b, "brief", "get", "--to", "c_alex")
	if !b.Required || b.Level != "all" {
		t.Fatalf("fresh: %+v", b)
	}
	old := upgradedHome(t, "v0.12.1")
	ok(t, old, &b, "brief", "get", "--to", "c_alex")
	if b.Required || b.Level != "legacy" || b.Reason != "legacy" {
		t.Fatalf("upgraded: %+v", b)
	}
}

func TestReviewAlignmentWalkthrough(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)
	call := func(dest any, args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		a := &App{Stdout: &stdout, Stderr: &stderr, Stores: sqlite.Factory{}, Now: func() time.Time { return now }, Getenv: func(k string) string {
			if k == "A2H_HOME" {
				return home
			}
			return ""
		}}
		if code := a.Run(args); code != 0 {
			t.Fatalf("%v: %d %s %s", args, code, stdout.String(), stderr.String())
		}
		if dest != nil {
			if err := json.Unmarshal(stdout.Bytes(), dest); err != nil {
				t.Fatalf("%v: %v: %s", args, err, stdout.String())
			}
		}
		return stdout.String()
	}
	step := func(name string, data any) { t.Helper(); raw, _ := json.Marshal(data); t.Logf("%s %s", name, raw) }
	call(nil, "init", "--lang", "en")
	call(nil, "policy", "apply", "--file", "../../examples/en/people.yaml")
	useFakeJudge(t, home, "ok")
	const recipient = "c_alex"
	checkDraft := func(text string) app.DraftReport {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"text": text})
		var report app.DraftReport
		call(&report, "draft", "check", "--to", recipient, "--channel", "slack", "--file", writeFile(t, "draft.json", string(raw)))
		return report
	}
	request := func(ck string) string {
		t.Helper()
		var a approvalOut
		call(&a, "approval", "request", "--check-id", ck)
		return a.ID
	}
	first := checkDraft("Alex, the test notes are in the shared folder.")
	if first.ReviewDecision == nil || first.Level != "all" || !first.Required {
		t.Fatalf("first check: %+v", first.ReviewDecision)
	}
	step("first draft", first.ReviewDecision)
	ap := request(first.CheckID)
	var edited app.ApproveResult
	call(&edited, "approval", "approve", "--id", ap, "--text-file", writeFile(t, "edit.txt", "Alex, the test notes are in the project folder."),
		"--make-rule", "Put the document location first in status updates.", "--via", "chat", "--said", "Use this version and keep that rule.")
	if !edited.Edited || edited.Proposal == nil || edited.Proposal.Status != "proposed" {
		t.Fatalf("edited approval: %+v", edited.ApprovalView)
	}
	corrections := voiceList(t, home, "--contact", recipient)
	if len(corrections) != 1 || corrections[0].ApprovalID != ap || corrections[0].Original == corrections[0].Text {
		t.Fatalf("correction: %+v", corrections)
	}
	step("proposal", edited.Proposal)
	var proposal domain.ReviewProposal
	call(&proposal, "review", "confirm", "--id", edited.Proposal.ID)
	if proposal.Status != "confirmed" || proposal.RuleID == "" {
		t.Fatalf("confirmed: %+v", proposal)
	}
	call(nil, "rule", "get", "--id", proposal.RuleID)
	step("confirmed rule", proposal.RuleID)
	for i := 1; i <= 19; i++ {
		now = now.Add(5 * time.Hour)
		report := checkDraft(fmt.Sprintf("Alex, update %d is in the project folder.", i))
		call(nil, "approval", "approve", "--id", request(report.CheckID))
		if i == 18 {
			var digest app.Digest
			call(&digest, "digest", "--no-link")
			if len(digest.Review.Suggestions) != 0 {
				t.Fatalf("19 decisions yielded suggestions: %+v", digest.Review.Suggestions)
			}
		}
	}
	var digest app.Digest
	call(&digest, "digest", "--no-link")
	var suggestion *app.ReviewSuggestion
	for _, item := range digest.Review.Suggestions {
		if item.Scope == "contact:"+recipient {
			suggestion = &item
		}
	}
	if suggestion == nil || suggestion.To != "risky" || suggestion.Counts.Unchanged != 19 || suggestion.Counts.Edited != 1 || suggestion.Counts.UnchangedRate != .95 {
		t.Fatalf("suggestions: %+v", digest.Review.Suggestions)
	}
	step("digest suggestion", suggestion)
	var set domain.ReviewChange
	call(&set, "review", "set", "--scope", "contact:"+recipient, "--level", "risky", "--reason", "The sample reached the threshold")
	if set.From != "all" || set.To != "risky" || set.Counts.Unchanged != 19 {
		t.Fatalf("set: %+v", set)
	}
	step("selected", set)
	routine := checkDraft("Alex, the test notes are in the project folder.")
	if routine.Required || routine.Level != "risky" {
		t.Fatalf("routine: %+v", routine.ReviewDecision)
	}
	step("routine", routine.ReviewDecision)
	promise := checkDraft("Alex, as agreed, you have my promise to send the test notes tomorrow.")
	if !promise.Required || promise.Reason != "risky" || !domain.Contains(promise.Risks, "commitment") {
		t.Fatalf("promise: %+v", promise.ReviewDecision)
	}
	step("commitment", promise.ReviewDecision)
	rejectID := request(promise.CheckID)
	var rejected app.ApprovalView
	call(&rejected, "approval", "reject", "--id", rejectID, "--reason", "Please confirm the date internally first")
	if len(rejected.Tightened) != 1 || rejected.Tightened[0].To != "all" || rejected.Tightened[0].Source != rejectID {
		t.Fatalf("rejected: %+v", rejected)
	}
	step("rejected, tightened", rejected.Tightened)
	var brief domain.ReviewDecision
	call(&brief, "brief", "get", "--to", recipient)
	if !brief.Required || brief.Level != "all" || len(brief.Tightened) != 1 {
		t.Fatalf("brief after rejection: %+v", brief)
	}
	call(&digest, "digest", "--no-link")
	if len(digest.Review.Suggestions) != 0 || len(digest.Review.Tightened) != 1 {
		t.Fatalf("digest after rejection: %+v", digest.Review)
	}
	var view app.ReviewView
	call(&view, "review", "show")
	if len(view.History) != 3 || view.History[2].Counts.Rejected != 1 {
		t.Fatalf("history: %+v", view.History)
	}

	// For after-send feedback, use a sent message without an approval.
	call(nil, "review", "set", "--scope", "contact:"+recipient, "--level", "after")
	report := checkDraft("Alex, the notes are ready.")
	var message app.MessageResult
	call(&message, "message", "log", "add", "--to", recipient, "--method", "api", "--status", "sent", "--check-id", report.CheckID,
		"--sent-at", now.Format(time.RFC3339), "--text", "Alex, the notes are ready.")
	call(&digest, "digest", "--no-link")
	if len(digest.Review.AfterSend) != 1 || digest.Review.AfterSend[0].ID != message.Message.ID {
		t.Fatalf("digest feedback: %+v", digest.Review)
	}
	var rating app.ReviewRateResult
	call(&rating, "review", "rate", "--message", message.Message.ID, "--bad", "--reason", "The folder is missing", "--better-text-file", writeFile(t, "better.txt", "Alex, the notes are in the test folder."))
	if len(rating.Tightened) != 1 || rating.Tightened[0].To != "sample" {
		t.Fatalf("after-send rollback: %+v", rating)
	}
	call(&digest, "digest", "--no-link")
	if len(digest.Review.AfterSend) != 0 {
		t.Fatalf("rated message still listed: %+v", digest.Review.AfterSend)
	}
	corrections = voiceList(t, home, "--contact", recipient)
	if len(corrections) != 2 || corrections[0].MessageID != message.Message.ID || !strings.Contains(corrections[0].Text, "test folder") {
		t.Fatalf("rating correction: %+v", corrections)
	}
}

func TestReviewSuggestionCoverage(t *testing.T) {
	t.Run("single contact and mandatory boss", func(t *testing.T) {
		home := initHome(t)
		ok(t, home, nil, "policy", "apply", "--file", "../../examples/people.yaml")
		useFakeJudge(t, home, "ok")
		for i := 1; i <= 20; i++ {
			approveForReviewEvidence(t, home, "c_zhang", fmt.Sprintf("张总，支付迁移第 %d 项已完成，详情见文档。", i))
		}
		assertSuggestionEvidence(t, home)
		for i := 1; i <= 20; i++ {
			approveForReviewEvidence(t, home, "c_li", fmt.Sprintf("李工，支付迁移第 %d 项已完成，详情见文档。", i))
		}
		assertSuggestionEvidence(t, home, "contact:c_li")
	})
	t.Run("five contacts and configurable coverage", func(t *testing.T) {
		home := initHome(t)
		useFakeJudge(t, home, "ok")
		for i, role := range []string{"peer", "peer", "peer", "report", "report"} {
			id := fmt.Sprintf("c_example_%d", i)
			ok(t, home, nil, "contact", "add", "--id", id, "--name", fmt.Sprintf("同事%d", i), "--role", role)
			for j := 1; j <= 4; j++ {
				approveForReviewEvidence(t, home, id, fmt.Sprintf("支付迁移第 %d 项已完成，详情见文档。", j))
			}
		}
		assertSuggestionEvidence(t, home, "global")
		args := []string{"review", "configure", "--window-days", "7", "--min-count", "20", "--min-unchanged-percent", "90", "--max-rejected", "0", "--sample-percent", "20"}
		ok(t, home, nil, append(append([]string{}, args...), "--min-global-contacts", "6", "--min-role-contacts", "4")...)
		ok(t, home, nil, args...)
		var settings app.ReviewView
		ok(t, home, &settings, "review", "show")
		if settings.Settings.MinGlobalContacts != 6 || settings.Settings.MinRoleContacts != 4 {
			t.Fatalf("coverage settings reset: %+v", settings.Settings)
		}
		assertSuggestionEvidence(t, home)
	})
	t.Run("role batch matches its ancestor", func(t *testing.T) {
		home := initHome(t)
		useFakeJudge(t, home, "ok")
		// Let the built-in boss role inherit manager as usual, but remove
		// the mandatory boss rule in this synthetic home to test dedup alone.
		ok(t, home, nil, "rule", "remove", "--id", "boss_approval")
		for i := 0; i < 3; i++ {
			id := fmt.Sprintf("c_boss_%d", i)
			ok(t, home, nil, "contact", "add", "--id", id, "--name", fmt.Sprintf("主管%d", i), "--role", "boss")
			for j := 0; j < 7; j++ {
				approveForReviewEvidence(t, home, id, fmt.Sprintf("支付迁移第 %d 项已完成。", j))
			}
		}
		assertSuggestionEvidence(t, home, "role:boss")
	})
}

func approveForReviewEvidence(t *testing.T, home, id, text string) {
	t.Helper()
	data, _ := json.Marshal(map[string]string{"text": text})
	var check, approval approvalOut
	ok(t, home, &check, "draft", "check", "--to", id, "--file", writeFile(t, "draft.json", string(data)))
	ok(t, home, &approval, "approval", "request", "--check-id", check.CheckID)
	ok(t, home, nil, "approval", "approve", "--id", approval.ID)
}

func assertSuggestionEvidence(t *testing.T, home string, want ...string) {
	t.Helper()
	var digest app.Digest
	ok(t, home, &digest, "digest", "--no-link")
	suggestions := digest.Review.Suggestions
	raw, _ := json.Marshal(suggestions)
	t.Logf("review.suggestions = %s", raw)
	if len(suggestions) != len(want) {
		t.Fatalf("suggestions %s, want scopes %v", raw, want)
	}
	for i, scope := range want {
		if suggestions[i].Scope != scope {
			t.Fatalf("suggestions %s, want scopes %v", raw, want)
		}
	}
}
