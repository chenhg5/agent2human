package cli

import (
	"context"
	"runtime"
	"runtime/debug"

	"github.com/chenhg5/agent2human/internal/policy"
	"github.com/chenhg5/agent2human/internal/port"
)

// Build information, set with -ldflags "-X ...cli.Version=v0.1.0" by the
// Makefile and the release workflow. When they are not set (go install
// …@v0.1.0), the module version and VCS data embedded by the Go toolchain
// are used instead; see buildVersion.
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
)

// readBuildInfo is debug.ReadBuildInfo, replaceable in tests.
var readBuildInfo = debug.ReadBuildInfo

// buildVersion returns the version, commit and date to report: ldflags
// values first, then the module version (go install …@vX.Y.Z) and VCS
// settings from the build info, else "dev".
func buildVersion() (version, commit, date string) {
	version, commit, date = Version, Commit, Date
	info, ok := readBuildInfo()
	if !ok {
		return
	}
	if version == "dev" || version == "" {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			version = v
		}
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			if commit == "" && len(s.Value) >= 7 {
				commit = s.Value[:7]
			}
		case "vcs.time":
			if date == "" {
				date = s.Value
			}
		}
	}
	return
}

// BuildVersion returns the version of this binary for remote negotiation.
func BuildVersion() string { version, _, _ := buildVersion(); return version }

// VersionInfo is the output of `a2h version`.
type VersionInfo struct {
	Version       string `json:"version"`
	Commit        string `json:"commit,omitempty"`
	Date          string `json:"date,omitempty"`
	Go            string `json:"go"`
	SchemaVersion int    `json:"schema_version"`
	PolicyFormat  int    `json:"policy_format"`
	// Latest and UpdateAvailable come from the last new-version check
	// (at most daily, in the background; off with A2H_NO_UPDATE_CHECK=1).
	Latest          string             `json:"latest,omitempty"`
	UpdateAvailable bool               `json:"update_available"`
	Remote          *port.RemoteStatus `json:"remote,omitempty"`
}

func versionCommand(a *App) *Command {
	return &Command{
		Name:      "version",
		Summary:   "Show the a2h version, database schema version and policy format version",
		Examples:  []Example{{"a2h version", ""}, {"a2h version --format text", "human-readable"}},
		ExitCodes: []int{ExitOK},
		Output:    "{version, commit, date, go, schema_version, policy_format, latest, update_available}",
		Run: func(*Context) (any, error) {
			version, commit, date := buildVersion()
			var latest string
			var available bool
			var remote *port.RemoteStatus
			if a.Remote != nil && a.Remote.Configured() {
				status, _ := a.Remote.Status(context.Background())
				remote = &status
			}
			if remote == nil {
				if svc, err := a.service(); err == nil && !a.updateChecksOff() {
					a.maybeCheckForUpdate(svc)
					st := svc.UpdateStatus()
					latest, available = st.Latest, st.UpdateAvailable
				}
			}
			return VersionInfo{
				Latest:          latest,
				UpdateAvailable: available,
				Version:         version,
				Commit:          commit,
				Date:            date,
				Go:              runtime.Version(),
				SchemaVersion:   len(a.Stores.Migrations()),
				PolicyFormat:    policy.FormatVersion,
				Remote:          remote,
			}, nil
		},
	}
}
