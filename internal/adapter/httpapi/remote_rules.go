package httpapi

import (
	"io/fs"
	"net/http"

	"github.com/chenhg5/agent2human/internal/app"
)

// RemoteRules exposes only the existing rule editor and its lookup data to
// an authenticated remote client. Administrative endpoints stay outside this
// boundary, including judge configuration and backup/restore.
func RemoteRules(svc *app.Service, assets fs.FS) http.Handler {
	all := routes(svc.As("web"), assets)
	mux := http.NewServeMux()
	for _, pattern := range []string{
		"GET /api/rules", "GET /api/rules/defaults", "POST /api/rules", "POST /api/rules/restore",
		"PATCH /api/rules/{id}", "DELETE /api/rules/{id}",
		"GET /api/contacts", "GET /api/roles", "GET /api/groups", "GET /api/tags",
		"GET /api/packs", "GET /api/platforms", "GET /api/scopes/{scope}/members",
	} {
		mux.Handle(pattern, all)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := mux.Handler(r)
		// Verify the final route selected by the normal web router as well.
		// This rejects redirects, traversal and overlapping routes.
		if _, actual := all.Handler(r); pattern == "" || pattern != actual {
			problem(w, r, http.StatusNotFound, "remote_workbench_route_unavailable", "This action is unavailable in the remote rules workbench.", "Use the workbench on the hub.")
			return
		}
		mux.ServeHTTP(w, r)
	})
}
