package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/app"
)

func TestUICommand(t *testing.T) {
	const entry = "http://127.0.0.1:8080/?token=test"
	home := t.TempDir()
	var out, errOut bytes.Buffer
	var calls int
	var pages []string
	a := &App{
		Stdout: &out, Stderr: &errOut, Stores: sqlite.Factory{},
		Getenv: func(key string) string {
			if key == "A2H_HOME" {
				return home
			}
			return ""
		},
		UI: func(svc *app.Service, o UIOptions, announce func(string, int) error) error {
			port, noOpen, page := o.Port, o.NoOpen, o.Page
			calls++
			pages = append(pages, page)
			if svc == nil || port != 8080 || !noOpen {
				t.Fatalf("unexpected UI startup parameters: service=%p port=%d no-open=%v", svc, port, noOpen)
			}
			return announce(entry, 1234)
		},
	}
	if code := a.Run([]string{"ui", "--help"}); code != ExitOK || !strings.Contains(out.String(), "--no-open") {
		t.Fatalf("help: exit %d, stdout %q, stderr %q", code, &out, &errOut)
	}
	out.Reset()
	if code := a.Run([]string{"schema", "ui"}); code != ExitOK || !strings.Contains(out.String(), "\"port\"") {
		t.Fatalf("schema: exit %d, stdout %q, stderr %q", code, &out, &errOut)
	}
	out.Reset()
	if code := a.Run([]string{"ui", "--no-open", "--port", "8080"}); code != ExitOK || calls != 1 {
		t.Fatalf("startup: exit %d, called %d times, stderr %q", code, calls, &errOut)
	}
	startup := decode(t, out.String())
	if startup["url"] != entry || startup["pid"] != float64(1234) {
		t.Fatalf("unexpected startup response: %v", startup)
	}
	out.Reset()
	if code := a.Run([]string{"ui", "--no-open", "--port", "8080", "--format", "text"}); code != ExitOK || out.String() != entry+"\n" {
		t.Fatalf("text startup: exit %d, stdout %q, stderr %q", code, &out, &errOut)
	}
	out.Reset()
	if code := a.Run([]string{"ui", "--no-open", "--port", "8080", "--page", "setup"}); code != ExitOK || pages[len(pages)-1] != "setup" {
		t.Fatalf("--page setup: exit %d, pages %v, stderr %q", code, pages, &errOut)
	}
	out.Reset()
	if code := a.Run([]string{"setup", "review", "--no-open", "--port", "8080"}); code != ExitOK || pages[len(pages)-1] != "setup" {
		t.Fatalf("setup review: exit %d, pages %v, stderr %q", code, pages, &errOut)
	}
	assertError(t, run(t, home, "ui", "--port", "65536"), ExitUsage, "invalid_port")
}
