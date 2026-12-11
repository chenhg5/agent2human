package app

import (
	"context"
)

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
