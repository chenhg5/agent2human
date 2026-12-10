package check

import (
	"fmt"
	"strings"

	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("max_lines", maxLines{}) }

// maxLines limits the number of non-blank lines.
type maxLines struct{}

func (maxLines) Name() string { return "max_lines" }

func (maxLines) Check(in port.CheckInput) port.CheckResult {
	limit := intParam(in.Params, "value")
	count, off := 0, 0
	var first *port.Evidence
	for _, line := range strings.SplitAfter(in.Text, "\n") {
		start := off
		off += len(line)
		if strings.TrimSpace(line) == "" {
			continue
		}
		count++
		if count == limit+1 {
			e := evidenceAt(in.Text, start, start+len(strings.TrimRight(line, "\r\n")))
			first = &e
		}
	}
	if count <= limit {
		return port.CheckResult{Pass: true}
	}
	first.Note = fmt.Sprintf("%d lines, limit %d; first extra line shown", count, limit)
	return port.CheckResult{Evidence: []port.Evidence{*first},
		Suggestion: fmt.Sprintf("压缩到 %d 行：结论 + 影响 + 请求，现在 %d 行", limit, count)}
}
