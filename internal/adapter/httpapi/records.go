package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

type messageSummary struct {
	ID        string   `json:"id"`
	CreatedAt string   `json:"created_at"`
	To        []string `json:"to"`
	Platform  string   `json:"platform"`
	Scenario  string   `json:"scenario"`
	Method    string   `json:"method"`
	Status    string   `json:"status"`
	Flags     []string `json:"flags"`
	Identity  string   `json:"identity,omitempty"`
	Preview   string   `json:"preview,omitempty"`
}

// The timeline needs metadata and the start of the text (the full text is
// fetched on detail selection); account identifiers stay behind the
// dedicated account reveal.
func summarizeMessage(record domain.MessageRecord) messageSummary {
	return messageSummary{
		ID: record.ID, CreatedAt: record.CreatedAt, To: record.To,
		Platform: record.Platform, Scenario: record.Scenario, Method: record.Method, Status: record.Status,
		Flags: append([]string{}, record.Flags()...), Identity: record.Identity, Preview: preview(record.Text),
	}
}

// previewRunes is how much of a message the list shows.
const previewRunes = 140

func preview(text *string) string {
	if text == nil {
		return ""
	}
	runes := []rune(strings.Join(strings.Fields(*text), " "))
	if len(runes) <= previewRunes {
		return string(runes)
	}
	return string(runes[:previewRunes]) + "…"
}

func listMessages(w http.ResponseWriter, r *http.Request, svc *app.Service) {
	query := r.URL.Query()
	filter := domain.MessageFilter{To: query.Get("to"), Platform: query.Get("platform"), Flag: query.Get("flag"), Identity: query.Get("identity"), Text: query.Get("q")}
	if query.Has("limit") {
		limit, err := strconv.Atoi(query.Get("limit"))
		if err != nil || limit <= 0 {
			respond(w, r, nil, app.Invalid("invalid_limit", "Use a positive whole number for limit.", "Limit must be a positive whole number."))
			return
		}
		filter.Limit = limit
	}
	records, err := svc.ListMessages(filter)
	if err != nil {
		respond(w, r, nil, err)
		return
	}
	out := make([]messageSummary, len(records))
	for i, record := range records {
		out[i] = summarizeMessage(record)
	}
	respond(w, r, out, nil)
}

func getMessage(w http.ResponseWriter, r *http.Request, svc *app.Service) {
	record, err := svc.GetMessage(r.PathValue("id"))
	if err != nil {
		respond(w, r, nil, err)
		return
	}
	// The service stores a snapshot of the linked check's verdict and version
	// when the message is logged. The UI shows that historical result.
	out := struct {
		messageSummary
		Text          *string `json:"text"`
		CheckID       string  `json:"check_id,omitempty"`
		Verdict       string  `json:"verdict,omitempty"`
		PolicyVersion string  `json:"policy_version,omitempty"`
		JudgedBy      string  `json:"judged_by,omitempty"` // who judged tone for the linked check
		ApprovedBy    string  `json:"approved_by,omitempty"`
		ApprovedAt    string  `json:"approved_at,omitempty"`
		ApprovalID    string  `json:"approval_id,omitempty"`
		Edited        bool    `json:"approval_edited,omitempty"` // the user edited the text when approving
	}{
		messageSummary: summarizeMessage(*record),
		Text:           record.Text, CheckID: record.CheckID, Verdict: record.Verdict, PolicyVersion: record.PolicyVersion,
		JudgedBy: svc.MessageJudgedBy(record), ApprovedBy: record.ApprovedBy, ApprovedAt: record.ApprovedAt, ApprovalID: record.ApprovalID,
	}
	if record.ApprovalID != "" {
		if a, err := svc.GetApproval(record.ApprovalID); err == nil {
			out.Edited = a.Edited
		}
	}
	respond(w, r, out, nil)
}
