package check

import (
	"regexp"
	"unicode"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("contact_names", contactNames{}) }

// contactNames fails when a draft names someone from the address book: a
// contact's name or alias (names, filled in by the brief). The default
// packs use it for public posts, where colleagues, customers and contacts
// must not be named. Latin names match as whole words, ignoring case.
type contactNames struct{}

func (contactNames) Name() string { return "contact_names" }

func (contactNames) Check(in port.CheckInput) port.CheckResult {
	var ev []port.Evidence
	for _, name := range stringsParam(in.Params, "names") {
		pattern := regexp.QuoteMeta(name)
		if latin(name) {
			pattern = `\b` + pattern + `\b`
		}
		re := regexp.MustCompile("(?i)" + pattern)
		for _, m := range re.FindAllStringIndex(in.Text, -1) {
			e := evidenceAt(in.Text, m[0], m[1])
			e.Note = domain.Msg("contact_names.note")
			ev = append(ev, e)
		}
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	sortEvidence(ev)
	return port.CheckResult{Evidence: dedupeEvidence(ev), Suggestion: domain.Msg("contact_names.suggest")}
}

// latin reports whether s has no Han characters (so word boundaries apply).
func latin(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return false
		}
	}
	return true
}
