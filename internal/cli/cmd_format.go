package cli

import (
	"encoding/json"
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
)

func formatDryRun(ctx *Context, res *app.FormatResult, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	if ctx.DryRun {
		return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: res.Changes, Details: res}, nil
	}
	return res, nil
}

func readFormatFile(ctx *Context) (*app.FormatPatch, error) {
	data, err := readInput(ctx.String("file"))
	if err != nil {
		return nil, err
	}
	f, err := app.ParseFormat(data)
	if err != nil {
		return nil, err
	}
	return &app.FormatPatch{Def: f}, nil
}

// previewSlots reads the slots of a draft.json ({"slots": {...}}) or a
// bare slots object.
func previewSlots(data []byte) (map[string]any, error) {
	var d struct {
		Slots map[string]any `json:"slots"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, usageError("invalid_draft", `pass a draft.json with "slots", e.g. {"slots": {"title": "..."}}`, "cannot read the draft: %v", err)
	}
	if d.Slots != nil {
		return d.Slots, nil
	}
	var m map[string]any
	json.Unmarshal(data, &m)
	return m, nil
}

func formatCommands() []*Command {
	write := []int{ExitOK, ExitUsage, ExitNotFound, ExitConflict, ExitDryRun}
	out := "{format{id, name, description, slots[{id, label, kind, required, max_chars, max_items}], look{lark{header_color, fold[]}, slack{}}, example, used_by[]}, changed, changes[], policy_version}"
	return []*Command{
		{
			Name: "format list", Summary: "List message formats (slots an agent fills in, rendered as Lark or Slack cards or plain text)",
			Examples:  []Example{{"a2h format list", ""}, {"a2h format list --format text", ""}},
			ExitCodes: []int{ExitOK},
			Output:    "[{id, name, description, slots[], look, example, used_by[]}]; used_by: the layers whose format.template picks it",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.ListFormats() })
			},
		},
		{
			Name: "format show", Summary: "Show one message format and the layers that use it",
			Examples:  []Example{{"a2h format show --id weekly_report", ""}, {"a2h format show --id incident --format text", ""}},
			Flags:     []Flag{{Name: "id", Type: FlagString, Required: true, Description: "Format id"}},
			ExitCodes: []int{ExitOK, ExitNotFound},
			Output:    "{id, name, description, slots[], look, example, used_by[]}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) { return s.GetFormat(ctx.String("id")) })
			},
		},
		{
			Name: "format add", Summary: "Add a message format from a YAML or JSON file",
			Examples: []Example{
				{"a2h format add --file release_note.yaml --dry-run", "{id, name, slots: [{id, label, kind, required, max_chars, max_items}], look, example}"},
				{"a2h format add --file release_note.yaml", "then pick it: a2h knob set --scope tag:ops --set format.template=release_note"},
			},
			Flags:   []Flag{{Name: "file", Type: FlagString, Required: true, Description: "The format: YAML or JSON (- for stdin); slot kinds line, text, list, ask, links, fields"}},
			Mutates: true, ExitCodes: write, Output: out,
			Run: func(ctx *Context) (any, error) {
				patch, err := readFormatFile(ctx)
				if err != nil {
					return nil, err
				}
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.AddFormat(*patch.Def, ctx.DryRun)
					return formatDryRun(ctx, res, err)
				})
			},
		},
		{
			Name: "format update", Summary: "Rename a message format, or replace its slots, look and example from a file",
			Examples: []Example{
				{`a2h format update --id weekly_report --name "支付组周报"`, ""},
				{"a2h format update --id weekly_report --file weekly.yaml --dry-run", "the id stays"},
			},
			Flags: []Flag{
				{Name: "id", Type: FlagString, Required: true, Description: "Format id"},
				{Name: "name", Type: FlagString, Description: "New name"},
				{Name: "description", Type: FlagString, Description: "New description"},
				{Name: "file", Type: FlagString, Description: "The whole definition (YAML or JSON); its id is ignored"},
			},
			Mutates: true, ExitCodes: write, Output: out,
			Run: func(ctx *Context) (any, error) {
				patch := &app.FormatPatch{}
				if ctx.String("file") != "" {
					p, err := readFormatFile(ctx)
					if err != nil {
						return nil, err
					}
					patch = p
				}
				patch.Name, patch.Description = optString(ctx, "name"), optString(ctx, "description")
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.UpdateFormat(ctx.String("id"), *patch, ctx.DryRun)
					return formatDryRun(ctx, res, err)
				})
			},
		},
		{
			Name: "format copy", Summary: "Copy a message format under a new id, to change it without touching the original",
			Examples: []Example{
				{`a2h format copy --id weekly_report --to ops_weekly --name "运维周报"`, ""},
				{"a2h format copy --id incident --to sev1 --dry-run", ""},
			},
			Flags: []Flag{
				{Name: "id", Type: FlagString, Required: true, Description: "Format to copy"},
				{Name: "to", Type: FlagString, Required: true, Description: "New format id"},
				{Name: "name", Type: FlagString, Description: "Name of the copy (default: the same)"},
			},
			Mutates: true, ExitCodes: write, Output: out,
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, err := s.CopyFormat(ctx.String("id"), ctx.String("to"), ctx.String("name"), ctx.DryRun)
					return formatDryRun(ctx, res, err)
				})
			},
		},
		{
			Name: "format remove", Summary: "Delete a message format; if layers still use it, list them and ask for --yes",
			Examples: []Example{
				{"a2h format remove --id ops_weekly --dry-run", "shows used_by"},
				{"a2h format remove --id ops_weekly --yes", "those layers stop using a format"},
			},
			Flags: []Flag{
				{Name: "id", Type: FlagString, Required: true, Description: "Format id"},
				{Name: "yes", Type: FlagBool, Default: false, Description: "Confirm removing a format layers still use"},
			},
			Mutates: true, ExitCodes: write,
			Output: "{changed, changes[], used_by[], policy_version}",
			Run: func(ctx *Context) (any, error) {
				return withService(ctx, func(s svc) (any, error) {
					res, used, err := s.RemoveFormat(ctx.String("id"), ctx.Bool("yes"), ctx.DryRun)
					if err != nil {
						return nil, err
					}
					v := map[string]any{"changed": res.Changed, "changes": res.Changes, "used_by": used, "policy_version": res.PolicyVersion}
					if ctx.DryRun {
						return &DryRun{DryRun: true, Command: ctx.Command.Name, Changes: res.Changes, Details: v}, nil
					}
					return v, nil
				})
			},
		},
		{
			Name: "format preview", Summary: "Render a message format for lark, slack or text, with a draft's slots or the format's own example",
			Examples: []Example{
				{"a2h format preview --id weekly_report --platform lark", "the example as a Lark card"},
				{"a2h format preview --id weekly_report --platform slack --file draft.json", `draft.json: {"slots": {...}}`},
			},
			Flags: []Flag{
				{Name: "id", Type: FlagString, Required: true, Description: "Format id"},
				{Name: "platform", Type: FlagString, Default: "lark", Enum: []string{"lark", "slack", "text"}, Description: "What to render for"},
				{Name: "file", Type: FlagString, Description: "draft.json with slots; default: the format's example"},
			},
			ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound},
			Output:    "{channel, layout: format, format, payload, text, footer}; payload is the Lark card (the content of an interactive message) or Slack {text, blocks}",
			Run: func(ctx *Context) (any, error) {
				var slots map[string]any
				if f := ctx.String("file"); f != "" {
					data, err := readInput(f)
					if err != nil {
						return nil, err
					}
					if slots, err = previewSlots(data); err != nil {
						return nil, err
					}
				}
				return withService(ctx, func(s svc) (any, error) {
					f, err := s.GetFormat(ctx.String("id"))
					if err != nil {
						return nil, err
					}
					platform := strings.TrimSpace(ctx.String("platform"))
					return s.PreviewFormat(f.FormatDef, platform, slots)
				})
			},
		},
	}
}
