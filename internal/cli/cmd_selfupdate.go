package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/chenhg5/agent2human/internal/app"
)

// NoUpdateCheckEnv turns the new-version check off entirely.
const NoUpdateCheckEnv = "A2H_NO_UPDATE_CHECK"

// backgroundCheckEnv marks the background check itself (set by the
// SelfBinary adapter), which must not start another.
const backgroundCheckEnv = "A2H_UPDATE_BACKGROUND"

func selfUpdateCommand() *Command {
	return &Command{
		Name:    "self-update",
		Summary: "Update a2h to the latest release (or --version), verified against the release checksums, and refresh installed skills",
		Examples: []Example{
			{"a2h self-update --check", "is there a newer release? downloads nothing"},
			{"a2h self-update", "install the latest release; the user should agree first"},
			{"a2h self-update --version v0.7.0 --yes", "install an older release"},
		},
		Flags: []Flag{
			{Name: "version", Type: FlagString, Description: "Release to install (vX.Y.Z); default: the latest release, never a pre-release"},
			{Name: "check", Type: FlagBool, Default: false, Description: "Only look for a newer release; download nothing"},
			{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm installing a release older than this one"},
		},
		Mutates:   true,
		ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitDryRun, ExitError},
		Output:    "{from, to, up_to_date, update_available, downgrade, asset, verified, replaced, executable, skills_updated[], highlights, url, message}; errors are retryable when the network or a download failed (nothing is changed)",
		Run: func(ctx *Context) (any, error) {
			svc, err := ctx.App.service()
			if err != nil {
				return nil, err
			}
			res, err := svc.SelfUpdate(context.Background(), app.SelfUpdateInput{
				Version: ctx.String("version"), Check: ctx.Bool("check"), DryRun: ctx.DryRun, Yes: ctx.Bool("yes"),
			})
			if err != nil {
				return nil, err
			}
			if res.DryRun {
				return &DryRun{DryRun: true, Command: "self-update", Changes: []Change{}, Details: res}, nil
			}
			return res, nil
		},
	}
}

func skillsCommands() []*Command {
	return []*Command{
		{
			Name: "skills install", Summary: "Install a2h's agent skills for Claude Code, Codex or into a directory, and remember where for updates",
			Examples: []Example{
				{"a2h skills install --target claude", "~/.claude/skills"},
				{"a2h skills install --target codex", "~/.agents/skills"},
				{"a2h skills install --target ./.claude/skills", "one repository"},
			},
			Flags: []Flag{{Name: "target", Type: FlagString, Required: true,
				Description: "claude (~/.claude/skills), codex or agents (~/.agents/skills), or a directory"}},
			Mutates:   true,
			ExitCodes: []int{ExitOK, ExitUsage, ExitDryRun, ExitError},
			Output:    "{dir, skills[], files, recorded}; only the a2h-communicate and a2h-setup folders in dir are replaced",
			Run: func(ctx *Context) (any, error) {
				svc, err := ctx.App.service()
				if err != nil {
					return nil, err
				}
				res, err := svc.InstallSkills(ctx.String("target"), ctx.DryRun)
				if err != nil {
					return nil, err
				}
				if ctx.DryRun {
					return &DryRun{DryRun: true, Command: "skills install", Changes: []Change{}, Details: res}, nil
				}
				return res, nil
			},
		},
		{
			Name: "skills update", Summary: "Copy the skills built into this a2h into every directory skills install wrote to",
			Examples: []Example{
				{"a2h skills update", ""},
				{"a2h skills update --dry-run", "which directories would change"},
			},
			Mutates:   true,
			ExitCodes: []int{ExitOK, ExitDryRun, ExitError},
			Output:    "{updated[], missing[]}; missing: recorded directories that no longer exist (skipped)",
			Run: func(ctx *Context) (any, error) {
				svc, err := ctx.App.service()
				if err != nil {
					return nil, err
				}
				res, err := svc.UpdateSkills(ctx.DryRun)
				if err != nil {
					return nil, err
				}
				if ctx.DryRun {
					return &DryRun{DryRun: true, Command: "skills update", Changes: []Change{}, Details: res}, nil
				}
				return res, nil
			},
		},
		{
			Name: "skills list", Summary: "List the directories a2h skills were installed into and whether they match this a2h",
			Examples:  []Example{{"a2h skills list", ""}, {"a2h skills list --format text", ""}},
			ExitCodes: []int{ExitOK, ExitError},
			Output:    "[{dir, installed, up_to_date}]",
			Run: func(ctx *Context) (any, error) {
				svc, err := ctx.App.service()
				if err != nil {
					return nil, err
				}
				return svc.ListSkills()
			},
		},
	}
}

// updateChecksOff reports whether the new-version check must not run.
func (a *App) updateChecksOff() bool {
	return a.Getenv(NoUpdateCheckEnv) != "" && a.Getenv(NoUpdateCheckEnv) != "0" || a.Getenv(backgroundCheckEnv) != ""
}

// maybeCheckForUpdate starts the background check when it is due. It
// never waits on the network and never fails the command.
func (a *App) maybeCheckForUpdate(svc *app.Service) {
	if a.updateChecksOff() || svc == nil {
		return
	}
	if svc.UpdateCheckDue(time.Now()) {
		a.Bin.CheckInBackground(svc.Home)
	}
}

// withNotices adds a top-level "notices" list to a JSON object result.
type withNotices struct {
	v       any
	notices []app.Notice
}

// MarshalJSON writes the result with "notices" added as its last field.
func (w withNotices) MarshalJSON() ([]byte, error) {
	b, err := json.Marshal(w.v)
	if err != nil {
		return nil, err
	}
	b = bytes.TrimSpace(b)
	if len(b) < 2 || b[0] != '{' {
		return b, nil
	}
	n, err := json.Marshal(w.notices)
	if err != nil {
		return nil, err
	}
	out := append([]byte{}, b[:len(b)-1]...)
	if len(b) > 2 {
		out = append(out, ',')
	}
	out = append(out, `"notices":`...)
	out = append(out, n...)
	return append(out, '}'), nil
}

// noticeCommands carry notices (a newer a2h) in their JSON, and start the
// background check when it is due: the commands agents run all the time.
var noticeCommands = map[string]bool{"brief get": true, "draft check": true, "setup status": true}

// addNotices wraps result with the update notice when there is one to show.
func (a *App) addNotices(cmd *Command, result any, format string) any {
	if !noticeCommands[cmd.Name] || a.updateChecksOff() {
		return result
	}
	switch result.(type) {
	case Raw, *DryRun, nil:
		return result
	}
	svc, err := a.service()
	if err != nil {
		return result
	}
	a.maybeCheckForUpdate(svc)
	if format != "json" {
		return result
	}
	if n := svc.UpdateNotice(time.Now()); n != nil {
		return withNotices{v: result, notices: []app.Notice{*n}}
	}
	return result
}
