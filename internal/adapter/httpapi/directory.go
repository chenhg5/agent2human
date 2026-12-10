package httpapi

import (
	"net/http"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

func registerDirectoryRoutes(mux *http.ServeMux, svc *app.Service) {
	mux.HandleFunc("GET /api/groups", func(w http.ResponseWriter, r *http.Request) {
		groups, err := svc.ListGroups(r.URL.Query().Get("kind"), false)
		for i := range groups {
			maskAccounts(groups[i].Accounts)
		}
		respond(w, r, groups, err)
	})
	mux.HandleFunc("GET /api/groups/{id}/accounts", func(w http.ResponseWriter, r *http.Request) {
		reveal := r.URL.Query().Get("reveal") == "1"
		group, err := svc.GetGroup(r.PathValue("id"), reveal)
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		respond(w, r, accountResponse(r, group.Accounts, reveal), nil)
	})
	mux.HandleFunc("GET /api/sensitivity", func(w http.ResponseWriter, r *http.Request) {
		categories, err := svc.ListSensitivity()
		respond(w, r, categories, err)
	})
	mux.HandleFunc("GET /api/attributes", func(w http.ResponseWriter, r *http.Request) {
		attributes, err := svc.ListAttributes()
		respond(w, r, attributes, err)
	})
	mux.HandleFunc("GET /api/find", func(w http.ResponseWriter, r *http.Request) {
		result, err := svc.FindAbout(r.URL.Query().Get("about"), "")
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		for i := range result.Candidates {
			result.Candidates[i].Accounts = nil
			result.Candidates[i].Identities = nil
		}
		respond(w, r, result, nil)
	})
}

func contactAccounts(w http.ResponseWriter, r *http.Request, svc *app.Service) {
	reveal := r.URL.Query().Get("reveal") == "1"
	contact, err := svc.GetContact(r.PathValue("id"), reveal)
	if err != nil {
		respond(w, r, nil, err)
		return
	}
	respond(w, r, accountResponse(r, contact.Accounts, reveal), nil)
}

func accountResponse(r *http.Request, accounts []app.AccountView, reveal bool) []app.AccountView {
	if platform := domain.CanonicalPlatform(r.URL.Query().Get("platform")); platform != "" {
		filtered := make([]app.AccountView, 0)
		for _, account := range accounts {
			if account.Platform == platform {
				filtered = append(filtered, account)
			}
		}
		accounts = filtered
	}
	if !reveal {
		maskAccounts(accounts)
	}
	return accounts
}
