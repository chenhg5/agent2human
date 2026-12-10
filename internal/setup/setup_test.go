package setup

import (
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
)

func testPolicy(t *testing.T) *domain.Policy {
	t.Helper()
	pack, err := policy.Parse(policy.DefaultPackFor("zh"))
	if err != nil {
		t.Fatal(err)
	}
	return pack.Policy
}

var me = &domain.SetupMe{EmailDomains: []string{"example.com"}, Tenants: []string{"示例科技"}, Department: "研发部",
	Leader: &domain.SetupRef{Platform: "lark", Field: "open_id", Value: "ou_boss"}, Accounts: []domain.SetupRef{{Platform: "lark", Field: "open_id", Value: "ou_me"}}}

func lark(id string) []domain.SetupRef {
	return []domain.SetupRef{{Platform: "lark", Field: "open_id", Value: id}}
}

func TestGuess(t *testing.T) {
	p := testPolicy(t)
	for _, tc := range []struct {
		name      string
		c         domain.SetupCandidate
		role      string
		fam       string
		clearance string
		ask       bool
		evidence  string
	}{
		{"directory leader", domain.SetupCandidate{Kind: "person", Accounts: lark("ou_boss"), DMIn: 200, DMOut: 100}, "manager", "familiar", "", false, "leader"},
		{"reports to me", domain.SetupCandidate{Kind: "person", Accounts: lark("ou_r"), Leader: &me.Accounts[0], DMIn: 20}, "report", "acquaintance", "", false, "上级是你"},
		{"same department", domain.SetupCandidate{Kind: "person", Accounts: lark("ou_p"), Department: "研发部", DMIn: 5}, "peer", "acquaintance", "", false, "研发部"},
		{"conflict: peer called 李总", domain.SetupCandidate{Kind: "person", Accounts: lark("ou_c"), Department: "研发部", Hints: []string{"用户称呼他李总"}}, "peer", "", "", true, "矛盾"},
		{"external domain", domain.SetupCandidate{Kind: "person", Email: "x@partner.example.net", DMIn: 3}, "customer", "acquaintance", "public", true, "partner.example.net"},
		{"external tenant", domain.SetupCandidate{Kind: "person", Accounts: lark("ou_t"), Tenant: "别家公司"}, "customer", "", "public", true, "别家公司"},
		{"no clue", domain.SetupCandidate{Kind: "person", Accounts: lark("ou_n"), DMIn: 2}, "", "acquaintance", "", true, "2 条私聊"},
		{"close words", domain.SetupCandidate{Kind: "person", Accounts: lark("ou_x"), Department: "研发部", DMIn: 300, Hints: []string{"用户叫她静姐"}}, "peer", "familiar", "", false, "亲近"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.c
			g := Guess(p, me, &c, 90, "zh")
			c.Guess = g
			if g.Role != tc.role || (tc.fam != "" && g.Familiarity != tc.fam) || g.Clearance != tc.clearance {
				t.Fatalf("guess %+v", g)
			}
			if NeedsQuestion(&c) != tc.ask {
				t.Errorf("needs question = %v, uncertain %v", !tc.ask, g.Uncertain)
			}
			if !strings.Contains(strings.Join(g.Evidence, " | "), tc.evidence) {
				t.Errorf("evidence %v lacks %q", g.Evidence, tc.evidence)
			}
		})
	}
}

func TestKnownContactGuessesItsOwnValues(t *testing.T) {
	p := testPolicy(t)
	p.Contacts = append(p.Contacts, domain.Contact{ID: "c_x", Name: "X", Roles: []domain.ContactRole{{Role: "boss", Primary: true}}, Familiarity: "close"})
	c := domain.SetupCandidate{Kind: "person", Match: "c_x", Department: "研发部"}
	g := Guess(p, me, &c, 90, "zh")
	if g.Role != "boss" || g.Familiarity != "close" {
		t.Fatalf("guess %+v", g)
	}
}

// Build writes guesses only into empty fields and marks them; on a later
// build a value setup guessed stays marked, one the contact had never is.
func TestBuildMarks(t *testing.T) {
	p := testPolicy(t)
	p.Contacts = append(p.Contacts, domain.Contact{ID: "c_old", Name: "Old", Familiarity: "close"})
	cands := []domain.SetupCandidate{
		{ID: "cand_0001", Kind: "person", Name: "New Person", Status: domain.CandidateGuessed, Accounts: lark("ou_new"),
			Guess: domain.SetupGuess{Role: "peer", Familiarity: "acquaintance", Evidence: []string{"e"}}},
		{ID: "cand_0002", Kind: "person", Name: "Old", Status: domain.CandidateGuessed, Match: "c_old", Accounts: lark("ou_old"),
			Guess: domain.SetupGuess{Role: "peer", Familiarity: "acquaintance", Evidence: []string{"e"}}},
		{ID: "cand_0003", Kind: "person", Name: "Asked", Status: domain.CandidatePending, Accounts: lark("ou_q"), Guess: domain.SetupGuess{Familiarity: "acquaintance"}},
		{ID: "cand_0004", Kind: "person", Name: "Answered", Status: domain.CandidateConfirmed, Accounts: lark("ou_a"),
			Guess: domain.SetupGuess{Role: "peer", Familiarity: "acquaintance"}, Answer: &domain.SetupAnswer{Role: "manager"}},
	}
	b := Build(p, cands, nil)
	marks := map[string]map[string]string{}
	for _, m := range b.Marks {
		marks[m.ID] = m.Fields
	}
	newID := b.Contacts["cand_0001"]
	if marks[newID]["role"] != "peer" || marks[newID]["familiarity"] != "acquaintance" {
		t.Fatalf("new contact marks: %v", marks[newID])
	}
	if p.Contact("c_old").Familiarity != "close" || marks["c_old"]["familiarity"] != "" || marks["c_old"]["role"] != "peer" {
		t.Fatalf("existing contact: %+v marks %v", p.Contact("c_old"), marks["c_old"])
	}
	if _, ok := b.Contacts["cand_0003"]; ok {
		t.Error("a pending candidate was written")
	}
	ans := b.Contacts["cand_0004"]
	if marks[ans]["role"] != "" || marks[ans]["familiarity"] != "acquaintance" || p.Contact(ans).PrimaryRole() != "manager" {
		t.Fatalf("answered: %v %+v", marks[ans], p.Contact(ans))
	}
	// Rebuild with the marks: the same marks come back.
	again := Build(p, cands, b.Marks)
	for _, m := range again.Marks {
		if len(m.Fields) != len(marks[m.ID]) {
			t.Errorf("rebuild marks of %s: %v, want %v", m.ID, m.Fields, marks[m.ID])
		}
	}
	// Confirm: no marks.
	for i := range cands {
		ApplyAnswer(&cands[i], domain.SetupAnswer{Confirm: true})
	}
	for _, m := range Build(p, cands, again.Marks).Marks {
		if len(m.Fields) != 0 {
			t.Errorf("after confirm %s still marked %v", m.ID, m.Fields)
		}
	}
}

func TestPlanAsksAtMostTwoRounds(t *testing.T) {
	p := testPolicy(t)
	f := &domain.SetupFile{Version: 1, Me: me}
	for i := 0; i < 12; i++ {
		f.People = append(f.People, domain.SetupPerson{Name: "N" + string(rune('a'+i)), Accounts: lark("ou_" + string(rune('a'+i))), DMIn: 12 - i})
	}
	cands, _ := Import(p, f, nil, nil, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC), "zh")
	pl := MakePlan(p, cands, "zh")
	if len(pl.Questions) != MaxQuestions || pl.Deferred != 4 || pl.Questions[0].Name != "Na" {
		t.Fatalf("plan: %d questions, %d deferred, first %s", len(pl.Questions), pl.Deferred, pl.Questions[0].Name)
	}
}
