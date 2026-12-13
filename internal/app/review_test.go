package app

import (
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

func TestReviewScopePrecedence(t *testing.T) {
	p := &domain.Policy{
		Roles:    []domain.Role{{ID: "manager"}, {ID: "boss", Extends: "manager"}, {ID: "peer"}},
		Contacts: []domain.Contact{{ID: "c_dana", Roles: []domain.ContactRole{{Role: "boss"}}}, {ID: "c_alex", Roles: []domain.ContactRole{{Role: "peer"}}}},
	}
	for _, tc := range []struct {
		levels      map[string]string
		want, scope string
	}{
		{nil, "legacy", "global"},
		{map[string]string{"global": "all", "role:manager": "risky"}, "risky", "role:manager"},
		{map[string]string{"global": "all", "role:manager": "risky", "role:boss": "sample"}, "sample", "role:boss"},
		{map[string]string{"global": "all", "role:boss": "sample", "contact:c_dana": "after"}, "after", "contact:c_dana"},
	} {
		if got, scope := recipientReview(p, tc.levels, "c_dana"); got != tc.want || scope != tc.scope {
			t.Errorf("%v: %s %s, want %s %s", tc.levels, got, scope, tc.want, tc.scope)
		}
	}
	state := domain.ReviewState{Levels: map[string]string{"global": "all", "contact:c_dana": "after", "contact:c_alex": "risky"}}
	if got := currentReview(p, state, []string{"c_dana", "c_alex"}); got.Level != "risky" || got.Scope != "contact:c_alex" {
		t.Fatalf("strictest recipient: %+v", got)
	}
}

func TestReviewRiskAndSample(t *testing.T) {
	ids := []string{"c_alex", "c_dana"}
	const text = "Here are the notes."
	for _, tc := range []struct {
		level, verdict string
		gate           bool
		risks          []string
		percent        int
		want           bool
		reason         string
	}{
		{"risky", "ok", false, nil, 0, false, "routine"},
		{"risky", "ok", false, []string{"commitment"}, 0, true, "risky"},
		{"risky", "revise", false, nil, 0, true, "risky"},
		{"sample", "unjudged", false, nil, 0, true, "risky"},
		{"sample", "ok", false, nil, 0, false, "routine"},
		{"sample", "ok", false, nil, 100, true, "sampled"},
		{"after", "ok", true, nil, 0, true, "policy_approval"},
	} {
		got := reviewDraft(domain.ReviewDecision{Level: tc.level}, tc.gate, tc.verdict, tc.risks, ids, text, tc.percent)
		if got.Required != tc.want || got.Reason != tc.reason {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
	if reviewSample(ids, text, 20) != reviewSample([]string{"c_dana", "c_alex"}, text, 20) {
		t.Fatal("sample changed when recipient order changed")
	}
	info := reviewDraft(domain.ReviewDecision{Level: "sample"}, false, "unjudged", nil, ids, text, 0)
	ck := &domain.CheckRecord{Review: &info, Approval: "required"}
	reviewAfterJudgment(ck, "ok", "en")
	if ck.Approval != "none" || ck.Review.Required || ck.Review.Reason != "routine" {
		t.Fatalf("resolved uncertainty: %+v", ck.Review)
	}
}

func TestReviewSuggestionsThreshold(t *testing.T) {
	state := domain.ReviewState{Levels: map[string]string{"global": "all"}, Settings: domain.ReviewSettings{WindowDays: 7, MinCount: 20, MinUnchangedPercent: 90, SamplePercent: 20}}
	for _, tc := range []struct {
		counts domain.ReviewCounts
		want   bool
	}{
		{domain.ReviewCounts{Approvals: 20, Unchanged: 18, Edited: 2}, true},
		{domain.ReviewCounts{Approvals: 20, Unchanged: 17, Edited: 3}, false},
		{domain.ReviewCounts{Approvals: 20, Pending: 1, Unchanged: 19}, false},
		{domain.ReviewCounts{Approvals: 20, Unchanged: 19, Rejected: 1}, false},
		{domain.ReviewCounts{Approvals: 20, Unchanged: 20, Bad: 1}, false},
	} {
		evidence := map[string]*reviewEvidence{"contact:c_alex": {counts: tc.counts, contacts: map[string]bool{"c_alex": true}}}
		evidence["contact:c_alex"].counts.Approvals -= tc.counts.Pending
		if got := reviewSuggestions(&domain.Policy{}, state, map[string]domain.ReviewCounts{"contact:c_alex": tc.counts}, evidence); (len(got) > 0) != tc.want {
			t.Errorf("%+v: %+v", tc, got)
		}
	}
}

func TestReviewDeduplicatesIdenticalBatches(t *testing.T) {
	p := &domain.Policy{Roles: []domain.Role{{ID: "parent"}, {ID: "child", Extends: "parent"}}}
	cfg := domain.ReviewSettings{MinCount: 2, MinUnchangedPercent: 90, MinGlobalContacts: 2, MinRoleContacts: 2}
	state := domain.ReviewState{Levels: map[string]string{"global": "all"}, Settings: cfg}
	makeEvidence := func(ids ...string) *reviewEvidence {
		return &reviewEvidence{counts: domain.ReviewCounts{Approvals: len(ids), Unchanged: len(ids)}, approvals: ids, contacts: map[string]bool{"c_a": true, "c_b": true}}
	}
	exact := makeEvidence("ap_1", "ap_2")
	evidence := map[string]*reviewEvidence{"global": exact, "role:parent": exact, "role:child": exact}
	got := reviewSuggestions(p, state, nil, evidence)
	if len(got) != 1 || got[0].Scope != "role:child" {
		t.Fatalf("same evidence selected twice: %+v", got)
	}
	evidence["global"] = makeEvidence("ap_3", "ap_4")
	got = reviewSuggestions(p, state, nil, evidence)
	if len(got) != 2 || got[1].Scope != "global" {
		t.Fatalf("different evidence deduplicated: %+v", got)
	}
}
