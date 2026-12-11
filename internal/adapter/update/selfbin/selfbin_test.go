package selfbin

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func exe(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "a2h")
	if err := os.WriteFile(p, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// Both strategies run here: the Windows one (move the running file aside)
// is plain renames, so it is tested on every OS.
func TestReplaceFile(t *testing.T) {
	for _, moveOld := range []bool{false, true} {
		p := exe(t)
		if err := ReplaceFile(p, []byte("new"), moveOld); err != nil {
			t.Fatalf("moveOld=%v: %v", moveOld, err)
		}
		if b, _ := os.ReadFile(p); string(b) != "new" {
			t.Fatalf("moveOld=%v: %q", moveOld, b)
		}
		fi, _ := os.Stat(p)
		if runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 {
			t.Errorf("moveOld=%v: not executable: %v", moveOld, fi.Mode())
		}
		_, err := os.Stat(p + ".old")
		if moveOld != (err == nil) {
			t.Errorf("moveOld=%v: .old exists=%v", moveOld, err == nil)
		}
		// A later start removes the old file.
		Binary{}.CleanupOld(p)
		if _, err := os.Stat(p + ".old"); err == nil {
			t.Error(".old left after cleanup")
		}
		entries, _ := os.ReadDir(filepath.Dir(p))
		if len(entries) != 1 {
			t.Errorf("moveOld=%v: leftovers %v", moveOld, entries)
		}
	}
}

// A replace that cannot happen leaves the old executable in place.
func TestReplaceFileFailureKeepsOld(t *testing.T) {
	if _, err := os.Stat("/nonexistent"); err == nil {
		t.Skip()
	}
	if err := ReplaceFile(filepath.Join(t.TempDir(), "missing"), []byte("new"), false); err == nil {
		t.Fatal("replacing a missing file succeeded")
	}
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("directory permissions do not stop this user")
	}
	p := exe(t)
	dir := filepath.Dir(p)
	os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o700)
	for _, moveOld := range []bool{false, true} {
		if err := ReplaceFile(p, []byte("new"), moveOld); err == nil {
			t.Fatalf("moveOld=%v: replace in a read-only directory succeeded", moveOld)
		}
		if b, _ := os.ReadFile(p); string(b) != "old" {
			t.Fatalf("moveOld=%v: old binary changed: %q", moveOld, b)
		}
	}
}
