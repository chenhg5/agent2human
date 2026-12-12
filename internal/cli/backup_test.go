package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// backupHome is a home with every kind of record a backup carries: people,
// an avatar, a voice example and correction, a check, a logged message and
// an approval. It also holds the files a backup must leave out.
func backupHome(t *testing.T) string {
	t.Helper()
	home := ghostHome(t)
	ok(t, home, nil, "contact", "update", "--id", "c_li", "--avatar", writeBytes(t, "li.png", pngBytes))
	ok(t, home, nil, "voice", "correct", "--to", "c_li", "--original", "李工您好，麻烦您看一下", "--text", "李工，帮看下")
	var c struct {
		CheckID string `json:"check_id"`
	}
	r := run(t, home, "draft", "check", "--to", "c_li", "--file", writeFile(t, "d.json", `{"text": "李工，接口文档周三前给我"}`))
	json.Unmarshal([]byte(r.stdout), &c)
	ok(t, home, nil, "message", "log", "add", "--to", "c_li", "--check-id", c.CheckID, "--method", "human", "--status", "sent", "--text", "李工，接口文档周三前给我")
	for _, f := range []string{"ui.json", "ui_sessions.json", "ui.log", "update.json", "skills.json"} {
		if err := os.WriteFile(filepath.Join(home, f), []byte(`{"secret":"session-token-example"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

type backupOut struct {
	File     string
	Manifest struct {
		SchemaVersion int `json:"schema_version"`
		Counts        map[string]int
		Avatars       int
		Files         []struct{ Name string }
	}
}

// entries lists the names in a backup file.
func entries(t *testing.T, file string) []string {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var out []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, h.Name)
	}
	return out
}

// A backup restored into a new home gives the same data, avatars and voice
// samples included; it holds nothing but the database, avatars and manifest.
func TestBackupRoundTrip(t *testing.T) {
	home := backupHome(t)
	var b backupOut
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	ok(t, home, &b, "backup", "create", "--output", out)
	if fi, err := os.Stat(out); err != nil || fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("backup file: %v %v", fi.Mode(), err)
	}
	if got := strings.Join(entries(t, out), ","); got != "manifest.json,a2h.db,avatars/c_li.png" {
		t.Fatalf("entries: %s", got)
	}
	m := b.Manifest
	if m.SchemaVersion != 26 || m.Avatars != 1 || m.Counts["contacts"] != 3 || m.Counts["voice_corrections"] != 1 || m.Counts["voice_examples"] != 2 || m.Counts["messages"] != 1 || m.Counts["checks"] != 1 || m.Counts["memory_kinds"] != 6 {
		t.Fatalf("manifest: %+v", m)
	}
	assertError(t, run(t, home, "backup", "create", "--output", out), ExitConflict, "file_exists")

	fresh := t.TempDir()
	if r := run(t, fresh, "backup", "restore", "--file", out); r.code != ExitUsage || !strings.Contains(r.stderr, "confirmation_required") {
		t.Fatalf("restore without --yes: %d %s", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(fresh, "a2h.db")); err == nil {
		t.Fatal("a refused restore wrote a database")
	}
	ok(t, fresh, nil, "backup", "restore", "--file", out, "--yes")
	for _, args := range [][]string{{"policy", "export"}, {"contact", "list"}, {"message", "log", "list"}, {"voice", "list"}, {"style", "show"}} {
		a, c := run(t, home, args...), run(t, fresh, args...)
		if a.stdout != c.stdout {
			t.Errorf("%v differs after restore:\n%s\n---\n%s", args, a.stdout, c.stdout)
		}
	}
	got, _ := os.ReadFile(filepath.Join(fresh, "avatars", "c_li.png"))
	if !bytes.Equal(got, pngBytes) {
		t.Fatal("the avatar did not come back")
	}
	for _, f := range []string{"ui.json", "ui_sessions.json", "ui.log", "update.json", "skills.json"} {
		if _, err := os.Stat(filepath.Join(fresh, f)); err == nil {
			t.Errorf("%s came along", f)
		}
	}
	var hist []struct{ Source, Via, Said string }
	ok(t, fresh, &hist, "policy", "history")
	if len(hist) == 0 || !strings.HasPrefix(hist[0].Source, "restore:") {
		t.Fatalf("history: %+v", hist)
	}
}

// Restoring over existing data: the dry run compares and changes nothing,
// the real one backs the current data up first and records the user's words.
func TestRestoreOverExistingData(t *testing.T) {
	home := backupHome(t)
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	ok(t, home, nil, "backup", "create", "--output", out)
	other := initHome(t)
	ok(t, other, nil, "contact", "add", "--id", "c_wu", "--name", "吴工", "--role", "peer")
	before, _ := os.ReadFile(filepath.Join(other, "a2h.db"))
	r := run(t, other, "backup", "restore", "--file", out, "--dry-run")
	var dr struct {
		Details struct {
			Backup, Current map[string]int
		}
	}
	json.Unmarshal([]byte(r.stdout), &dr)
	if r.code != ExitDryRun || dr.Details.Backup["contacts"] != 3 || dr.Details.Current["contacts"] != 1 {
		t.Fatalf("dry run: %d %s", r.code, r.stdout)
	}
	after, _ := os.ReadFile(filepath.Join(other, "a2h.db"))
	if !bytes.Equal(before, after) {
		t.Fatal("the dry run changed the database")
	}
	var res struct {
		AutoBackup string `json:"auto_backup"`
	}
	ok(t, other, &res, "backup", "restore", "--file", out, "--yes", "--via", "chat", "--said", "恢复上周的备份")
	if res.AutoBackup == "" || !strings.HasPrefix(res.AutoBackup, filepath.Join(other, "backups")) {
		t.Fatalf("auto backup: %+v", res)
	}
	if _, err := os.Stat(res.AutoBackup); err != nil {
		t.Fatal(err)
	}
	var list []struct{ File string }
	ok(t, other, &list, "backup", "list")
	if len(list) != 1 || list[0].File != res.AutoBackup {
		t.Fatalf("backup list: %+v", list)
	}
	var hist []struct{ Source, Via, Said string }
	ok(t, other, &hist, "policy", "history")
	if hist[0].Via != "chat" || hist[0].Said != "恢复上周的备份" {
		t.Fatalf("history: %+v", hist[0])
	}
	assertError(t, run(t, other, "contact", "get", "--id", "c_wu"), ExitNotFound, "contact_not_found")
	// The automatic backup brings the replaced data back.
	ok(t, other, nil, "backup", "restore", "--file", res.AutoBackup, "--yes")
	ok(t, other, nil, "contact", "get", "--id", "c_wu")
}

// rebuild writes a backup whose entries are given in order; manifest.json
// is generated with matching checksums unless given.
func rebuild(t *testing.T, dir, file string, files map[string][]byte, order []string, edit func(m map[string]any)) string {
	t.Helper()
	if _, has := files["manifest.json"]; !has {
		var list []map[string]any
		for _, n := range order {
			sum := sha256.Sum256(files[n])
			list = append(list, map[string]any{"name": n, "size": len(files[n]), "sha256": hex.EncodeToString(sum[:])})
		}
		m := map[string]any{"format": 1, "a2h_version": "test", "schema_version": 23, "policy_format": 8, "created_at": "2026-12-11T00:00:00Z", "counts": map[string]int{}, "files": list}
		if edit != nil {
			edit(m)
		}
		files["manifest.json"], _ = json.Marshal(m)
		order = append([]string{"manifest.json"}, order...)
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, n := range order {
		tw.WriteHeader(&tar.Header{Name: n, Mode: 0o600, Size: int64(len(files[n])), Typeflag: tar.TypeReg})
		tw.Write(files[n])
	}
	tw.Close()
	gz.Close()
	p := filepath.Join(dir, file+".tar.gz")
	os.WriteFile(p, buf.Bytes(), 0o600)
	return p
}

// Changed files, paths outside the home, unknown entries and backups from
// a newer a2h are refused; a backup of an older database is upgraded.
func TestRestoreRefusesAndUpgrades(t *testing.T) {
	home := initHome(t)
	db, _ := os.ReadFile(filepath.Join(home, "a2h.db"))
	dir := t.TempDir()
	fresh := t.TempDir()
	tampered := append([]byte{}, db...)
	copy(tampered, make([]byte, 100)) // the SQLite header is gone
	for name, file := range map[string]string{
		"tampered":  rebuild(t, dir, "tampered", map[string][]byte{"a2h.db": db}, []string{"a2h.db"}, func(m map[string]any) { m["files"].([]map[string]any)[0]["sha256"] = strings.Repeat("0", 64) }),
		"traversal": rebuild(t, dir, "traversal", map[string][]byte{"a2h.db": db, "../evil.sh": []byte("x")}, []string{"a2h.db", "../evil.sh"}, nil),
		"unknown":   rebuild(t, dir, "unknown", map[string][]byte{"a2h.db": db, "ui.json": []byte("{}")}, []string{"a2h.db", "ui.json"}, nil),
		"damaged":   rebuild(t, dir, "damaged", map[string][]byte{"a2h.db": tampered}, []string{"a2h.db"}, nil),
		"not_a2h":   writeBytes(t, "n.tar.gz", []byte("hello")),
	} {
		r := run(t, fresh, "backup", "restore", "--file", file, "--dry-run")
		if r.code != ExitUsage || !strings.Contains(r.stderr, "invalid_backup") {
			t.Errorf("%s: %d %s", name, r.code, r.stderr)
		}
		if _, err := os.Stat(filepath.Join(fresh, "a2h.db")); err == nil {
			t.Fatalf("%s left a database", name)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(fresh), "evil.sh")); err == nil {
			t.Fatal("path traversal wrote a file")
		}
	}
	newer := rebuild(t, dir, "newer", map[string][]byte{"a2h.db": db}, []string{"a2h.db"}, func(m map[string]any) { m["schema_version"] = 999 })
	assertError(t, run(t, fresh, "backup", "restore", "--file", newer, "--dry-run"), ExitConflict, "backup_too_new")

	old, _ := os.ReadFile(filepath.Join("testdata", "v0.10.1", "a2h.db"))
	oldFile := rebuild(t, dir, "old", map[string][]byte{"a2h.db": old}, []string{"a2h.db"}, func(m map[string]any) { m["schema_version"] = 21 })
	var res struct{ Migrated bool }
	ok(t, fresh, &res, "backup", "restore", "--file", oldFile, "--yes")
	var v struct {
		SchemaVersion int `json:"schema_version"`
	}
	ok(t, fresh, &v, "version")
	var contacts []map[string]any
	ok(t, fresh, &contacts, "contact", "list")
	if !res.Migrated || v.SchemaVersion != 26 || len(contacts) != 2 {
		t.Fatalf("old backup: %+v schema %d, %d contacts", res, v.SchemaVersion, len(contacts))
	}
	names := []string{}
	for _, c := range contacts {
		names = append(names, c["id"].(string))
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "c_li,c_zhang" {
		t.Fatalf("contacts: %v", names)
	}
}
