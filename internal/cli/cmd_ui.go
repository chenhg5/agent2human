package cli

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/port"
)

// UIOptions say how to run the workbench: in the foreground (a2h ui) or as
// the background workbench a2h ui ensure starts.
type UIOptions struct {
	Remote *port.RemoteStatus
	Port   int
	NoOpen bool
	Page   string // workbench page to open ("" or one of app.UIPages)
	// Background: control endpoints with ControlSecret, sessions kept in
	// SessionFile, exit after IdleExit without requests (BusyIdleExit while
	// drafts or people wait for the user).
	Background             bool
	ControlSecret          string
	SessionFile            string
	IdleExit, BusyIdleExit time.Duration
}

// UIRunner starts the local UI. announce writes its startup information
// before the runner waits for shutdown.
type UIRunner func(service *app.Service, opts UIOptions, announce func(url string, pid int) error) error

// Background workbench defaults: it exits after an hour without requests,
// or after a day while drafts or people wait for the user.
const (
	DefaultIdleExit     = 60 * time.Minute
	DefaultBusyIdleExit = 24 * time.Hour
)

func pageHelp() string { return strings.Join(app.UIPages, ", ") }

func checkPage(page string) error {
	if page == "" {
		return nil
	}
	if _, ok := app.UIFragment(page); !ok {
		return usageError("invalid_page", "use --page "+strings.Join(app.UIPages, "|"), "unknown page %q", page)
	}
	return nil
}

func uiCommand() *Command {
	return &Command{
		Name: "ui", Summary: "Run the local a2h web interface in this terminal (agents: use a2h ui ensure)",
		Examples: []Example{
			{"a2h ui", "open the UI on a random loopback port"},
			{"a2h ui --no-open --port 8080", "print the one-time URL without opening a browser"},
			{"a2h ui --open --page setup", "straight to the setup review page"},
		},
		Flags: []Flag{
			{Name: "no-open", Type: FlagBool, Default: false, Description: "Print the URL without opening a browser"},
			{Name: "port", Type: FlagInt, Default: 0, Description: "Loopback port, 0 to choose a free port"},
			{Name: "open", Type: FlagBool, Default: false, Description: "Open the browser (the default; for symmetry with --no-open)"},
			{Name: "page", Type: FlagString, Description: "Page to open: " + pageHelp()},
			{Name: "background", Type: FlagBool, Default: false, Description: "Run as the background workbench (started by a2h ui ensure; needs " + "A2H_UI_CONTROL)"},
			{Name: "idle-exit", Type: FlagString, Description: "Background: exit after this long without requests (default 60m; a day while work waits for the user)"},
		},
		ExitCodes: []int{ExitOK, ExitUsage, ExitError},
		Output:    "{url, pid} on startup; serves until interrupted",
		Run: func(ctx *Context) (any, error) {
			port := ctx.Int("port")
			if port < 0 || port > 65535 {
				return nil, usageError("invalid_port", "pass --port 0 or a free port from 1 to 65535", "port must be between 0 and 65535")
			}
			page := ctx.String("page")
			if err := checkPage(page); err != nil {
				return nil, err
			}
			if ctx.Bool("open") && ctx.Bool("no-open") {
				return nil, usageError("conflicting_flags", "pass --open or --no-open, not both", "--open and --no-open both given")
			}
			opts := UIOptions{Port: port, NoOpen: ctx.Bool("no-open"), Page: page}
			if ctx.Bool("background") {
				secret := ""
				if ctx.App.Getenv != nil {
					secret = ctx.App.Getenv("A2H_UI_CONTROL")
				}
				if secret == "" {
					return nil, usageError("missing_control", "start the background workbench with a2h ui ensure", "--background needs A2H_UI_CONTROL")
				}
				idle := DefaultIdleExit
				if v := ctx.String("idle-exit"); v != "" {
					d, err := time.ParseDuration(v)
					if err != nil || d <= 0 {
						return nil, usageError("invalid_flag_value", "pass a duration such as --idle-exit 60m", "--idle-exit is not a duration")
					}
					idle = d
				}
				home, err := ctx.App.Home()
				if err != nil {
					return nil, err
				}
				busy := DefaultBusyIdleExit
				if busy < idle {
					busy = idle
				}
				opts = UIOptions{Port: port, NoOpen: true, Background: true, ControlSecret: secret,
					SessionFile: home + "/ui_sessions.json", IdleExit: idle, BusyIdleExit: busy}
			}
			return runUI(ctx, opts)
		},
	}
}

// runUI starts the UI and writes {url, pid} when it is up.
func runUI(ctx *Context, opts UIOptions) (any, error) {
	if opts.Port < 0 || opts.Port > 65535 {
		return nil, usageError("invalid_port", "pass --port 0 or a free port from 1 to 65535", "port must be between 0 and 65535")
	}
	if r := ctx.App.Remote; r != nil && r.Configured() {
		status, err := r.Status(context.Background())
		if err != nil {
			return nil, err
		}
		if !status.WorkbenchRules {
			return nil, &Error{Code: "remote_workbench_unavailable", Message: "the hub does not support the remote rules workbench / 服务端不支持远程规矩工作台", Suggestion: "upgrade a2h on the hub / 请升级服务端 a2h", Exit: ExitUsage}
		}
		opts.Remote = &status
	}
	svc, err := ctx.App.service()
	if err != nil {
		return nil, err
	}
	if ctx.App.UI == nil {
		return nil, &Error{Code: "ui_unavailable", Message: "the UI runtime is unavailable", Suggestion: "use the a2h executable", Exit: ExitError}
	}
	err = ctx.App.UI(svc, opts, func(url string, pid int) error {
		if ctx.App.resolveFormat(ctx.Flags) == "text" {
			return ctx.App.write(Raw(url+"\n"), "text")
		}
		return ctx.App.write(struct {
			URL string `json:"url"`
			PID int    `json:"pid"`
		}{url, pid}, "json")
	})
	if err != nil {
		return nil, Internal(err, "check that the port is free and stdout is writable")
	}
	return Raw(nil), nil // the startup callback already wrote the result
}

func uiControl(ctx *Context) (string, error) {
	if ctx.App.UICtl == nil {
		return "", &Error{Code: "ui_unavailable", Message: "the background workbench is unavailable", Suggestion: "use the a2h executable", Exit: ExitError}
	}
	return ctx.App.Home()
}

func uiControlCommands() []*Command {
	info := "{running, url, login_url, pid, port, started, started_at, last_request, waiting}"
	return []*Command{
		{
			Name: "ui ensure", Summary: "Start or reuse the workbench; optionally open its sign-in page locally",
			Examples: []Example{
				{"a2h ui ensure --open --page setup", "open setup in the local browser without printing a sign-in token"},
				{"a2h ui ensure --page approval/ap_0003", "get a link for a user on another machine"},
			},
			Flags: []Flag{
				{Name: "page", Type: FlagString, Description: "Page the link opens: " + pageHelp()},
				{Name: "open", Type: FlagBool, Description: "Open the sign-in page in this machine's browser / 在本机浏览器打开登录页面"},
			},
			ExitCodes: []int{ExitOK, ExitUsage, ExitError},
			Output:    info + "; --open success: {opened:true,page,url}; open failure: {opened:false,page,url,login_url,open_error}",
			Run: func(ctx *Context) (any, error) {
				page := ctx.String("page")
				if err := checkPage(page); err != nil {
					return nil, err
				}
				home, err := uiControl(ctx)
				if err != nil {
					return nil, err
				}
				v, err := ctx.App.UICtl.Ensure(home, page)
				if err != nil {
					return nil, Internal(err, "see ui.log in A2H_HOME, or run a2h ui in a terminal")
				}
				if ctx.Bool("open") {
					return openUIEnsure(ctx.App.OpenURL, page, v), nil
				}
				if ctx.App.resolveFormat(ctx.Flags) == "text" {
					return Raw(v.LoginURL + "\n"), nil
				}
				return v, nil
			},
		},
		{
			Name: "ui status", Summary: "Whether the background workbench runs, on which port, and when it was last used",
			Examples:  []Example{{"a2h ui status", ""}, {"a2h ui status --format text", ""}},
			ExitCodes: []int{ExitOK, ExitError}, Output: info,
			Run: func(ctx *Context) (any, error) {
				home, err := uiControl(ctx)
				if err != nil {
					return nil, err
				}
				v, err := ctx.App.UICtl.Status(home)
				if err != nil {
					return nil, Internal(err, "")
				}
				return v, nil
			},
		},
		{
			Name: "ui stop", Summary: "Stop the background workbench",
			Examples:  []Example{{"a2h ui stop", ""}, {"a2h ui stop --format text", ""}},
			ExitCodes: []int{ExitOK, ExitError}, Output: "{running: false, port, pid}",
			Run: func(ctx *Context) (any, error) {
				home, err := uiControl(ctx)
				if err != nil {
					return nil, err
				}
				v, err := ctx.App.UICtl.Stop(home)
				if err != nil {
					return nil, Internal(err, "")
				}
				return v, nil
			},
		},
	}
}

func openUIEnsure(openURL func(string) error, page string, info *port.UIInfo) any {
	// The control endpoint's URL is meant to be public. Strip any query as a
	// second guard against ever returning the sign-in token on success.
	publicURL := ""
	if u, err := url.Parse(info.URL); err == nil {
		u.User, u.RawQuery, u.ForceQuery = nil, "", false
		publicURL = u.String()
	}
	if openURL != nil && info.LoginURL != "" && openURL(info.LoginURL) == nil {
		return struct {
			Opened bool   `json:"opened"`
			Page   string `json:"page"`
			URL    string `json:"url"`
		}{true, page, publicURL}
	}
	return struct {
		*port.UIInfo
		Opened    bool   `json:"opened"`
		Page      string `json:"page"`
		OpenError string `json:"open_error"`
	}{info, false, page, "Could not open the local browser / 无法打开本机浏览器"}
}
