package app

import (
	"encoding/json"
	"strings"

	"github.com/chenhg5/agent2human/internal/domain"
	"gopkg.in/yaml.v3"
)

// FormatView is a message format with the layers that pick it.
type FormatView struct {
	domain.FormatDef
	UsedBy []string `json:"used_by"`
}

// FormatResult is the outcome of a format write.
type FormatResult struct {
	Format *FormatView `json:"format,omitempty"`
	*MutationResult
}

func formatNotFound(id string) *Error {
	return NotFound("format_not_found", "list formats with a2h format list", "no format %q", id)
}

// ListFormats lists the message formats.
func (s *Service) ListFormats() ([]FormatView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	out := []FormatView{}
	for _, f := range p.Formats {
		out = append(out, FormatView{FormatDef: f, UsedBy: scopesOrEmpty(p.TemplateUsers(f.ID))})
	}
	return out, nil
}

func scopesOrEmpty(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// GetFormat returns one format.
func (s *Service) GetFormat(id string) (*FormatView, error) {
	p, err := s.load()
	if err != nil {
		return nil, err
	}
	f := p.Format(id)
	if f == nil {
		return nil, formatNotFound(id)
	}
	return &FormatView{FormatDef: *f, UsedBy: scopesOrEmpty(p.TemplateUsers(id))}, nil
}

// ParseFormat reads a format definition from YAML or JSON.
func ParseFormat(data []byte) (*domain.FormatDef, error) {
	var f domain.FormatDef
	trimmed := strings.TrimSpace(string(data))
	var err error
	if strings.HasPrefix(trimmed, "{") {
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.DisallowUnknownFields()
		err = dec.Decode(&f)
	} else {
		dec := yaml.NewDecoder(strings.NewReader(trimmed))
		dec.KnownFields(true)
		err = dec.Decode(&f)
	}
	if err != nil {
		return nil, Invalid("invalid_format", "write {id, name, description, slots: [{id, label, kind, required, max_chars, max_items}], look, example} (docs/policy.md)", "cannot read the format: %v", err)
	}
	f.Example = jsonValues(f.Example)
	return &f, nil
}

// jsonValues turns YAML-decoded values into plain JSON values.
func jsonValues(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return m
	}
	var out map[string]any
	json.Unmarshal(raw, &out)
	return out
}

func (s *Service) formatWrite(command, id string, dryRun bool, fn func(p *domain.Policy) error) (*FormatResult, error) {
	res, p, err := s.mutate(command, dryRun, func(p *domain.Policy) (*domain.MergeEvent, error) {
		return nil, fn(p)
	})
	if err != nil {
		return nil, err
	}
	out := &FormatResult{MutationResult: res}
	if f := p.Format(id); f != nil {
		out.Format = &FormatView{FormatDef: *f, UsedBy: scopesOrEmpty(p.TemplateUsers(id))}
	}
	return out, nil
}

// AddFormat adds a new format.
func (s *Service) AddFormat(f domain.FormatDef, dryRun bool) (*FormatResult, error) {
	if ps := domain.ValidateFormat("format", f); len(ps) > 0 {
		return nil, invalidProblems(ps)
	}
	return s.formatWrite("format add", f.ID, dryRun, func(p *domain.Policy) error {
		if p.Format(f.ID) != nil {
			return Conflict("format_exists", "pick another id, or change it with a2h format update --id "+f.ID, "format %q already exists", f.ID)
		}
		p.Formats = append(p.Formats, f)
		return nil
	})
}

// FormatPatch changes a format: name and description, or the whole
// definition (slots, look, example) from def.
type FormatPatch struct {
	Name        *string
	Description *string
	Def         *domain.FormatDef
}

// UpdateFormat changes a format; its id stays.
func (s *Service) UpdateFormat(id string, in FormatPatch, dryRun bool) (*FormatResult, error) {
	if in.Name == nil && in.Description == nil && in.Def == nil {
		return nil, Invalid("nothing_to_update", "pass --name, --description or --file", "no change given")
	}
	return s.formatWrite("format update", id, dryRun, func(p *domain.Policy) error {
		f := p.Format(id)
		if f == nil {
			return formatNotFound(id)
		}
		if in.Def != nil {
			def := *in.Def
			def.ID = id
			if def.Name == "" {
				def.Name = f.Name
			}
			*f = def
		}
		if in.Name != nil {
			f.Name = *in.Name
		}
		if in.Description != nil {
			f.Description = *in.Description
		}
		return nil
	})
}

// CopyFormat copies a format (a built-in one, say) under a new id, to
// change it without touching the original.
func (s *Service) CopyFormat(from, to, name string, dryRun bool) (*FormatResult, error) {
	return s.formatWrite("format copy", to, dryRun, func(p *domain.Policy) error {
		f := p.Format(from)
		if f == nil {
			return formatNotFound(from)
		}
		if p.Format(to) != nil {
			return Conflict("format_exists", "pick another --to id", "format %q already exists", to)
		}
		raw, _ := json.Marshal(f)
		var cp domain.FormatDef
		json.Unmarshal(raw, &cp)
		cp.ID = to
		if name != "" {
			cp.Name = name
		}
		p.Formats = append(p.Formats, cp)
		return nil
	})
}

// RemoveFormat deletes a format. When layers still pick it, it needs
// confirm, and those layers stop using a format.
func (s *Service) RemoveFormat(id string, confirm, dryRun bool) (*FormatResult, []string, error) {
	p, err := s.load()
	if err != nil {
		return nil, nil, err
	}
	if p.Format(id) == nil {
		return nil, nil, formatNotFound(id)
	}
	used := scopesOrEmpty(p.TemplateUsers(id))
	if len(used) > 0 && !confirm && !dryRun {
		e := Invalid("confirmation_required", "ask the user, then pass --yes; these layers will stop using a format", "format %q is used by %s", id, strings.Join(used, ", "))
		e.Details = map[string]any{"used_by": used}
		return nil, nil, e
	}
	res, err := s.formatWrite("format remove", id, dryRun, func(p *domain.Policy) error {
		p.ClearTemplate(id)
		for i := range p.Formats {
			if p.Formats[i].ID == id {
				p.Formats = append(p.Formats[:i], p.Formats[i+1:]...)
				break
			}
		}
		return nil
	})
	return res, used, err
}
