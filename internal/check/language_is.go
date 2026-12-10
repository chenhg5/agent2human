package check

import (
	"unicode"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("language_is", languageIs{}) }

// languageIs checks the message language by the share of CJK characters
// among CJK characters plus Latin words (a heuristic): at least 70% → zh,
// at most 30% → en, otherwise mixed. Mixed passes neither zh nor en.
type languageIs struct{}

func (languageIs) Name() string { return "language_is" }

// DetectLanguage returns zh, en, mixed or "" (no letters) and the CJK share.
func DetectLanguage(s string) (string, float64) {
	cjk, words := 0, 0
	inWord := false
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			cjk++
			inWord = false
		case r < 0x250 && unicode.IsLetter(r):
			if !inWord {
				words++
			}
			inWord = true
		default:
			inWord = false
		}
	}
	if cjk+words == 0 {
		return "", 0
	}
	share := float64(cjk) / float64(cjk+words)
	switch {
	case share >= 0.7:
		return "zh", share
	case share <= 0.3:
		return "en", share
	}
	return "mixed", share
}

func (languageIs) Check(in port.CheckInput) port.CheckResult {
	want, _ := in.Params["value"].(string)
	got, share := DetectLanguage(in.Text)
	if got == want || got == "" {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{
		Evidence:   []port.Evidence{{Note: domain.Msg("language.note", domain.Msg("language."+got), share*100, domain.Msg("language."+want))}},
		Suggestion: domain.Msg("language.suggest", domain.Msg("language."+want)),
	}
}
