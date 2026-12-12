// Command a2h manages communication policy for agents. See README.md.
//
// This is the composition root: the only place that picks concrete
// adapters and hands them to the core.
package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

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
	os.Exit(cli.Main(os.Args[1:], sqlite.Factory{}, httpsfetch.Fetcher{}, runUI, uictl.Controller{}, releases, selfbin.Binary{}, skills.FS, transport))
}

func runUI(svc *app.Service, o cli.UIOptions, announce func(string, int) error) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	opts := httpapi.Options{Port: o.Port, Page: o.Page}
	if o.Background {
		opts.ControlSecret, opts.SessionFile, opts.IdleExit, opts.BusyIdleExit = o.ControlSecret, o.SessionFile, o.IdleExit, o.BusyIdleExit
	}
	return httpapi.ServeOptions(ctx, svc, web.Assets(), opts, func(url string, pid int) error {
		if err := announce(url, pid); err != nil {
			return err
		}
		if !o.NoOpen {
			openBrowser(url)
		}
		return nil
	})
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "Could not open the browser. Use the URL printed above.")
		return
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			fmt.Fprintln(os.Stderr, "Could not open the browser. Use the URL printed above.")
		}
	}()
}
