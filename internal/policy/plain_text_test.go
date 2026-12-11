package policy

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/domain"
)

// Internal words and field paths must not reach text a person reads in
// the workbench (rule texts, names, descriptions, templates, examples).
var (
	internalWordRE = regexp.MustCompile(`(?i)\b(brief|briefs|disclosure|clearance|knobs?|gate|judge|judged|scenarios?|enforcement|rubric)\b`)
	fieldPathRE    = regexp.MustCompile(`\b[a-z_]+\.[a-z_]+\b`)
)

// PlainTextProblems lists texts in p that contain internal words or field
// paths, as "where: text".
func plainTextProblems(p *domain.Policy) []string {
	var out []string
	check := func(where, text string) {
		if text == "" {
			return
		}
		if m := internalWordRE.FindString(text); m != "" {
			out = append(out, fmt.Sprintf("%s: %q has %q", where, text, m))
		}
		if m := fieldPathRE.FindString(text); m != "" {
			out = append(out, fmt.Sprintf("%s: %q has the field path %q", where, text, m))
		}
	}
	for _, r := range p.Roles {
		check("roles["+r.ID+"].name", r.Name)
		check("roles["+r.ID+"].description", r.Description)
	}
	for _, s := range p.Scenarios {
		check("scenarios["+s.ID+"].name", s.Name)
		check("scenarios["+s.ID+"].description", s.Description)
		for _, t := range s.Template {
			check("scenarios["+s.ID+"].template", t)
		}
	}
	for _, c := range p.Channels {
		check("channels["+c.ID+"].name", c.Name)
		check("channels["+c.ID+"].description", c.Description)
	}
	for tag, l := range p.Locales {
		if l != nil {
			check("locales."+tag+".description", l.Description)
		}
	}
	for lvl, l := range p.Familiarity {
		if l != nil {
			check("familiarity."+lvl+".description", l.Description)
		}
	}
	for _, s := range p.Sensitivity {
		check("sensitivity["+s.ID+"].name", s.Name)
		check("sensitivity["+s.ID+"].description", s.Description)
	}
	for _, a := range p.Attributes {
		check("attributes["+a.Name+"].description", a.Description)
	}
	for _, t := range p.Tags {
		check("tags["+t.Name+"].description", t.Description)
	}
	for _, r := range p.Rules {
		check("rules["+r.ID+"].statement", r.Statement)
		check("rules["+r.ID+"].why", r.Why)
		if r.Examples != nil {
			for _, e := range append(append([]string{}, r.Examples.Good...), r.Examples.Bad...) {
				check("rules["+r.ID+"].examples", e)
			}
		}
	}
	return out
}

func TestDefaultPacksSpeakPlainly(t *testing.T) {
	for _, lang := range DefaultLanguages {
		pack, err := Parse(DefaultPackFor(lang))
		if err != nil {
			t.Fatal(err)
		}
		if ps := plainTextProblems(pack.Policy); len(ps) > 0 {
			t.Errorf("default pack %s:\n%s", lang, strings.Join(ps, "\n"))
		}
	}
}
