package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// Policy export and import, and whole backups, for the page: every route
// needs a session; previews change nothing; restores back up first.
func TestBackupAndPolicyRoutes(t *testing.T) {
	entry, base, svc := startTestServer(t)
	client := testClient(t)
	for _, rt := range []struct{ method, path string }{
		{"GET", "/api/policy/export"}, {"POST", "/api/policy/preview"}, {"POST", "/api/policy/apply"},
		{"GET", "/api/backup"}, {"POST", "/api/backup/preview"}, {"POST", "/api/backup/restore"},
	} {
		do(t, client, rt.method, base+rt.path, base, "", "", http.StatusUnauthorized)
	}
	signInTest(t, client, entry, base, base, http.StatusSeeOther)

	res, yaml := do(t, client, "GET", base+"/api/policy/export", "", "", "", 200)
	if !strings.HasPrefix(yaml, "version: 8\n") || !strings.Contains(res.Header.Get("Content-Disposition"), "a2h-policy.yaml") {
		t.Fatalf("export: %q %.40s", res.Header.Get("Content-Disposition"), yaml)
	}
	_, js := do(t, client, "GET", base+"/api/policy/export?format=json", "", "", "", 200)
	if !strings.HasPrefix(js, "{") {
		t.Fatalf("json export: %.40s", js)
	}
	do(t, client, "GET", base+"/api/policy/export?format=xml", "", "", "", 400)

	edited := strings.Replace(yaml, "\ncontacts:\n", "\ncontacts:\n  - id: c_wu\n    name: 吴工\n    roles: [{role: peer, primary: true}]\n", 1)
	_, before := do(t, client, "GET", base+"/api/policy/version", "", "", "", 200)
	_, pv := do(t, client, "POST", base+"/api/policy/preview?name=team.yaml", base, "", edited, 200)
	if !strings.Contains(pv, `"valid":true`) || !strings.Contains(pv, `"target":"c_wu"`) {
		t.Fatalf("preview: %s", pv)
	}
	if _, after := do(t, client, "GET", base+"/api/policy/version", "", "", "", 200); after != before {
		t.Fatal("the preview changed the policy")
	}
	_, ap := do(t, client, "POST", base+"/api/policy/apply", base, "", edited, 200)
	if !strings.Contains(ap, `"changed":true`) || !strings.Contains(ap, `"via":"web"`) {
		t.Fatalf("apply: %s", ap)
	}
	_, bad := do(t, client, "POST", base+"/api/policy/preview", base, "", "roles: [", 400)
	if !strings.Contains(bad, "invalid_policy") {
		t.Fatalf("bad pack: %s", bad)
	}
	do(t, client, "POST", base+"/api/policy/apply", base, "", "", 400)

	res, backup := do(t, client, "GET", base+"/api/backup", "", "", "", 200)
	if res.Header.Get("Content-Type") != "application/gzip" || !strings.Contains(res.Header.Get("Content-Disposition"), "a2h-backup-") || len(backup) < 100 {
		t.Fatalf("backup download: %v %d bytes", res.Header, len(backup))
	}
	_, prev := do(t, client, "POST", base+"/api/backup/preview?name=b.tar.gz", base, "", backup, 200)
	if !strings.Contains(prev, `"dry_run":true`) || !strings.Contains(prev, `"backup":{`) {
		t.Fatalf("backup preview: %s", prev)
	}
	_, nc := do(t, client, "POST", base+"/api/backup/restore", base, "", backup, 400)
	if !strings.Contains(nc, "confirmation_required") {
		t.Fatalf("restore without confirm: %s", nc)
	}
	_, rs := do(t, client, "POST", base+"/api/backup/restore?confirm=1&name=b.tar.gz", base, "", backup, 200)
	if !strings.Contains(rs, `"auto_backup":"`+svc.Home) || !strings.Contains(rs, `"source":"restore:b.tar.gz"`) || !strings.Contains(rs, `"via":"web"`) {
		t.Fatalf("restore: %s", rs)
	}
	_, junk := do(t, client, "POST", base+"/api/backup/preview", base, "", "not a backup", 400)
	if !strings.Contains(junk, "invalid_backup") {
		t.Fatalf("junk: %s", junk)
	}
	// The restored data is what the page reads next.
	_, c := do(t, client, "GET", base+"/api/contacts/c_wu", "", "", "", 200)
	if !strings.Contains(c, "吴工") {
		t.Fatalf("after restore: %s", c)
	}
}
