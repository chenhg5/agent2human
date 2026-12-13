package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/i18n"
	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// ScenarioIgnored is the warning for a request that still names a scenario.
const ScenarioIgnored = "scenario_ignored: scenarios were removed in a2h v0.11 and the scenario given is ignored (the result is the same as without one); what a message looks like comes from its message format, brief.format.template"

// Brief resolves the communication brief for writing to contacts `to`
// (and optionally on a channel), from the stored policy. scenario is
// accepted from older callers and ignored, with the warning
// scenario_ignored.
func (s *Service) Brief(to []string, scenario, channel string) (*resolve.Brief, error) {
	return s.BriefFor(to, scenario, channel, nil)
}

// IdentityRequest is a signature the user asked for, for one message:
// agent at any time; as_user (ghostwritten, important ones shown to the
// user first) with the user's words when the settings do not ghostwrite
// already. Never as_user_direct.
type IdentityRequest struct {
	Mode string // agent | as_user
	Said string // what the user said
	Via  string // cli | chat; cli when empty (web is set through Web)
	// Web is set by the HTTP adapter only: the signed-in user chose it on
	// the page themselves, so no words are needed (said is left empty).
	Web bool
}

// checkIdentityRequest refuses what a request may never ask for.
func checkIdentityRequest(id *IdentityRequest) error {
	if id == nil || id.Mode == "" {
		return nil
	}
	if id.Mode == "as_user_direct" {
		return Invalid("identity_override_limit", "ask for --identity as_user (the user still sees important messages first); to send without their look, set identity.mode=as_user_direct on the contact and confirm it",
			"a message can be switched to as_user at most, never to as_user_direct")
	}
	if !domain.Contains(domain.IdentityOverrideModes, id.Mode) {
		return Invalid("invalid_identity", "use --identity agent or --identity as_user", "--identity %q is not agent or as_user", id.Mode)
	}
	if id.Via != "" && id.Via != domain.ViaCLI && id.Via != domain.ViaChat {
		// web is only what the signed-in user chooses on the page.
		return Invalid("invalid_via", "use --via cli or chat", "--via %q is not cli or chat", id.Via)
	}
	return nil
}

// Override is the record of an identity request against the brief it
// changed, or nil without one. It fails with said_required when the
// request turns ghostwriting on without the user's words.
func (id *IdentityRequest) override(b *resolve.Brief) (*domain.IdentityOverride, error) {
	if id == nil || id.Mode == "" || b.Format.IdentityConfigured == nil {
		return nil, nil
	}
	c := b.Format.IdentityConfigured
	if id.Web {
		return &domain.IdentityOverride{Mode: id.Mode, Configured: c.Mode, ConfiguredFrom: c.From, Via: domain.ViaWeb}, nil
	}
	if domain.IsGhostwrite(id.Mode) && !domain.IsGhostwrite(c.Mode) && strings.TrimSpace(id.Said) == "" {
		return nil, Invalid("said_required", "put the user's own words asking for this, as they said them, in --said (for example --said \"这条用我的口吻发\")",
			"switching this message to as_user needs the user's words: it is set to %s (from %s)", c.Mode, c.From)
	}
	via := id.Via
	if via == "" {
		via = domain.ViaCLI
	}
	return &domain.IdentityOverride{Mode: id.Mode, Configured: c.Mode, ConfiguredFrom: c.From, Said: strings.TrimSpace(id.Said), Via: via}, nil
}

// BriefFor is Brief with a signature asked for this message (id may be
// nil).
func (s *Service) BriefFor(to []string, scenario, channel string, id *IdentityRequest) (*resolve.Brief, error) {
	if err := checkIdentityRequest(id); err != nil {
		return nil, err
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	p, err := st.LoadPolicy(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	pv, err := st.LatestPolicyVersion(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	in := resolve.Input{To: to, Channel: channel, Guessed: map[string]map[string]string{}}
	in.Voice = loadVoice(ctx, st, p, to)
	if marks, err := st.GuessMarks(ctx); err == nil {
		for _, m := range marks {
			if m.Kind == "contact" {
				if live := m.Live(p); len(live) > 0 {
					in.Guessed[m.ID] = live
				}
			}
		}
	}
	if pv != nil {
		in.PolicyVersion = pv.ID
	}
	if id != nil {
		in.Identity = id.Mode
	}
	b, err := resolve.Resolve(p, in)
	if err == nil {
		b.Relationship, err = relationshipData(st, to, time.Now().In(relationshipLocation(p)))
		if err != nil {
			return nil, err
		}
		state, err := st.LoadReview(ctx, false)
		if err != nil {
			return nil, Internal(err, "")
		}
		b.ReviewDecision = currentReview(p, state, to)
		b.ReviewDecision.Reason = b.ReviewDecision.Level
		if b.Gate.Approval == "required" {
			b.ReviewDecision.Required, b.ReviewDecision.Reason = true, "policy_approval"
		} else if b.ReviewDecision.Level == "all" {
			b.ReviewDecision.Required = true
		} else if b.ReviewDecision.Level == "risky" || b.ReviewDecision.Level == "sample" {
			b.ReviewDecision.Reason = "evaluate_draft"
		}
		applyReviewGate(&b.Gate, b.ReviewDecision, i18n.ForBrief(b.Locale, b.Knobs["language"].Value))
		b.BriefEtag = resolve.Etag(b)
		if _, err := id.override(b); err != nil {
			return nil, err
		}
		if strings.TrimSpace(scenario) != "" {
			b.Warnings = append(b.Warnings, ScenarioIgnored)
		}
		// Keep what the brief said under its etag, for draft check --brief.
		raw, _ := json.Marshal(resolve.Snapshot(b))
		if err := st.SaveBriefSnapshot(ctx, b.BriefEtag, raw); err != nil {
			return nil, Internal(err, "")
		}
	}
	var nf *resolve.NotFoundError
	if errors.As(err, &nf) {
		switch nf.Kind {
		case "chat":
			return nil, notAChat(p, p.Group(nf.ID))
		case "public_alone":
			return nil, Invalid("public_alone", "write to the public place "+nf.ID+" on its own: --to "+nf.ID, "a public place cannot share a draft with other recipients")
		case "contact":
			return nil, NotFound("contact_not_found", "find the contact id with a2h contact find --query <name> or --role <role>, or a chat with a2h group list --kind chat", "%s", nf.Error())
		default:
			return nil, Invalid("invalid_platform", "a platform is any name without spaces, colons or commas, e.g. --channel mastodon", "%s", nf.Error())
		}
	}
	if err != nil {
		return nil, Internal(err, "")
	}
	return b, nil
}

// NotModified is the answer to brief get --if-none-match when the brief
// still says the same.
type NotModified struct {
	Unchanged bool   `json:"unchanged"`
	BriefEtag string `json:"brief_etag"`
}

// BriefIfNoneMatch returns NotModified when the brief's etag is etag,
// otherwise the full brief.
func (s *Service) BriefIfNoneMatch(to []string, scenario, channel, etag string, id *IdentityRequest) (any, error) {
	b, err := s.BriefFor(to, scenario, channel, id)
	if err != nil {
		return nil, err
	}
	if b.BriefEtag == etag {
		return NotModified{Unchanged: true, BriefEtag: etag}, nil
	}
	return b, nil
}

// briefSnapshot returns the brief stored under etag, or nil.
func (s *Service) briefSnapshot(etag string) (*resolve.Brief, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	raw, err := st.BriefSnapshot(context.Background(), etag)
	if err != nil {
		return nil, Internal(err, "")
	}
	if raw == nil {
		return nil, nil
	}
	var b resolve.Brief
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, nil
	}
	return &b, nil
}

// CompactBrief shortens a brief (brief get --compact).
func CompactBrief(b *resolve.Brief) *resolve.CompactBrief { return resolve.Compact(b) }

// loadVoice reads how the user writes, for ghostwriting briefs. Errors
// leave it out: the brief then has an empty voice section.
func loadVoice(ctx context.Context, st port.Store, p *domain.Policy, to []string) *resolve.VoiceInput {
	v := &resolve.VoiceInput{PerContact: map[string]*domain.UserStyle{}}
	v.Overall, _ = st.StyleObserved(ctx, "")
	for _, id := range to {
		if s, _ := st.StyleObserved(ctx, id); s != nil {
			v.PerContact[id] = s
		}
	}
	v.Examples, _ = st.StyleExamples(ctx)
	// The user's rewrites for the one recipient (a person or a chat);
	// never other people's.
	if len(to) == 1 {
		f := domain.VoiceFilter{Kind: "voice"}
		switch {
		case p.Contact(to[0]) != nil:
			f.Contact = to[0]
		case p.Group(to[0]) != nil:
			f.Group = to[0]
		}
		if f.Contact != "" || f.Group != "" {
			v.Corrections, _ = st.ListVoiceCorrections(ctx, f)
		}
	}
	return v
}
