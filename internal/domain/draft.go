package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Draft is what an agent wants to send: either structured fields or plain
// text. Facts are for checking only and are never sent.
type Draft struct {
	// Title is a post's title, for platforms that have one (Xiaohongshu,
	// a WeChat official account); it is checked against the platform's
	// title limit and is not part of the text.
	Title   string   `json:"title,omitempty"`
	Text    string   `json:"text,omitempty"`
	Summary string   `json:"summary,omitempty"`
	Points  []string `json:"points,omitempty"`
	Ask     *Ask     `json:"ask,omitempty"`
	Links   []Link   `json:"links,omitempty"`
	Facts   []Fact   `json:"facts,omitempty"`
	// Slots fill in the message format the brief names (brief.format.
	// template): slot id → text, list, ask, links or fields.
	Slots map[string]any `json:"slots,omitempty"`
	// Card is a card the agent wrote itself, only when the format cannot
	// say it: {platform: lark | slack, payload}.
	Card *DraftCard `json:"card,omitempty"`
}

// DraftCard is a card written by the agent.
type DraftCard struct {
	Platform string `json:"platform"`
	Payload  any    `json:"payload"`
}

// Ask is the request to the reader.
type Ask struct {
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
	Deadline string   `json:"deadline,omitempty"`
}

// Link is a titled URL.
type Link struct {
	Title string `json:"title,omitempty"`
	URL   string `json:"url"`
}

// Fact is a claim and where it comes from; used by reviewers, not sent.
type Fact struct {
	Text   string `json:"text"`
	Source string `json:"source,omitempty"`
}

// ParseDraft decodes draft.json strictly (unknown fields are errors) and
// validates it.
func ParseDraft(data []byte) (*Draft, []Problem) {
	var d Draft
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return nil, []Problem{{Path: "", Message: "not a valid draft: " + err.Error() +
			`; write {"summary": ..., "points": [...], "ask": {...}, "links": [...], "facts": [...]} or {"text": ...}`}}
	}
	if dec.More() {
		return nil, []Problem{{Message: "the file holds more than one JSON value"}}
	}
	return &d, d.Validate()
}

// Validate checks the draft's shape.
func (d *Draft) Validate() []Problem {
	var ps []Problem
	add := func(path, msg string) { ps = append(ps, Problem{path, msg}) }
	structured := d.Summary != "" || len(d.Points) > 0 || d.Ask != nil || len(d.Links) > 0
	shapes := 0
	for _, has := range []bool{d.Text != "", structured, len(d.Slots) > 0, d.Card != nil} {
		if has {
			shapes++
		}
	}
	switch {
	case shapes > 1:
		add("text", "use only one of: text, the structured fields (summary, points, ask, links), slots, or card, not both")
	case len(d.Slots) > 0 || d.Card != nil:
	case d.Text == "" && strings.TrimSpace(d.Summary) == "":
		add("summary", "is required (or give the whole message as text, or slots for the brief's format)")
	}
	if d.Card != nil {
		if d.Card.Platform == "" {
			add("card.platform", "is required: lark or slack")
		}
		if d.Card.Payload == nil {
			add("card.payload", "is required")
		}
	}
	for i, p := range d.Points {
		if strings.TrimSpace(p) == "" {
			add(fmt.Sprintf("points[%d]", i), "must not be empty")
		}
	}
	if d.Ask != nil {
		if strings.TrimSpace(d.Ask.Question) == "" {
			add("ask.question", "is required when ask is given")
		}
		for i, o := range d.Ask.Options {
			if strings.TrimSpace(o) == "" {
				add(fmt.Sprintf("ask.options[%d]", i), "must not be empty")
			}
		}
	}
	for i, l := range d.Links {
		if strings.TrimSpace(l.URL) == "" {
			add(fmt.Sprintf("links[%d].url", i), "is required")
		}
	}
	for i, f := range d.Facts {
		if strings.TrimSpace(f.Text) == "" {
			add(fmt.Sprintf("facts[%d].text", i), "is required")
		}
	}
	return ps
}

// Render returns the text the recipient will read, in lang ("zh" or "en";
// only the deadline wording depends on it). A plain-text draft is returned
// as is. A structured draft becomes, with blank lines between the sections
// that are present:
//
//	<summary>
//
//	- <point>
//	- <point>
//
//	<question> (due: <deadline>)   [zh: <question>（截止：<deadline>）]
//	1. <option>
//	2. <option>
//
//	<title>: <url>
//
// Facts are not rendered: they are never sent.
func (d *Draft) Render(lang string) string {
	return joinDraftSections(d.sections(lang)...)
}

// RenderLayered keeps the request with the summary and the points and links
// in details. Plain text remains one visible section; it has no field boundary.
func (d *Draft) RenderLayered(lang string) (visible, details string) {
	if d.Text != "" {
		return d.Text, ""
	}
	sections := d.sections(lang)
	return joinDraftSections(sections[0], sections[2]), joinDraftSections(sections[1], sections[3])
}

func joinDraftSections(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			out = append(out, part)
		}
	}
	return strings.Join(out, "\n\n")
}

func (d *Draft) sections(lang string) []string {
	if d.Text != "" {
		return []string{d.Text}
	}
	sections := []string{strings.TrimSpace(d.Summary), "", "", ""}
	if len(d.Points) > 0 {
		lines := make([]string, len(d.Points))
		for i, p := range d.Points {
			lines[i] = "- " + strings.TrimSpace(p)
		}
		sections[1] = strings.Join(lines, "\n")
	}
	if d.Ask != nil {
		q := strings.TrimSpace(d.Ask.Question)
		if d.Ask.Deadline != "" {
			if lang == "en" {
				q += " (due: " + strings.TrimSpace(d.Ask.Deadline) + ")"
			} else {
				q += "（截止：" + strings.TrimSpace(d.Ask.Deadline) + "）"
			}
		}
		lines := []string{q}
		for i, o := range d.Ask.Options {
			lines = append(lines, fmt.Sprintf("%d. %s", i+1, strings.TrimSpace(o)))
		}
		sections[2] = strings.Join(lines, "\n")
	}
	if len(d.Links) > 0 {
		lines := make([]string, len(d.Links))
		for i, l := range d.Links {
			if l.Title != "" {
				lines[i] = strings.TrimSpace(l.Title) + ": " + strings.TrimSpace(l.URL)
			} else {
				lines[i] = strings.TrimSpace(l.URL)
			}
		}
		sections[3] = strings.Join(lines, "\n")
	}
	return sections
}

// FactTexts returns the facts' text and source, for checks that also look
// at what is not sent (secrets).
func (d *Draft) FactTexts() []string {
	var out []string
	for _, f := range d.Facts {
		s := f.Text
		if f.Source != "" {
			s += " (" + f.Source + ")"
		}
		out = append(out, s)
	}
	return out
}

// Sections of a scenario template that become the draft's ask.
var askSections = map[string]bool{"ask": true, "question": true, "options": true}

// CanonicalDraft is the smallest well-formed draft for a scenario template:
// one sentence per section, the first section as the summary, ask /
// question / options as one question with two options, deadline on the
// ask (or as a point when there is no ask), every other section as a
// point. It contains no promises, emoji or credentials. Policy consistency
// checks use it to see whether a template fits a role's limits.
func CanonicalDraft(template []string, lang string) Draft {
	sentence, question, optA, optB, due := "：一句话说明。", "选方案 A 还是方案 B？", "方案 A", "方案 B", "周三 18:00"
	if lang == "en" {
		sentence, question, optA, optB, due = ": one sentence.", "Option A or option B?", "Option A", "Option B", "Wednesday 18:00"
	}
	var d Draft
	for i, sec := range template {
		switch {
		case i == 0:
			d.Summary = sec + sentence
		case askSections[sec]:
			if d.Ask == nil {
				d.Ask = &Ask{Question: question, Options: []string{optA, optB}}
			}
		case sec == "deadline" && d.Ask != nil:
			d.Ask.Deadline = due
		default:
			d.Points = append(d.Points, sec+sentence)
		}
	}
	if d.Summary == "" {
		d.Summary = "summary" + sentence
	}
	return d
}

// TemplateMinLines is the number of non-blank lines a well-formed draft
// for the template needs (see CanonicalDraft).
func TemplateMinLines(template []string) int {
	d := CanonicalDraft(template, "zh")
	return NonBlankLines(d.Render("zh"))
}

// NonBlankLines counts the lines a message length limit considers.
func NonBlankLines(text string) int {
	n := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}
