package app

import (
	"strings"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/check"
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// DraftReport is the outcome of DraftCheck.
type DraftReport struct {
	Preview *DraftPreview `json:"preview,omitempty"`

	Verdict       string              `json:"verdict"` // pass | revise | blocked
	Checks        []check.Result      `json:"checks"`
	Judge         []resolve.JudgeItem `json:"judge"`
	Gate          resolve.Gate        `json:"gate"`
	Next          string              `json:"next"`
	Text          string              `json:"text"` // what was checked (the rendered draft), secrets masked; evidence offsets refer to it
	PolicyVersion string              `json:"policy_version"`
	CheckID       string              `json:"check_id,omitempty"` // cite it in message log add; set when the check was recorded
	Scenario      *resolve.Ref        `json:"scenario"`           // null when checked without a scenario
	// AckOnly is a hint that the text is a bare acknowledgement ("好的张总",
	// "Thanks!"): no new information, date, number or promise. It does not
	// change the verdict.
	AckOnly  bool     `json:"ack_only"`
	Warnings []string `json:"warnings,omitempty"`
	// BriefEtag is the etag of the brief the draft was checked against.
	// With --brief <etag> of an older brief, BriefChanges lists what is
	// different now (or, when the old brief is unknown, Brief is the
	// current one in compact form).
	BriefEtag    string                `json:"brief_etag"`
	BriefChanges []resolve.BriefChange `json:"brief_changes,omitempty"`
	Brief        *resolve.CompactBrief `json:"brief,omitempty"`
}

// DraftPreview carries the checked layers for the workbench, including failed checks.
type DraftPreview struct {
	Visible      string              `json:"visible_text"`
	Details      string              `json:"details_text"`
	Footer       string              `json:"footer"`
	Capabilities domain.Capabilities `json:"capabilities"`
}

// DraftCheckInput names the brief to check against and the draft.
type DraftCheckInput struct {
	To       []string
	Scenario string
	Channel  string
	Draft    []byte // draft.json
	File     string // for messages and the next command
	Record   bool   // keep a check record (text hash, verdict, gate) and return its check_id
	Brief    string // etag of the brief the agent wrote from (optional)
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
	lang := i18n.ForBrief(b.Locale, b.Knobs["language"].Value)
	plan := domain.RenderPlan{Layout: b.Format.Layout, Identity: b.Format.Identity, Lang: lang,
		Visible: d.Render(lang), Footer: b.Format.Footer, Capabilities: b.Format.Capabilities}
	if plan.Layout == "layered" {
		plan.Visible, plan.Details = d.RenderLayered(lang)
	}
	text := joinMessage(plan.Visible, plan.Details)
	results, err := checkDraftSections(specs, plan, d.FactTexts(), lang, b.Locale)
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
	r.Gate.Reasons = append([]resolve.GateReason{}, b.Gate.Reasons...)
	pol, err := s.load()
	if err != nil {
		return nil, err
	}
	if b.Format.Identity == "as_user" {
		// Ghostwriting: commitments, sensitive topics, money and personnel
		// need the user's own approval.
		for _, risk := range check.GhostwriteRisks(text, b.Locale, pol.Sensitivity) {
			what := i18n.T(lang, "ghostwrite."+risk)
			if id, ok := strings.CutPrefix(risk, "sensitive:"); ok {
				name := id
				if c := pol.SensitivityCategory(id); c != nil {
					name = c.Name
				}
				what = i18n.T(lang, "ghostwrite.sensitive", name)
			}
			r.Gate.Approval = "required"
			r.Gate.Reasons = append(r.Gate.Reasons, resolve.GateReason{RuleID: resolve.GhostwriteRuleID, Text: i18n.T(lang, "ghostwrite.risk", what), From: "identity:as_user"})
		}
	}
	safePlan := plan
	safePlan.Visible, safePlan.Details, safePlan.Footer = mask(plan.Visible), mask(plan.Details), mask(plan.Footer)
	if plan.Layout == "layered" {
		r.Preview = &DraftPreview{Visible: safePlan.Visible, Details: safePlan.Details, Footer: safePlan.Footer, Capabilities: plan.Capabilities}
	}
	if in.Scenario != "" {
		sc := b.Scenario
		r.Scenario = &sc
	}
	for _, w := range b.Warnings {
		if strings.HasPrefix(w, "no_scenario:") || strings.HasPrefix(w, "no_sensitivity_categories:") {
			r.Warnings = append(r.Warnings, w)
		}
	}
	r.BriefEtag = b.BriefEtag
	if in.Brief != "" && in.Brief != b.BriefEtag {
		r.Warnings = append(r.Warnings, "brief_stale: the brief changed since "+in.Brief+"; adjust the draft to brief_changes (the checks above already use the current policy)")
		old, err := s.briefSnapshot(in.Brief)
		if err != nil {
			return nil, err
		}
		if old != nil {
			r.BriefChanges = resolve.Changes(old, b)
		} else {
			r.Brief = resolve.Compact(b)
		}
	}
	ack := check.AckInput{Text: text, Lang: lang}
	for _, res := range results {
		if res.Type == "commitment_terms" && !res.Pass {
			ack.Promise = true
		}
	}
	for _, to := range b.To {
		ack.Honorifics = append(ack.Honorifics, to.Honorific, to.Name)
	}
	if l := pol.Locales[b.Locale]; l != nil && len(l.Acknowledgements) > 0 {
		ack.Words = l.Acknowledgements
	}
	r.AckOnly = ack.Text != "" && check.AckOnly(ack)
	if in.Record {
		rec := &domain.CheckRecord{To: in.To, Scenario: in.Scenario, Channel: in.Channel, TextSHA256: domain.TextHash(text),
			Verdict: r.Verdict, Approval: r.Gate.Approval, PolicyVersion: b.PolicyVersion}
		// A failed check retains audit metadata without retaining draft text.
		rec.Render = &domain.RenderPlan{Layout: plan.Layout, Identity: plan.Identity}
		if r.Verdict == check.Pass {
			rec.Render = &safePlan
		}
		if err := s.saveCheck(rec); err != nil {
			return nil, err
		}
		r.CheckID = rec.ID
	}
	r.Next = nextStep(r, in, lang)
	return r, nil
}

func checkDraftSections(specs []check.Spec, plan domain.RenderPlan, facts []string, lang, locale string) ([]check.Result, error) {
	results := make([]check.Result, 0, len(specs))
	body := joinMessage(plan.Visible, plan.Details)
	full := joinMessage(body, plan.Footer)
	detailOffset := utf8.RuneCountInString(plan.Visible) + 2
	bodyEnd := utf8.RuneCountInString(body)
	for _, spec := range specs {
		input := full
		section := ""
		switch {
		case spec.RuleID == resolve.DetailsLimitRule && spec.Type == "max_lines":
			// Facts remain check-only, but they count toward the detail budget.
			input, section = joinMessage(plan.Details, strings.Join(facts, "\n")), "details"
		case spec.Type == "max_chars" || spec.Type == "max_lines":
			input = body
			if plan.Layout == "layered" {
				input, section = plan.Visible, "conclusion"
			}
		}
		out, err := check.Run([]check.Spec{spec}, input, facts, lang, locale)
		if err != nil {
			return nil, err
		}
		for i := range out[0].Evidence {
			e := &out[0].Evidence[i]
			e.Section = section
			switch {
			case section == "details":
				if e.End > utf8.RuneCountInString(plan.Details) {
					// The evidence is a private fact, rather than part of the preview.
					e.In = "facts"
				} else {
					e.Start, e.End = e.Start+detailOffset, e.End+detailOffset
				}
			case e.In == "" || e.In == "text":
				if e.End > bodyEnd {
					e.In = "footer"
				} else if plan.Layout == "layered" {
					e.Section = "conclusion"
					if e.Start >= detailOffset {
						e.Section = "details"
					}
				}
			}
		}
		results = append(results, out[0])
	}
	return results, nil
}

func maskProblems(ps []domain.Problem) []domain.Problem {
	out := make([]domain.Problem, len(ps))
	for i, p := range ps {
		out[i] = domain.Problem{Path: p.Path, Message: check.MaskSecretsInText(p.Message, nil)}
	}
	return out
}

// nextStep says what to do now, with a command to run, in lang.
func nextStep(r *DraftReport, in DraftCheckInput, lang string) string {
	cmd := "a2h draft check --to " + strings.Join(in.To, ",")
	if in.Scenario != "" {
		cmd += " --scenario " + in.Scenario
	}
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
		return i18n.T(lang, "next.blocked", strings.Join(ids, ", "), cmd)
	case check.Revise:
		return i18n.T(lang, "next.revise", cmd)
	}
	judge := ""
	if len(r.Judge) > 0 {
		judge = i18n.T(lang, "next.judge_pending", len(r.Judge))
	}
	logCmd := "a2h message log add --to " + strings.Join(in.To, ",")
	if r.CheckID != "" {
		logCmd = "a2h message log add --check-id " + r.CheckID + " --to " + strings.Join(in.To, ",")
	}
	platform := "<platform>"
	if domain.LookupPlatform(in.Channel) != nil {
		platform = domain.CanonicalPlatform(in.Channel)
	}
	if in.Scenario != "" {
		logCmd += " --scenario " + in.Scenario
	}
	logCmd += " --platform " + platform + " --method <method> --status sent --text-file <final text>"
	if r.Gate.Approval == "required" {
		return i18n.T(lang, "next.pass_approval", judge, logCmd+" --approved-by <who>")
	}
	return i18n.T(lang, "next.pass", judge, logCmd)
}
