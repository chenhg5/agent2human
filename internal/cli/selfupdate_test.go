package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chenhg5/agent2human/internal/adapter/sqlite"
	"github.com/chenhg5/agent2human/internal/adapter/update/github"
	"github.com/chenhg5/agent2human/internal/app"
	upd "github.com/chenhg5/agent2human/internal/update"
	"github.com/chenhg5/agent2human/skills"
)

// fakeReleases is a fake GitHub release API: tests never reach the real
// one. Each release has a package for this platform (unless noPackage),
// whose binary says "a2h <tag>", and a checksums.txt.
type fakeReleases struct {
	srv       *httptest.Server
	mu        sync.Mutex
	latest    string
	notes     string
	files     map[string][]byte // download name -> content
	tags      map[string][]string
	downloads int
}

type fakeRelease struct {
	tag       string
	noBinary  bool // the package lacks the executable
	noPackage bool // no package for this platform
	corrupt   bool // the package does not match its checksum
}

func newFakeReleases(t *testing.T, latest string, rels ...fakeRelease) *fakeReleases {
	t.Helper()
	f := &fakeReleases{latest: latest, notes: "## " + latest + "\n\n- **Self-update.** Update a2h in place.\n- Notices about new versions.\n", files: map[string][]byte{}, tags: map[string][]string{}}
	for _, r := range rels {
		asset := upd.AssetName(r.tag, runtime.GOOS, runtime.GOARCH)
		files := map[string]string{
			"README.md":                       "readme",
			"skills/a2h-setup/SKILL.md":       "setup skill " + r.tag,
			"skills/a2h-communicate/SKILL.md": "communicate skill " + r.tag,
		}
		if !r.noBinary {
			files[upd.BinaryName(runtime.GOOS)] = "a2h " + r.tag
		}
		pkg := makePackage(t, asset, files)
		sum := upd.SHA256(pkg)
		if r.corrupt {
			pkg = append(pkg, 0)
		}
		names := []string{"checksums.txt"}
		f.files[r.tag+"/checksums.txt"] = []byte(sum + "  " + asset + "\n")
		if !r.noPackage {
			names = append(names, asset)
			f.files[r.tag+"/"+asset] = pkg
		}
		f.tags[r.tag] = names
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /releases/latest", func(w http.ResponseWriter, r *http.Request) { f.serveRelease(w, f.latest) })
	mux.HandleFunc("GET /releases/tags/{tag}", func(w http.ResponseWriter, r *http.Request) { f.serveRelease(w, r.PathValue("tag")) })
	mux.HandleFunc("GET /dl/{tag}/{name}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.downloads++
		b, ok := f.files[r.PathValue("tag")+"/"+r.PathValue("name")]
		f.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeReleases) serveRelease(w http.ResponseWriter, tag string) {
	names, ok := f.tags[tag]
	if !ok {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		return
	}
	type asset struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	}
	rel := struct {
		Tag    string  `json:"tag_name"`
		Body   string  `json:"body"`
		URL    string  `json:"html_url"`
		Assets []asset `json:"assets"`
	}{Tag: tag, Body: f.notes, URL: "https://example.com/releases/" + tag}
	for _, n := range names {
		rel.Assets = append(rel.Assets, asset{n, f.srv.URL + "/dl/" + tag + "/" + n})
	}
	json.NewEncoder(w).Encode(rel)
}

func makePackage(t *testing.T, asset string, files map[string]string) []byte {
	t.Helper()
	pkg := strings.TrimSuffix(strings.TrimSuffix(asset, ".zip"), ".tar.gz")
	var buf bytes.Buffer
	if strings.HasSuffix(asset, ".zip") {
		zw := zip.NewWriter(&buf)
		for name, body := range files {
			w, _ := zw.Create(pkg + "/" + name)
			w.Write([]byte(body))
		}
		zw.Close()
		return buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: pkg + "/" + name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// fakeBin stands in for the running executable: a file in a temp dir.
type fakeBin struct {
	path   string
	checks int // background checks started
}

func newFakeBin(t *testing.T) *fakeBin {
	p := filepath.Join(t.TempDir(), "a2h")
	if err := os.WriteFile(p, []byte("a2h old"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &fakeBin{path: p}
}

func (b *fakeBin) Path() (string, error) { return b.path, nil }
func (b *fakeBin) Replace(path string, data []byte) error {
	return os.WriteFile(path, data, 0o755)
}
func (b *fakeBin) CleanupOld(string)                   {}
func (b *fakeBin) CheckInBackground(home string) error { b.checks++; return nil }
func (b *fakeBin) content(t *testing.T) string {
	data, err := os.ReadFile(b.path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// runUpdate runs a2h as version with a fake release server and executable.
func runUpdate(t *testing.T, home, version string, env map[string]string, f *fakeReleases, bin *fakeBin, args ...string) result {
	t.Helper()
	old := Version
	Version = version
	defer func() { Version = old }()
	var out, errOut bytes.Buffer
	all := map[string]string{"A2H_HOME": home}
	for k, v := range env {
		all[k] = v
	}
	a := &App{Stdout: &out, Stderr: &errOut, Getenv: func(k string) string { return all[k] }, Stores: sqlite.Factory{},
		Releases: github.Releases{Base: f.srv.URL}, Bin: bin, Skills: skills.FS}
	code := a.Run(args)
	return result{code, out.String(), errOut.String()}
}

type updateOut struct {
	From, To, Asset, Message, Highlights, Executable string
	UpToDate                                         bool `json:"up_to_date"`
	UpdateAvailable                                  bool `json:"update_available"`
	Verified, Replaced, Downgrade                    bool
	SkillsUpdated                                    []string `json:"skills_updated"`
}

func decodeUpdate(t *testing.T, r result) updateOut {
	t.Helper()
	var u updateOut
	if r.code != ExitOK || json.Unmarshal([]byte(r.stdout), &u) != nil {
		t.Fatalf("exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	return u
}

func TestSelfUpdate(t *testing.T) {
	home := t.TempDir()
	f := newFakeReleases(t, "v0.8.0",
		fakeRelease{tag: "v0.8.0"}, fakeRelease{tag: "v0.7.5"}, fakeRelease{tag: "v0.7.0"},
		fakeRelease{tag: "v0.8.1", noBinary: true}, fakeRelease{tag: "v0.8.2", noPackage: true}, fakeRelease{tag: "v0.8.3", corrupt: true})
	bin := newFakeBin(t)
	up := func(version string, args ...string) result {
		return runUpdate(t, home, version, nil, f, bin, append([]string{"self-update"}, args...)...)
	}

	// --check looks and downloads nothing.
	u := decodeUpdate(t, up("v0.7.0", "--check"))
	if !u.UpdateAvailable || u.To != "v0.8.0" || u.From != "v0.7.0" || u.Replaced || f.downloads != 0 || bin.content(t) != "a2h old" ||
		!strings.Contains(u.Highlights, "Self-update.") {
		t.Fatalf("check: %+v, %d downloads", u, f.downloads)
	}
	// --dry-run says what would happen.
	r := up("v0.7.0", "--dry-run")
	if r.code != ExitDryRun || !strings.Contains(r.stdout, "verify its SHA-256") || bin.content(t) != "a2h old" || f.downloads != 0 {
		t.Fatalf("dry run: %d %s", r.code, r.stdout)
	}

	// Skills installed earlier are updated with the binary; other skills
	// in the same directory are left alone.
	skillDir := t.TempDir()
	os.MkdirAll(filepath.Join(skillDir, "someone-else"), 0o755)
	os.WriteFile(filepath.Join(skillDir, "someone-else", "SKILL.md"), []byte("keep me"), 0o644)
	if r := runUpdate(t, home, "v0.7.0", nil, f, bin, "skills", "install", "--target", skillDir); r.code != ExitOK {
		t.Fatal(r.stderr)
	}
	u = decodeUpdate(t, up("v0.7.0"))
	if !u.Verified || !u.Replaced || u.To != "v0.8.0" || bin.content(t) != "a2h v0.8.0" || len(u.SkillsUpdated) != 1 || u.SkillsUpdated[0] != skillDir ||
		u.Asset != upd.AssetName("v0.8.0", runtime.GOOS, runtime.GOARCH) {
		t.Fatalf("update: %+v", u)
	}
	if b, _ := os.ReadFile(filepath.Join(skillDir, "a2h-setup", "SKILL.md")); string(b) != "setup skill v0.8.0" {
		t.Fatalf("skill not updated: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(skillDir, "someone-else", "SKILL.md")); string(b) != "keep me" {
		t.Fatal("another skill was touched")
	}

	// Already the latest: exit 0, nothing downloaded.
	n := f.downloads
	u = decodeUpdate(t, up("v0.8.0"))
	if !u.UpToDate || u.Replaced || !strings.Contains(u.Message, "已是最新") || f.downloads != n {
		t.Fatalf("up to date: %+v", u)
	}
	// A given version; going back needs --yes.
	u = decodeUpdate(t, up("v0.7.0", "--version", "v0.7.5"))
	if !u.Replaced || bin.content(t) != "a2h v0.7.5" {
		t.Fatalf("--version: %+v", u)
	}
	assertError(t, up("v0.8.0", "--version", "v0.7.0"), ExitUsage, "confirmation_required")
	if bin.content(t) != "a2h v0.7.5" {
		t.Fatal("a refused downgrade changed the binary")
	}
	u = decodeUpdate(t, up("v0.8.0", "--version", "0.7.0", "--yes"))
	if !u.Downgrade || !u.Replaced || bin.content(t) != "a2h v0.7.0" {
		t.Fatalf("downgrade: %+v", u)
	}
	assertError(t, up("v0.7.0", "--version", "v0.6.9"), ExitNotFound, "release_not_found")
	assertError(t, up("v0.7.0", "--version", "newest"), ExitUsage, "invalid_version")

	// Failures leave the old binary in place.
	e := assertError(t, up("v0.7.0", "--version", "v0.8.3"), ExitError, "checksum_mismatch")
	if e["retryable"] != true {
		t.Fatalf("checksum mismatch not retryable: %v", e)
	}
	assertError(t, up("v0.7.0", "--version", "v0.8.1"), ExitError, "package_incomplete")
	assertError(t, up("v0.7.0", "--version", "v0.8.2"), ExitNotFound, "package_not_found")
	if bin.content(t) != "a2h v0.7.0" {
		t.Fatalf("a failed update changed the binary: %q", bin.content(t))
	}
	// No network: retryable, nothing changed.
	f.srv.Close()
	e = assertError(t, up("v0.7.0"), ExitError, "release_lookup_failed")
	if e["retryable"] != true || bin.content(t) != "a2h v0.7.0" {
		t.Fatalf("offline: %v", e)
	}
}

func TestSkillsCommands(t *testing.T) {
	home, user := t.TempDir(), t.TempDir()
	f := newFakeReleases(t, "v0.8.0")
	bin := newFakeBin(t)
	env := map[string]string{"HOME": user}
	sk := func(args ...string) result {
		return runUpdate(t, home, "v0.7.0", env, f, bin, append([]string{"skills"}, args...)...)
	}
	assertError(t, sk("install"), ExitUsage, "missing_flag")
	if r := sk("install", "--target", "claude", "--dry-run"); r.code != ExitDryRun {
		t.Fatalf("dry run: %d %s", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(user, ".claude")); err == nil {
		t.Fatal("dry run wrote files")
	}
	var in app.SkillsInstallResult
	if r := sk("install", "--target", "claude"); r.code != ExitOK || json.Unmarshal([]byte(r.stdout), &in) != nil {
		t.Fatalf("install: %d %s", r.code, r.stderr)
	}
	claude := filepath.Join(user, ".claude", "skills")
	if in.Dir != claude || !in.Recorded || in.Files < 2 {
		t.Fatalf("install: %+v", in)
	}
	// The installed files are the ones in skills/.
	fs.WalkDir(skills.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		want, _ := fs.ReadFile(skills.FS, p)
		if got, _ := os.ReadFile(filepath.Join(claude, filepath.FromSlash(p))); !bytes.Equal(got, want) {
			t.Errorf("%s differs", p)
		}
		return nil
	})
	codex := filepath.Join(user, ".agents", "skills")
	if r := sk("install", "--target", "codex"); r.code != ExitOK {
		t.Fatal(r.stderr)
	}
	var list []app.SkillDir
	if r := sk("list"); r.code != ExitOK || json.Unmarshal([]byte(r.stdout), &list) != nil || len(list) != 2 || !list[0].UpToDate || !list[1].Installed {
		t.Fatalf("list: %s", r.stdout)
	}
	// A changed file shows as out of date; update puts it back.
	os.WriteFile(filepath.Join(claude, "a2h-setup", "SKILL.md"), []byte("edited"), 0o644)
	os.WriteFile(filepath.Join(claude, "a2h-setup", "stale.md"), []byte("old file"), 0o644)
	var after []app.SkillDir
	json.Unmarshal([]byte(sk("list").stdout), &after)
	if after[1].Dir != claude || after[1].UpToDate || !after[0].UpToDate { // sorted: .agents, .claude
		t.Fatalf("edited skill still up to date: %+v", after)
	}
	os.RemoveAll(codex)
	var upd app.SkillsUpdateResult
	if r := sk("update"); r.code != ExitOK || json.Unmarshal([]byte(r.stdout), &upd) != nil {
		t.Fatal(r.stderr)
	}
	if len(upd.Updated) != 1 || upd.Updated[0] != claude || len(upd.Missing) != 1 || upd.Missing[0] != codex {
		t.Fatalf("update: %+v", upd)
	}
	if _, err := os.Stat(filepath.Join(claude, "a2h-setup", "stale.md")); err == nil {
		t.Fatal("stale file kept in an a2h skill folder")
	}
	json.Unmarshal([]byte(sk("list").stdout), &after)
	if !after[1].UpToDate {
		t.Fatalf("not restored: %+v", after)
	}
}

type briefNotices struct {
	Notices []app.Notice `json:"notices"`
}

func TestUpdateNotices(t *testing.T) {
	home := judgeHome(t)
	f := newFakeReleases(t, "v0.8.0", fakeRelease{tag: "v0.8.0"})
	bin := newFakeBin(t)
	cmd := func(env map[string]string, args ...string) result {
		return runUpdate(t, home, "v0.7.0", env, f, bin, args...)
	}
	brief := func(env map[string]string) briefNotices {
		t.Helper()
		var b briefNotices
		r := cmd(env, "brief", "get", "--to", "c_zhang", "--scenario", "push_back")
		if r.code != ExitOK || json.Unmarshal([]byte(r.stdout), &b) != nil {
			t.Fatalf("brief: %d %s %s", r.code, r.stdout, r.stderr)
		}
		return b
	}
	// Off: no check, no notice.
	brief(map[string]string{NoUpdateCheckEnv: "1"})
	if bin.checks != 0 {
		t.Fatal("A2H_NO_UPDATE_CHECK started a check")
	}
	// First command: the check starts in the background; nothing known yet.
	if b := brief(nil); len(b.Notices) != 0 || bin.checks != 1 {
		t.Fatalf("first: %+v, %d checks", b, bin.checks)
	}
	// Right after, no second check (one attempt an hour, one check a day).
	brief(nil)
	if bin.checks != 1 {
		t.Fatalf("checked again: %d", bin.checks)
	}
	// The background check is `self-update --check`; it fills the cache.
	decodeUpdate(t, cmd(nil, "self-update", "--check"))
	if f.downloads != 0 {
		t.Fatal("the check downloaded something")
	}
	b := brief(nil)
	if len(b.Notices) != 1 || b.Notices[0].Code != "update_available" || b.Notices[0].Latest != "v0.8.0" || b.Notices[0].Current != "v0.7.0" ||
		!strings.Contains(b.Notices[0].Message, "Self-update.") || !strings.Contains(b.Notices[0].Message, "a2h self-update") {
		t.Fatalf("notice: %+v", b)
	}
	// Once a day per version: not again in brief, draft check or setup status.
	if r := cmd(nil, "setup", "import", "--file", writeFile(t, "h.json", `{"version":1,"sources":["lark"],"people":[{"name":"甲","department":"研发部","accounts":[{"platform":"lark","field":"open_id","value":"ou_a"}]}]}`)); r.code != ExitOK {
		t.Fatal(r.stderr)
	}
	if b := brief(nil); len(b.Notices) != 0 {
		t.Fatalf("notice repeated: %+v", b)
	}
	for _, args := range [][]string{{"setup", "status"}, {"draft", "check", "--to", "c_zhang", "--scenario", "push_back", "--file", writeFile(t, "d.json", `{"text": "`+politeBoss+`"}`)}} {
		if r := cmd(nil, args...); r.stdout == "" || strings.Contains(r.stdout, "notices") {
			t.Fatalf("%v repeated the notice: %s", args, r.stdout)
		}
	}
	if bin.checks != 1 {
		t.Fatalf("a fresh check was repeated: %d", bin.checks)
	}
	// The next day it shows again (setup status carries it too), and a
	// check a day old is due again.
	cache := filepath.Join(home, app.UpdateFile)
	var c map[string]any
	data, _ := os.ReadFile(cache)
	json.Unmarshal(data, &c)
	yesterday := time.Now().Add(-25 * time.Hour).UTC()
	c["notified"] = map[string]string{"v0.8.0": yesterday.Format("2006-01-02")}
	c["checked_at"], c["attempted_at"] = yesterday.Format(time.RFC3339), yesterday.Format(time.RFC3339)
	data, _ = json.Marshal(c)
	os.WriteFile(cache, data, 0o600)
	r := cmd(nil, "setup", "status")
	if r.code != ExitOK || !strings.Contains(r.stdout, `"update_available"`) || bin.checks != 2 {
		t.Fatalf("next day: %d checks\n%s%s", bin.checks, r.stdout, r.stderr)
	}
	// a2h version shows what the last check found.
	var v VersionInfo
	if r := cmd(nil, "version"); json.Unmarshal([]byte(r.stdout), &v) != nil || v.Latest != "v0.8.0" || !v.UpdateAvailable {
		t.Fatalf("version: %s", r.stdout)
	}
	if r := cmd(map[string]string{NoUpdateCheckEnv: "1"}, "version"); strings.Contains(r.stdout, "v0.8.0") {
		t.Fatalf("version with checks off: %s", r.stdout)
	}
	// Text output has no notices.
	if r := cmd(nil, "brief", "get", "--to", "c_zhang", "--scenario", "push_back", "--format", "text"); strings.Contains(r.stdout, "notices") {
		t.Fatal("text output with notices")
	}
}
