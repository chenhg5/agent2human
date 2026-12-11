package app

import (
	"context"
	"regexp"
	"strings"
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

// UIPages are the pages a2h ui ensure --page opens: the To do list, setup
// review, the message log, one person, and one approval (on To do).
var UIPages = []string{"todo", "setup", "messages", "people/<id>", "approval/<ap>"}

var uiPageRE = regexp.MustCompile(`^(todo|setup|messages|people/[a-z][a-z0-9_]{0,63}|approval/ap_[0-9]{4,})$`)

// UIFragment is the URL fragment (after #) a workbench page is reached at:
// todo, setup, messages, people/c_li, and todo/ap_0003 for an approval.
// ok is false for an unknown page.
func UIFragment(page string) (string, bool) {
	if !uiPageRE.MatchString(page) {
		return "", false
	}
	if ap, found := strings.CutPrefix(page, "approval/"); found {
		return "todo/" + ap, true
	}
	return page, true
}

// WaitingForUser counts what waits for the user in the workbench: drafts
// to review and people from setup to confirm. The background workbench
// stays up longer while it is not zero.
func (s *Service) WaitingForUser() (int, error) {
	st, err := s.open()
	if err != nil {
		return 0, err
	}
	aps, err := st.ListApprovals(context.Background(), "pending")
	st.Close()
	if err != nil {
		return 0, Internal(err, "")
	}
	n := len(aps)
	if v, err := s.GetSetup(); err == nil && !v.Done {
		n += v.Progress.Guessed + v.Progress.Pending
	}
	return n, nil
}
