package port

import (
	"context"
	"io"
)

// RemoteResult is the byte-for-byte result of a command executed by the hub.
type RemoteResult struct {
	Stdout []byte `json:"stdout"`
	Stderr []byte `json:"stderr"`
	Exit   int    `json:"exit"`
	File   []byte `json:"file,omitempty"`
}

type RemoteToken struct {
	Name      string `json:"name"`
	ExpiresAt string `json:"expires_at,omitempty"`
	Revoked   bool   `json:"revoked,omitempty"`
	Paired    bool   `json:"paired"`
}

// RemoteInvite describes a batch invitation without exposing its secret.
type RemoteInvite struct {
	ID        string `json:"id"`
	MaxUses   int    `json:"max_uses"`
	Used      int    `json:"used"`
	ExpiresAt string `json:"expires_at"`
	Revoked   bool   `json:"revoked"`
}

type WorkbenchRequest struct {
	Method string `json:"method"`
	URI    string `json:"uri"`
	Body   []byte `json:"body,omitempty"`
}

type WorkbenchResponse struct {
	Status int    `json:"status"`
	Body   []byte `json:"body"`
}

type RemoteStatus struct {
	URL               string `json:"url"`
	ServerFingerprint string `json:"server_key_fingerprint"`
	ClientName        string `json:"client_name"`
	ClientVersion     string `json:"client_version"`
	ServerVersion     string `json:"server_version,omitempty"`
	WorkbenchRules    bool   `json:"workbench_rules,omitempty"`
	Reachable         bool   `json:"reachable"`
}

// RemoteFault is a transport failure with a stable public error code.
type RemoteFault struct {
	Code       string
	Message    string
	Suggestion string
	Retryable  bool
}

func (e *RemoteFault) Error() string { return e.Code + ": " + e.Message }

// Remote is the client/server transport chosen by the composition root.
// Command execution stays behind this interface so CLI tests can inject one.
type Remote interface {
	Configured() bool
	Forward(context.Context, []string, io.Reader) (RemoteResult, error)
	Connect(context.Context, string, string) (RemoteStatus, error)
	Disconnect() error
	Status(context.Context) (RemoteStatus, error)
	CreateToken(context.Context, string, string) (string, error)
	CreateInvite(context.Context, string, int, int) (RemoteInvite, string, error)
	ListInvites(context.Context) ([]RemoteInvite, error)
	RevokeInvite(context.Context, string) error
	ListTokens(context.Context) ([]RemoteToken, error)
	RevokeToken(context.Context, string) error
	Serve(context.Context, string, bool, string, string) error
}
