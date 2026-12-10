package cli

import "github.com/chenhg5/agent2human/internal/app"

// UIRunner starts the local UI. announce writes its startup information
// before the runner waits for shutdown. page ("" or e.g. "setup") is the
// workbench page to open.
type UIRunner func(service *app.Service, port int, noOpen bool, page string, announce func(url string, pid int) error) error

// uiPages are the pages ui --page can open.
var uiPages = []string{"setup"}

func uiCommand() *Command {
	return &Command{
		Name: "ui", Summary: "Run the local a2h web interface",
		Examples: []Example{
			{"a2h ui", "open the UI on a random loopback port"},
			{"a2h ui --no-open --port 8080", "print the one-time URL without opening a browser"},
			{"a2h ui --open --page setup", "straight to the setup review page"},
		},
		Flags: []Flag{
			{Name: "no-open", Type: FlagBool, Default: false, Description: "Print the URL without opening a browser"},
			{Name: "port", Type: FlagInt, Default: 0, Description: "Loopback port, 0 to choose a free port"},
			{Name: "open", Type: FlagBool, Default: false, Description: "Open the browser (the default; for symmetry with --no-open)"},
			{Name: "page", Type: FlagString, Description: "Page to open: setup"},
		},
		ExitCodes: []int{ExitOK, ExitUsage, ExitError},
		Output:    "{url, pid} on startup; serves until interrupted",
		Run: func(ctx *Context) (any, error) {
			port := ctx.Int("port")
			if port < 0 || port > 65535 {
				return nil, usageError("invalid_port", "pass --port 0 or a free port from 1 to 65535", "port must be between 0 and 65535")
			}
			page := ctx.String("page")
			if page != "" && !contains(uiPages, page) {
				return nil, usageError("invalid_page", "use --page setup", "unknown page %q", page)
			}
			if ctx.Bool("open") && ctx.Bool("no-open") {
				return nil, usageError("conflicting_flags", "pass --open or --no-open, not both", "--open and --no-open both given")
			}
			return runUI(ctx, port, ctx.Bool("no-open"), page)
		},
	}
}

// runUI starts the UI on port and writes {url, pid} when it is up.
func runUI(ctx *Context, port int, noOpen bool, page string) (any, error) {
	if port < 0 || port > 65535 {
		return nil, usageError("invalid_port", "pass --port 0 or a free port from 1 to 65535", "port must be between 0 and 65535")
	}
	svc, err := ctx.App.service()
	if err != nil {
		return nil, err
	}
	if ctx.App.UI == nil {
		return nil, &Error{Code: "ui_unavailable", Message: "the UI runtime is unavailable", Suggestion: "use the a2h executable", Exit: ExitError}
	}
	err = ctx.App.UI(svc, port, noOpen, page, func(url string, pid int) error {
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
