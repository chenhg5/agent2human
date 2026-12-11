package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/setup"
)

// SetupRetention is how long candidates stay after apply, for merging a
// later import; a2h setup reset clears them earlier.
const SetupRetention = 30 * 24 * time.Hour

// SetupSource is the recipe for collecting candidates from one platform.
type SetupSource struct {
	Platform   string   `json:"platform"`
	Name       string   `json:"name"`
	MCPPattern string   `json:"mcp_pattern"` // regular expression over MCP tool names; the agent checks its own tools
	CLIs       []string `json:"clis"`        // executables to look for on PATH
	FoundCLIs  []string `json:"found_clis"`  // the ones a2h found on PATH
	ListChats  string   `json:"list_chats"`  // what to call to list direct and group chats
	GetUser    string   `json:"get_user"`    // what to call for a person's profile
	Fields     []string `json:"fields"`      // account fields to fill, as in a2h platform list
	Notes      string   `json:"notes,omitempty"`
}

// SetupSources lists the built-in recipes and which of their CLIs are on
// PATH. a2h never reads another application's credentials or data; the
// agent uses its own connections.
func (s *Service) SetupSources() []SetupSource {
	out := []SetupSource{
		{Platform: "lark", Name: "Lark / Feishu", MCPPattern: "(?i)lark|feishu", CLIs: []string{"lark-cli", "lark", "feishu"},
			ListChats: "list the user's chats (im chat list) and, per chat, message counts in the window; for direct chats, the other member",
			GetUser:   "contact user get (name, email, mobile, job_title, department, leader_user_id, tenant)",
			Fields:    []string{"open_id", "union_id", "user_id", "email", "phone"},
			Notes:     "groups: chat_id (oc_...); people: open_id (ou_...)"},
		{Platform: "slack", Name: "Slack", MCPPattern: "(?i)slack", CLIs: []string{"slack"},
			ListChats: "conversations.list for im, mpim and private/public channels the user is in; count messages in the window",
			GetUser:   "users.info (real_name, profile.email, profile.title, is_restricted, team_id)",
			Fields:    []string{"user_id", "email"},
			Notes:     "groups: channel_id (C... or G...); a user from another team_id is external"},
		{Platform: "email", Name: "Email (Gmail or IMAP)", MCPPattern: "(?i)gmail|mail|imap|outlook", CLIs: []string{"himalaya", "notmuch", "mutt"},
			ListChats: "search sent and received mail in the window; count messages per correspondent",
			GetUser:   "the From/To display name and address; contacts API if there is one",
			Fields:    []string{"address"},
			Notes:     "put the address in email; people outside the user's email_domains are external"},
	}
	for i := range out {
		out[i].FoundCLIs = []string{}
		for _, c := range out[i].CLIs {
			if _, err := exec.LookPath(c); err == nil {
				out[i].FoundCLIs = append(out[i].FoundCLIs, c)
			}
		}
	}
	return out
}

// SetupSchema describes candidates.json with an example.
func SetupSchema() map[string]any {
	return map[string]any{
		"version": "1",
		"rules": []string{"names, account ids, counts and dates only: never message text", fmt.Sprintf("hints are conclusions of at most %d characters (\"the user calls them by a title\"), never quotes; at most %d per person", domain.MaxHintRunes, domain.MaxHints), "unknown fields are rejected", "default window: the last 90 days",
			fmt.Sprintf("user_style holds statistics of the user's own sent messages (only with the user's consent): counts and short phrases of at most %d characters, at most %d per list; never a message", domain.MaxStylePhraseRunes, domain.MaxStylePhrases),
			fmt.Sprintf("avatar_file is an image you saved with your own connection (PNG, JPEG or WebP, at most %d KB); avatar_url must be https and is downloaded only with --fetch-avatars", domain.MaxAvatarBytes>>10)},
		"sources":     "platforms read, e.g. [lark, slack, email]",
		"window_days": "how far back you read, default 90",
		"me":          "{name, email_domains[], tenants[], department, leader: ref, accounts: [ref]}: the user, to tell colleagues from outsiders and find their manager",
		"people":      "[{name, accounts: [ref], email, phone, title, department, tenant, external, leader: ref, dm_count_in, dm_count_out, last_contact: YYYY-MM-DD, shared_groups: [chat_id], hints: [short conclusion], user_style: style, avatar_file, avatar_url}]",
		"user_style":  "overall at the top level, and per person: {messages, avg_chars, p90_chars, punctuation: none|light|standard, emoji: never|sometimes|often, emoji_common[], openings[], closings[], phrases[], address (per person: how the user addresses them)}",
		"groups":      "[{name, platform, chat_id, member_count, message_count, last_active, members: [ref]}]",
		"exclude":     "{people: [name or platform.field=value or email:addr], groups: [name or chat_id]}: never imported, kept for later setups",
		"ref":         "{platform, field, value}, e.g. {platform: lark, field: open_id, value: ou_x}; an email is {platform: email, value: a@example.com}",
		"example":     "examples/setup/candidates.json",
	}
}

// SetupView is a setup session as shown to callers: candidates with their
// identifiers masked.
type SetupView struct {
	Session    *domain.SetupSession `json:"session"`
	Progress   SetupProgress        `json:"progress"`
	Done       bool                 `json:"done"`
	Candidates []SetupCandidateView `json:"candidates"`
}

// SetupCandidateView is a candidate as the review page shows it: the values
// setup uses and which of them are still guesses.
type SetupCandidateView struct {
	domain.SetupCandidate
	Values  map[string]string `json:"values"`  // role, familiarity, clearance or group_kind written
	Guessed []string          `json:"guessed"` // fields of Values that are guesses
}

// SetupProgress counts candidates by state.
type SetupProgress struct {
	Total     int `json:"total"`
	Pending   int `json:"pending"`
	Guessed   int `json:"guessed"`
	Confirmed int `json:"confirmed"`
	Skipped   int `json:"skipped"`
	Merged    int `json:"merged"`
}

func progressOf(cands []domain.SetupCandidate) SetupProgress {
	p := SetupProgress{Total: len(cands)}
	for _, c := range cands {
		switch c.Status {
		case domain.CandidatePending:
			p.Pending++
		case domain.CandidateGuessed:
			p.Guessed++
		case domain.CandidateConfirmed:
			p.Confirmed++
		case domain.CandidateSkipped:
			p.Skipped++
		case domain.CandidateMerged:
			p.Merged++
		}
	}
	return p
}

// maskCandidates hides identifiers in candidates shown to the user or the
// agent. Shared groups become the group's candidate id when it was imported
// and "***" otherwise.
func maskCandidates(cands []domain.SetupCandidate) []domain.SetupCandidate {
	chats := map[string]string{}
	for _, c := range cands {
		if c.Kind == "group" {
			for _, a := range c.Accounts {
				chats[a.Value] = c.ID
			}
		}
	}
	out := make([]domain.SetupCandidate, len(cands))
	for i, c := range cands {
		if len(c.Groups) > 0 {
			groups := make([]string, len(c.Groups))
			for j, g := range c.Groups {
				if id, ok := chats[g]; ok {
					groups[j] = id
				} else {
					groups[j] = "***"
				}
			}
			c.Groups = groups
		}
		c.Accounts = append([]domain.SetupRef{}, c.Accounts...)
		for j, a := range c.Accounts {
			if a.Platform == "email" {
				c.Accounts[j].Value = domain.MaskValue(domain.KindEmail, a.Value)
			} else {
				c.Accounts[j].Value = domain.MaskField(a.Platform, a.Field, a.Value)
			}
		}
		if c.Email != "" {
			c.Email = domain.MaskValue(domain.KindEmail, c.Email)
		}
		if c.Phone != "" {
			if ph, err := domain.NormalizePhone(c.Phone); err == nil {
				c.Phone = domain.MaskValue(domain.KindPhone, ph)
			} else {
				c.Phone = "***"
			}
		}
		if c.Leader != nil {
			l := *c.Leader
			l.Value = "***"
			c.Leader = &l
		}
		if c.Accounts == nil {
			c.Accounts = []domain.SetupRef{}
		}
		out[i] = c
	}
	return out
}

func noSetup() *Error {
	return NotFound("no_setup", "start one: collect candidates (a2h setup sources, a2h setup schema), then a2h setup import --file candidates.json", "there is no setup session")
}

// loadSetup returns the current session, dropping one applied more than
// SetupRetention ago.
func (s *Service) loadSetup() (*domain.SetupSession, []domain.SetupCandidate, error) {
	st, err := s.open()
	if err != nil {
		return nil, nil, err
	}
	defer st.Close()
	ctx := context.Background()
	ss, cands, err := st.LoadSetup(ctx)
	if err != nil {
		return nil, nil, Internal(err, "")
	}
	if ss != nil && (ss.Status == domain.SetupApplied || ss.Status == domain.SetupConfirmed) {
		if t, err := time.Parse(time.RFC3339, ss.UpdatedAt); err == nil && time.Since(t) > SetupRetention {
			exclude := ss.Exclude
			if err := st.ResetSetup(ctx); err != nil {
				return nil, nil, Internal(err, "")
			}
			os.RemoveAll(filepath.Join(s.avatarDir(), "setup"))
			if len(exclude) > 0 { // the exclude list outlives the session
				ss = &domain.SetupSession{ID: ss.ID, Status: domain.SetupConfirmed, Exclude: exclude, Sources: []string{}, CreatedAt: ss.CreatedAt, UpdatedAt: ss.UpdatedAt}
				return ss, nil, st.SaveSetup(ctx, ss, nil)
			}
			return nil, nil, nil
		}
	}
	return ss, cands, nil
}

func (s *Service) saveSetup(ss *domain.SetupSession, cands []domain.SetupCandidate) error {
	st, err := s.open()
	if err != nil {
		return err
	}
	defer st.Close()
	ss.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	for i := range cands {
		cands[i].ConfirmedByUser = setup.ConfirmedByUser(&cands[i])
	}
	if err := st.SaveSetup(context.Background(), ss, cands); err != nil {
		return Internal(err, "")
	}
	return nil
}

func (s *Service) policyLang(p *domain.Policy) string {
	if strings.HasPrefix(p.Locale, "en") {
		return "en"
	}
	return "zh"
}

// SetupImportResult is the outcome of SetupImport.
type SetupImportResult struct {
	Session  *domain.SetupSession `json:"session"`
	Stats    setup.Stats          `json:"stats"`
	Plan     setup.Plan           `json:"plan"`
	Avatars  int                  `json:"avatars"` // avatars stored for candidates
	Warnings []string             `json:"warnings,omitempty"`
	DryRun   bool                 `json:"-"`
}

// ParseSetupFile decodes candidates.json strictly: unknown fields (a
// messages or text field, say) are an error, so message text cannot slip
// in. Errors never repeat the file's content.
func ParseSetupFile(data []byte) (*domain.SetupFile, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f domain.SetupFile
	if err := dec.Decode(&f); err != nil {
		msg := "not valid candidates.json"
		var se *json.SyntaxError
		if errors.As(err, &se) {
			msg = fmt.Sprintf("not valid JSON at byte %d", se.Offset)
		} else if strings.Contains(err.Error(), "unknown field") {
			field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
			msg = "unknown field " + field + ": candidates.json holds names, ids, counts and dates only, never message text"
		}
		return nil, Invalid("invalid_candidates", "see the format with a2h setup schema", "%s", msg)
	}
	if ps := domain.ValidateSetupFile(&f); len(ps) > 0 {
		e := Invalid("invalid_candidates", "fix candidates.json; see a2h setup schema", "%s", ps[0].Error())
		e.Details = map[string]any{"problems": ps}
		return nil, e
	}
	return &f, nil
}

// SetupImport merges, matches, ranks and guesses the candidates in
// candidates.json, keeps answers from an earlier import of the same people,
// and returns the question plan. With dryRun nothing is stored.
func (s *Service) SetupImport(data []byte, dryRun, fetchAvatars bool) (*SetupImportResult, error) {
	f, err := ParseSetupFile(data)
	if err != nil {
		return nil, err
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	ss, prev, err := s.loadSetup()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	exclude := []string{}
	if ss != nil {
		exclude = append(exclude, ss.Exclude...)
	}
	if f.Exclude != nil {
		for _, e := range append(append([]string{}, f.Exclude.People...), f.Exclude.Groups...) {
			if e = strings.TrimSpace(e); e != "" && !domain.Contains(exclude, e) {
				exclude = append(exclude, e)
			}
		}
	}
	lang := s.policyLang(p)
	cands, stats := setup.Import(p, f, prev, exclude, now, lang)
	sess := &domain.SetupSession{ID: "su_" + now.Format("20060102T150405"), Status: domain.SetupCollecting, Sources: nonNilStrings(f.Sources),
		Exclude: exclude, CreatedAt: now.Format(time.RFC3339), UserStyle: f.UserStyle}
	if stats.Kept > 0 {
		sess.Status = domain.SetupInterviewing
	}
	res := &SetupImportResult{Session: sess, Stats: stats, Plan: setup.MakePlan(p, cands, lang), DryRun: dryRun}
	if !dryRun {
		res.Warnings = s.importAvatars(cands, fetchAvatars)
		for _, c := range cands {
			if c.Avatar != "" {
				res.Avatars++
			}
		}
		if err := s.saveSetup(sess, cands); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// SetupAnswers is answers.json.
type SetupAnswers struct {
	Answers []SetupAnswerEntry `json:"answers"`
	Batch   *SetupBatchAnswer  `json:"batch,omitempty"`
	Add     []SetupNewPerson   `json:"add,omitempty"` // people the user names who were not found
}

// SetupAnswerEntry answers for one candidate.
type SetupAnswerEntry struct {
	ID string `json:"id"`
	domain.SetupAnswer
}

// SetupBatchAnswer answers the same for many candidates.
type SetupBatchAnswer struct {
	IDs         []string `json:"ids"`
	Role        string   `json:"role,omitempty"`
	Familiarity string   `json:"familiarity,omitempty"`
	Skip        bool     `json:"skip,omitempty"`
}

// SetupNewPerson is someone the user adds by hand.
type SetupNewPerson struct {
	Name     string            `json:"name"`
	Email    string            `json:"email,omitempty"`
	Phone    string            `json:"phone,omitempty"`
	Accounts []domain.SetupRef `json:"accounts,omitempty"`
	domain.SetupAnswer
}

// SetupAnswerResult is the outcome of SetupAnswer.
type SetupAnswerResult struct {
	Updated  []string      `json:"updated"`
	Added    []string      `json:"added"`
	Progress SetupProgress `json:"progress"`
	Plan     setup.Plan    `json:"plan"` // what is left to ask
}

// ParseSetupAnswers decodes answers.json strictly.
func ParseSetupAnswers(data []byte) (*SetupAnswers, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var a SetupAnswers
	if err := dec.Decode(&a); err != nil {
		return nil, Invalid("invalid_answers", `write {"answers": [{"id": "cand_0001", "role": "peer", "confirm": true}], "add": [{"name": "...", "role": "...", "email": "..."}]}; answer fields: skip, name, role, familiarity, clearance, aliases, responsibilities, notes, group_kind, purpose, key_members, merge_into, confirm`, "not valid answers.json: %s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return &a, nil
}

func checkAnswer(p *domain.Policy, id string, a domain.SetupAnswer, kind string) error {
	bad := func(field, v, allowed string) error {
		return Invalid("invalid_answer", "use one of: "+allowed, "%s: unknown %s %q", id, field, v)
	}
	if a.Role != "" && p.Role(a.Role) == nil {
		var ids []string
		for _, r := range p.Roles {
			ids = append(ids, r.ID)
		}
		return bad("role", a.Role, strings.Join(ids, ", "))
	}
	if a.Familiarity != "" && !domain.Contains(domain.FamiliarityLevels, a.Familiarity) {
		return bad("familiarity", a.Familiarity, strings.Join(domain.FamiliarityLevels, ", "))
	}
	if a.Clearance != "" && !domain.Contains(domain.ClearanceLevels, a.Clearance) {
		return bad("clearance", a.Clearance, strings.Join(domain.ClearanceLevels, ", "))
	}
	if a.GroupKind != "" && !domain.Contains(domain.GroupKinds, a.GroupKind) {
		return bad("group_kind", a.GroupKind, strings.Join(domain.GroupKinds, ", "))
	}
	if kind == "group" && (a.Role != "" || a.Familiarity != "") {
		return Invalid("invalid_answer", "a group takes group_kind, name, purpose and key_members", "%s is a group", id)
	}
	return nil
}

// SetupAnswer records answers; it can be called any number of times.
func (s *Service) SetupAnswer(in *SetupAnswers) (*SetupAnswerResult, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	ss, cands, err := s.loadSetup()
	if err != nil {
		return nil, err
	}
	if ss == nil || len(cands) == 0 {
		return nil, noSetup()
	}
	idx := map[string]int{}
	for i, c := range cands {
		idx[c.ID] = i
	}
	find := func(id string) (*domain.SetupCandidate, error) {
		i, ok := idx[id]
		if !ok {
			return nil, NotFound("candidate_not_found", "see the candidates with a2h setup status", "no candidate %q", id)
		}
		return &cands[i], nil
	}
	res := &SetupAnswerResult{Updated: []string{}, Added: []string{}}
	for _, e := range in.Answers {
		c, err := find(e.ID)
		if err != nil {
			return nil, err
		}
		if err := checkAnswer(p, e.ID, e.SetupAnswer, c.Kind); err != nil {
			return nil, err
		}
		if e.MergeInto != "" {
			if t, err := find(e.MergeInto); err != nil || t.Kind != c.Kind || t.ID == c.ID {
				return nil, Invalid("invalid_answer", "merge_into names another candidate of the same kind", "%s cannot merge into %q", e.ID, e.MergeInto)
			}
		}
		for _, k := range e.KeyMembers {
			if _, err := find(k); err != nil {
				return nil, err
			}
		}
		setup.ApplyAnswer(c, e.SetupAnswer)
		res.Updated = append(res.Updated, c.ID)
	}
	if b := in.Batch; b != nil {
		a := domain.SetupAnswer{Role: b.Role, Familiarity: b.Familiarity, Skip: b.Skip}
		for _, id := range b.IDs {
			c, err := find(id)
			if err != nil {
				return nil, err
			}
			if err := checkAnswer(p, id, a, c.Kind); err != nil {
				return nil, err
			}
			setup.ApplyAnswer(c, a)
			res.Updated = append(res.Updated, id)
		}
	}
	for _, np := range in.Add {
		if strings.TrimSpace(np.Name) == "" {
			return nil, Invalid("invalid_answer", "give the person's name", "an added person needs a name")
		}
		if err := checkAnswer(p, "add", np.SetupAnswer, "person"); err != nil {
			return nil, err
		}
		c := domain.SetupCandidate{ID: domain.SetupCandidateID(len(cands) + 1), Kind: "person", Name: strings.TrimSpace(np.Name), Status: domain.CandidatePending,
			Origin: "user", Email: strings.ToLower(np.Email), Phone: np.Phone, Accounts: np.Accounts, Sources: []string{}, Guess: domain.SetupGuess{Evidence: []string{}}}
		if c.Accounts == nil {
			c.Accounts = []domain.SetupRef{}
		}
		setup.ApplyAnswer(&c, np.SetupAnswer)
		cands = append(cands, c)
		idx[c.ID] = len(cands) - 1
		res.Added = append(res.Added, c.ID)
	}
	if ss.Status == domain.SetupCollecting {
		ss.Status = domain.SetupInterviewing
	}
	if err := s.saveSetup(ss, cands); err != nil {
		return nil, err
	}
	res.Progress = progressOf(cands)
	res.Plan = setup.MakePlan(p, cands, s.policyLang(p))
	return res, nil
}

// SetupStatus is the answer of SetupStatus.
type SetupStatus struct {
	Session  *domain.SetupSession `json:"session"`
	Progress SetupProgress        `json:"progress"`
	Done     bool                 `json:"done"` // the user confirmed in the UI
	Plan     setup.Plan           `json:"plan"`
	TimedOut bool                 `json:"timed_out,omitempty"`
	Next     string               `json:"next"`
}

// SetupStatusWait reports where setup stands. With wait > 0 it polls until
// the user confirms in the UI or wait runs out.
func (s *Service) SetupStatusWait(wait time.Duration) (*SetupStatus, error) {
	deadline := time.Now().Add(wait)
	for {
		ss, cands, err := s.loadSetup()
		if err != nil {
			return nil, err
		}
		if ss == nil {
			return nil, noSetup()
		}
		done := ss.Status == domain.SetupConfirmed
		if done || wait <= 0 || time.Now().After(deadline) {
			p, err := s.load()
			if err != nil {
				return nil, err
			}
			out := &SetupStatus{Session: ss, Progress: progressOf(cands), Done: done, Plan: setup.MakePlan(p, cands, s.policyLang(p)), TimedOut: wait > 0 && !done}
			switch {
			case done:
				out.Next = "setup is complete"
			case ss.Status == domain.SetupApplied:
				out.Next = "ask the user to review and confirm: a2h setup review (then a2h setup status --wait 600)"
			case out.Progress.Pending > 0:
				out.Next = "ask the questions in plan, then a2h setup answer --file answers.json"
			default:
				out.Next = "a2h setup apply --dry-run, then a2h setup apply"
			}
			return out, nil
		}
		time.Sleep(time.Second)
	}
}

// SetupApplyResult is the outcome of SetupApply.
type SetupApplyResult struct {
	*MutationResult
	Created       []string `json:"created"`
	Updated       []string `json:"updated"`
	Skipped       int      `json:"skipped"`
	Pending       int      `json:"pending"`
	AddedDefaults []string `json:"added_sensitivity,omitempty"` // default categories added because the policy had none
	Warnings      []string `json:"warnings,omitempty"`
}

// SetupApply writes the guessed and confirmed candidates into the policy as
// one version with source "setup", marking the values that are guesses;
// with no sensitivity categories it adds the defaults too. Skipped and
// pending candidates stay in the session.
func (s *Service) SetupApply(dryRun bool) (*SetupApplyResult, error) {
	ss, cands, err := s.loadSetup()
	if err != nil {
		return nil, err
	}
	if ss == nil || len(cands) == 0 {
		return nil, noSetup()
	}
	out := &SetupApplyResult{Created: []string{}, Updated: []string{}}
	var lang string
	var b setup.Built
	marks, err := s.allGuessMarks()
	if err != nil {
		return nil, err
	}
	res, _, err := s.mutateFrom("setup", dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		lang = s.policyLang(p)
		b = setup.Build(p, cands, marks)
		out.Created, out.Updated = nonNilStrings(b.Created), nonNilStrings(b.Updated)
		if len(p.Sensitivity) == 0 {
			if pack, err := policy.Parse(policy.DefaultPackFor(lang)); err == nil {
				for _, c := range pack.Policy.Sensitivity {
					p.Sensitivity = append(p.Sensitivity, c)
					out.AddedDefaults = append(out.AddedDefaults, c.ID)
				}
			}
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	out.MutationResult = res
	for _, c := range cands {
		switch c.Status {
		case domain.CandidateSkipped:
			out.Skipped++
		case domain.CandidatePending:
			out.Pending++
		}
	}
	if out.Pending > 0 {
		var ids []string
		for _, c := range cands {
			if c.Status == domain.CandidatePending {
				ids = append(ids, c.ID+" ("+c.Name+")")
			}
		}
		out.Warnings = append(out.Warnings, fmt.Sprintf("pending_not_written: %d candidates a2h could not guess are not written: %s; answer or skip them (a2h setup status), then apply again", out.Pending, strings.Join(ids, ", ")))
	}
	if !dryRun {
		if err := s.saveSetupEffects(ss, cands, b); err != nil {
			return nil, err
		}
		ss.Status = domain.SetupApplied
		if res.PolicyVersion != nil {
			ss.AppliedVersion = res.PolicyVersion.ID
		}
		if err := s.saveSetup(ss, cands); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) allGuessMarks() ([]domain.GuessMark, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	marks, err := st.GuessMarks(context.Background())
	if err != nil {
		return nil, Internal(err, "")
	}
	return marks, nil
}

// saveSetupEffects stores what apply wrote besides the policy: the guess
// marks, and the user's observed style overall and per contact.
func (s *Service) saveSetupEffects(ss *domain.SetupSession, cands []domain.SetupCandidate, b setup.Built) error {
	st, err := s.open()
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.SaveGuessMarks(ctx, b.Marks); err != nil {
		return Internal(err, "")
	}
	at := time.Now().UTC().Format(time.RFC3339)
	if ss.UserStyle != nil {
		if err := st.SaveStyleObserved(ctx, "", ss.UserStyle, at); err != nil {
			return Internal(err, "")
		}
	}
	s.placeAvatars(cands)
	for _, c := range cands {
		if c.UserStyle != nil && c.ContactID != "" {
			if err := st.SaveStyleObserved(ctx, c.ContactID, c.UserStyle, at); err != nil {
				return Internal(err, "")
			}
		}
	}
	return nil
}

// SetupReset deletes the setup session and its candidates.
func (s *Service) SetupReset(dryRun bool) (*SetupProgress, error) {
	ss, cands, err := s.loadSetup()
	if err != nil {
		return nil, err
	}
	if ss == nil {
		return nil, noSetup()
	}
	pr := progressOf(cands)
	if dryRun {
		return &pr, nil
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	if err := st.ResetSetup(context.Background()); err != nil {
		return nil, Internal(err, "")
	}
	os.RemoveAll(filepath.Join(s.avatarDir(), "setup"))
	return &pr, nil
}

// GetSetup returns the session for the review page, identifiers masked.
func (s *Service) GetSetup() (*SetupView, error) {
	ss, cands, err := s.loadSetup()
	if err != nil {
		return nil, err
	}
	if ss == nil {
		return nil, noSetup()
	}
	if cands == nil {
		cands = []domain.SetupCandidate{}
	}
	view := &SetupView{Session: ss, Progress: progressOf(cands), Done: ss.Status == domain.SetupConfirmed, Candidates: []SetupCandidateView{}}
	for _, c := range maskCandidates(cands) {
		values, guessed := c.Used()
		v := SetupCandidateView{SetupCandidate: c, Values: values, Guessed: []string{}}
		for _, f := range []string{domain.GuessRole, domain.GuessFamiliarity, domain.GuessClearance, domain.GuessGroupKind} {
			if _, ok := guessed[f]; ok {
				v.Guessed = append(v.Guessed, f)
			}
		}
		view.Candidates = append(view.Candidates, v)
	}
	return view, nil
}

// ConfirmSetup is "confirm all" on the review page: the guesses in place
// become the user's, everything is written, and the session is done.
// Pending candidates (a2h could not guess) stay unwritten.
func (s *Service) ConfirmSetup() (*SetupView, error) {
	ss, cands, err := s.loadSetup()
	if err != nil {
		return nil, err
	}
	if ss == nil {
		return nil, noSetup()
	}
	for i := range cands {
		c := &cands[i]
		if c.Status == domain.CandidateGuessed || c.Status == domain.CandidateConfirmed {
			setup.ApplyAnswer(c, domain.SetupAnswer{Confirm: true})
		}
	}
	if err := s.saveSetup(ss, cands); err != nil {
		return nil, err
	}
	if _, err := s.SetupApply(false); err != nil {
		return nil, err
	}
	ss, cands, err = s.loadSetup()
	if err != nil {
		return nil, err
	}
	ss.Status = domain.SetupConfirmed
	ss.ConfirmedAt, ss.ConfirmedVia, ss.ConfirmedSaid = time.Now().UTC().Format(time.RFC3339), s.via(), s.said()
	if err := s.saveSetup(ss, cands); err != nil {
		return nil, err
	}
	return s.GetSetup()
}

// UpdateSetupCandidate changes one candidate's answer from the review page
// and, once setup was applied, writes it to the policy at once.
func (s *Service) UpdateSetupCandidate(id string, a domain.SetupAnswer) (*SetupView, error) {
	ss, cands, err := s.loadSetup()
	if err != nil {
		return nil, err
	}
	if ss == nil {
		return nil, noSetup()
	}
	if _, err := s.SetupAnswer(&SetupAnswers{Answers: []SetupAnswerEntry{{ID: id, SetupAnswer: a}}}); err != nil {
		return nil, err
	}
	_ = cands
	if ss.Status == domain.SetupApplied || ss.Status == domain.SetupConfirmed {
		status := ss.Status
		if _, err := s.SetupApply(false); err != nil {
			return nil, err
		}
		if status == domain.SetupConfirmed {
			ss2, c2, err := s.loadSetup()
			if err != nil {
				return nil, err
			}
			ss2.Status = status
			if err := s.saveSetup(ss2, c2); err != nil {
				return nil, err
			}
		}
	}
	return s.GetSetup()
}

// ConfirmContactGuesses makes the values setup guessed for contact id the
// user's own. A contact written by the current setup session is confirmed
// there, so the session agrees; otherwise its guess mark is dropped.
func (s *Service) ConfirmContactGuesses(id string) (*ContactView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	if p.Contact(id) == nil {
		return nil, contactNotFound(id)
	}
	ss, cands, err := s.loadSetup()
	if err != nil {
		return nil, err
	}
	if ss != nil {
		for _, c := range cands {
			if c.ContactID == id && (c.Status == domain.CandidateGuessed || c.Status == domain.CandidateConfirmed) {
				if _, err := s.UpdateSetupCandidate(c.ID, domain.SetupAnswer{Confirm: true}); err != nil {
					return nil, err
				}
				return s.GetContact(id, false)
			}
		}
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	marks, err := st.GuessMarks(ctx)
	if err != nil {
		return nil, Internal(err, "check that the local policy database is readable")
	}
	for _, m := range marks {
		if m.Kind == "contact" && m.ID == id {
			if err := st.SaveGuessMarks(ctx, []domain.GuessMark{{Kind: "contact", ID: id}}); err != nil {
				return nil, Internal(err, "check that the local policy database is writable")
			}
		}
	}
	return s.GetContact(id, false)
}
