package cli

import (
	"runtime"

	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/store"
)

// Build information, set with -ldflags "-X ...cli.Version=v0.1.0".
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
)

// VersionInfo is the output of `a2h version`.
type VersionInfo struct {
	Version       string `json:"version"`
	Commit        string `json:"commit,omitempty"`
	Date          string `json:"date,omitempty"`
	Go            string `json:"go"`
	SchemaVersion int    `json:"schema_version"`
	PolicyFormat  int    `json:"policy_format"`
}

func versionCommand() *Command {
	return &Command{
		Name:      "version",
		Summary:   "Show the a2h version, database schema version and policy format version",
		Examples:  []Example{{"a2h version", ""}, {"a2h version --format text", "human-readable"}},
		ExitCodes: []int{ExitOK},
		Output:    "{version, commit, date, go, schema_version, policy_format}",
		Run: func(*Context) (any, error) {
			return VersionInfo{
				Version:       Version,
				Commit:        Commit,
				Date:          Date,
				Go:            runtime.Version(),
				SchemaVersion: store.LatestVersion(),
				PolicyFormat:  policy.FormatVersion,
			}, nil
		},
	}
}
