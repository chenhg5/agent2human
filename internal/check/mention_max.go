package check

import (
	"regexp"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("mention_max", mentionMax{}) }

// mentionMax limits @mentions. An @ right after an ASCII letter, digit or
// one of _.+- is part of an email address, not a mention; after CJK text it
// is a mention (Chinese has no spaces before @).
type mentionMax struct{}

func (mentionMax) Name() string { return "mention_max" }

var mentionRE = regexp.MustCompile(`(^|[^A-Za-z0-9_.+\-])(@[\p{L}\p{N}_.\-]+)`)

func (mentionMax) Check(in port.CheckInput) port.CheckResult {
	limit := intParam(in.Params, "value")
	var ev []port.Evidence
	for _, m := range mentionRE.FindAllStringSubmatchIndex(in.Text, -1) {
		ev = append(ev, evidenceAt(in.Text, m[4], m[5]))
	}
	if len(ev) <= limit {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{Evidence: ev,
		Suggestion: domain.Msg("mention.suggest", limit, len(ev))}
}
