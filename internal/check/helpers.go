package check

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/port"
)

// intParam reads an integer param (YAML gives int, JSON gives float64).
func intParam(p map[string]any, name string) int {
	switch v := p[name].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

// stringsParam reads a list-of-strings param.
func stringsParam(p map[string]any, name string) []string {
	var out []string
	switch v := p[name].(type) {
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	case []string:
		out = append(out, v...)
	}
	return out
}

// runeOffset converts a byte offset in s to a rune offset.
func runeOffset(s string, byteOff int) int { return utf8.RuneCountInString(s[:byteOff]) }

// evidenceAt builds evidence for the byte range [start, end) of s.
func evidenceAt(s string, start, end int) port.Evidence {
	return port.Evidence{Snippet: s[start:end], Start: runeOffset(s, start), End: runeOffset(s, end)}
}

// findTerms finds every occurrence of each term (case-insensitive for
// Latin letters), in text order.
func findTerms(text string, terms []string) []port.Evidence {
	var out []port.Evidence
	for _, term := range terms {
		re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(term))
		for _, m := range re.FindAllStringIndex(text, -1) {
			out = append(out, evidenceAt(text, m[0], m[1]))
		}
	}
	sortEvidence(out)
	return out
}

func sortEvidence(ev []port.Evidence) {
	for i := 1; i < len(ev); i++ {
		for j := i; j > 0 && ev[j].Start < ev[j-1].Start; j-- {
			ev[j], ev[j-1] = ev[j-1], ev[j]
		}
	}
}

// quoteList renders terms as 「a」、「b」.
func quoteList(terms []string) string {
	q := make([]string, len(terms))
	for i, t := range terms {
		q[i] = "「" + t + "」"
	}
	return strings.Join(q, "、")
}

// uniqueSnippets lists distinct evidence snippets, in order.
func uniqueSnippets(ev []port.Evidence) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range ev {
		if !seen[e.Snippet] {
			seen[e.Snippet] = true
			out = append(out, e.Snippet)
		}
	}
	return out
}
