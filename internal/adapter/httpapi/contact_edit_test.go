package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestEditContact(t *testing.T) {
	entry, base, svc := startTestServer(t)
	client := testClient(t)
	do(t, client, "PATCH", base+"/api/contacts/c_li", base, "", `{"title":"x"}`, http.StatusUnauthorized)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)

	do(t, client, "PATCH", base+"/api/contacts/c_li", "", "", `{"title":"x"}`, http.StatusForbidden)
	do(t, client, "PATCH", base+"/api/contacts/c_li", base, "", `{"title":"x","phone":"1"}`, http.StatusBadRequest)
	do(t, client, "PATCH", base+"/api/contacts/c_nobody", base, "", `{"title":"x"}`, http.StatusNotFound)
	_, body := do(t, client, "PATCH", base+"/api/contacts/c_li", base, "", `{"familiarity":"best_friend"}`, http.StatusBadRequest)
	if !strings.Contains(body, "invalid_familiarity") {
		t.Fatalf("familiarity: %s", body)
	}
	do(t, client, "PATCH", base+"/api/contacts/c_li", base, "", `{"name":"  "}`, http.StatusBadRequest)
	do(t, client, "PATCH", base+"/api/contacts/c_li", base, "", `{"primary_role":"ceo_of_everything"}`, http.StatusNotFound)

	before, err := svc.GetContact("c_li", false)
	if err != nil {
		t.Fatal(err)
	}
	_, body = do(t, client, "PATCH", base+"/api/contacts/c_li", base, "",
		`{"title":"资深后端工程师","notes":"周三下午不开会","familiarity":"close","primary_role":"manager","aliases":["李工","阿李"],"responsibilities":["支付接口"]}`, http.StatusOK)
	var res struct {
		Changed       bool
		PolicyVersion struct{ ID string } `json:"policy_version"`
		Contact       struct {
			Title, Notes, Familiarity string
			PrimaryRole               string `json:"primary_role"`
			Roles                     []struct{ Role string }
			Aliases, Responsibilities []string
		}
	}
	if err := json.Unmarshal([]byte(body), &res); err != nil || !res.Changed || res.PolicyVersion.ID == "" {
		t.Fatalf("edit: %s", body)
	}
	c := res.Contact
	if c.Title != "资深后端工程师" || c.Notes != "周三下午不开会" || c.Familiarity != "close" || c.PrimaryRole != "manager" ||
		strings.Join(c.Aliases, ",") != "李工,阿李" || strings.Join(c.Responsibilities, ",") != "支付接口" {
		t.Fatalf("contact after edit: %+v", c)
	}
	for _, r := range c.Roles {
		if r.Role == before.PrimaryRole && before.PrimaryRole != "manager" {
			t.Fatalf("old primary role %q kept: %+v", before.PrimaryRole, c.Roles)
		}
	}
	_, body = do(t, client, "PATCH", base+"/api/contacts/c_li", base, "", `{"title":"资深后端工程师"}`, http.StatusOK)
	if !strings.Contains(body, `"changed":false`) {
		t.Fatalf("unchanged edit: %s", body)
	}
}

func TestContactAvatarUpload(t *testing.T) {
	entry, base, _ := startTestServer(t)
	client := testClient(t)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAFklEQVR4nGNgYPj/n4GBgYGB4T+QAQAz+AT9IMhcOAAAAABJRU5ErkJggg==")

	do(t, client, "PUT", base+"/api/contacts/c_li/avatar", "", "", string(png), http.StatusForbidden)
	_, body := do(t, client, "PUT", base+"/api/contacts/c_li/avatar", base, "", "not an image", http.StatusBadRequest)
	if !strings.Contains(body, "invalid_avatar") {
		t.Fatalf("bad image: %s", body)
	}
	do(t, client, "PUT", base+"/api/contacts/c_li/avatar", base, "", strings.Repeat("x", 300<<10), http.StatusBadRequest)
	do(t, client, "PUT", base+"/api/contacts/c_nobody/avatar", base, "", string(png), http.StatusNotFound)
	_, body = do(t, client, "PUT", base+"/api/contacts/c_li/avatar", base, "", string(png), http.StatusOK)
	if !strings.Contains(body, `"has_avatar":true`) {
		t.Fatalf("upload: %s", body)
	}
	res, got := do(t, client, "GET", base+"/api/contacts/c_li/avatar", "", "", "", http.StatusOK)
	if got != string(png) || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("avatar: %d bytes, %q", len(got), res.Header.Get("Cache-Control"))
	}
	do(t, client, "DELETE", base+"/api/contacts/c_li/avatar", base, "", "", http.StatusOK)
	do(t, client, "GET", base+"/api/contacts/c_li/avatar", "", "", "", http.StatusNotFound)
}
