package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestStyleExampleEndpoints(t *testing.T) {
	entry, base, _ := startTestServer(t)
	client := testClient(t)
	for _, req := range []struct{ method, path, body string }{
		{"GET", "/api/style", ""}, {"POST", "/api/style/examples", `{"text":"收到"}`},
		{"DELETE", "/api/style/examples/se_0001", ""}, {"POST", "/api/contacts/c_li/confirm", ""},
	} {
		_, body := do(t, client, req.method, base+req.path, base, "", req.body, http.StatusUnauthorized)
		if !strings.Contains(body, "session_required") {
			t.Fatalf("%s %s: %s", req.method, req.path, body)
		}
	}
	signInTest(t, client, entry, base, base, http.StatusSeeOther)

	do(t, client, "POST", base+"/api/style/examples", "", "", `{"text":"收到"}`, http.StatusForbidden)
	do(t, client, "POST", base+"/api/style/examples", base, "", `{"text":"收到","extra":1}`, http.StatusBadRequest)
	_, body := do(t, client, "POST", base+"/api/style/examples", base, "", `{"text":"`+strings.Repeat("长", 51)+`"}`, http.StatusBadRequest)
	if !strings.Contains(body, "example_too_long") {
		t.Fatalf("too long: %s", body)
	}
	do(t, client, "POST", base+"/api/style/examples", base, "", `{"text":"收到","contact":"c_nobody"}`, http.StatusNotFound)
	_, body = do(t, client, "POST", base+"/api/style/examples", base, "", `{"text":"收到，我看下","contact":"c_li"}`, http.StatusOK)
	var added struct {
		Example struct{ ID, Contact, Text string }
	}
	if err := json.Unmarshal([]byte(body), &added); err != nil || added.Example.ID == "" || added.Example.Contact != "c_li" {
		t.Fatalf("add: %s", body)
	}
	for i := 1; i < 5; i++ {
		do(t, client, "POST", base+"/api/style/examples", base, "", `{"text":"例句`+string(rune('0'+i))+`","contact":"c_li"}`, http.StatusOK)
	}
	_, body = do(t, client, "POST", base+"/api/style/examples", base, "", `{"text":"第六句","contact":"c_li"}`, http.StatusConflict)
	if !strings.Contains(body, "too_many_examples") {
		t.Fatalf("limit: %s", body)
	}
	res, body := do(t, client, "GET", base+"/api/style?contact=c_li", "", "", "", http.StatusOK)
	if res.Header.Get("Cache-Control") != "no-store" || !strings.Contains(body, "收到，我看下") {
		t.Fatalf("show: %s", body)
	}
	do(t, client, "DELETE", base+"/api/style/examples/"+added.Example.ID, "", "", "", http.StatusForbidden)
	do(t, client, "DELETE", base+"/api/style/examples/"+added.Example.ID, base, "", "", http.StatusOK)
	_, body = do(t, client, "DELETE", base+"/api/style/examples/"+added.Example.ID, base, "", "", http.StatusNotFound)
	if !strings.Contains(body, "example_not_found") {
		t.Fatalf("remove twice: %s", body)
	}
}

func TestConfirmContactGuesses(t *testing.T) {
	entry, base, svc := startTestServer(t)
	client := testClient(t)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	data, err := os.ReadFile("../../../examples/setup/candidates.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetupImport(data, false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetupApply(false); err != nil {
		t.Fatal(err)
	}
	type view struct {
		ID              string            `json:"id"`
		ConfirmedByUser bool              `json:"confirmed_by_user"`
		Guessed         map[string]string `json:"guessed"`
		Evidence        []string          `json:"evidence"`
	}
	var list []view
	_, body := do(t, client, "GET", base+"/api/contacts", "", "", "", http.StatusOK)
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, c := range list {
		if len(c.Guessed) > 0 && len(c.Evidence) > 0 && !c.ConfirmedByUser {
			id = c.ID
			break
		}
	}
	if id == "" {
		t.Fatalf("no guessed contact: %s", body)
	}
	do(t, client, "POST", base+"/api/contacts/"+id+"/confirm", "", "", "", http.StatusForbidden)
	do(t, client, "POST", base+"/api/contacts/c_nobody/confirm", base, "", "", http.StatusNotFound)
	var after view
	_, body = do(t, client, "POST", base+"/api/contacts/"+id+"/confirm", base, "", "", http.StatusOK)
	if err := json.Unmarshal([]byte(body), &after); err != nil || !after.ConfirmedByUser || len(after.Guessed) != 0 {
		t.Fatalf("after: %s", body)
	}
	s, err := svc.GetSetup()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range s.Candidates {
		if c.ContactID == id && (c.Status != "confirmed" || !c.ConfirmedByUser) {
			t.Fatalf("candidate not confirmed: %+v", c)
		}
	}
}
