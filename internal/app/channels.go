package app

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
)

// ChannelInput is a channel written by a person (channel add, channel
// update); nil fields stay as they are.
type ChannelInput struct {
	ID            string
	Name          *string
	Description   *string
	MaxChars      *int  // the platform's body limit (0: none)
	TitleMaxChars *int  // the platform's title limit (0: no title)
	Hashtags      *bool // the platform uses hashtags
	Public        *bool // a public feed (Twitter, Moments, ...)
	Markdown      *bool
}

// ChannelResult is a channel after a change.
type ChannelResult struct {
	Channel       *domain.Channel       `json:"channel"`
	Changes       []Change              `json:"changes"`
	PolicyVersion *domain.PolicyVersion `json:"policy_version"`
	DryRun        bool                  `json:"dry_run,omitempty"`
}

// AddChannel adds a channel (a platform a draft is written for).
func (s *Service) AddChannel(in ChannelInput, dryRun bool) (*ChannelResult, error) {
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		return nil, Invalid("missing_field", "pass --name", "a channel needs a name")
	}
	return s.writeChannel("channel add", in, true, dryRun)
}

// UpdateChannel changes a channel's name, description or limits.
func (s *Service) UpdateChannel(in ChannelInput, dryRun bool) (*ChannelResult, error) {
	return s.writeChannel("channel update", in, false, dryRun)
}

func (s *Service) writeChannel(cmd string, in ChannelInput, create, dryRun bool) (*ChannelResult, error) {
	res, p, err := s.mutate(cmd, dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		ch := p.Channel(in.ID)
		switch {
		case create && ch != nil:
			return nil, Conflict("channel_exists", "use a2h channel update --id "+in.ID, "channel %q already exists", in.ID)
		case create:
			if !domain.ValidID(in.ID) {
				return nil, Invalid("invalid_id", "use lowercase letters, digits and _, e.g. mastodon", "%q is not a channel id", in.ID)
			}
			caps := domain.ChannelCapabilities(in.ID)
			p.Channels = append(p.Channels, domain.Channel{ID: in.ID, Capabilities: &caps})
			ch = &p.Channels[len(p.Channels)-1]
		case ch == nil:
			return nil, NotFound("channel_not_found", "list channels with a2h channel list", "no channel %q", in.ID)
		}
		if in.Name != nil {
			ch.Name = strings.TrimSpace(*in.Name)
		}
		if in.Description != nil {
			ch.Description = strings.TrimSpace(*in.Description)
		}
		if ch.Capabilities == nil {
			caps := domain.ChannelCapabilities(ch.ID)
			ch.Capabilities = &caps
		}
		c := ch.Capabilities
		for _, n := range []*int{in.MaxChars, in.TitleMaxChars} {
			if n != nil && *n < 0 {
				return nil, Invalid("invalid_limit", "use a number of characters, 0 for none", "a limit cannot be negative")
			}
		}
		if in.MaxChars != nil {
			c.MaxChars = *in.MaxChars
		}
		if in.TitleMaxChars != nil {
			c.TitleMaxChars = *in.TitleMaxChars
		}
		if in.Hashtags != nil {
			c.Hashtags = *in.Hashtags
		}
		if in.Public != nil {
			c.Public = *in.Public
		}
		if in.Markdown != nil {
			c.Markdown = *in.Markdown
		}
		return nil, nil
	})
	if err != nil {
		return nil, err
	}
	return &ChannelResult{Channel: p.Channel(in.ID), Changes: res.Changes, PolicyVersion: res.PolicyVersion, DryRun: res.DryRun}, nil
}
