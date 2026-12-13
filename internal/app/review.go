package app

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/resolve"
)

func (s *Service) reviewNow() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func reviewScope(p *domain.Policy, scope string) error {
	switch kind, id, _ := strings.Cut(scope, ":"); {
	case scope == "global", kind == "role" && p.Role(id) != nil, kind == "contact" && p.Contact(id) != nil:
		return nil
	}
	return Invalid("invalid_review_scope", "use global, role:<existing role> or contact:<existing contact>", "unknown review scope %q", scope)
}

func reviewScopes(p *domain.Policy, to []string) []string {
	out := []string{"global"}
	for _, id := range to {
		if c := p.Contact(id); c != nil {
			out = append(out, "contact:"+id)
			for _, role := range c.Roles {
				for _, name := range p.RoleChain(role.Role) {
					out = append(out, "role:"+name)
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func recipientReview(p *domain.Policy, levels map[string]string, id string) (level, scope string) {
	if scope = "contact:" + id; levels[scope] != "" {
		return levels[scope], scope
	}
	if c := p.Contact(id); c != nil {
		// The deepest role wins. Equally specific roles use the stricter
		// setting, then a stable scope order.
		bestDepth := 0
		for _, role := range c.Roles {
			for i, name := range p.RoleChain(role.Role) {
				key := "role:" + name
				candidate := levels[key]
				if candidate == "" {
					continue
				}
				if i+1 > bestDepth || i+1 == bestDepth && stricterReview(candidate, key, level, scope) {
					level, scope, bestDepth = candidate, key, i+1
				}
			}
		}
		if bestDepth > 0 {
			return level, scope
		}
	}
	if level := levels["global"]; level != "" {
		return level, "global"
	}
	return "legacy", "global"
}

func stricterReview(level, scope, other, otherScope string) bool {
	rank := func(level string) int {
		if level == "legacy" {
			return 3
		}
		return slices.Index(domain.ReviewLevels, level)
	}
	if a, b := rank(level), rank(other); a != b {
		return a < b
	}
	if level != other {
		return level == "legacy"
	}
	return scope < otherScope
}

func currentReview(p *domain.Policy, state domain.ReviewState, ids []string) *domain.ReviewDecision {
	if len(ids) == 0 {
		ids = []string{""}
	}
	level, scope := recipientReview(p, state.Levels, ids[0])
	for _, id := range ids[1:] {
		l, sc := recipientReview(p, state.Levels, id)
		if stricterReview(l, sc, level, scope) {
			level, scope = l, sc
		}
	}
	out := &domain.ReviewDecision{Level: level, Scope: scope}
	seen := map[string]bool{}
	scopes := reviewScopes(p, ids)
	for i := len(state.History) - 1; i >= 0; i-- {
		change := state.History[i]
		if seen[change.Scope] || !domain.Contains(scopes, change.Scope) {
			continue
		}
		seen[change.Scope] = true
		if change.By == "system" && change.Source != "" {
			out.Tightened = append(out.Tightened, change)
		}
	}
	return out
}

func applyReviewGate(gate *resolve.Gate, info *domain.ReviewDecision, lang string) {
	if !info.Required || gate.Approval == "required" {
		return
	}
	gate.Approval = "required"
	gate.Reasons = append(gate.Reasons, resolve.GateReason{RuleID: "review_" + info.Reason, Text: i18n.T(lang, "review."+info.Reason), From: info.Scope})
}

func reviewDraft(info domain.ReviewDecision, gate bool, verdict string, risks, to []string, text string, samplePercent int) domain.ReviewDecision {
	info.Required, info.Risks = false, nil
	info.Sampled = info.Level == "sample" && reviewSample(to, text, samplePercent)
	info.Reason = info.Level
	switch {
	case gate:
		info.Required, info.Reason = true, "policy_approval"
	case info.Level == "all":
		info.Required = true
	case info.Level == "risky" || info.Level == "sample":
		info.Risks = risks
		if len(risks) != 0 || verdict == "revise" || verdict == "unjudged" {
			info.Required, info.Reason = true, "risky"
			if verdict == "revise" || verdict == "unjudged" {
				info.Risks = append(info.Risks, verdict)
			}
		} else if info.Sampled {
			info.Required, info.Reason = true, "sampled"
		} else {
			info.Reason = "routine"
		}
	}
	return info
}

// A deferred judge can remove the uncertainty that held a routine draft.
// The original sample and program risks remain attached to the check.
func reviewAfterJudgment(ck *domain.CheckRecord, verdict, lang string) {
	info := ck.Review
	if info == nil || info.Reason == "policy_approval" || (info.Level != "risky" && info.Level != "sample") {
		return
	}
	info.Risks = slices.DeleteFunc(info.Risks, func(risk string) bool { return risk == "unjudged" || risk == "revise" })
	if verdict == "revise" || verdict == "unjudged" {
		info.Risks = append(info.Risks, verdict)
	}
	switch {
	case len(info.Risks) > 0:
		info.Required, info.Reason = true, "risky"
	case info.Sampled:
		info.Required, info.Reason = true, "sampled"
	default:
		info.Required, info.Reason = false, "routine"
	}
	ck.GateReasons = slices.DeleteFunc(ck.GateReasons, func(reason domain.GateReason) bool {
		return reason.RuleID == "review_risky" || reason.RuleID == "review_sampled"
	})
	ck.Approval = "none"
	if info.Required {
		ck.Approval = "required"
		ck.GateReasons = append(ck.GateReasons, domain.GateReason{RuleID: "review_" + info.Reason, Text: i18n.T(lang, "review."+info.Reason), From: info.Scope})
	}
}

func reviewSample(to []string, text string, percent int) bool {
	ids := slices.Clone(to)
	sort.Strings(ids)
	sum := sha256.Sum256([]byte(strings.Join(ids, "\x00") + "\x00" + domain.NormalizeText(text)))
	return binary.BigEndian.Uint64(sum[:8])%100 < uint64(percent)
}

func (s *Service) reviewState(full bool) (*domain.Policy, domain.ReviewState, error) {
	st, err := s.open()
	if err != nil {
		return nil, domain.ReviewState{}, err
	}
	defer st.Close()
	ctx := context.Background()
	p, err := st.LoadPolicy(ctx)
	if err != nil {
		return nil, domain.ReviewState{}, Internal(err, "")
	}
	state, err := st.LoadReview(ctx, full)
	if err != nil {
		return nil, state, Internal(err, "")
	}
	return p, state, nil
}

type ReviewScopeView struct {
	Scope      string `json:"scope"`
	Level      string `json:"level"`
	Source     string `json:"source"`
	Configured bool   `json:"configured"`
}

type ReviewView struct {
	Settings domain.ReviewSettings `json:"settings"`
	Scopes   []ReviewScopeView     `json:"scopes"`
	History  []domain.ReviewChange `json:"history"`
}

func (s *Service) ReviewShow() (*ReviewView, error) {
	p, state, err := s.reviewState(false)
	if err != nil {
		return nil, err
	}
	out := &ReviewView{Settings: state.Settings, History: state.History}
	l, sc := recipientReview(p, state.Levels, "")
	out.Scopes = append(out.Scopes, ReviewScopeView{"global", l, sc, state.Levels["global"] != ""})
	for _, role := range p.Roles {
		level, source := l, "global"
		for _, id := range p.RoleChain(role.ID) {
			if v := state.Levels["role:"+id]; v != "" {
				level, source = v, "role:"+id
			}
		}
		scope := "role:" + role.ID
		out.Scopes = append(out.Scopes, ReviewScopeView{scope, level, source, state.Levels[scope] != ""})
	}
	for _, c := range p.Contacts {
		level, source := recipientReview(p, state.Levels, c.ID)
		scope := "contact:" + c.ID
		out.Scopes = append(out.Scopes, ReviewScopeView{scope, level, source, state.Levels[scope] != ""})
	}
	return out, nil
}

type ReviewUpdate struct {
	Scope  string `json:"scope"`
	Level  string `json:"level"`
	By     string `json:"by,omitempty"`
	Reason string `json:"reason,omitempty"`
}

func (s *Service) ReviewSet(in ReviewUpdate) (*domain.ReviewChange, error) {
	p, state, err := s.reviewState(false)
	if err != nil {
		return nil, err
	}
	if err := reviewScope(p, in.Scope); err != nil {
		return nil, err
	}
	if !domain.Contains(domain.ReviewLevels, in.Level) {
		return nil, Invalid("invalid_review_level", "use all, risky, sample or after", "unknown review level %q", in.Level)
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	now := s.reviewNow()
	counts, err := reviewCounts(ctx, st, p, state.Settings, now, "")
	if err != nil {
		return nil, err
	}
	event := &domain.ReviewChange{Scope: in.Scope, To: in.Level, By: decider(in.By), Via: s.via(), Reason: strings.TrimSpace(in.Reason), At: now.Format(time.RFC3339Nano), Counts: counts[in.Scope]}
	if event.Reason == "" {
		event.Reason = "user_selected"
	}
	_, err = st.CommitReview(ctx, nil, nil, func(state *domain.ReviewState) error {
		event.From = configuredReview(p, state.Levels, in.Scope)
		if state.Levels[in.Scope] != in.Level {
			state.Levels[in.Scope] = in.Level
			state.History = append(state.History, *event)
		}
		return nil
	})
	return event, reviewStoreError(err)
}

func configuredReview(p *domain.Policy, levels map[string]string, scope string) string {
	kind, id, _ := strings.Cut(scope, ":")
	if kind == "role" {
		chain := p.RoleChain(id)
		for i := len(chain) - 1; i >= 0; i-- {
			if level := levels["role:"+chain[i]]; level != "" {
				return level
			}
		}
		id = ""
	}
	level, _ := recipientReview(p, levels, id)
	return level
}

func (s *Service) ReviewConfigure(settings domain.ReviewSettings) (*domain.ReviewSettings, error) {
	if settings.WindowDays < 1 || settings.WindowDays > 365 || settings.MinCount < 1 || settings.MinUnchangedPercent < 0 || settings.MinUnchangedPercent > 100 ||
		settings.SamplePercent < 0 || settings.SamplePercent > 100 || settings.MaxRejected < 0 || settings.MinGlobalContacts < 0 || settings.MinRoleContacts < 0 {
		return nil, Invalid("invalid_review_settings", "use 1–365 window days, positive minimum count, nonnegative rejection allowance and percentages from 0 to 100", "invalid review thresholds")
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	_, err = st.CommitReview(context.Background(), nil, nil, func(state *domain.ReviewState) error {
		if settings.MinGlobalContacts == 0 {
			settings.MinGlobalContacts = state.Settings.MinGlobalContacts
		}
		if settings.MinRoleContacts == 0 {
			settings.MinRoleContacts = state.Settings.MinRoleContacts
		}
		state.Settings = settings
		return nil
	})
	return &settings, reviewStoreError(err)
}

func reviewStoreError(err error) error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return Internal(err, "")
}

func tightenReview(p *domain.Policy, state *domain.ReviewState, ids []string, counts map[string]domain.ReviewCounts, source, reason string, now time.Time) []domain.ReviewChange {
	scopes := map[string]string{}
	for _, id := range appendIfEmpty(ids) {
		level, scope := recipientReview(p, state.Levels, id)
		scopes[scope] = level
	}
	var out []domain.ReviewChange
	keys := make([]string, 0, len(scopes))
	for scope := range scopes {
		keys = append(keys, scope)
	}
	slices.Sort(keys)
	for _, scope := range keys {
		level := scopes[scope]
		index := slices.Index(domain.ReviewLevels, level)
		if index <= 0 {
			continue
		}
		to := domain.ReviewLevels[index-1]
		state.Levels[scope] = to
		change := domain.ReviewChange{Scope: scope, From: level, To: to, By: "system", Via: "auto", Source: source, Reason: reason, At: now.Format(time.RFC3339Nano), Counts: counts[scope]}
		state.History = append(state.History, change)
		out = append(out, change)
	}
	return out
}

func appendIfEmpty(ids []string) []string {
	if len(ids) == 0 {
		return []string{""}
	}
	return ids
}

func reviewCounts(ctx context.Context, st port.Store, p *domain.Policy, config domain.ReviewSettings, now time.Time, since string) (map[string]domain.ReviewCounts, error) {
	return collectReviewCounts(ctx, st, p, config, now, since, nil)
}

func collectReviewCounts(ctx context.Context, st port.Store, p *domain.Policy, config domain.ReviewSettings, now time.Time, since string, observe func(domain.Approval, *domain.CheckRecord, []string)) (map[string]domain.ReviewCounts, error) {
	from := now.AddDate(0, 0, -config.WindowDays)
	if since != "" {
		v, err := parseTimeArgAt("since", since, now)
		if err != nil {
			return nil, err
		}
		from = recordTime(v)
	}
	as, err := st.ListApprovals(ctx, "")
	if err != nil {
		return nil, Internal(err, "")
	}
	state, err := st.LoadReview(ctx, true)
	if err != nil {
		return nil, Internal(err, "")
	}
	out := map[string]domain.ReviewCounts{}
	for _, a := range as {
		at := a.DecidedAt
		if at == "" {
			at = a.CreatedAt
		}
		if recordTime(at).Before(from) || recordTime(at).After(now) {
			continue
		}
		ck, err := st.GetCheck(ctx, a.CheckID)
		if err != nil {
			return nil, Internal(err, "")
		}
		if ck == nil {
			continue
		}
		scopes := reviewScopes(p, ck.To)
		if observe != nil {
			observe(a, ck, scopes)
		}
		for _, scope := range scopes {
			out[scope] = countReviewApproval(out[scope], a)
		}
	}
	for _, rate := range state.Ratings {
		if recordTime(rate.At).Before(from) || recordTime(rate.At).After(now) {
			continue
		}
		for _, scope := range reviewScopes(p, rate.To) {
			c := out[scope]
			if rate.Good {
				c.Good++
			} else {
				c.Bad++
			}
			out[scope] = c
		}
	}
	for scope, c := range out {
		if decided := c.Approvals - c.Pending; decided > 0 {
			c.UnchangedRate = float64(c.Unchanged) / float64(decided)
			out[scope] = c
		}
	}
	return out, nil
}

func countReviewApproval(c domain.ReviewCounts, a domain.Approval) domain.ReviewCounts {
	c.Approvals++
	switch {
	case a.Status == "pending":
		c.Pending++
	case a.Status == "rejected":
		c.Rejected++
	case a.FinalText != "":
		c.Edited++
	default:
		c.Unchanged++
	}
	return c
}

func (s *Service) ReviewStats(scope, since string) (map[string]domain.ReviewCounts, error) {
	p, state, err := s.reviewState(false)
	if err != nil {
		return nil, err
	}
	if scope != "" {
		if err := reviewScope(p, scope); err != nil {
			return nil, err
		}
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	counts, err := reviewCounts(context.Background(), st, p, state.Settings, s.reviewNow(), since)
	if err != nil {
		return nil, err
	}
	if scope != "" {
		return map[string]domain.ReviewCounts{scope: counts[scope]}, nil
	}
	for _, id := range reviewScopes(p, contactIDsForReview(p)) {
		counts[id] = counts[id]
	}
	for _, role := range p.Roles {
		id := "role:" + role.ID
		counts[id] = counts[id]
	}
	return counts, nil
}

func contactIDsForReview(p *domain.Policy) []string {
	ids := make([]string, 0, len(p.Contacts))
	for _, c := range p.Contacts {
		ids = append(ids, c.ID)
	}
	return ids
}
