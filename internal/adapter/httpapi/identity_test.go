package httpapi

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// A signature asked for one message: query parameters on the brief, body
// fields on the check (recorded via web); old clients see no change.
func TestIdentityOverrideRoutes(t *testing.T) {
	entry, base, _ := startTestServer(t)
	client := testClient(t)
	signInTest(t, client, entry, base, base, http.StatusSeeOther)
	brief := base + "/api/brief?to=c_zhang&scenario=ask_info"
	_, plain := do(t, client, "GET", brief, "", "", "", 200)
	if strings.Contains(plain, "identity_from") || strings.Contains(plain, "identity_configured") {
		t.Fatalf("plain brief changed: %s", plain)
	}
	// The signed-in user chose it on the page: no words needed.
	_, nb := do(t, client, "GET", brief+"&identity=as_user", "", "", "", 200)
	if !strings.Contains(nb, `"identity_from":"request"`) {
		t.Fatalf("web choice without words: %s", nb)
	}
	_, e := do(t, client, "GET", brief+"&identity=as_user_direct", "", "", "", 400)
	if !strings.Contains(e, "identity_override_limit") {
		t.Fatalf("direct: %s", e)
	}
	_, b := do(t, client, "GET", brief+"&identity=as_user&said="+url.QueryEscape("这条用我的口吻发"), "", "", "", 200)
	if !strings.Contains(b, `"identity":"as_user"`) || !strings.Contains(b, `"identity_from":"request"`) {
		t.Fatalf("as_user brief: %s", b)
	}

	_, ck := do(t, client, "POST", base+"/api/draft/check", base, "", `{"to":["c_zhang"],"scenario":"ask_info","draft":{"text":"张总，好的"},"judge":false}`, 200)
	if strings.Contains(ck, "identity_override") {
		t.Fatalf("plain check changed: %s", ck)
	}
	_, ck = do(t, client, "POST", base+"/api/draft/check", base, "", `{"to":["c_zhang"],"draft":{"text":"张总，好的"},"judge":false,"identity":"as_user"}`, 200)
	if !strings.Contains(ck, `"identity_override":{"mode":"as_user","configured":"agent"`) || !strings.Contains(ck, `"via":"web"`) || strings.Contains(ck, `"said"`) {
		t.Fatalf("as_user check: %s", ck)
	}
}
