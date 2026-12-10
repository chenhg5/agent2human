package httpapi

import (
	"net/http"
	"strconv"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

func contactAccounts(w http.ResponseWriter, r *http.Request, svc *app.Service) {
	query := r.URL.Query()
	reveal := query.Get("reveal") == "1"
	contact, err := svc.GetContact(r.PathValue("id"), reveal)
	if err != nil {
		respond(w, r, nil, err)
		return
	}
	accounts := contact.Accounts
	if platform := domain.CanonicalPlatform(query.Get("platform")); platform != "" {
		accounts = make([]app.AccountView, 0)
		for _, account := range contact.Accounts {
			if account.Platform == platform {
				accounts = append(accounts, account)
			}
		}
	}
	if !reveal {
		maskAccounts(accounts)
	}
	respond(w, r, accounts, nil)
}

type messageSummary struct {
	ID        string   `json:"id"`
	CreatedAt string   `json:"created_at"`
	To        []string `json:"to"`
	Platform  string   `json:"platform"`
	Scenario  string   `json:"scenario"`
	Method    string   `json:"method"`
	Status    string   `json:"status"`
	Flags     []string `json:"flags"`
}

// The timeline needs metadata only. The text is fetched on detail selection,
// and account identifiers are kept behind the dedicated account reveal.
func summarizeMessage(record domain.MessageRecord) messageSummary {
	return messageSummary{
		ID: record.ID, CreatedAt: record.CreatedAt, To: record.To,
		Platform: record.Platform, Scenario: record.Scenario, Method: record.Method, Status: record.Status,
		Flags: append([]string{}, record.Flags()...),
	}
}

func listMessages(w http.ResponseWriter, r *http.Request, svc *app.Service) {
	query := r.URL.Query()
	filter := domain.MessageFilter{To: query.Get("to"), Platform: query.Get("platform"), Flag: query.Get("flag")}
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
	}{
		messageSummary: summarizeMessage(*record),
		Text:           record.Text, CheckID: record.CheckID, Verdict: record.Verdict, PolicyVersion: record.PolicyVersion,
	}
	respond(w, r, out, nil)
}
