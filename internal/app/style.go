package app

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/chenhg5/agent2human/internal/domain"
)

// StyleView is how the user writes, overall or to one contact: observed
// statistics from setup (merged, with the source of each field) and the
// example sentences the user chose. None of it is exported.
type StyleView struct {
	Contact  string                `json:"contact,omitempty"`
	Name     string                `json:"name,omitempty"`
	Observed *domain.UserStyle     `json:"observed"`
	Sources  map[string]string     `json:"sources,omitempty"` // field → contact | overall
	Examples []domain.StyleExample `json:"examples"`
}

// StyleShow returns the user's style, overall or towards contact.
func (s *Service) StyleShow(contact string) (*StyleView, error) {
	v := &StyleView{Contact: contact, Examples: []domain.StyleExample{}}
	if contact != "" {
		p, err := s.load()
		if err != nil {
			return nil, err
		}
		c := p.Contact(contact)
		if c == nil {
			return nil, contactNotFound(contact)
		}
		v.Name = c.Name
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	overall, err := st.StyleObserved(ctx, "")
	if err != nil {
		return nil, Internal(err, "")
	}
	var person *domain.UserStyle
	if contact != "" {
		if person, err = st.StyleObserved(ctx, contact); err != nil {
			return nil, Internal(err, "")
		}
	}
	v.Observed, v.Sources = domain.MergeStyle(overall, person)
	all, err := st.StyleExamples(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	for _, e := range all {
		if e.Contact == "" || e.Contact == contact {
			v.Examples = append(v.Examples, e)
		}
	}
	return v, nil
}

// StyleExampleResult is the outcome of adding or removing an example.
type StyleExampleResult struct {
	Changed bool                 `json:"changed"`
	Changes []Change             `json:"changes"`
	Example *domain.StyleExample `json:"example,omitempty"`
}

// StyleExampleAdd stores a sentence the user chose as typical of how they
// write, overall or to one contact.
func (s *Service) StyleExampleAdd(text, contact string, dryRun bool) (*StyleExampleResult, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, Invalid("missing_text", `pass --text "a sentence the user wrote and picked as typical"`, "an example needs text")
	}
	if n := utf8.RuneCountInString(text); n > domain.MaxStyleExampleRunes {
		return nil, Invalid("example_too_long", "pick a shorter sentence, or a part of it", "an example is at most %d characters, got %d", domain.MaxStyleExampleRunes, n)
	}
	if contact != "" {
		p, err := s.load()
		if err != nil {
			return nil, err
		}
		if p.Contact(contact) == nil {
			return nil, contactNotFound(contact)
		}
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	all, err := st.StyleExamples(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	n, limit := 0, domain.MaxStyleExamplesOverall
	if contact != "" {
		limit = domain.MaxStyleExamplesPerPerson
	}
	for _, e := range all {
		if e.Contact == contact {
			n++
		}
	}
	if n >= limit {
		return nil, Conflict("too_many_examples", "remove one first: a2h style show, then a2h style example remove --id se_...", "there are already %d examples here (at most %d)", n, limit)
	}
	target := "overall"
	if contact != "" {
		target = contact
	}
	res := &StyleExampleResult{Changed: true, Changes: []Change{{Op: "create", Kind: "style_example", Target: target, Detail: "kept on this machine only"}}}
	if dryRun {
		return res, nil
	}
	e, err := st.AddStyleExample(ctx, domain.StyleExample{Contact: contact, Text: text, CreatedAt: time.Now().UTC().Format(time.RFC3339)})
	if err != nil {
		return nil, Internal(err, "")
	}
	res.Example = e
	return res, nil
}

// StyleExampleRemove deletes an example.
func (s *Service) StyleExampleRemove(id string, dryRun bool) (*StyleExampleResult, error) {
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	all, err := st.StyleExamples(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	for _, e := range all {
		if e.ID != id {
			continue
		}
		res := &StyleExampleResult{Changed: true, Changes: []Change{{Op: "delete", Kind: "style_example", Target: id}}}
		if !dryRun {
			if _, err := st.RemoveStyleExample(ctx, id); err != nil {
				return nil, Internal(err, "")
			}
		}
		return res, nil
	}
	return nil, NotFound("example_not_found", "see the ids with a2h style show", "no example %q", id)
}

// StyleImportResult is the outcome of importing example sentences.
type StyleImportResult struct {
	Added   []domain.StyleExample `json:"added"`
	Skipped []StyleImportSkip     `json:"skipped"`
	DryRun  bool                  `json:"dry_run,omitempty"`
}

// StyleImportSkip is a line that was not imported (line is 1-based).
type StyleImportSkip struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"` // empty | too_long | contact_not_found | limit
}

// StyleExampleImport adds sentences the user actually sent, as examples:
// data is one sentence per line, or JSON [{contact, text}] (or [text]).
// contact applies to lines without their own. The per-person and overall
// limits still hold; what does not fit is skipped and said so. Only with
// the user's consent: these are their own messages.
func (s *Service) StyleExampleImport(data []byte, contact string, dryRun bool) (*StyleImportResult, error) {
	type item struct {
		Contact string `json:"contact"`
		Text    string `json:"text"`
	}
	var items []item
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "[") {
		var objs []item
		if err := json.Unmarshal([]byte(trimmed), &objs); err != nil {
			var texts []string
			if err2 := json.Unmarshal([]byte(trimmed), &texts); err2 != nil {
				return nil, Invalid("invalid_file", `pass one sentence per line, or JSON [{"contact": "c_li", "text": "..."}]`, "cannot read the file: %v", err)
			}
			for _, t := range texts {
				objs = append(objs, item{Text: t})
			}
		}
		items = objs
	} else {
		for _, line := range strings.Split(trimmed, "\n") {
			items = append(items, item{Text: line})
		}
	}
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	if contact != "" && p.Contact(contact) == nil {
		return nil, contactNotFound(contact)
	}
	st, err := s.open()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ctx := context.Background()
	all, err := st.StyleExamples(ctx)
	if err != nil {
		return nil, Internal(err, "")
	}
	count := map[string]int{}
	for _, e := range all {
		count[e.Contact]++
	}
	res := &StyleImportResult{Added: []domain.StyleExample{}, Skipped: []StyleImportSkip{}, DryRun: dryRun}
	now := time.Now().UTC().Format(time.RFC3339)
	for i, it := range items {
		text := strings.TrimSpace(it.Text)
		c := it.Contact
		if c == "" {
			c = contact
		}
		limit := domain.MaxStyleExamplesOverall
		if c != "" {
			limit = domain.MaxStyleExamplesPerPerson
		}
		skip := ""
		switch {
		case text == "":
			skip = "empty"
		case utf8.RuneCountInString(text) > domain.MaxStyleExampleRunes:
			skip = "too_long"
		case c != "" && p.Contact(c) == nil:
			skip = "contact_not_found"
		case count[c] >= limit:
			skip = "limit"
		}
		if skip != "" {
			if skip != "empty" || strings.HasPrefix(trimmed, "[") {
				res.Skipped = append(res.Skipped, StyleImportSkip{Line: i + 1, Reason: skip})
			}
			continue
		}
		count[c]++
		e := domain.StyleExample{Contact: c, Text: text, CreatedAt: now}
		if !dryRun {
			added, err := st.AddStyleExample(ctx, e)
			if err != nil {
				return nil, Internal(err, "")
			}
			e = *added
		}
		res.Added = append(res.Added, e)
	}
	return res, nil
}
