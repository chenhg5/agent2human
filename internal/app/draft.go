package app

import (
	"fmt"
	"strings"

	"github.com/chenhg5/agent2human/internal/check"
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// DraftReport is the outcome of DraftCheck.
type DraftReport struct {
	Verdict       string              `json:"verdict"` // pass | revise | blocked
	Checks        []check.Result      `json:"checks"`
	Judge         []resolve.JudgeItem `json:"judge"`
	Gate          resolve.Gate        `json:"gate"`
	Next          string              `json:"next"`
	Text          string              `json:"text"` // what was checked (the rendered draft), secrets masked; evidence offsets refer to it
	PolicyVersion string              `json:"policy_version"`
}

// DraftCheckInput names the brief to check against and the draft.
type DraftCheckInput struct {
	To       []string
	Scenario string
	Channel  string
	Draft    []byte // draft.json
	File     string // for messages and the next command
}

// DraftCheck resolves the brief for the recipients and scenario, renders
// the draft and runs exactly the brief's checks, so brief and check always
// agree. Secrets are masked everywhere in the report.
func (s *Service) DraftCheck(in DraftCheckInput) (*DraftReport, error) {
	d, ps := domain.ParseDraft(in.Draft)
	if len(ps) > 0 {
		e := Invalid("invalid_draft", `fix draft.json: {"summary", "points", "ask": {"question", "options", "deadline"}, "links": [{"title", "url"}], "facts": [{"text", "source"}]} or {"text"}`,
			"%s: %s", in.File, ps[0].Error())
		e.Details = map[string]any{"problems": maskProblems(ps)}
		return nil, e
	}
	b, err := s.Brief(in.To, in.Scenario, in.Channel)
	if err != nil {
		return nil, err
	}
	specs := make([]check.Spec, 0, len(b.Checks))
	var extraSecrets []string
	for _, c := range b.Checks {
		specs = append(specs, check.Spec{RuleID: c.RuleID, Type: c.Type, Params: c.Params, Strength: c.Strength, From: c.From})
		if c.Type == "secret_patterns" {
			if list, ok := c.Params["patterns"].([]any); ok {
				for _, p := range list {
					if s, ok := p.(string); ok {
						extraSecrets = append(extraSecrets, s)
					}
				}
			}
		}
	}
	text := d.Render()
	results, err := check.Run(specs, text, d.FactTexts())
	if err != nil {
		return nil, Internal(err, "the stored policy names a check this a2h does not have; upgrade a2h or fix the rule")
	}
	mask := func(s string) string { return check.MaskSecretsInText(s, extraSecrets) }
	for i := range results {
		results[i].Suggestion = mask(results[i].Suggestion)
		for j := range results[i].Evidence {
			results[i].Evidence[j].Snippet = mask(results[i].Evidence[j].Snippet)
		}
	}
	r := &DraftReport{Verdict: check.Verdict(results), Checks: results, Judge: b.JudgeItems, Gate: b.Gate,
		Text: mask(text), PolicyVersion: b.PolicyVersion}
	r.Next = nextStep(r, in)
	return r, nil
}

func maskProblems(ps []domain.Problem) []domain.Problem {
	out := make([]domain.Problem, len(ps))
	for i, p := range ps {
		out[i] = domain.Problem{Path: p.Path, Message: check.MaskSecretsInText(p.Message, nil)}
	}
	return out
}

// nextStep says what to do now, with a command to run.
func nextStep(r *DraftReport, in DraftCheckInput) string {
	cmd := fmt.Sprintf("a2h draft check --to %s --scenario %s", strings.Join(in.To, ","), in.Scenario)
	if in.Channel != "" {
		cmd += " --channel " + in.Channel
	}
	cmd += " --file " + in.File
	switch r.Verdict {
	case check.Blocked:
		var ids []string
		for _, c := range r.Checks {
			if !c.Pass && c.Strength == "must" {
				ids = append(ids, c.RuleID)
			}
		}
		return fmt.Sprintf("blocked by must rules (%s): do not rephrase to get around them; stop and tell the person why. After changing the content, check again: %s",
			strings.Join(ids, ", "), cmd)
	case check.Revise:
		return "revise the draft following each failed check's suggestion, then check again: " + cmd
	}
	judge := ""
	if len(r.Judge) > 0 {
		judge = fmt.Sprintf("; the %d judge items were not evaluated (M0), so re-read the draft against them yourself", len(r.Judge))
	}
	if r.Gate.Approval == "required" {
		return "passed the programmatic checks" + judge + ". Approval is required: hand the text to the person to review and send (M0 does not send messages)"
	}
	return "passed the programmatic checks" + judge + ". Hand the text to the person or an existing channel to send (M0 does not send messages)"
}
