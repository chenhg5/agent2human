package check

import (
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("question_max", questionMax{}) }

// questionMax limits the number of questions: runs of ? or ？ (with only
// spaces between) count as one question.
type questionMax struct{}

func (questionMax) Name() string { return "question_max" }

func (questionMax) Check(in port.CheckInput) port.CheckResult {
	limit := intParam(in.Params, "value")
	s := in.Text
	var ev []port.Evidence
	sentenceStart := 0
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "?"), strings.HasPrefix(s[i:], "？"):
			end := i
			for end < len(s) {
				switch {
				case s[end] == '?' || s[end] == ' ':
					end++
				case strings.HasPrefix(s[end:], "？"):
					end += len("？")
				default:
					goto done
				}
			}
		done:
			a, b := sentenceStart, end
			for a < b && (s[a] == ' ' || s[a] == '\t') {
				a++
			}
			for b > a && s[b-1] == ' ' {
				b--
			}
			ev = append(ev, evidenceAt(s, a, b))
			i, sentenceStart = end, end
		case strings.HasPrefix(s[i:], "\n"), strings.HasPrefix(s[i:], "。"), strings.HasPrefix(s[i:], "！"), strings.HasPrefix(s[i:], "!"), strings.HasPrefix(s[i:], "."):
			_, size := firstRune(s[i:])
			i += size
			sentenceStart = i
		default:
			_, size := firstRune(s[i:])
			i += size
		}
	}
	if len(ev) <= limit {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{Evidence: ev,
		Suggestion: domain.Msg("question.suggest", limit, len(ev))}
}

func firstRune(s string) (rune, int) {
	for _, r := range s {
		return r, len(string(r))
	}
	return 0, 1
}
