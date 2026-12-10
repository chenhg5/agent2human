package check

import (
	"regexp"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("regex_forbid", regexForbid{}) }

// regexForbid fails on any match of the listed patterns (Go RE2 syntax;
// invalid patterns are rejected by policy apply).
type regexForbid struct{}

func (regexForbid) Name() string { return "regex_forbid" }

func (regexForbid) Check(in port.CheckInput) port.CheckResult {
	var ev []port.Evidence
	for _, p := range stringsParam(in.Params, "patterns") {
		re, err := regexp.Compile(p)
		if err != nil {
			continue // rejected at apply time; never reached with a stored policy
		}
		for _, m := range re.FindAllStringIndex(in.Text, -1) {
			if m[0] < m[1] {
				ev = append(ev, evidenceAt(in.Text, m[0], m[1]))
			}
		}
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	sortEvidence(ev)
	return port.CheckResult{Evidence: ev, Suggestion: domain.Msg("terms.suggest", uniqueSnippets(ev))}
}
