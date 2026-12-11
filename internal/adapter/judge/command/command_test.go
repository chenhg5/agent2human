package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/port"
	"github.com/chenhg5/agent2human/internal/port/judgetest"
)

// A fake judge command: a shell script that checks its input, records each
// run in a file and answers from another.
func TestContract(t *testing.T) {
	judgetest.Run(t, Judge{}, func(t *testing.T, b judgetest.Behaviour) (port.JudgeConfig, func() int) {
		dir := t.TempDir()
		reply, _ := json.Marshal(map[string]any{"answers": b.Answers})
		os.WriteFile(filepath.Join(dir, "reply.json"), reply, 0o600)
		script := "#!/bin/sh\ninput=$(cat)\ncase \"$input\" in *'\"questions\"'*) ;; *) echo 'no questions' >&2; exit 3;; esac\necho run >> '" + dir + "/calls'\n"
		switch {
		case b.Slow:
			script += "exec sleep 1\n"
		case b.Fail:
			script += "echo \"upstream refused key $A2H_JUDGE_KEY\" >&2; exit 1\n"
		default:
			script += "cat '" + dir + "/reply.json'\n"
		}
		path := filepath.Join(dir, "judge.sh")
		os.WriteFile(path, []byte(script), 0o700)
		calls := func() int {
			b, _ := os.ReadFile(filepath.Join(dir, "calls"))
			return strings.Count(string(b), "run")
		}
		return port.JudgeConfig{Type: "command", Command: []string{path}, APIKey: judgetest.Key}, calls
	})
}
