package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

func routes(svc *app.Service, assets fs.FS) http.Handler {
	mux := http.NewServeMux()
	registerDirectoryRoutes(mux, svc)
	registerEditRoutes(mux, svc)
	mux.HandleFunc("GET /api/contacts", func(w http.ResponseWriter, r *http.Request) {
		contacts, err := svc.ListContacts("", false)
		for i := range contacts {
			maskPlatformIDs(&contacts[i])
		}
		respond(w, r, contacts, err)
	})
	mux.HandleFunc("GET /api/contacts/{id}", func(w http.ResponseWriter, r *http.Request) {
		reveal := r.URL.Query().Get("reveal") == "true"
		contact, err := svc.GetContact(r.PathValue("id"), reveal)
		if contact != nil {
			if reveal {
				// This is the legacy identity reveal. Platform accounts have their own endpoint.
				contact.Accounts = nil
			} else {
				maskPlatformIDs(contact)
			}
		}
		respond(w, r, contact, err)
	})
	mux.HandleFunc("GET /api/contacts/{id}/avatar", func(w http.ResponseWriter, r *http.Request) {
		data, contentType, err := svc.ContactAvatar(r.PathValue("id"))
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.WriteHeader(http.StatusOK)
		w.Write(data)
	})
	mux.HandleFunc("GET /api/contacts/{id}/accounts", func(w http.ResponseWriter, r *http.Request) {
		contactAccounts(w, r, svc)
	})
	mux.HandleFunc("GET /api/platforms", func(w http.ResponseWriter, r *http.Request) {
		platforms, err := svc.Platforms(r.URL.Query().Get("lang"))
		respond(w, r, platforms, err)
	})
	mux.HandleFunc("GET /api/messages", func(w http.ResponseWriter, r *http.Request) {
		listMessages(w, r, svc)
	})
	mux.HandleFunc("GET /api/messages/{id}", func(w http.ResponseWriter, r *http.Request) {
		getMessage(w, r, svc)
	})
	mux.HandleFunc("GET /api/roles", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ListRoles()
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/scenarios", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ListScenarios("")
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/policy/version", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.PolicyInfo()
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/policy/versions", func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		v, err := svc.PolicyHistory(r.URL.Query().Get("since"), limit)
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/meta", func(w http.ResponseWriter, r *http.Request) {
		respond(w, r, svc.UpdateStatus(), nil)
	})
	mux.HandleFunc("GET /api/digest", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.Digest(r.URL.Query().Get("since"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/brief", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		to := strings.Split(q.Get("to"), ",")
		if err := checkSelection(to, q.Get("scenario")); err != nil {
			respond(w, r, nil, err)
			return
		}
		var idr *app.IdentityRequest
		if q.Get("identity") != "" {
			idr = &app.IdentityRequest{Mode: q.Get("identity"), Said: q.Get("said"), Via: domain.ViaWeb}
		}
		v, err := svc.BriefFor(to, q.Get("scenario"), q.Get("channel"), idr)
		if v != nil {
			for i := range v.To {
				v.To[i].Reach = nil // only the explicit account reveal returns unmasked identifiers
			}
			if etag := q.Get("if_none_match"); etag != "" && etag == v.BriefEtag {
				respond(w, r, app.NotModified{Unchanged: true, BriefEtag: etag}, nil)
				return
			}
			if q.Get("compact") == "1" || q.Get("compact") == "true" {
				respond(w, r, app.CompactBrief(v), nil)
				return
			}
		}
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/setup", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.GetSetup()
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/setup/confirm", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ConfirmSetup()
		respond(w, r, v, err)
	})
	mux.HandleFunc("PATCH /api/setup/candidates/{id}", func(w http.ResponseWriter, r *http.Request) {
		if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
			problem(w, r, http.StatusUnsupportedMediaType, "invalid_content_type", "Expected a JSON request.", "Set Content-Type to application/json.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		var a domain.SetupAnswer
		if err := dec.Decode(&a); err != nil {
			problem(w, r, http.StatusBadRequest, "invalid_request", "Could not read the change.", "Send a JSON object with role, familiarity, clearance, name, aliases, responsibilities, group_kind, key_members or skip.")
			return
		}
		v, err := svc.UpdateSetupCandidate(r.PathValue("id"), a)
		respond(w, r, v, err)
	})
	mux.HandleFunc("PATCH /api/contacts/{id}", func(w http.ResponseWriter, r *http.Request) {
		var e app.ContactEdit
		if !readJSON(w, r, &e, "Send a JSON object with the fields to change: name, title, org, locale, notes, primary_role, familiarity, reports_to, clearance, aliases or responsibilities.") {
			return
		}
		v, err := svc.EditContact(r.PathValue("id"), e, dryRun(r), flag(r, "confirm"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("PUT /api/contacts/{id}/avatar", func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, domain.MaxAvatarBytes+1))
		if err != nil || len(data) == 0 {
			problem(w, r, http.StatusBadRequest, "invalid_avatar", "Could not read the image.", "Send a PNG, JPEG or WebP image of at most 256 KB as the request body.")
			return
		}
		v, err := svc.SetContactAvatar(r.PathValue("id"), data)
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/contacts/{id}/avatar", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.SetContactAvatar(r.PathValue("id"), nil)
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/contacts/{id}/confirm", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ConfirmContactGuesses(r.PathValue("id"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/style", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.StyleShow(r.URL.Query().Get("contact"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/style/examples", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text    string `json:"text"`
			Contact string `json:"contact"`
		}
		if !readJSON(w, r, &in, "Send a JSON object with text and, for one person, contact.") {
			return
		}
		v, err := svc.StyleExampleAdd(in.Text, in.Contact, false)
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/style/examples/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.StyleExampleRemove(r.PathValue("id"), false)
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/formats", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ListFormats()
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/formats/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.GetFormat(r.PathValue("id"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/formats", func(w http.ResponseWriter, r *http.Request) {
		var f domain.FormatDef
		if !readJSON(w, r, &f, "Send a format: {id, name, description, slots: [{id, label, kind, required, max_chars, max_items}], look, example}.") {
			return
		}
		v, err := svc.AddFormat(f, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("PATCH /api/formats/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name        *string           `json:"name"`
			Description *string           `json:"description"`
			Format      *domain.FormatDef `json:"format"`
		}
		if !readJSON(w, r, &in, "Send {name, description} and/or {format: the whole definition}.") {
			return
		}
		v, err := svc.UpdateFormat(r.PathValue("id"), app.FormatPatch{Name: in.Name, Description: in.Description, Def: in.Format}, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/formats/{id}/copy", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			To   string `json:"to"`
			Name string `json:"name"`
		}
		if !readJSON(w, r, &in, "Send {to, name}.") {
			return
		}
		v, err := svc.CopyFormat(r.PathValue("id"), in.To, in.Name, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/formats/{id}", func(w http.ResponseWriter, r *http.Request) {
		res, used, err := svc.RemoveFormat(r.PathValue("id"), flag(r, "confirm"), dryRun(r))
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		respond(w, r, map[string]any{"changed": res.Changed, "changes": res.Changes, "used_by": used, "policy_version": res.PolicyVersion, "dry_run": dryRun(r)}, nil)
	})
	// Preview a saved format ({platform, slots}), or one not saved yet
	// ({format, platform, slots}); without slots, its example.
	mux.HandleFunc("POST /api/formats/{id}/preview", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Platform string            `json:"platform"`
			Slots    map[string]any    `json:"slots"`
			Format   *domain.FormatDef `json:"format"`
		}
		if !readJSON(w, r, &in, "Send {platform: lark|slack|text, slots} and, for a format not saved yet, format.") {
			return
		}
		f := in.Format
		if f == nil {
			v, err := svc.GetFormat(r.PathValue("id"))
			if err != nil {
				respond(w, r, nil, err)
				return
			}
			f = &v.FormatDef
		}
		v, err := svc.PreviewFormat(*f, in.Platform, in.Slots)
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/voice", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		v, err := svc.ListVoice(q.Get("contact"), q.Get("kind"), limit)
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/voice", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Message  string `json:"message"`
			To       string `json:"to"`
			Original string `json:"original"`
			Text     string `json:"text"`
			Reason   string `json:"reason"`
			Note     string `json:"note"`
			Kind     string `json:"kind"`
			Scenario string `json:"scenario"`
			Channel  string `json:"channel"`
		}
		if !readJSON(w, r, &in, "Send a JSON object with text and either message, or to and original.") {
			return
		}
		v, err := svc.CorrectVoice(app.VoiceCorrectInput{Message: in.Message, To: in.To, Original: in.Original, Text: in.Text,
			Reason: in.Reason, Note: in.Note, Kind: in.Kind, Scenario: in.Scenario, Channel: in.Channel}, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("PATCH /api/voice/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Kind   *string `json:"kind"`
			Reason *string `json:"reason"`
		}
		if !readJSON(w, r, &in, "Send a JSON object with kind and/or reason.") {
			return
		}
		v, err := svc.UpdateVoice(r.PathValue("id"), in.Kind, in.Reason, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/voice/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.RemoveVoice(r.PathValue("id"), "", false, false, dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("DELETE /api/voice", func(w http.ResponseWriter, r *http.Request) {
		to := r.URL.Query().Get("contact")
		if to == "" {
			respond(w, r, nil, app.Invalid("missing_contact", "pass ?contact=<id>&confirm=1", "say whose corrections to remove"))
			return
		}
		v, err := svc.RemoveVoice("", to, true, flag(r, "confirm"), dryRun(r))
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/draft/render", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			CheckID string `json:"check_id"`
			Channel string `json:"channel"`
		}
		if !readDraftJSON(w, r, &in) {
			return
		}
		if strings.TrimSpace(in.CheckID) == "" {
			respond(w, r, nil, app.Invalid("missing_check_id", "pass a saved draft check id", "check_id is required"))
			return
		}
		result, err := svc.RenderDraft(in.CheckID, in.Channel)
		respond(w, r, result, err)
	})
	mux.HandleFunc("POST /api/draft/check", func(w http.ResponseWriter, r *http.Request) {
		checkDraft(w, r, svc)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete} {
			request := r.Clone(r.Context())
			request.Method = method
			if _, found := mux.Handler(request); found != "/api/" {
				w.Header().Set("Allow", method)
				problem(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Unsupported HTTP method.", "Use "+method+" for this endpoint.")
				return
			}
		}
		problem(w, r, http.StatusNotFound, "not_found", "Unknown API endpoint.", "Open the a2h UI at /.")
	})
	files := http.FileServerFS(assets)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			problem(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Unsupported HTTP method.", "Open the a2h UI at /.")
			return
		}
		files.ServeHTTP(w, r)
	})
	return mux
}

func checkSelection(to []string, scenario string) error {
	if len(to) == 0 || strings.TrimSpace(scenario) == "" {
		return app.Invalid("missing_selection", "Select a recipient and a scenario.", "A recipient and scenario are required.")
	}
	for _, id := range to {
		if strings.TrimSpace(id) == "" {
			return app.Invalid("missing_selection", "Select a recipient and a scenario.", "A recipient is required.")
		}
	}
	return nil
}

func checkRecipients(to []string) error {
	if len(to) == 0 {
		return app.Invalid("missing_selection", "Select a recipient.", "A recipient is required.")
	}
	for _, id := range to {
		if strings.TrimSpace(id) == "" {
			return app.Invalid("missing_selection", "Select a recipient.", "A recipient is required.")
		}
	}
	return nil
}

func checkDraft(w http.ResponseWriter, r *http.Request, svc *app.Service) {
	var in struct {
		To       []string        `json:"to"`
		Scenario string          `json:"scenario"`
		Channel  string          `json:"channel"`
		Draft    json.RawMessage `json:"draft"`
		Record   bool            `json:"record"` // opt in to saving a check for draft render
		Brief    string          `json:"brief"`  // brief_etag the draft was written from
		Judge    *bool           `json:"judge"`  // false: hard rules only, at once (judge_deferred)
		// Identity is a signature for this message only (agent or
		// as_user), with what the user said; recorded via web.
		Identity string `json:"identity"`
		Said     string `json:"said"`
	}
	if !readDraftJSON(w, r, &in) {
		return
	}
	// A draft check may leave the scenario out (a short reply: general and
	// personal rules only).
	if err := checkRecipients(in.To); err != nil {
		respond(w, r, nil, err)
		return
	}
	var idr *app.IdentityRequest
	if in.Identity != "" {
		idr = &app.IdentityRequest{Mode: in.Identity, Said: in.Said, Via: domain.ViaWeb}
	}
	report, err := svc.DraftCheck(app.DraftCheckInput{To: in.To, Scenario: in.Scenario, Channel: in.Channel, Draft: in.Draft, File: "draft.json", Brief: in.Brief, Record: in.Record,
		SkipJudge: in.Judge != nil && !*in.Judge, Identity: idr})
	respond(w, r, report, err)
}

func readDraftJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		problem(w, r, http.StatusUnsupportedMediaType, "invalid_content_type", "Expected a JSON request.", "Set Content-Type to application/json.")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(out)
	if err == nil {
		switch extra := decoder.Decode(new(json.RawMessage)); {
		case extra == io.EOF:
		case extra == nil:
			err = errors.New("unexpected trailing data")
		default:
			err = extra
		}
	}
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			problem(w, r, http.StatusRequestEntityTooLarge, "request_too_large", "Draft requests are limited to 1 MiB.", "Shorten the draft.")
			return false
		}
		problem(w, r, http.StatusBadRequest, "invalid_request", "Could not read the draft check request.", "Send a single JSON object with the endpoint’s fields.")
		return false
	}
	return true
}

// Mask platform identities at the UI boundary as well as phone and email.
func maskPlatformIDs(contact *app.ContactView) {
	for i := range contact.Identities {
		identity := &contact.Identities[i]
		if !identity.Masked {
			identity.Value, identity.Masked = "••••", true
		}
	}
	maskAccounts(contact.Accounts)
}

func maskAccounts(accounts []app.AccountView) {
	for i := range accounts {
		account := &accounts[i]
		for field := range account.Fields {
			if domain.IsIDField(account.Platform, field) && !domain.Contains(account.Masked, field) {
				account.Fields[field] = "••••"
				account.Masked = append(account.Masked, field)
			}
		}
		sort.Strings(account.Masked)
	}
}

type apiError struct {
	Code       string            `json:"error"`
	Message    string            `json:"message"`
	Suggestion string            `json:"suggestion"`
	Retryable  bool              `json:"retryable"`
	Input      map[string]string `json:"input"`
	Details    any               `json:"details,omitempty"`
}

func respond(w http.ResponseWriter, r *http.Request, value any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, value)
		return
	}
	var e *app.Error
	if !errors.As(err, &e) {
		problem(w, r, http.StatusInternalServerError, "internal", "The request failed.", "Check the local a2h database.")
		return
	}
	status := http.StatusInternalServerError
	switch e.Kind {
	case app.KindInvalid:
		status = http.StatusBadRequest
	case app.KindNotFound:
		status = http.StatusNotFound
	case app.KindConflict:
		status = http.StatusConflict
	}
	writeJSON(w, status, apiError{Code: e.Code, Message: e.Message, Suggestion: e.Suggestion, Input: requestInput(r), Details: e.Details})
}

func problem(w http.ResponseWriter, r *http.Request, status int, code, message, suggestion string) {
	writeJSON(w, status, apiError{Code: code, Message: message, Suggestion: suggestion, Input: requestInput(r)})
}

func requestInput(r *http.Request) map[string]string {
	// Query and body can contain private text and the startup capability.
	return map[string]string{"method": r.Method, "path": r.URL.Path}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// readJSON decodes a small JSON request body into v, rejecting unknown
// fields; on failure it writes the problem and returns false.
func readJSON(w http.ResponseWriter, r *http.Request, v any, shape string) bool {
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		problem(w, r, http.StatusUnsupportedMediaType, "invalid_content_type", "Expected a JSON request.", "Set Content-Type to application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		problem(w, r, http.StatusBadRequest, "invalid_request", "Could not read the request.", shape)
		return false
	}
	return true
}
