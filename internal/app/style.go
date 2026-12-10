package app

import (
	"context"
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
