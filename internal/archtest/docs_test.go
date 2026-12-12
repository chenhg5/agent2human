package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Documentation is monolingual apart from the README language switchers and
// translated READMEs. Chinese files (*.zh-CN.md) contain no English sentences
// outside code, commands, links and product names.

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
		case rel == "README.zh-TW.md" || rel == "README.ja.md" || rel == "README.es.md" || rel == "README.pt-BR.md":
			// Translations are checked for links and structure separately.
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
			if f == "README.md" && strings.HasPrefix(line, `<p align="center">English · <a href="README.zh-CN.md">`) {
				continue // the language switcher intentionally names other languages
			}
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

func TestReadmeTranslations(t *testing.T) {
	languages := []struct{ file, label, installFile, installLabel, installHeading, draftHeading string }{
		{"README.md", "English", "INSTALL.md", "Install", "Install", "A draft a2h blocks"},
		{"README.zh-CN.md", "简体中文", "INSTALL.zh-CN.md", "安装指南", "安装", "一条被 a2h 拦截的草稿"},
		{"README.zh-TW.md", "繁體中文", "INSTALL.md", "安裝指南", "安裝", "a2h 擋下的一份草稿"},
		{"README.ja.md", "日本語", "INSTALL.md", "インストール", "インストール", "a2h が止める下書き"},
		{"README.es.md", "Español", "INSTALL.md", "Instalación", "Instalación", "Un borrador que a2h bloquea"},
		{"README.pt-BR.md", "Português (BR)", "INSTALL.md", "Instalação", "Instalação", "Um rascunho que o a2h bloqueia"},
	}
	const agentInstallURL = "https://raw.githubusercontent.com/chenhg5/agent2human/main/INSTALL.md"
	englishBlocks := fenceRE.FindAllString(read(t, "README.md"), -1)
	markdownLinks := regexp.MustCompile(`!?\[[^]]*\]\(([^)]+)\)`)
	htmlLinks := regexp.MustCompile(`(?:href|src)="([^"]+)"`)
	images := regexp.MustCompile(`!\[[^]]*\]\(([^)]+)\)`)
	englishImages := images.FindAllStringSubmatch(read(t, "README.md"), -1)
	commandRows := func(body string) []string {
		var commands []string
		for _, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(line, "| `a2h") {
				command, _, _ := strings.Cut(line[2:], " | ")
				commands = append(commands, command)
			}
		}
		return commands
	}
	englishCommands := commandRows(read(t, "README.md"))
	for i, language := range languages {
		body := read(t, language.file)
		if !strings.HasPrefix(body, `<h1 align="center">agent2human</h1>`) {
			t.Errorf("%s: heading must be first", language.file)
		}
		var switcher []string
		for j, item := range languages {
			if i == j {
				switcher = append(switcher, item.label)
			} else {
				switcher = append(switcher, `<a href="`+item.file+`">`+item.label+`</a>`)
			}
		}
		switcher = append(switcher, `<a href="`+language.installFile+`">`+language.installLabel+`</a>`)
		want := `<p align="center">` + strings.Join(switcher, " · ") + `</p>`
		if !strings.Contains(body, "</p>\n"+want+"\n") || strings.Count(body, want) != 1 {
			t.Errorf("%s: language switcher under badges differs", language.file)
		}
		screenshot := strings.Index(body, "![")
		install := strings.Index(body, "\n## "+language.installHeading+"\n")
		draft := strings.Index(body, "\n## "+language.draftHeading+"\n")
		if screenshot < 0 || install <= screenshot || draft <= install || !strings.Contains(body, agentInstallURL) || !strings.Contains(body, "```sh\nnpx skills add chenhg5/agent2human\n```") {
			t.Errorf("%s: install section is missing or out of order", language.file)
		}
		if i >= 2 {
			for _, prefix := range []string{"\n## ", "\n### "} {
				if strings.Count(body, prefix) != strings.Count(read(t, "README.md"), prefix) {
					t.Errorf("%s: heading structure differs from English", language.file)
				}
			}
			commands := commandRows(body)
			if len(commands) != len(englishCommands) {
				t.Errorf("%s: command table length differs from English", language.file)
			} else {
				for j := range commands {
					if commands[j] != englishCommands[j] {
						t.Errorf("%s: command table row %d differs from English", language.file, j+1)
					}
				}
			}
			blocks := fenceRE.FindAllString(body, -1)
			if len(blocks) != len(englishBlocks) {
				t.Errorf("%s: got %d code blocks, want %d", language.file, len(blocks), len(englishBlocks))
			} else {
				for j := range blocks {
					if strings.Contains(englishBlocks[j], agentInstallURL) {
						if !strings.HasPrefix(blocks[j], "```text\n") || !strings.Contains(blocks[j], agentInstallURL) {
							t.Errorf("%s: agent install prompt %d differs", language.file, j+1)
						}
						continue // the agent prompt is translated, but its URL stays the same
					}
					if blocks[j] != englishBlocks[j] {
						t.Errorf("%s: code block %d differs from English", language.file, j+1)
					}
				}
			}
			gotImages := images.FindAllStringSubmatch(body, -1)
			if len(gotImages) != len(englishImages) {
				t.Errorf("%s: screenshot count differs from English", language.file)
			} else {
				for j := range gotImages {
					if gotImages[j][1] != englishImages[j][1] {
						t.Errorf("%s: screenshot %d differs from English", language.file, j+1)
					}
				}
			}
		}
		for _, pattern := range []*regexp.Regexp{markdownLinks, htmlLinks} {
			for _, match := range pattern.FindAllStringSubmatch(body, -1) {
				path, _, _ := strings.Cut(match[1], "#")
				if path == "" || strings.HasPrefix(path, "https://") || strings.HasPrefix(path, "http://") {
					continue
				}
				if _, err := os.Stat(filepath.Join("../..", path)); err != nil {
					t.Errorf("%s: link %q does not resolve: %v", language.file, match[1], err)
				}
			}
		}
	}
}
