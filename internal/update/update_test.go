package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
)

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.8.0", "v0.7.0", 1},
		{"v0.7.0", "v0.7.0", 0},
		{"0.7.0", "v0.7.0", 0},
		{"v0.7.1", "v0.7.10", -1},
		{"v1.0.0", "v0.99.99", 1},
		{"v0.8.0-rc.1", "v0.8.0", -1},
		{"v0.8.0-rc.2", "v0.8.0-rc.1", 1},
		{"dev", "v0.1.0", -1},
		{"v0.1.0", "dev", 1},
		{"dev", "", 0},
		{"v0.8", "v0.7.0", -1},                    // not a version
		{"v0.7.0-13-g717ff20-dirty", "v0.7.0", 1}, // built after the tag
		{"v0.7.0-13-g717ff20", "v0.8.0", -1},
		{"v0.8.0-rc.1", "v0.7.0-13-g717ff20", 1},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	if v := Parse("0.8.0"); !v.Valid() || v.Tag() != "v0.8.0" {
		t.Errorf("Parse: %+v", v)
	}
}

func TestNames(t *testing.T) {
	if got := AssetName("v0.8.0", "linux", "arm64"); got != "a2h_0.8.0_linux_arm64.tar.gz" {
		t.Error(got)
	}
	if got := AssetName("v0.8.0", "windows", "amd64"); got != "a2h_0.8.0_windows_amd64.zip" {
		t.Error(got)
	}
	if BinaryName("windows") != "a2h.exe" || BinaryName("darwin") != "a2h" {
		t.Error("binary names")
	}
}

func TestChecksum(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	list := []byte(sum + "  a2h_0.8.0_linux_amd64.tar.gz\n" + strings.Repeat("cd", 32) + " *a2h_0.8.0_windows_amd64.zip\n")
	if got, ok := Checksum(list, "a2h_0.8.0_linux_amd64.tar.gz"); !ok || got != sum {
		t.Errorf("tar.gz: %q %v", got, ok)
	}
	if _, ok := Checksum(list, "a2h_0.8.0_windows_amd64.zip"); !ok {
		t.Error("binary-mode line")
	}
	if _, ok := Checksum(list, "a2h_0.8.0_darwin_arm64.tar.gz"); ok {
		t.Error("absent file found")
	}
	if SHA256([]byte("abc")) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Error("sha256")
	}
}

// buildPackage builds a release package in memory: files are paths under the
// package folder.
func buildPackage(t testing.TB, asset string, files map[string]string) []byte {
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

func TestExtract(t *testing.T) {
	files := map[string]string{
		"a2h":                             "new binary",
		"a2h.exe":                         "windows binary",
		"README.md":                       "readme",
		"skills/a2h-setup/SKILL.md":       "setup skill",
		"skills/a2h-communicate/SKILL.md": "communicate skill",
		"skills/a2h-communicate/ref/x.md": "nested",
		"skills/embed.go":                 "package skills",
		"skills/other-skill/SKILL.md":     "not ours",
	}
	for _, c := range []struct{ asset, goos, bin string }{
		{"a2h_0.8.0_linux_amd64.tar.gz", "linux", "new binary"},
		{"a2h_0.8.0_windows_amd64.zip", "windows", "windows binary"},
	} {
		p, err := Extract(buildPackage(t, c.asset, files), c.asset, strings.TrimSuffix(strings.TrimSuffix(c.asset, ".zip"), ".tar.gz"), c.goos)
		if err != nil {
			t.Fatalf("%s: %v", c.asset, err)
		}
		if string(p.Binary) != c.bin {
			t.Errorf("%s binary: %q", c.asset, p.Binary)
		}
		if len(p.Skills) != 3 || string(p.Skills["a2h-communicate/ref/x.md"]) != "nested" || p.Skills["other-skill/SKILL.md"] != nil {
			t.Errorf("%s skills: %v", c.asset, p.Skills)
		}
	}
	// No binary: an error. Not an archive: an error.
	asset := "a2h_0.8.0_linux_amd64.tar.gz"
	if _, err := Extract(buildPackage(t, asset, map[string]string{"README.md": "x"}), asset, "a2h_0.8.0_linux_amd64", "linux"); err == nil {
		t.Error("package without binary accepted")
	}
	if _, err := Extract([]byte("not gzip"), asset, "a2h_0.8.0_linux_amd64", "linux"); err == nil {
		t.Error("garbage accepted")
	}
}

func TestHighlights(t *testing.T) {
	notes := "## v0.8.0\n\n- **Self-update.** `a2h self-update` installs the latest release.\n- Notices about new versions.\n- A third item.\n"
	if got := Highlights(notes); got != "Self-update. a2h self-update installs the latest release. Notices about new versions." {
		t.Errorf("highlights: %q", got)
	}
	if got := Highlights(strings.Repeat("长", 300)); len([]rune(got)) != 200 {
		t.Errorf("cap: %d", len([]rune(got)))
	}
	if Highlights("") != "" {
		t.Error("empty")
	}
}
