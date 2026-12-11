package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/app"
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
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	do(t, client, "GET", base+"/api/setup", "", "", "", http.StatusNotFound)

	data, err := os.ReadFile("../../../examples/setup/candidates.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetupImport(data, false, false); err != nil {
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
			Values           map[string]string
			Guessed          []string
			ConfirmedByUser  bool `json:"confirmed_by_user"`
			Guess            struct{ Evidence []string }
		}
	}
	if err := json.Unmarshal([]byte(body), &view); err != nil || view.Session.Status != "collecting" || len(view.Candidates) == 0 {
		t.Fatalf("view: %s", body)
	}
	if strings.Contains(body, "wang.jianguo@example.com") || strings.Contains(body, "ou_example_wang") || strings.Contains(body, "oc_example_pay") || !strings.Contains(body, `"shared_groups":["cand_0021","cand_0022"]`) {
		t.Error("setup view shows identifiers unmasked")
	}
	guessed := 0
	for _, c := range view.Candidates {
		if c.Status == "guessed" {
			guessed++
			if len(c.Guessed) == 0 || len(c.Guess.Evidence) == 0 || c.ConfirmedByUser || len(c.Values) == 0 {
				t.Fatalf("guessed candidate without guesses or evidence: %+v", c)
			}
		}
	}
	if guessed == 0 {
		t.Fatal("nothing guessed")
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
	// Before confirming, applied guesses show on the contact as guesses.
	applied, err := svc.SetupApply(false)
	if err != nil || len(applied.Created) == 0 {
		t.Fatal(err)
	}
	created := applied.Created[0]
	_, body = do(t, client, "GET", base+"/api/contacts/"+created, "", "", "", http.StatusOK)
	if !strings.Contains(body, `"confirmed_by_user":false`) || !strings.Contains(body, `"evidence":[`) {
		t.Fatalf("guessed contact: %s", body)
	}
	_, body = do(t, client, "POST", base+"/api/setup/confirm", base, "", "{}", http.StatusOK)
	if err := json.Unmarshal([]byte(body), &view); err != nil || !view.Done || view.Session.Status != "confirmed" {
		t.Fatalf("confirm: %s", body)
	}
	for _, c := range view.Candidates {
		if c.Status == "guessed" || (c.Status == "confirmed" && !c.ConfirmedByUser) {
			t.Fatalf("after confirm all: %+v", c)
		}
	}
	_, body = do(t, client, "GET", base+"/api/contacts/"+created, "", "", "", http.StatusOK)
	if !strings.Contains(body, `"confirmed_by_user":true`) {
		t.Fatalf("confirmed contact: %s", body)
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

func TestContactAvatarEndpoint(t *testing.T) {
	entry, base, svc := startTestServer(t)
	client := testClient(t)
	res, _ := do(t, client, "GET", base+"/api/contacts/c_zhang/avatar", "", "", "", http.StatusUnauthorized)
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("401 without no-store")
	}
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	do(t, client, "GET", base+"/api/contacts/c_zhang/avatar", "", "", "", http.StatusNotFound)
	do(t, client, "GET", base+"/api/contacts/c_nobody/avatar", "", "", "", http.StatusNotFound)
	img := []byte("RIFF\x00\x00\x00\x00WEBPVP8 ")
	path := t.TempDir() + "/a.webp"
	if err := os.WriteFile(path, img, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateContact(app.ContactUpdate{ID: "c_zhang", AvatarFile: path}, false); err != nil {
		t.Fatal(err)
	}
	res, body := do(t, client, "GET", base+"/api/contacts/c_zhang/avatar", "", "", "", http.StatusOK)
	if body != string(img) || res.Header.Get("Content-Type") != "image/webp" || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("avatar response: %q %v", body, res.Header)
	}
	_, body = do(t, client, "GET", base+"/api/contacts/c_zhang", "", "", "", http.StatusOK)
	if !strings.Contains(body, `"has_avatar":true`) {
		t.Fatalf("contact without has_avatar: %s", body)
	}
}
