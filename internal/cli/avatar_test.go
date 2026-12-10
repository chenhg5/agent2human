package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
)

var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

func writeBytes(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestContactAvatar(t *testing.T) {
	home := setupHome(t)
	img := writeBytes(t, "me.png", pngBytes)
	if r := run(t, home, "contact", "update", "--id", "c_zhang", "--avatar", img, "--dry-run"); r.code != ExitDryRun || !strings.Contains(r.stdout, `"avatar"`) {
		t.Fatalf("dry run: %d %s", r.code, r.stdout)
	}
	var c struct {
		HasAvatar bool `json:"has_avatar"`
	}
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	if c.HasAvatar {
		t.Fatal("dry run stored the avatar")
	}
	// The type comes from the bytes, never the name; size is capped.
	assertError(t, run(t, home, "contact", "update", "--id", "c_zhang", "--avatar", writeBytes(t, "fake.png", []byte("<svg onload=alert(1)>"))), ExitUsage, "invalid_avatar")
	big := append(append([]byte{}, pngBytes...), bytes.Repeat([]byte{0}, 300<<10)...)
	assertError(t, run(t, home, "contact", "update", "--id", "c_zhang", "--avatar", writeBytes(t, "big.png", big)), ExitUsage, "invalid_avatar")
	assertError(t, run(t, home, "contact", "update", "--id", "c_zhang", "--avatar", img, "--avatar-clear"), ExitUsage, "conflicting_flags")

	ok(t, home, nil, "contact", "update", "--id", "c_zhang", "--avatar", writeBytes(t, "photo.jpeg.png", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10}))
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	if _, err := os.Stat(filepath.Join(home, "avatars", "c_zhang.jpg")); err != nil || !c.HasAvatar {
		t.Fatalf("avatar not stored as jpg: %v %+v", err, c)
	}
	if strings.Contains(run(t, home, "policy", "export").stdout, "avatar") {
		t.Error("the export mentions the avatar")
	}
	ok(t, home, nil, "contact", "update", "--id", "c_zhang", "--avatar-clear")
	ok(t, home, &c, "contact", "get", "--id", "c_zhang")
	if c.HasAvatar {
		t.Fatal("avatar not cleared")
	}
	ok(t, home, nil, "contact", "update", "--id", "c_zhang", "--avatar", img)
	ok(t, home, nil, "contact", "delete", "--id", "c_zhang", "--yes")
	if _, err := os.Stat(filepath.Join(home, "avatars", "c_zhang.png")); err == nil {
		t.Error("deleting the contact kept its avatar")
	}
}

type fakeFetcher struct{ urls []string }

func (f *fakeFetcher) FetchImage(_ context.Context, url string, max int64) ([]byte, error) {
	f.urls = append(f.urls, url)
	if strings.Contains(url, "page") {
		return nil, errors.New("not an image")
	}
	return pngBytes, nil
}

func TestSetupAvatars(t *testing.T) {
	home := initHome(t)
	img := writeBytes(t, "a.png", pngBytes)
	fake := writeBytes(t, "b.png", []byte("GIF89a"))
	file := writeFile(t, "c.json", `{"version":1,"sources":["lark"],"me":{"department":"研发部"},"people":[
 {"name":"甲","department":"研发部","accounts":[{"platform":"lark","field":"open_id","value":"ou_a"}],"avatar_file":"`+img+`"},
 {"name":"乙","department":"研发部","accounts":[{"platform":"lark","field":"open_id","value":"ou_b"}],"avatar_file":"`+fake+`"},
 {"name":"丙","department":"研发部","accounts":[{"platform":"lark","field":"open_id","value":"ou_c"}],"avatar_url":"https://img.example.com/c.png"},
 {"name":"丁","department":"研发部","accounts":[{"platform":"lark","field":"open_id","value":"ou_d"}],"avatar_url":"https://img.example.com/page"}]}`)
	assertError(t, run(t, home, "setup", "import", "--file", writeFile(t, "h.json", `{"version":1,"sources":["lark"],"people":[{"name":"甲","department":"研发部","accounts":[{"platform":"lark","field":"open_id","value":"ou_a"}],"avatar_url":"http://img.example.com/a.png"}]}`)), ExitUsage, "invalid_candidates")

	// Offline by default: the URL is not fetched.
	var imp struct {
		Avatars  int
		Warnings []string
	}
	ok(t, home, &imp, "setup", "import", "--file", file)
	w := strings.Join(imp.Warnings, "\n")
	if imp.Avatars != 1 || !strings.Contains(w, "--fetch-avatars") || !strings.Contains(w, "not a PNG") || strings.Contains(w, "example.com") || strings.Contains(w, fake) {
		t.Fatalf("offline import: %+v", imp)
	}

	// With --fetch-avatars the fetcher is asked; a non-image is refused.
	f := &fakeFetcher{}
	var out, errOut bytes.Buffer
	a := &App{Stdout: &out, Stderr: &errOut, Getenv: func(k string) string {
		if k == "A2H_HOME" {
			return home
		}
		return ""
	}, Stores: sqlite.Factory{}, Fetch: f}
	if code := a.Run([]string{"setup", "import", "--file", file, "--fetch-avatars"}); code != ExitOK {
		t.Fatalf("fetch import: %d %s", code, errOut.String())
	}
	if len(f.urls) != 2 || decode(t, out.String())["avatars"] != float64(2) {
		t.Fatalf("fetched %v: %s", f.urls, out.String())
	}
	ok(t, home, nil, "setup", "apply")
	var list []struct {
		Name      string
		HasAvatar bool `json:"has_avatar"`
	}
	ok(t, home, &list, "contact", "list")
	with := map[string]bool{}
	for _, c := range list {
		with[c.Name] = c.HasAvatar
	}
	if !with["甲"] || with["乙"] || !with["丙"] || with["丁"] {
		t.Fatalf("avatars after apply: %v", with)
	}
	ok(t, home, nil, "setup", "reset")
	if _, err := os.Stat(filepath.Join(home, "avatars", "setup")); err == nil {
		t.Error("reset kept the imported avatars")
	}
}
