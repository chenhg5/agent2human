package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Documentation is monolingual: English files contain no CJK characters,
// and Chinese files (*.zh-CN.md) contain no English sentences outside code,
// commands, links and product names.

func isCJK(r rune) bool {
	return r >= 0x3400 && r <= 0x9FFF || r >= 0x3000 && r <= 0x303F || r >= 0xFF00 && r <= 0xFFEF ||
		r >= 0x3040 && r <= 0x30FF || r >= 0xAC00 && r <= 0xD7AF
}

func docFiles(t *testing.T) (english, chinese []string) {
	t.Helper()
	root, _ := filepath.Abs("../..")
	var all []string
	for _, pattern := range []string{"*.md", "docs/*.md", "examples/*.md", "skills/*/*.md", "evals/*.md"} {
		m, _ := filepath.Glob(filepath.Join(root, pattern))
		all = append(all, m...)
	}
	for _, f := range all {
		rel, _ := filepath.Rel(root, f)
		switch {
		case strings.HasSuffix(f, ".zh-CN.md"):
			chinese = append(chinese, rel)
		case rel == "AGENTS.md":
			// Developer notes; they quote Chinese test data on purpose.
		case rel == "CHANGELOG.md":
			// Bilingual by design; checked section by section in TestChangelogLanguages.
		default:
			english = append(english, rel)
		}
	}
	if len(english) < 5 || len(chinese) < 3 {
		t.Fatalf("found %d English and %d Chinese docs; is the test running from internal/archtest?", len(english), len(chinese))
	}
	return english, chinese
}

func read(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../..", rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEnglishDocsHaveNoCJK(t *testing.T) {
	english, _ := docFiles(t)
	for _, f := range english {
		for i, line := range strings.Split(read(t, f), "\n") {
			for _, r := range line {
				if isCJK(r) {
					t.Errorf("%s:%d contains CJK %q: %s", f, i+1, r, line)
					break
				}
			}
		}
	}
}

var (
	fenceRE   = regexp.MustCompile("(?s)```.*?```")
	inlineRE  = regexp.MustCompile("`[^`]*`")
	linkRE    = regexp.MustCompile(`\]\([^)]*\)|https?://\S+`)
	htmlRE    = regexp.MustCompile(`<[^>]+>`)
	sentRE    = regexp.MustCompile(`[A-Za-z][A-Za-z'-]*(?:[ ,]+[A-Za-z][A-Za-z'-]*){4,}`)
	allowedRE = regexp.MustCompile(`^(Claude Code|Codex)$`)
)

// chineseProse returns the English sentences found in Chinese prose.
func chineseProse(text string) []string {
	text = fenceRE.ReplaceAllString(text, "")
	var out []string
	for _, line := range strings.Split(text, "\n") {
		prose := htmlRE.ReplaceAllString(linkRE.ReplaceAllString(inlineRE.ReplaceAllString(line, " "), " "), " ")
		for _, m := range sentRE.FindAllString(prose, -1) {
			if !allowedRE.MatchString(m) {
				out = append(out, m)
			}
		}
	}
	return out
}

// CHANGELOG.md is bilingual: every "## vX" section has English notes, then
// a "**中文**" line, then the same notes in Chinese. The English part (and
// the preamble, apart from inline code) has no CJK; the Chinese part has
// no English sentences.
func TestChangelogLanguages(t *testing.T) {
	text := read(t, "CHANGELOG.md")
	parts := strings.Split(text, "\n## ")
	hasCJK := func(s string) bool {
		for _, r := range inlineRE.ReplaceAllString(s, " ") {
			if isCJK(r) {
				return true
			}
		}
		return false
	}
	if hasCJK(parts[0]) {
		t.Errorf("CHANGELOG.md preamble contains CJK outside inline code")
	}
	if len(parts) < 2 {
		t.Fatal("CHANGELOG.md has no version sections")
	}
	for _, sec := range parts[1:] {
		title, _, _ := strings.Cut(sec, "\n")
		en, zh, ok := strings.Cut(sec, "\n**中文**\n")
		if !ok {
			t.Errorf("CHANGELOG.md %s: missing the **中文** line between the English and Chinese notes", title)
			continue
		}
		if hasCJK(en) {
			t.Errorf("CHANGELOG.md %s: English notes contain CJK", title)
		}
		if !hasCJK(zh) {
			t.Errorf("CHANGELOG.md %s: Chinese notes are missing", title)
		}
		for _, m := range chineseProse(zh) {
			t.Errorf("CHANGELOG.md %s: English sentence in the Chinese notes: %q", title, m)
		}
	}
}

// Chinese docs may use code, commands, links and product names in English,
// but no English sentence (five or more English words in a row) in prose.
func TestChineseDocsHaveNoEnglishSentences(t *testing.T) {
	_, chinese := docFiles(t)
	for _, f := range chinese {
		text := fenceRE.ReplaceAllString(read(t, f), "")
		for _, line := range strings.Split(text, "\n") {
			prose := htmlRE.ReplaceAllString(linkRE.ReplaceAllString(inlineRE.ReplaceAllString(line, " "), " "), " ")
			for _, m := range sentRE.FindAllString(prose, -1) {
				if !allowedRE.MatchString(m) {
					t.Errorf("%s: English sentence in Chinese doc: %q (line: %s)", f, m, strings.TrimSpace(line))
				}
			}
		}
	}
}
