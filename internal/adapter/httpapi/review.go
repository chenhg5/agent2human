package httpapi

import (
	"net/http"

	"github.com/chenhg5/agent2human/internal/app"
	"github.com/chenhg5/agent2human/internal/domain"
)

func registerReviewRoutes(mux *http.ServeMux, svc *app.Service) {
	mux.HandleFunc("GET /api/review", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ReviewShow()
		respond(w, r, v, err)
	})
	mux.HandleFunc("PUT /api/review/level", func(w http.ResponseWriter, r *http.Request) {
		var in app.ReviewUpdate
		if !readJSON(w, r, &in, "Send scope, level and optionally reason and by.") {
			return
		}
		v, err := svc.ReviewSet(in)
		respond(w, r, v, err)
	})
	mux.HandleFunc("PUT /api/review/settings", func(w http.ResponseWriter, r *http.Request) {
		var in domain.ReviewSettings
		if !readJSON(w, r, &in, "Send the five review thresholds and optionally min_global_contacts and min_role_contacts.") {
			return
		}
		v, err := svc.ReviewConfigure(in)
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/review/stats", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ReviewStats(r.URL.Query().Get("scope"), r.URL.Query().Get("since"))
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/review/ratings", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ReviewRatings()
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/review/ratings", func(w http.ResponseWriter, r *http.Request) {
		var in app.ReviewRateInput
		if !readJSON(w, r, &in, "Send message_id, good and a reason for negative feedback.") {
			return
		}
		v, err := svc.ReviewRate(in)
		respond(w, r, v, err)
	})
	mux.HandleFunc("GET /api/review/proposals", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ReviewProposals()
		respond(w, r, v, err)
	})
	mux.HandleFunc("POST /api/review/proposals/{id}/confirm", func(w http.ResponseWriter, r *http.Request) {
		v, err := svc.ReviewConfirm(r.PathValue("id"))
		respond(w, r, v, err)
	})
}
