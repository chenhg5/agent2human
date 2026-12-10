package check

import (
	"fmt"

	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("max_chars", maxChars{}) }

// maxChars limits the number of characters (runes), not counting line breaks.
type maxChars struct{}

func (maxChars) Name() string { return "max_chars" }

func (maxChars) Check(in port.CheckInput) port.CheckResult {
	limit := intParam(in.Params, "value")
	count, cut := 0, -1
	for i, r := range in.Text {
		if r == '\n' || r == '\r' {
			continue
		}
		count++
		if count == limit+1 {
			cut = i
		}
	}
	if count <= limit {
		return port.CheckResult{Pass: true}
	}
	ev := evidenceAt(in.Text, cut, len(in.Text))
	if r := []rune(ev.Snippet); len(r) > 20 {
		ev.Snippet = string(r[:20]) + "…"
	}
	ev.Note = fmt.Sprintf("%d characters, limit %d", count, limit)
	return port.CheckResult{Evidence: []port.Evidence{ev},
		Suggestion: fmt.Sprintf("压缩到 %d 字以内（现在 %d 字）：保留结论和请求，细节放到文档里给链接", limit, count)}
}
