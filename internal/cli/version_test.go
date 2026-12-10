package cli

import (
	"runtime/debug"
	"testing"
)

func TestBuildVersion(t *testing.T) {
	defer func(v, c, d string, r func() (*debug.BuildInfo, bool)) {
		Version, Commit, Date, readBuildInfo = v, c, d, r
	}(Version, Commit, Date, readBuildInfo)

	info := func(version string, settings ...debug.BuildSetting) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Main: debug.Module{Path: "github.com/chenhg5/agent2human", Version: version}, Settings: settings}, true
		}
	}
	vcs := []debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef"}, {Key: "vcs.time", Value: "2026-12-10T00:00:00Z"}}
	cases := []struct {
		name                  string
		ldVersion, ldCommit   string
		read                  func() (*debug.BuildInfo, bool)
		version, commit, date string
	}{
		{"go install @v0.1.0", "dev", "", info("v0.1.0"), "v0.1.0", "", ""},
		{"ldflags win", "v0.1.0-3-gabc", "abc1234", info("v0.0.9", vcs...), "v0.1.0-3-gabc", "abc1234", "2026-12-10T00:00:00Z"},
		{"local build from a checkout", "dev", "", info("(devel)", vcs...), "dev", "0123456", "2026-12-10T00:00:00Z"},
		{"no build info", "dev", "", func() (*debug.BuildInfo, bool) { return nil, false }, "dev", "", ""},
		{"empty ldflags version", "", "", info("v0.2.0"), "v0.2.0", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			Version, Commit, Date, readBuildInfo = tc.ldVersion, tc.ldCommit, "", tc.read
			v, c, d := buildVersion()
			if v != tc.version || c != tc.commit || d != tc.date {
				t.Fatalf("got %q %q %q, want %q %q %q", v, c, d, tc.version, tc.commit, tc.date)
			}
		})
	}
}
