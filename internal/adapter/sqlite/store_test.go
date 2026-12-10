package sqlite

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chenhg5/agent2human/internal/port/storetest"
)

func TestContract(t *testing.T) { storetest.Run(t, Factory{}) }

func TestOpenRestrictsPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a2h.db")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", fi.Mode().Perm())
	}
}
