// Command a2h manages communication policy for agents. See README.md.
//
// This is the composition root: the only place that picks concrete
// adapters and hands them to the core.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/chenhg5/agent2human/internal/adapter/fetch/httpsfetch"
	"github.com/chenhg5/agent2human/internal/adapter/httpapi"
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/command"  // judge type command
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/decision" // judge type decision
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/llm"      // judge type llm
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/typesafe" // decision provider typesafe
	"github.com/chenhg5/agent2human/internal/adapter/remote"
	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/adapter/uictl"
	"github.com/chenhg5/agent2human/internal/adapter/update/github"
	"github.com/chenhg5/agent2human/internal/adapter/update/selfbin"
	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/cli"
	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/web"
	"github.com/chenhg5/agent2human/skills"
)

func main() {
	releases := github.Releases{Base: os.Getenv("A2H_UPDATE_URL")}
	home := os.Getenv("A2H_HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(h, ".a2h")
		}
	}
	exe, _ := os.Executable()
	transport := &remote.Manager{Home: home, Version: cli.BuildVersion()}
	transport.Execute = func(ctx context.Context, args []string, stdin []byte) port.RemoteResult {
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Env = append(os.Environ(), "A2H_HOME="+home, "A2H_REMOTE_SERVER_CHILD=1", "A2H_NO_UPDATE_CHECK=1")
		cmd.Stdin = bytes.NewReader(stdin)
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		err := cmd.Run()
		code := 0
		if err != nil {
			if e, ok := err.(*exec.ExitError); ok {
				code = e.ExitCode()
			} else {
				code = 1
				errOut.WriteString(err.Error())
			}
		}
		return port.RemoteResult{Stdout: out.Bytes(), Stderr: errOut.Bytes(), Exit: code}
	}
	hub := &app.Service{Home: home, Stores: sqlite.Factory{}, Version: transport.Version, Fetch: httpsfetch.Fetcher{}, Getenv: os.Getenv}
	transport.Workbench = serveRemoteRules(httpapi.RemoteRules(hub, web.Assets()))
	ui := func(svc *app.Service, opts cli.UIOptions, announce func(string, int) error) error {
		return runUI(svc, opts, transport, announce)
	}
	os.Exit(cli.Main(os.Args[1:], sqlite.Factory{}, httpsfetch.Fetcher{}, ui, openBrowser, uictl.Controller{}, releases, selfbin.Binary{}, skills.FS, transport))
}

func runUI(svc *app.Service, o cli.UIOptions, transport *remote.Manager, announce func(string, int) error) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	opts := httpapi.Options{Port: o.Port, Page: o.Page}
	if o.Remote != nil {
		opts.RemoteURL = o.Remote.URL
		opts.RemoteRules = forwardRemoteRules(transport, *o.Remote)
	}
	if o.Background {
		opts.ControlSecret, opts.SessionFile, opts.IdleExit, opts.BusyIdleExit = o.ControlSecret, o.SessionFile, o.IdleExit, o.BusyIdleExit
	}
	return httpapi.ServeOptions(ctx, svc, web.Assets(), opts, func(url string, pid int) error {
		if err := announce(url, pid); err != nil {
			return err
		}
		if !o.NoOpen {
			if err := openBrowser(url); err != nil {
				fmt.Fprintln(os.Stderr, "Could not open the browser. Use the URL printed above. / 无法打开浏览器，请使用上方链接。")
			}
		}
		return nil
	})
}

func browserLauncher(goos string, wsl bool) string {
	switch {
	case goos == "darwin":
		return "open"
	case goos == "windows" || wsl:
		return "rundll32.exe"
	default:
		return "xdg-open"
	}
}

func isWSL() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if os.Getenv("WSL_INTEROP") != "" || os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	release, err := os.ReadFile("/proc/sys/kernel/osrelease")
	return err == nil && isWSLRelease(string(release))
}

func isWSLRelease(release string) bool {
	release = strings.ToLower(release)
	return strings.Contains(release, "microsoft") || strings.Contains(release, "wsl")
}

func openBrowser(url string) error {
	if os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
		return errors.New("remote shell has no local browser")
	}
	wsl := isWSL()
	if runtime.GOOS == "linux" && !wsl && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return errors.New("no graphical session")
	}
	launcher := browserLauncher(runtime.GOOS, wsl)
	if wsl {
		if _, err := exec.LookPath(launcher); err != nil {
			// WSL shells may omit the Windows PATH even while interop is enabled.
			launcher = "/mnt/c/Windows/System32/rundll32.exe"
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if launcher == "rundll32.exe" {
		cmd = exec.CommandContext(ctx, launcher, "url.dll,FileProtocolHandler", url)
	} else {
		cmd = exec.CommandContext(ctx, launcher, url)
	}
	return cmd.Run()
}
