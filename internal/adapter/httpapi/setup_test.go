package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestSetupEndpointsRequireSession(t *testing.T) {
	_, base, _ := startTestServer(t)
	client := testClient(t)
	for _, req := range []struct{ method, path, body string }{
		{"GET", "/api/setup", ""}, {"POST", "/api/setup/confirm", "{}"},
		{"PATCH", "/api/setup/candidates/cand_0001", `{"role":"peer"}`},
	} {
		res, body := do(t, client, req.method, base+req.path, base, "", req.body, http.StatusUnauthorized)
		if res.Header.Get("Cache-Control") != "no-store" || !strings.Contains(body, "session_required") {
			t.Fatalf("%s %s: %s", req.method, req.path, body)
		}
	}
}

func TestSetupReviewFlow(t *testing.T) {
	entry, base, svc := startTestServer(t)
	client := testClient(t)
	do(t, client, "GET", entry, "", "", "", http.StatusFound)
	do(t, client, "GET", base+"/api/setup", "", "", "", http.StatusNotFound)

	data, err := os.ReadFile("../../../examples/setup/candidates.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetupImport(data, false); err != nil {
		t.Fatal(err)
	}
	res, body := do(t, client, "GET", base+"/api/setup", "", "", "", http.StatusOK)
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("setup view is cacheable")
	}
	var view struct {
		Session    struct{ Status string }
		Done       bool
		Candidates []struct {
			ID, Name, Status string
			Accounts         []struct{ Value string }
		}
	}
	if err := json.Unmarshal([]byte(body), &view); err != nil || view.Session.Status != "collecting" || len(view.Candidates) == 0 {
		t.Fatalf("view: %s", body)
	}
	if strings.Contains(body, "wang.jianguo@example.com") || strings.Contains(body, "ou_example_wang") || strings.Contains(body, "oc_example_pay") || !strings.Contains(body, `"shared_groups":["cand_0021","cand_0022"]`) {
		t.Error("setup view shows identifiers unmasked")
	}
	id := view.Candidates[0].ID
	do(t, client, "PATCH", base+"/api/setup/candidates/"+id, "", "", `{"role":"peer"}`, http.StatusForbidden)
	do(t, client, "PATCH", base+"/api/setup/candidates/"+id, base, "", `{"role":"ceo"}`, http.StatusBadRequest)
	do(t, client, "PATCH", base+"/api/setup/candidates/"+id, base, "", `{"role":"peer","text":"x"}`, http.StatusBadRequest)
	do(t, client, "PATCH", base+"/api/setup/candidates/cand_0999", base, "", `{"role":"peer"}`, http.StatusNotFound)
	_, body = do(t, client, "PATCH", base+"/api/setup/candidates/"+id, base, "", `{"role":"manager","familiarity":"familiar"}`, http.StatusOK)
	if !strings.Contains(body, `"confirmed"`) {
		t.Fatalf("patch: %s", body)
	}
	_, body = do(t, client, "POST", base+"/api/setup/confirm", base, "", "{}", http.StatusOK)
	if err := json.Unmarshal([]byte(body), &view); err != nil || !view.Done || view.Session.Status != "confirmed" {
		t.Fatalf("confirm: %s", body)
	}
	// After confirmation an edit goes straight to the policy.
	do(t, client, "PATCH", base+"/api/setup/candidates/"+id, base, "", `{"familiarity":"close"}`, http.StatusOK)
	_, body = do(t, client, "GET", base+"/api/contacts/c_wang", "", "", "", http.StatusOK)
	if !strings.Contains(body, `"familiarity":"close"`) {
		t.Fatalf("confirmed setup not written: %s", body)
	}
	_, body = do(t, client, "GET", base+"/api/setup", "", "", "", http.StatusOK)
	if err := json.Unmarshal([]byte(body), &view); err != nil || !view.Done {
		t.Fatalf("edit after confirm lost confirmation: %s", body)
	}
}
