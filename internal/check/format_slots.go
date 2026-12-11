package check

import (
	"encoding/json"

	"github.com/chenhg5/agent2human/internal/domain"
	"github.com/chenhg5/agent2human/internal/port"
)

func init() { Checkers.Register("format_slots", formatSlots{}) }

// formatSlots checks a draft against the message format its layer picked
// (format.template): required slots filled, lines and items within
// max_chars, lists within max_items, values of the slot's kind, no slots
// the format does not have. A draft given as plain text where a format is
// asked for fails too (the caller makes that a should). a2h adds it to the
// brief; the draft check fills in slots and mode.
type formatSlots struct{}

func (formatSlots) Name() string { return "format_slots" }

// formatParam decodes a format definition passed as a check param.
func formatParam(p map[string]any, name string) *domain.FormatDef {
	v, ok := p[name]
	if !ok || v == nil {
		return nil
	}
	if f, ok := v.(*domain.FormatDef); ok {
		return f
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var f domain.FormatDef
	if json.Unmarshal(raw, &f) != nil || f.ID == "" {
		return nil
	}
	return &f
}

func (formatSlots) Check(in port.CheckInput) port.CheckResult {
	f := formatParam(in.Params, "format")
	if f == nil {
		return port.CheckResult{Pass: true}
	}
	mode, _ := in.Params["mode"].(string)
	switch mode {
	case "card":
		return port.CheckResult{Pass: true} // card_valid looks at the card
	case "slots":
	default:
		return port.CheckResult{
			Evidence:   []port.Evidence{{Snippet: f.Name, Note: domain.Msg("format.text_only_note", f.Name)}},
			Suggestion: domain.Msg("format.use_slots", f.Name, f.ID),
		}
	}
	slots, _ := in.Params["slots"].(map[string]any)
	var ev []port.Evidence
	for _, p := range f.CheckSlots(slots) {
		label := p.Slot
		if s := f.Slot(p.Slot); s != nil {
			label = s.Label
		}
		e := port.Evidence{Snippet: label, In: "slots." + p.Slot}
		switch p.Code {
		case "missing":
			e.Note = domain.Msg("format.slot_missing", label)
		case "too_long":
			e.Note = domain.Msg("format.slot_too_long", label, p.Count, p.Limit)
		case "too_many":
			e.Note = domain.Msg("format.slot_too_many", label, p.Count, p.Limit)
		case "wrong_kind":
			e.Note = domain.Msg("format.slot_wrong_kind", label, f.Slot(p.Slot).Kind)
		default:
			e.Note = domain.Msg("format.slot_unknown", p.Slot)
		}
		ev = append(ev, e)
	}
	if len(ev) == 0 {
		return port.CheckResult{Pass: true}
	}
	return port.CheckResult{Evidence: ev, Suggestion: domain.Msg("format.fix_slots", f.Name)}
}
