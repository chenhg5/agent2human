package httpapi

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"

	"github.com/chenhg5/agent2human/internal/app"
)

// dryRun reports whether the request asks for a dry run (?dry_run=1).
func dryRun(r *http.Request) bool { return flag(r, "dry_run") }

// flag reads a boolean query parameter (1 or true).
func flag(r *http.Request, name string) bool {
	v := r.URL.Query().Get(name)
	return v == "1" || v == "true"
}

// readRaw reads a small JSON request body as is.
func readRaw(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		problem(w, r, http.StatusUnsupportedMediaType, "invalid_content_type", "Expected a JSON request.", "Set Content-Type to application/json.")
		return nil, false
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil || !json.Valid(data) {
		problem(w, r, http.StatusBadRequest, "invalid_request", "Could not read the request.", "Send a JSON object.")
		return nil, false
	}
	return data, true
}

func maskContactResult(res *app.ContactResult) {
	if res != nil && res.Contact != nil {
		maskPlatformIDs(res.Contact)
	}
}

func maskGroupResult(res *app.GroupResult) {
	if res != nil && res.Group != nil {
		maskAccounts(res.Group.Accounts)
	}
}

// registerEditRoutes adds the v0.5 endpoints that change rules, settings,
// tags, contacts and groups (docs/api.md). The session middleware already
// requires the cookie and, for writes, the UI's Origin.
func registerEditRoutes(mux *http.ServeMux, svc *app.Service) {
	mux.HandleFunc("GET /api/rules", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ListRuleViews(r.URL.Query().Get("scope"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/rules", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Scope, Text, Kind *string
			Why               *string
			ExceptionOf       *string `json:"exception_of"`
		}
		if !readJSON(w, r, &in, "Send a JSON object with scope, text, kind and optionally why and exception_of.") {
			return
		}
		v, err := svc.AddRule(app.RuleInput{Scope: in.Scope, Text: in.Text, Kind: in.Kind, Why: in.Why, ExceptionOf: in.ExceptionOf, Confirm: flag(r, "confirm")}, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/rules/defaults", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.DefaultRules(flag(r, "missing"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/rules/restore", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ ID string }
		if !readJSON(w, r, &in, "Send a JSON object with the id of the default rule to restore.") {
			return
		}
		v, err := svc.RestoreRule(in.ID, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("PATCH /api/rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Scope, Text, Kind *string
			Why               *string
			ExceptionOf       *string `json:"exception_of"`
		}
		if !readJSON(w, r, &in, "Send a JSON object with any of scope, text, kind, why and exception_of.") {
			return
		}
		v, err := svc.UpdateRule(app.RuleInput{ID: r.PathValue("id"), Scope: in.Scope, Text: in.Text, Kind: in.Kind, Why: in.Why, ExceptionOf: in.ExceptionOf, Confirm: flag(r, "confirm")}, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.RemoveRule(r.PathValue("id"), flag(r, "reopen"), dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/packs", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ListPacks()
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/packs/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.GetPack(r.PathValue("id"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/packs", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID, Name    string
			Description *string
			Scopes      []string
		}
		if !readJSON(w, r, &in, "Send a JSON object with id, name and optionally description and scopes.") {
			return
		}
		v, err := svc.AddPack(app.PackInput{ID: in.ID, Name: &in.Name, Description: in.Description, Scopes: in.Scopes}, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("PATCH /api/packs/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name, Description *string
			Off               *bool
		}
		if !readJSON(w, r, &in, "Send a JSON object with any of name, description and off.") {
			return
		}
		v, err := svc.UpdatePack(app.PackInput{ID: r.PathValue("id"), Name: in.Name, Description: in.Description, Off: in.Off, Confirm: flag(r, "confirm")}, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/packs/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.RemovePack(r.PathValue("id"), flag(r, "confirm"), dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/packs/{id}/scopes/{scope}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.AttachPack(r.PathValue("id"), r.PathValue("scope"), dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/packs/{id}/scopes/{scope}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.DetachPack(r.PathValue("id"), r.PathValue("scope"), flag(r, "confirm"), dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/channels", func(w http.ResponseWriter, r *http.Request) {
		var in channelBody
		if !readJSON(w, r, &in, "Send a JSON object with id, name and optionally description, max_chars, title_max_chars, hashtags, public and markdown.") {
			return
		}
		v, err := svc.AddChannel(in.input(in.ID), dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("PATCH /api/channels/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in channelBody
		if !readJSON(w, r, &in, "Send a JSON object with any of name, description, max_chars, title_max_chars, hashtags, public and markdown.") {
			return
		}
		id := r.PathValue("id")
		v, err := svc.UpdateChannel(in.input(&id), dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/layers/{scope}/rules/{rule}/off", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.TurnRuleIn(r.PathValue("scope"), r.PathValue("rule"), true, flag(r, "confirm"), dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/layers/{scope}/rules/{rule}/off", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.TurnRuleIn(r.PathValue("scope"), r.PathValue("rule"), false, false, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("PATCH /api/layers/{scope}/knobs", func(w http.ResponseWriter, r *http.Request) {
		data, ok := readRaw(w, r)
		if !ok {
			return
		}
		v, err := svc.PatchKnobs(r.PathValue("scope"), data, dryRun(r), flag(r, "confirm"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/people/{id}/rules", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.PersonRulesOf(r.PathValue("id"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/people/{id}/rules/{rule}/off", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.TurnRule(r.PathValue("id"), r.PathValue("rule"), true, flag(r, "confirm"), dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/people/{id}/rules/{rule}/off", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.TurnRule(r.PathValue("id"), r.PathValue("rule"), false, false, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/scopes/{scope}/members", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.MembersOf(r.PathValue("scope"))
		respond(w, r, v, err)
	})

	guide := func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.Guide(r.PathValue("id"), r.URL.Query().Get("about"))
		respond(w, r, v, err)
	}
	mux.HandleFunc("GET /api/people/{id}/guide", guide)
	mux.HandleFunc("GET /api/groups/{id}/guide", guide)
	mux.HandleFunc("GET /api/approvals", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ListApprovals(r.URL.Query().Get("status"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/approvals/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.GetApproval(r.PathValue("id"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/approvals/{id}/approve", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text *string `json:"text"`
			By   string  `json:"by"`
		}
		if r.ContentLength != 0 && !readJSON(w, r, &in, "Send nothing, or a JSON object with text (the edited draft) and by.") {
			return
		}
		v, err := svc.Approve(r.PathValue("id"), in.Text, in.By)
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/approvals/{id}/reject", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Reason string `json:"reason"`
			By     string `json:"by"`
		}
		if !readJSON(w, r, &in, "Send a JSON object with reason and optionally by.") {
			return
		}
		v, err := svc.Reject(r.PathValue("id"), in.Reason, in.By)
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/judge", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.JudgeShow()
		respond(w, r, v, err)
	})
	mux.HandleFunc("PUT /api/judge", func(w http.ResponseWriter, r *http.Request) {
		var in app.JudgeSettings
		if !readJSON(w, r, &in, "Send a JSON object with type (llm, decision or command) and provider, model, base_url, key_env, command or timeout_seconds.") {
			return
		}
		v, err := svc.JudgeSet(in, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/judge", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.JudgeClear(dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/judge/test", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.JudgeTest(r.URL.Query().Get("lang"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/tags", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ListTags()
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/tags", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name, Description string }
		if !readJSON(w, r, &in, "Send a JSON object with name and optionally description.") {
			return
		}
		v, err := svc.AddTag(in.Name, in.Description, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("PATCH /api/tags/{name}", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name, Description *string }
		if !readJSON(w, r, &in, "Send a JSON object with name (to rename) and/or description.") {
			return
		}
		v, err := svc.UpdateTag(r.PathValue("name"), in.Name, in.Description, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/tags/{name}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.RemoveTag(r.PathValue("name"), dryRun(r))
		respond(w, r, v, err)
	})

	mux.HandleFunc("POST /api/contacts", func(w http.ResponseWriter, r *http.Request) {
		var in app.ContactCreate
		if !readJSON(w, r, &in, "Send a JSON object with name and optionally id, honorific, title, org, roles, primary_role, tags, familiarity, clearance, locale, notes, aliases, responsibilities and accounts.") {
			return
		}
		v, err := svc.CreateContact(in, dryRun(r))
		maskContactResult(v)
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/contacts/batch", func(w http.ResponseWriter, r *http.Request) {
		var in app.ContactBatch
		if !readJSON(w, r, &in, "Send a JSON object with ids and any of add_tags, remove_tags, add_roles and remove_roles.") {
			return
		}
		v, err := svc.BatchContacts(in, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/contacts/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.RemoveContact(r.PathValue("id"), dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("PUT /api/contacts/{id}/accounts/{platform}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Label   string            `json:"label"`
			Fields  map[string]string `json:"fields"`
			Primary bool              `json:"primary"`
		}
		if !readJSON(w, r, &in, "Send a JSON object with fields and optionally label and primary.") {
			return
		}
		v, err := svc.SetAccount(app.AccountInput{Contact: r.PathValue("id"), Platform: r.PathValue("platform"), Label: in.Label, Fields: in.Fields, Primary: in.Primary}, dryRun(r))
		maskContactResult(v)
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/contacts/{id}/accounts/{platform}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.RemoveAccount(r.PathValue("id"), r.PathValue("platform"), r.URL.Query().Get("label"), dryRun(r))
		maskContactResult(v)
		respond(w, r, v, err)
	})

	mux.HandleFunc("POST /api/groups", func(w http.ResponseWriter, r *http.Request) {
		var in app.GroupCreate
		if !readJSON(w, r, &in, "Send a JSON object with name, kind and optionally id, purpose, locale and clearance.") {
			return
		}
		v, err := svc.CreateGroup(in, dryRun(r))
		maskGroupResult(v)
		respond(w, r, v, err)
	})
	mux.HandleFunc("PATCH /api/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in app.GroupEdit
		if !readJSON(w, r, &in, "Send a JSON object with any of name, kind, purpose, locale, clearance and aliases.") {
			return
		}
		v, err := svc.EditGroup(r.PathValue("id"), in, dryRun(r), flag(r, "confirm"))
		maskGroupResult(v)
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.RemoveGroup(r.PathValue("id"), dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("PUT /api/groups/{id}/members/{contact}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Role *string `json:"role"`
			Key  *bool   `json:"key"`
		}
		if r.ContentLength != 0 && !readJSON(w, r, &in, "Send a JSON object with optionally role and key.") {
			return
		}
		v, err := svc.SetMember(app.MemberInput{Group: r.PathValue("id"), Contact: r.PathValue("contact"), Role: in.Role, Key: in.Key}, dryRun(r))
		maskGroupResult(v)
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/groups/{id}/members/{contact}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.RemoveMember(r.PathValue("id"), r.PathValue("contact"), dryRun(r))
		maskGroupResult(v)
		respond(w, r, v, err)
	})
	mux.HandleFunc("PUT /api/groups/{id}/accounts/{platform}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Label  string            `json:"label"`
			Fields map[string]string `json:"fields"`
		}
		if !readJSON(w, r, &in, "Send a JSON object with fields and optionally label.") {
			return
		}
		v, err := svc.SetGroupAccount(app.AccountInput{Contact: r.PathValue("id"), Platform: r.PathValue("platform"), Label: in.Label, Fields: in.Fields}, dryRun(r))
		maskGroupResult(v)
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/groups/{id}/accounts/{platform}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.RemoveGroupAccount(r.PathValue("id"), r.PathValue("platform"), r.URL.Query().Get("label"), dryRun(r))
		maskGroupResult(v)
		respond(w, r, v, err)
	})
}

// channelBody is a channel write over HTTP.
type channelBody struct {
	ID, Name, Description *string
	MaxChars              *int  `json:"max_chars"`
	TitleMaxChars         *int  `json:"title_max_chars"`
	Hashtags              *bool `json:"hashtags"`
	Public                *bool `json:"public"`
	Markdown              *bool `json:"markdown"`
}

func (b channelBody) input(id *string) app.ChannelInput {
	in := app.ChannelInput{Name: b.Name, Description: b.Description, MaxChars: b.MaxChars, TitleMaxChars: b.TitleMaxChars, Hashtags: b.Hashtags, Public: b.Public, Markdown: b.Markdown}
	if id != nil {
		in.ID = *id
	}
	return in
}
