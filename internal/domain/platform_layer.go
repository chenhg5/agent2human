package domain

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// CanonicalScope is the form a scope is kept in: platform:<name> with the
// name folded (CanonicalPlatform); channel:<id>, the name before v0.8, is
// the same scope. Other scopes are returned trimmed.
func CanonicalScope(scope string) string {
	scope = strings.TrimSpace(scope)
	t, id, ok := strings.Cut(scope, ":")
	if ok && (t == "platform" || t == "channel") {
		return "platform:" + CanonicalPlatform(id)
	}
	return scope
}

// PlatformRuleID is the id of a platform's limit rule (what is max_chars
// or title_max_chars): <name>_<what> when that is a valid id, otherwise
// platform_<what>_<hash of the name>.
func PlatformRuleID(name, what string) string {
	if id := name + "_" + what; ValidID(id) {
		return id
	}
	h := fnv.New32a()
	h.Write([]byte(name))
	return fmt.Sprintf("platform_%s_%08x", what, h.Sum32())
}

// PlatformLimitRules are the rules a v0.7 channel's body and title limits
// become: must rules on platform:<name> with a max_chars or
// title_max_chars check, worded in lang (zh or en).
func PlatformLimitRules(name string, maxChars, titleMaxChars int, lang string) []Rule {
	name = CanonicalPlatform(name)
	var out []Rule
	add := func(what, check string, n int, zh, en string) {
		text := fmt.Sprintf(en, n)
		if lang == "zh" {
			text = fmt.Sprintf(zh, n)
		}
		out = append(out, Rule{ID: PlatformRuleID(name, what), Scope: "platform:" + name, Category: "format", Statement: text,
			Strength: "must", Enforcement: []string{"check"}, Check: map[string]any{"type": check, "value": n},
			Overridable: boolPtr(false), Enabled: boolPtr(true)})
	}
	if maxChars > 0 {
		add("max_chars", "max_chars", maxChars, "正文不超过 %d 字", "The body is at most %d characters")
	}
	if titleMaxChars > 0 {
		add("title_max_chars", "title_max_chars", titleMaxChars, "标题不超过 %d 字", "The title is at most %d characters")
	}
	return out
}

// policyLang is the language rules written for p are worded in.
func policyLang(p *Policy) string {
	if strings.HasPrefix(p.Locale, "zh") {
		return "zh"
	}
	return "en"
}

// normalizePlatforms folds platform names and scopes, turns the channels
// of formats 1 to 5 into platform layers and limit rules, and drops
// platform layers with nothing in them.
func normalizePlatforms(p *Policy) {
	byName := map[string]*PlatformLayer{}
	var layers []PlatformLayer
	keep := func(l PlatformLayer) {
		l.Name = CanonicalPlatform(l.Name)
		l.Description = strings.TrimSpace(l.Description)
		if prev := byName[l.Name]; prev != nil {
			if l.Description != "" {
				prev.Description = l.Description
			}
			if l.Knobs != nil {
				prev.Knobs = l.Knobs
			}
			prev.DisableRules = cleanList(append(prev.DisableRules, l.DisableRules...))
			return
		}
		layers = append(layers, l)
		byName[l.Name] = &layers[len(layers)-1]
	}
	for _, l := range p.Platforms {
		keep(l)
	}
	have := map[string]bool{}
	for _, r := range p.Rules {
		have[r.ID] = true
	}
	for _, c := range p.LegacyChannels {
		keep(PlatformLayer{Name: c.ID, Description: c.Description, Knobs: c.Knobs, DisableRules: c.DisableRules})
		if c.Capabilities != nil {
			for _, r := range PlatformLimitRules(c.ID, c.Capabilities.MaxChars, c.Capabilities.TitleMaxChars, policyLang(p)) {
				if !have[r.ID] {
					p.Rules = append(p.Rules, r)
					have[r.ID] = true
				}
			}
		}
	}
	p.LegacyChannels = nil
	p.Platforms = nil
	for _, l := range layers {
		if l.Description != "" || !l.Knobs.IsZero() || len(l.DisableRules) > 0 {
			p.Platforms = append(p.Platforms, l)
		}
	}
	for i := range p.Rules {
		p.Rules[i].Scope = CanonicalScope(p.Rules[i].Scope)
	}
	for i := range p.Packs {
		for j, s := range p.Packs[i].Scopes {
			p.Packs[i].Scopes[j] = CanonicalScope(s)
		}
	}
	for i := range p.Groups {
		if p.Groups[i].Platform != "" {
			p.Groups[i].Platform = CanonicalPlatform(p.Groups[i].Platform)
		}
	}
}

// PlatformLayerFor returns the layer of platform name, adding an empty one
// when it has none yet (to hold settings or turned-off rules).
func (p *Policy) PlatformLayerFor(name string) *PlatformLayer {
	if l := p.Platform(name); l != nil {
		return l
	}
	p.Platforms = append(p.Platforms, PlatformLayer{Name: CanonicalPlatform(name)})
	return &p.Platforms[len(p.Platforms)-1]
}
