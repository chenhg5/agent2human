// Command a2h manages communication policy for agents. See README.md.
//
// This is the composition root: the only place that picks concrete
// adapters and hands them to the core.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/chenhg5/agent2human/internal/adapter/fetch/httpsfetch"
	"github.com/chenhg5/agent2human/internal/adapter/httpapi"
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/command"  // judge type command
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/decision" // judge type decision
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/llm"      // judge type llm
	_ "github.com/chenhg5/agent2human/internal/adapter/judge/typesafe" // decision provider typesafe
	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/cli"
	"github.com/chenhg5/agent2human/internal/web"
)

func main() { os.Exit(cli.Main(os.Args[1:], sqlite.Factory{}, httpsfetch.Fetcher{}, runUI)) }

func runUI(svc *app.Service, port int, noOpen bool, page string, announce func(string, int) error) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return httpapi.Serve(ctx, svc, web.Assets(), port, page, func(url string, pid int) error {
		if err := announce(url, pid); err != nil {
			return err
		}
		if !noOpen {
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
