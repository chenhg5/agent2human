package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/resolve"
)

// Brief resolves the communication brief for writing to contacts `to` in a
// scenario (and optionally on a channel), from the stored policy.
func (s *Service) Brief(to []string, scenario, channel string) (*resolve.Brief, error) {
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
	in := resolve.Input{To: to, Scenario: scenario, Channel: channel, Guessed: map[string]map[string]string{}}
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
	b, err := resolve.Resolve(p, in)
	if err == nil {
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
		case "scenario":
			ids := []string{}
			for _, sc := range p.Scenarios {
				ids = append(ids, sc.ID)
			}
			return nil, NotFound("scenario_not_found", "run a2h scenario list; ids: "+strings.Join(ids, ", "), "%s", nf.Error())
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
func (s *Service) BriefIfNoneMatch(to []string, scenario, channel, etag string) (any, error) {
	b, err := s.Brief(to, scenario, channel)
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
