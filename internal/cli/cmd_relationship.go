package cli

import (
	"encoding/json"
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

func relDry(c *Context, op, kind, id string, details any) any {
	if !c.DryRun {
		return details
	}
	return &DryRun{DryRun: true, Command: c.Command.Name, Changes: []Change{{Op: op, Kind: kind, Target: id}}, Details: details}
}
func present(c *Context, name string) bool { _, ok := c.Flags[name]; return ok }
func stringPtr(c *Context, name string) *string {
	if !present(c, name) {
		return nil
	}
	v := c.String(name)
	return &v
}

func relationshipCommands() []*Command {
	mut := []int{ExitOK, ExitUsage, ExitNotFound, ExitDryRun}
	return []*Command{
		{Name: "memory propose", Summary: "Record model-proposed relationship memories from a JSON file", Examples: []Example{{"a2h memory propose --contact c_li --file items.json", "items.json has source, items, resolves, needs_reply or new_kind"}, {"a2h memory propose --contact c_li --file items.json --dry-run", "preview confirmation decisions"}}, Flags: []Flag{{Name: "contact", Type: FlagString, Required: true, Description: "Contact id"}, {Name: "file", Type: FlagString, Required: true, Description: "JSON proposal file; - reads stdin"}}, Mutates: true, ExitCodes: append(mut, ExitConflict), Output: "{items[],resolved[],needs_reply?,new_kind?,dry_run?}", Run: func(c *Context) (any, error) {
			data, e := readInput(c.String("file"))
			if e != nil {
				return nil, e
			}
			var p app.MemoryProposal
			if json.Unmarshal(data, &p) != nil {
				return nil, usageError("invalid_memory_json", "pass JSON with source and items, resolves, needs_reply or new_kind", "invalid proposal JSON")
			}
			return withService(c, func(s svc) (any, error) {
				v, e := s.ProposeMemories(c.String("contact"), p, c.DryRun)
				if e != nil {
					return nil, e
				}
				return relDry(c, "create", "memory", c.String("contact"), v), nil
			})
		}},
		{Name: "memory list", Summary: "List relationship memories", Examples: []Example{{"a2h memory list --contact c_li", ""}, {"a2h memory list --status proposed --due-before 2026-12-31", ""}}, Flags: []Flag{{Name: "contact", Type: FlagString, Description: "Contact id"}, {Name: "status", Type: FlagString, Description: "proposed|confirmed|done|dismissed"}, {Name: "kind", Type: FlagString, Description: "Kind name"}, {Name: "due-before", Type: FlagString, Description: "Date or RFC 3339"}}, ExitCodes: []int{ExitOK, ExitUsage}, Output: "[{id,contact_id,kind,text,owes,due_at,repeat,status,source,...}]", Run: func(c *Context) (any, error) {
			return withService(c, func(s svc) (any, error) {
				return s.ListMemories(domain.MemoryFilter{Contact: c.String("contact"), Status: c.String("status"), Kind: c.String("kind"), DueBefore: c.String("due-before")})
			})
		}},
		{Name: "memory add", Summary: "Add a user-confirmed relationship memory", Examples: []Example{{"a2h memory add --contact c_li --kind interest --text 'Enjoys diagrams'", ""}, {"a2h memory add --contact c_li --kind promise --text 'Send outline' --due-at 2026-12-20", ""}}, Flags: []Flag{{Name: "contact", Type: FlagString, Required: true, Description: "Contact id"}, {Name: "kind", Type: FlagString, Required: true, Description: "Confirmed kind name"}, {Name: "text", Type: FlagString, Required: true, Sensitive: true, Description: "Fact to remember"}, {Name: "owes", Type: FlagString, Description: "me|them|empty"}, {Name: "due-at", Type: FlagString, Description: "Date or RFC 3339"}, {Name: "repeat", Type: FlagString, Description: "yearly|monthly|weekly"}, {Name: "source-note", Type: FlagString, Description: "Provenance in the user's words"}}, Mutates: true, ExitCodes: mut, Output: "{id,contact_id,kind,text,status:confirmed,...}", Run: func(c *Context) (any, error) {
			item := app.MemoryItem{Kind: c.String("kind"), Text: c.String("text"), Owes: c.String("owes"), DueAt: c.String("due-at"), Repeat: c.String("repeat"), SourceNote: c.String("source-note")}
			return withService(c, func(s svc) (any, error) {
				v, e := s.AddMemoryManual(c.String("contact"), item, c.DryRun)
				if e != nil {
					return nil, e
				}
				return relDry(c, "create", "memory", c.String("contact"), v), nil
			})
		}},
		{Name: "memory update", Summary: "Edit a relationship memory without changing its source", Examples: []Example{{"a2h memory update --id mem_0001 --due-at 2026-12-20", ""}, {"a2h memory update --id mem_0001 --text 'New fact' --kind interest", ""}}, Flags: append([]Flag{{Name: "id", Type: FlagString, Required: true, Description: "Memory id"}}, memoryEditFlags()...), Mutates: true, ExitCodes: mut, Output: "{id,contact_id,kind,text,...}", Run: func(c *Context) (any, error) { return changeMemoryCommand(c, "update") }},
		memoryStatusCommand("confirm"), memoryStatusCommand("done"), memoryStatusCommand("dismiss"),
		{Name: "memory remove", Summary: "Delete one relationship memory", Examples: []Example{{"a2h memory remove --id mem_0001", ""}, {"a2h memory remove --id mem_0001 --dry-run", ""}}, Flags: []Flag{{Name: "id", Type: FlagString, Required: true, Description: "Memory id"}}, Mutates: true, ExitCodes: mut, Output: "{removed,dry_run?}", Run: func(c *Context) (any, error) {
			return withService(c, func(s svc) (any, error) {
				v, e := s.RemoveMemory(c.String("id"), c.DryRun)
				if e != nil {
					return nil, e
				}
				return relDry(c, "delete", "memory", c.String("id"), v), nil
			})
		}},
		{Name: "memory kind list", Summary: "List editable memory kinds", Examples: []Example{{"a2h memory kind list", ""}, {"a2h memory kind list --format json", ""}}, ExitCodes: []int{ExitOK}, Output: "[{name,about,default_owes,needs_due,default_repeat,auto_confirm,status,built_in_starter}]", Run: func(c *Context) (any, error) {
			return withService(c, func(s svc) (any, error) { return s.MemoryKinds() })
		}},
		{Name: "memory kind add", Summary: "Add a confirmed user-defined memory kind", Examples: []Example{{"a2h memory kind add --name milestone --about 'A project milestone'", ""}, {"a2h memory kind add --name repayment --about 'An amount owed' --owes them --needs-due", ""}}, Flags: kindFlags(true), Mutates: true, ExitCodes: mut, Output: "{name,about,defaults,status:confirmed}", Run: func(c *Context) (any, error) { return saveKindCommand(c, true) }},
		{Name: "memory kind update", Summary: "Edit or confirm a memory kind", Examples: []Example{{"a2h memory kind update --name interest --about 'Topics they care about'", ""}, {"a2h memory kind update --name milestone --confirm", ""}}, Flags: append(kindFlags(false), Flag{Name: "confirm", Type: FlagBool, Description: "Confirm a model-proposed kind"}), Mutates: true, ExitCodes: mut, Output: "{name,about,defaults,status}", Run: func(c *Context) (any, error) { return saveKindCommand(c, false) }},
		{Name: "memory kind remove", Summary: "Remove an unused memory kind; entries must be moved or removed first", Examples: []Example{{"a2h memory kind remove --name milestone", ""}, {"a2h memory kind remove --name milestone --dry-run", ""}}, Flags: []Flag{{Name: "name", Type: FlagString, Required: true, Description: "Kind name"}}, Mutates: true, ExitCodes: append(mut, ExitConflict), Output: "{removed,dry_run?}", Run: func(c *Context) (any, error) {
			return withService(c, func(s svc) (any, error) {
				v, e := s.RemoveMemoryKind(c.String("name"), c.DryRun)
				if e != nil {
					return nil, e
				}
				return relDry(c, "delete", "memory_kind", c.String("name"), v), nil
			})
		}},
		{Name: "message outcome set", Summary: "Record the model's or user's judgment of an outgoing message", Examples: []Example{{"a2h message outcome set --id ml_0001 --expects-reply --result answered --tone same", ""}, {"a2h message outcome set --id ml_0001 --tags clear,short --set-by model", ""}}, Flags: []Flag{{Name: "id", Type: FlagString, Required: true, Description: "Outgoing message id"}, {Name: "expects-reply", Type: FlagBool, Description: "This message needs a reply"}, {Name: "no-expects-reply", Type: FlagBool, Description: "This message does not need a reply"}, {Name: "result", Type: FlagString, Description: "answered|agreed|declined|partial|no_reply"}, {Name: "tone", Type: FlagString, Description: "warmer|same|colder"}, {Name: "tags", Type: FlagString, Description: "Comma-separated writing tags"}, {Name: "set-by", Type: FlagString, Description: "model|user|auto (default model)"}}, Mutates: true, ExitCodes: mut, Output: "{message_id,expects_reply,result,latency_seconds,tone,tags,reply_message_id,set_by}", Run: func(c *Context) (any, error) {
			if c.Bool("expects-reply") && c.Bool("no-expects-reply") {
				return nil, usageError("conflicting_flags", "choose one reply expectation", "both flags given")
			}
			ch := app.OutcomeChanges{Result: stringPtr(c, "result"), Tone: stringPtr(c, "tone"), SetBy: c.String("set-by"), HasTags: present(c, "tags")}
			if present(c, "expects-reply") || present(c, "no-expects-reply") {
				v := c.Bool("expects-reply") && !c.Bool("no-expects-reply")
				ch.ExpectsReply = &v
			}
			if ch.HasTags {
				for _, tag := range strings.Split(c.String("tags"), ",") {
					if t := strings.TrimSpace(tag); t != "" {
						ch.Tags = append(ch.Tags, t)
					}
				}
			}
			return withService(c, func(s svc) (any, error) {
				v, e := s.SetOutcome(c.String("id"), ch, c.DryRun)
				if e != nil {
					return nil, e
				}
				return relDry(c, "update", "outcome", c.String("id"), v), nil
			})
		}},
		{Name: "message outcome list", Summary: "List outcomes with no_reply derived at read time", Examples: []Example{{"a2h message outcome list", ""}, {"a2h message outcome list --contact c_li", ""}}, Flags: []Flag{{Name: "contact", Type: FlagString, Description: "Outgoing recipient id"}}, ExitCodes: []int{ExitOK}, Output: "[{message_id,expects_reply,result,latency_seconds,tone,tags,...}]", Run: func(c *Context) (any, error) {
			return withService(c, func(s svc) (any, error) { return s.ListOutcomes(c.String("contact")) })
		}},
		{Name: "message inbound-text", Summary: "Show or set how incoming message text is stored", Examples: []Example{{"a2h message inbound-text", "default: none"}, {"a2h message inbound-text --mode summary", "store a supplied summary"}}, Flags: []Flag{{Name: "mode", Type: FlagString, Description: "none|summary|text; omit to show"}}, Mutates: true, ExitCodes: []int{ExitOK, ExitUsage, ExitDryRun}, Output: "{inbound_text,dry_run?}", Run: func(c *Context) (any, error) {
			return withService(c, func(s svc) (any, error) {
				v, e := s.InboundText(c.String("mode"), c.DryRun)
				if e != nil {
					return nil, e
				}
				return relDry(c, "update", "setting", "inbound_text", v), nil
			})
		}},
	}
}

func memoryEditFlags() []Flag {
	return []Flag{{Name: "kind", Type: FlagString, Description: "Kind name"}, {Name: "text", Type: FlagString, Sensitive: true, Description: "Fact to remember"}, {Name: "owes", Type: FlagString, Description: "me|them|empty"}, {Name: "due-at", Type: FlagString, Description: "Date or RFC 3339; empty clears"}, {Name: "repeat", Type: FlagString, Description: "yearly|monthly|weekly; empty clears"}, {Name: "via", Type: FlagString, Description: "cli|chat|web"}, {Name: "said", Type: FlagString, Description: "User's words when confirming"}}
}
func changeMemoryCommand(c *Context, action string) (any, error) {
	ch := app.MemoryChanges{Kind: stringPtr(c, "kind"), Text: stringPtr(c, "text"), Owes: stringPtr(c, "owes"), DueAt: stringPtr(c, "due-at"), Repeat: stringPtr(c, "repeat")}
	return withService(c, func(s svc) (any, error) {
		v, e := s.ChangeMemory(c.String("id"), action, ch, c.String("via"), c.String("said"), c.DryRun)
		if e != nil {
			return nil, e
		}
		return relDry(c, "update", "memory", c.String("id"), v), nil
	})
}
func memoryStatusCommand(action string) *Command {
	return &Command{Name: "memory " + action, Summary: strings.Title(action) + " a relationship memory", Examples: []Example{{"a2h memory " + action + " --id mem_0001", ""}, {"a2h memory " + action + " --id mem_0001 --via chat --said 'I agree'", ""}}, Flags: []Flag{{Name: "id", Type: FlagString, Required: true, Description: "Memory id"}, {Name: "via", Type: FlagString, Description: "cli|chat|web"}, {Name: "said", Type: FlagString, Description: "User's words"}}, Mutates: true, ExitCodes: []int{ExitOK, ExitUsage, ExitNotFound, ExitDryRun}, Output: "{id,contact_id,kind,status,...}", Run: func(c *Context) (any, error) { return changeMemoryCommand(c, action) }}
}
func kindFlags(create bool) []Flag {
	return []Flag{{Name: "name", Type: FlagString, Required: true, Description: "Stable lowercase kind name"}, {Name: "about", Type: FlagString, Required: create, Description: "One sentence for the extracting model"}, {Name: "owes", Type: FlagString, Description: "Default: me|them|empty"}, {Name: "needs-due", Type: FlagBool, Description: "Require due_at"}, {Name: "repeat", Type: FlagString, Description: "Default: yearly|monthly|weekly|empty"}, {Name: "auto-confirm", Type: FlagString, Description: "none|own_outbound|always"}}
}
func saveKindCommand(c *Context, create bool) (any, error) {
	return withService(c, func(s svc) (any, error) {
		k := domain.MemoryKind{Name: c.String("name"), About: c.String("about"), DefaultOwes: c.String("owes"), NeedsDue: c.Bool("needs-due"), DefaultRepeat: c.String("repeat"), AutoConfirm: c.String("auto-confirm"), Status: "confirmed"}
		if !create {
			kinds, e := s.MemoryKinds()
			if e != nil {
				return nil, e
			}
			found := false
			for _, old := range kinds {
				if old.Name == k.Name {
					k = old
					found = true
					break
				}
			}
			if !found {
				return nil, usageError("kind_not_found", "list kinds with a2h memory kind list", "kind not found")
			}
			if present(c, "about") {
				k.About = c.String("about")
			}
			if present(c, "owes") {
				k.DefaultOwes = c.String("owes")
			}
			if present(c, "needs-due") {
				k.NeedsDue = c.Bool("needs-due")
			}
			if present(c, "repeat") {
				k.DefaultRepeat = c.String("repeat")
			}
			if present(c, "auto-confirm") {
				k.AutoConfirm = c.String("auto-confirm")
			}
			if c.Bool("confirm") {
				k.Status = "confirmed"
			}
		}
		if k.AutoConfirm == "" {
			k.AutoConfirm = "none"
		}
		v, e := s.SaveMemoryKind(k, create, c.DryRun)
		if e != nil {
			return nil, e
		}
		op := "update"
		if create {
			op = "create"
		}
		return relDry(c, op, "memory_kind", k.Name, v), nil
	})
}
