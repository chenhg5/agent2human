package app

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/judge"
	"github.com/chenhg5/agent2human/internal/port"
)

// JudgeReport is the result of draft judge.
type JudgeReport struct {
	*domain.ReviewDecision
	CheckID  string        `json:"check_id"`
	Verdict  string        `json:"verdict"` // ok | revise | blocked
	JudgedBy string        `json:"judged_by"`
	Judge    []JudgeResult `json:"judge"`
	Next     string        `json:"next"`
}

// DraftJudge records a subagent's (or, when none could be started, the
// agent's own) answers to a check's items of tone and judgment that are
// still open: all of them, or, when the configured judge answered some,
// the rest (judged_by then names both, e.g.
// decision:typesafe/jev-1.14.0+subagent). Every open item must be
// answered true or false with a reason; a failing answer quotes the
// draft, and every quote must be in it. by is subagent or agent_self.
func (s *Service) DraftJudge(checkID string, data []byte, by string) (*JudgeReport, error) {
	if by == "" {
		by = "subagent"
	}
	if by != "subagent" && by != "agent_self" {
		return nil, Invalid("invalid_judged_by", "use --by subagent, or agent_self only when no subagent could be started", "unknown judge %q", by)
	}
	answers, err := parseAnswers(data)
	if err != nil {
		return nil, err
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	ck, err := st.GetCheck(ctx, checkID)
	if err != nil {
		return nil, Internal(err, "")
	}
	if ck == nil {
		return nil, NotFound("check_not_found", "use the check_id printed by draft check", "no check %q", checkID)
	}
	if ck.Verdict != judge.Unjudged {
		return nil, Conflict("check_not_unjudged", "only a check whose verdict is unjudged takes answers; check the draft again to judge a new text", "check %s is %s", checkID, ck.Verdict)
	}
	if ck.Render == nil || ck.Render.Visible == "" && ck.Render.Details == "" {
		return nil, Conflict("check_not_judgeable", "run draft check again to save the text the answers quote", "check %s has no saved text", checkID)
	}
	qs := questionsOf(ck.Judge)
	text := joinMessage(ck.Render.Visible, ck.Render.Details)
	// Items the configured judge already answered keep their answer; the
	// subagent answers the rest (the items in judge_prompt).
	prior := []port.JudgeAnswer{}
	open := []port.JudgeQuestion{}
	for _, it := range ck.Judge {
		if it.OK != nil {
			prior = append(prior, port.JudgeAnswer{ID: it.RuleID, OK: it.OK, Quote: it.Quote, Reason: it.Reason})
		} else {
			open = append(open, port.JudgeQuestion{ID: it.RuleID, Question: it.Question, Strength: it.Strength})
		}
	}
	var ps []judge.Problem
	for _, a := range answers {
		for _, p := range prior {
			if a.ID == p.ID {
				ps = append(ps, judge.Problem{ID: a.ID, Message: "already judged by " + ck.JudgedBy + "; answer only the items in judge_prompt"})
			}
		}
	}
	if len(ps) == 0 {
		ps = judge.Check(answers, open, text, false)
	}
	if len(ps) > 0 {
		e := Invalid("invalid_answers", "answer every item of judge_prompt with ok true or false and a reason; quote the draft word for word (a failing answer must quote it)", "%s: %s", ps[0].ID, ps[0].Message)
		e.Details = map[string]any{"problems": ps}
		return nil, e
	}
	if len(prior) > 0 && ck.JudgedBy != "" && ck.JudgedBy != "none" {
		by = ck.JudgedBy + "+" + by
	}
	answers = append(prior, answers...)
	verdict := judge.Verdict(ck.HardVerdict, qs, answers)
	items := records(qs, answers)
	lang := ck.Render.Lang
	if lang == "" {
		lang = "zh"
	}
	reviewAfterJudgment(ck, verdict, lang)
	if err := st.SaveJudgment(ctx, checkID, verdict, by, items, ck); err != nil {
		return nil, Internal(err, "")
	}
	out := &JudgeReport{ReviewDecision: ck.Review, CheckID: checkID, Verdict: verdict, JudgedBy: by}
	for _, it := range items {
		r := JudgeResult{RuleID: it.RuleID, Question: it.Question, Strength: it.Strength, Status: "fail", Answer: &Answer{OK: it.OK, Quote: it.Quote, Reason: it.Reason}}
		if it.OK != nil && *it.OK {
			r.Status = "pass"
		}
		out.Judge = append(out.Judge, r)
	}
	out.Next = judgeNext(out, ck, lang)
	return out, nil
}

func parseAnswers(data []byte) ([]port.JudgeAnswer, error) {
	trimmed := strings.TrimSpace(string(data))
	var answers []port.JudgeAnswer
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &answers); err != nil {
			return nil, Invalid("invalid_answers", `send {"answers":[{"rule_id","ok","quote","reason"}]}`, "the answers are not JSON: %v", err)
		}
		return answers, nil
	}
	a, err := judge.Parse(trimmed)
	if err != nil {
		return nil, Invalid("invalid_answers", `send {"answers":[{"rule_id","ok","quote","reason"}]}`, "%s", err.Error())
	}
	return a, nil
}

func judgeNext(r *JudgeReport, ck *domain.CheckRecord, lang string) string {
	switch r.Verdict {
	case judge.Blocked, judge.Revise:
		var ids []string
		for _, j := range r.Judge {
			if j.Status == "fail" {
				ids = append(ids, j.RuleID)
			}
		}
		if r.Verdict == judge.Blocked {
			return i18n.T(lang, "next.judge_blocked", strings.Join(ids, ", "))
		}
		return i18n.T(lang, "next.judge_revise", strings.Join(ids, ", "))
	}
	logCmd := "a2h message log add --check-id " + ck.ID + " --to " + strings.Join(ck.To, ",") + " --platform <platform> --method <method> --status sent --text-file <final text>"
	by := i18n.T(lang, "judged_by.suffix", r.JudgedBy)
	if ck.Approval == "required" {
		return i18n.T(lang, "next.pass_approval", by, logCmd+" --approved-by <who>")
	}
	return i18n.T(lang, "next.pass", by, logCmd)
}

// CheckItems lists the rule ids of a saved check's items of tone and
// judgment.
func (s *Service) CheckItems(checkID string) ([]string, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ck, err := st.GetCheck(context.Background(), checkID)
	if err != nil {
		return nil, Internal(err, "")
	}
	if ck == nil {
		return nil, NotFound("check_not_found", "use the check_id printed by draft check", "no check %q", checkID)
	}
	out := []string{}
	for _, it := range ck.Judge {
		out = append(out, it.RuleID)
	}
	return out, nil
}
