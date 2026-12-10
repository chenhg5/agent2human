package app

import (
	"context"

	"github.com/chenhg5/agent2human/internal/domain"
)

// ListChannels lists the channel layers available in a brief.
func (s *Service) ListChannels() ([]domain.Channel, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	if p.Channels == nil {
		return []domain.Channel{}, nil
	}
	return p.Channels, nil
}

// PolicyInfo describes the active local policy.
type PolicyInfo struct {
	Version    string `json:"policy_version"`
	Database   string `json:"database"`
	AppVersion string `json:"app_version,omitempty"` // the a2h build serving the UI
}

func (s *Service) PolicyInfo() (PolicyInfo, error) {
	st, err := s.open()
	if err != nil {
		return PolicyInfo{}, err
	}
	defer st.Close()
	v, err := st.LatestPolicyVersion(context.Background())
	if err != nil {
		return PolicyInfo{}, Internal(err, "check that the local policy database is readable")
	}
	info := PolicyInfo{Database: s.DBPath(), AppVersion: s.Version}
	if v != nil {
		info.Version = v.ID
	}
	return info, nil
}
