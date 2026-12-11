// Package command is the judge type command: an external program gets the
// uniform judge request as JSON on stdin and writes the uniform answers
// ({"answers": [...]}) to stdout. Private models and gateways connect this
// way without a2h knowing them.
package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/chenhg5/agent2human/internal/judge"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { judge.Types.Register("command", Judge{}) }

// Judge runs the configured command once.
type Judge struct{}

// Judge writes req to the command's stdin and reads its answers. The key,
// when configured, is passed in the environment as A2H_JUDGE_KEY.
func (Judge) Judge(ctx context.Context, cfg port.JudgeConfig, req port.JudgeRequest) ([]port.JudgeAnswer, error) {
	if len(cfg.Command) == 0 {
		return nil, errors.New("a command judge needs --command")
	}
	in, _ := json.Marshal(req)
	cmd := exec.CommandContext(ctx, cfg.Command[0], cfg.Command[1:]...)
	cmd.Stdin = bytes.NewReader(in)
	cmd.WaitDelay = 0
	if cfg.APIKey != "" {
		cmd.Env = append(os.Environ(), "A2H_JUDGE_KEY="+cfg.APIKey)
	}
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := cmd.Run()
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return nil, errors.New("the judge command did not answer in time")
	case err != nil:
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 200 {
			msg = msg[:200]
		}
		if cfg.APIKey != "" {
			msg = strings.ReplaceAll(msg, cfg.APIKey, "***")
		}
		return nil, fmt.Errorf("the judge command failed (%v): %s", exitText(err), msg)
	}
	return judge.Parse(out.String())
}

func exitText(err error) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return fmt.Sprintf("exit %d", ee.ExitCode())
	}
	return "could not start"
}
