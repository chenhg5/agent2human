package remote

import (
	"context"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
)

// RulesRequest binds the workbench to the pairing in use when it was opened.
func (m *Manager) RulesRequest(ctx context.Context, hub port.RemoteStatus, req port.WorkbenchRequest) (port.WorkbenchResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	c, err := m.readConfig()
	if err != nil {
		return port.WorkbenchResponse{}, fault("remote_unreachable", "pairing is unavailable", "check the pairing and reopen a2h ui", false)
	}
	key, err := decoded(c.ServerKey)
	if err != nil || c.URL != hub.URL || c.Name != hub.ClientName || fingerprint(key) != hub.ServerFingerprint {
		return port.WorkbenchResponse{}, fault("remote_bad_server_key", "the active pairing changed", "reopen a2h ui for the active hub", false)
	}
	res, err := m.call(ctx, c, request{Kind: "workbench", Workbench: &req})
	if err != nil {
		return port.WorkbenchResponse{}, err
	}
	if res.Workbench == nil {
		return port.WorkbenchResponse{}, fault("remote_version_mismatch", "no workbench response", "upgrade the hub and reopen a2h ui", false)
	}
	return *res.Workbench, nil
}
