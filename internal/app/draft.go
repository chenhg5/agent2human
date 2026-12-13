package app

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/check"
	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/judge"
	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// DraftReport is the outcome of DraftCheck.
type DraftReport struct {
	*domain.ReviewDecision
	Preview *DraftPreview `json:"preview,omitempty"`
	// Audience is who the draft is for: dm, group or public.
	Audience string `json:"audience"`

	// Verdict: ok (good to send), revise, blocked, or unjudged (the rules
	// pass but the semantic items are still to judge).
	Verdict string         `json:"verdict"`
	Summary DraftSummary   `json:"summary"`
	Checks  []check.Result `json:"checks"`
	Judge   []JudgeResult  `json:"judge"`
	// JudgedBy: model:<id>, decision:<id>, command:<name>, or none.
	JudgedBy   string      `json:"judged_by"`
	JudgeError *JudgeError `json:"judge_error,omitempty"`
	// JudgePrompt is a complete prompt to hand a subagent when the verdict
	// is unjudged.
	JudgePrompt   string       `json:"judge_prompt,omitempty"`
	Gate          resolve.Gate `json:"gate"`
	Next          string       `json:"next"`
	Text          string       `json:"text"` // what was checked (the rendered draft), secrets masked; evidence offsets refer to it
	PolicyVersion string       `json:"policy_version"`
	CheckID       string       `json:"check_id,omitempty"` // cite it in message log add; set when the check was recorded
	// IdentityOverride is the signature asked for this message only, with
	// what the settings give; absent when the settings applied.
	IdentityOverride *domain.IdentityOverride `json:"identity_override,omitempty"`
	Scenario         *resolve.Ref             `json:"scenario"` // always null: scenarios were removed in v0.11 (kept for older clients)
	// AckOnly is a hint that the text is a bare acknowledgement ("好的张总",
	// "Thanks!"): no new information, date, number or promise. It does not
	// change the verdict.
	AckOnly           bool     `json:"ack_only"`
	Warnings          []string `json:"warnings,omitempty"`
	RelationshipHints []string `json:"relationship_hints,omitempty"`
	// BriefEtag is the etag of the brief the draft was checked against.
	// With --brief <etag> of an older brief, BriefChanges lists what is
	// different now (or, when the old brief is unknown, Brief is the
	// current one in compact form).
	BriefEtag    string                `json:"brief_etag"`
	BriefChanges []resolve.BriefChange `json:"brief_changes,omitempty"`
	Brief        *resolve.CompactBrief `json:"brief,omitempty"`
}

// DraftSummary says what was checked: rules by program, items of tone and
// judgment, and by whom.
type DraftSummary struct {
	Rules          int    `json:"rules"`
	RulesFailed    int    `json:"rules_failed"`
	Judgment       int    `json:"judgment"`
	Judged         int    `json:"judged"`
	JudgmentFailed int    `json:"judgment_failed"`
	JudgedBy       string `json:"judged_by"`
}

// JudgeResult is one item of tone and judgment and how it was judged.
type JudgeResult struct {
	RuleID   string  `json:"rule_id"`
	Question string  `json:"question"`
	Text     string  `json:"text"`
	Strength string  `json:"strength"`
	From     string  `json:"from"`
	Status   string  `json:"status"` // pass | fail | not_judged
	Answer   *Answer `json:"answer,omitempty"`
}

// Answer is a judge's answer to one item.
type Answer struct {
	OK     *bool  `json:"ok"`
	Quote  string `json:"quote"`
	Reason string `json:"reason"`
}

func judgeResults(items []resolve.JudgeItem, answers []port.JudgeAnswer) []JudgeResult {
	byID := map[string]port.JudgeAnswer{}
	for _, a := range answers {
		byID[a.ID] = a
	}
	out := make([]JudgeResult, 0, len(items))
	for _, it := range items {
		r := JudgeResult{RuleID: it.RuleID, Question: it.Question, Text: it.Text, Strength: it.Strength, From: it.From, Status: "not_judged"}
		if a, ok := byID[it.RuleID]; ok {
			r.Answer = &Answer{OK: a.OK, Quote: a.Quote, Reason: a.Reason}
			switch {
			case a.OK != nil && *a.OK:
				r.Status = "pass"
			case a.OK != nil:
				r.Status = "fail"
			}
		}
		out = append(out, r)
	}
	return out
}

func summarize(r *DraftReport) DraftSummary {
	sum := DraftSummary{Judgment: len(r.Judge), JudgedBy: r.JudgedBy}
	for _, c := range r.Checks {
		if c.Strength == "hint" {
			continue
		}
		sum.Rules++
		if !c.Pass {
			sum.RulesFailed++
		}
	}
	for _, j := range r.Judge {
		switch j.Status {
		case "pass":
			sum.Judged++
		case "fail":
			sum.Judged++
			sum.JudgmentFailed++
		}
	}
	return sum
}

// judgeRequest is what a judge gets: the draft and, per recipient, how it
// addresses them and their relation (role names); nothing else.
func judgeRequest(p *domain.Policy, b *resolve.Brief, text, lang string) port.JudgeRequest {
	req := port.JudgeRequest{Lang: lang, Draft: text, Recipients: []port.JudgeRecipient{}, Questions: []port.JudgeQuestion{}}
	for _, to := range b.To {
		if to.Mention {
			continue
		}
		rc := port.JudgeRecipient{Address: to.Honorific, Relation: to.PrimaryRole}
		if rc.Address == "" {
			rc.Address = to.Name
		}
		if r := p.Role(to.PrimaryRole); r != nil {
			rc.Relation = r.Name
		}
		req.Recipients = append(req.Recipients, rc)
	}
	for _, it := range b.JudgeItems {
		req.Questions = append(req.Questions, port.JudgeQuestion{ID: it.RuleID, Question: it.Question, Strength: it.Strength})
	}
	return req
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
	Scenario string // from older callers: ignored, with the warning scenario_ignored
	Channel  string
	Draft    []byte // draft.json
	File     string // for messages and the next command
	Record   bool   // keep a check record (text hash, verdict, gate) and return its check_id
	Brief    string // etag of the brief the agent wrote from (optional)
	// Identity is a signature asked for this message only (optional); the
	// check keeps it, and render, the log and approvals follow it.
	Identity *IdentityRequest
	// SkipJudge answers at once with the hard rules only (judge_deferred):
	// the workbench asks again with the judge and shows the first answer meanwhile.
	SkipJudge bool

	// eval (a2h judge eval): ask the judge even when a must rule failed,
	// without the cache, and report the call here.
	eval *evalCall
}

// evalCall is what one judge call cost, for a2h judge eval.
type evalCall struct {
	cached  bool // use the judge cache (a2h judge eval --cached)
	called  bool
	latency time.Duration
	usage   *port.JudgeUsage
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
	b, err := s.BriefFor(in.To, in.Scenario, in.Channel, in.Identity)
	if err != nil {
		return nil, err
	}
	override, err := in.Identity.override(b)
	if err != nil {
		return nil, err
	}
	pol, err := s.load()
	if err != nil {
		return nil, err
	}
	lang := i18n.ForBrief(b.Locale, b.Knobs["language"].Value)
	// What the draft gave: slots of the brief's format, a card the agent
	// wrote, or text (plain or structured).
	var fdef *domain.FormatDef
	if t := b.Format.Template; t != nil {
		fdef = pol.Format(t.ID)
	}
	mode := "text"
	switch {
	case len(d.Slots) > 0:
		mode = "slots"
	case d.Card != nil:
		mode = "card"
	}
	if mode == "slots" && fdef == nil {
		return nil, Invalid("no_format", "write the draft as text (or summary, points, ask, links); brief.format.template is null for these recipients",
			"%s: %s", in.File, i18n.T(lang, "format.no_template"))
	}
	ghost := domain.IsGhostwrite(b.Format.Identity)
	specs := make([]check.Spec, 0, len(b.Checks)+1)
	var extraSecrets []string
	for _, c := range b.Checks {
		params := c.Params
		if c.Type == "format_slots" {
			params = map[string]any{"format": c.Params["format"], "slots": d.Slots, "mode": mode}
		}
		specs = append(specs, check.Spec{RuleID: c.RuleID, Type: c.Type, Params: params, Strength: c.Strength, From: c.From})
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
	if d.Card != nil {
		// A card the agent wrote: its structure, and with a format, the
		// required slots in it. In the user's voice there are no cards.
		// A format problem is the agent's to fix: revise, never blocked.
		cs := check.Spec{RuleID: "card_valid", Type: "card_valid", Strength: "should", From: "a2h",
			Params: map[string]any{"card": map[string]any{"platform": d.Card.Platform, "payload": d.Card.Payload}}}
		if fdef != nil {
			cs.Params["format"] = fdef
		}
		if ghost {
			cs.Params["ghostwrite"] = true
		}
		specs = append(specs, cs)
	}
	plan := domain.RenderPlan{Layout: b.Format.Layout, Identity: b.Format.Identity, Lang: lang,
		Visible: d.Render(lang), Footer: b.Format.Footer, Capabilities: b.Format.Capabilities}
	switch mode {
	case "slots":
		// The slots as text, label by label: what the other rules check.
		plan.Layout, plan.Visible, plan.Format, plan.Slots = "plain", fdef.SlotsText(d.Slots, lang), fdef, d.Slots
	case "card":
		plan.Layout, plan.Visible, plan.Card = "plain", check.CardText(d.Card.Payload), d.Card
	default:
		if plan.Layout == "layered" {
			plan.Visible, plan.Details = d.RenderLayered(lang)
		}
	}
	text := joinMessage(plan.Visible, plan.Details)
	results, err := checkDraftSections(specs, plan, d.Title, d.FactTexts(), lang, b.Locale)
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
	hard := check.Verdict(results)
	r := &DraftReport{Audience: b.Audience, Verdict: hard, Checks: results, Gate: b.Gate, Text: mask(text), PolicyVersion: b.PolicyVersion, JudgedBy: "none", IdentityOverride: override}
	now := time.Now().In(relationshipLocation(pol))
	for _, rel := range b.Relationship {
		for _, m := range rel.TheyOwe {
			overdue := parseRelationshipDue(m.DueAt).overdue(now)
			if m.DueAt == "" {
				overdue = now.Sub(recordTime(m.CreatedAt)) > outcomeThreshold(rel.MedianReplySeconds)
			}
			if overdue {
				r.RelationshipHints = append(r.RelationshipHints, i18n.T(lang, "relationship.follow_up", m.Text))
			}
		}
	}
	r.Gate.Reasons = append([]resolve.GateReason{}, b.Gate.Reasons...)
	for _, res := range results {
		if res.Type != "ghostwrite_risk" || res.Pass || b.ReviewDecision.Level != "legacy" && b.ReviewDecision.Level != "all" {
			continue
		}
		// A ghostwriting risk rule: commitments, sensitive topics, money and
		// personnel need the user's own approval.
		for _, risk := range check.GhostwriteRisks(text, b.Locale, pol.Sensitivity) {
			what := ""
			if i18n.Has(lang, "ghostwrite."+risk) {
				what = i18n.T(lang, "ghostwrite."+risk)
			}
			if id, ok := strings.CutPrefix(risk, "sensitive:"); ok {
				name := id
				if c := pol.SensitivityCategory(id); c != nil {
					name = c.Name
				}
				what = i18n.T(lang, "ghostwrite.sensitive", name)
			}
			text := i18n.T(lang, "ghostwrite.risk", what)
			if i18n.Has(lang, "ghostwrite.reason."+risk) {
				text = i18n.T(lang, "ghostwrite.reason."+risk) // bad news, push-back, apology, decision
			}
			r.Gate.Approval = "required"
			r.Gate.Reasons = append(r.Gate.Reasons, resolve.GateReason{RuleID: res.RuleID, Text: text, From: res.From})
		}
	}
	safePlan := plan
	safePlan.Visible, safePlan.Details, safePlan.Footer = mask(plan.Visible), mask(plan.Details), mask(plan.Footer)
	if plan.Layout == "layered" {
		r.Preview = &DraftPreview{Visible: safePlan.Visible, Details: safePlan.Details, Footer: safePlan.Footer, Capabilities: plan.Capabilities}
	}
	for _, w := range b.Warnings {
		if strings.HasPrefix(w, "scenario_ignored:") || strings.HasPrefix(w, "no_sensitivity_categories:") {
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

	// Tone and judgment: the configured judge, once and within its
	// timeout; otherwise (none, failure, timeout) the verdict is unjudged
	// and the agent has a subagent judge with judge_prompt.
	req := judgeRequest(pol, b, r.Text, lang)
	var answers []port.JudgeAnswer
	if len(req.Questions) > 0 {
		if hard == check.Blocked && in.eval == nil {
			r.JudgeError = &JudgeError{Code: "skipped_blocked"}
		} else if in.SkipJudge {
			r.JudgeError = &JudgeError{Code: "judge_deferred"}
		} else {
			j, err := s.judgeSettings()
			if err != nil {
				return nil, err
			}
			st, err := s.open()
			if err != nil {
				return nil, err
			}
			if in.eval != nil {
				start := time.Now()
				answers, r.JudgedBy, in.eval.usage, r.JudgeError = s.callJudge(st, j, req, b.PolicyVersion, in.eval.cached)
				in.eval.called, in.eval.latency = true, time.Since(start)
			} else {
				answers, r.JudgedBy, r.JudgeError = s.askJudge(st, j, req, b.PolicyVersion)
			}
			st.Close()
		}
	}
	r.JudgeError = r.JudgeError.localize(lang)
	r.Verdict = judge.Verdict(hard, req.Questions, answers)
	info := *b.ReviewDecision
	var risks []string
	var samplePercent int
	if info.Level == "risky" || info.Level == "sample" {
		risks = check.GhostwriteRisks(text, b.Locale, pol.Sensitivity)
		for _, res := range results {
			if res.Type == "commitment_terms" && !res.Pass && !domain.Contains(risks, "commitment") {
				risks = append(risks, "commitment")
			}
		}
	}
	if info.Level == "sample" {
		_, state, err := s.reviewState(false)
		if err != nil {
			return nil, err
		}
		samplePercent = state.Settings.SamplePercent
	}
	decision := reviewDraft(info, r.Gate.Approval == "required" && info.Reason != "all", r.Verdict, risks, in.To, text, samplePercent)
	r.ReviewDecision = &decision
	applyReviewGate(&r.Gate, &decision, lang)
	r.Judge = judgeResults(b.JudgeItems, answers)
	r.Summary = summarize(r)
	if r.Verdict == judge.Unjudged {
		// Only what is still open: items a judge already answered keep
		// their answer, and draft judge takes the rest.
		r.JudgePrompt = judge.Prompt(pending(req, answers))
	}
	if in.Record {
		rec := &domain.CheckRecord{Review: r.ReviewDecision, To: in.To, Channel: in.Channel, TextSHA256: domain.TextHash(text),
			Verdict: r.Verdict, HardVerdict: hard, Approval: r.Gate.Approval, PolicyVersion: b.PolicyVersion,
			JudgedBy: r.JudgedBy, Judge: records(req.Questions, answers), IdentityOverride: override, GateReasons: []domain.GateReason{}}
		for _, g := range r.Gate.Reasons {
			rec.GateReasons = append(rec.GateReasons, domain.GateReason{RuleID: g.RuleID, Text: g.Text, From: g.From})
		}
		// A failed check retains audit metadata without retaining draft text.
		rec.Render = &domain.RenderPlan{Layout: plan.Layout, Identity: plan.Identity}
		if hard == check.OK {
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

func checkDraftSections(specs []check.Spec, plan domain.RenderPlan, title string, facts []string, lang, locale string) ([]check.Result, error) {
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
		out, err := check.RunDraft([]check.Spec{spec}, input, title, facts, lang, locale)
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
		for _, j := range r.Judge {
			if j.Status == "fail" && j.Strength == "must" {
				ids = append(ids, j.RuleID)
			}
		}
		return i18n.T(lang, "next.blocked", strings.Join(ids, ", "), cmd)
	case check.Revise:
		return i18n.T(lang, "next.revise", cmd)
	}
	why := ""
	if r.JudgeError != nil {
		why = i18n.T(lang, "judge.why_not", r.JudgeError.Message)
	}
	if r.Verdict == judge.Unjudged {
		n := len(r.Judge) - r.Summary.Judged
		if r.CheckID == "" {
			return i18n.T(lang, "next.unjudged_norecord", n, why)
		}
		return i18n.T(lang, "next.unjudged", n, why, r.CheckID)
	}
	by := ""
	if r.JudgedBy != "none" && r.JudgedBy != "" {
		by = i18n.T(lang, "judged_by.suffix", r.JudgedBy)
	}
	logCmd := "a2h message log add --to " + strings.Join(in.To, ",")
	if r.CheckID != "" {
		logCmd = "a2h message log add --check-id " + r.CheckID + " --to " + strings.Join(in.To, ",")
	}
	platform := "<platform>"
	if in.Channel != "" {
		platform = domain.CanonicalPlatform(in.Channel)
	}
	logCmd += " --platform " + platform + " --method <method> --status sent --text-file <final text>"
	if r.Gate.Approval == "required" {
		return i18n.T(lang, "next.pass_approval", by, logCmd+" --approved-by <who>")
	}
	return i18n.T(lang, "next.pass", by, logCmd)
}
