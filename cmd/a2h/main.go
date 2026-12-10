// Command a2h manages communication policy for agents. See README.md.
//
// This is the composition root: the only place that picks concrete
// adapters and hands them to the core.
package main

import (
	"os"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/cli"
)

func main() { os.Exit(cli.Main(os.Args[1:], sqlite.Factory{})) }
