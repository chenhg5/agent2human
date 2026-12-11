package uictl

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake is a stand-in workbench: Spawn starts it in-process on the port.
type fake struct {
	mu     sync.Mutex
	spawns int
	ports  []int
	lns    []net.Listener
	dead   bool // Spawn succeeds but nothing comes up
}

func (f *fake) spawn(t *testing.T) func(home string, port int, secret string) error {
	return func(home string, port int, secret string) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.spawns++
		f.ports = append(f.ports, port)
		if f.dead {
			return nil
		}
		l, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			return err
		}
		f.lns = append(f.lns, l)
		srv := &http.Server{}
		srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get(ControlHeader) != secret {
				http.NotFound(w, r)
				return
			}
			base := "http://" + l.Addr().String() + "/"
			switch r.URL.Path {
			case "/_a2h/status":
				json.NewEncoder(w).Encode(map[string]any{"pid": 4242, "url": base, "started_at": "2026-12-11T00:00:00Z", "last_request": "2026-12-11T00:00:00Z", "waiting": 2})
			case "/_a2h/login":
				page := r.URL.Query().Get("page")
				json.NewEncoder(w).Encode(map[string]any{"pid": 4242, "url": base + "#" + page, "login_url": base + "?token=t1&page=" + page})
			case "/_a2h/stop":
				json.NewEncoder(w).Encode(map[string]any{"stopped": true, "pid": 4242})
				go srv.Close()
			}
		})
		go srv.Serve(l)
		t.Cleanup(func() { srv.Close() })
		return nil
	}
}

func TestEnsureStartsOnceAndKeepsThePort(t *testing.T) {
	home := t.TempDir()
	f := &fake{}
	c := Controller{Spawn: f.spawn(t), Wait: 2 * time.Second}
	first, err := c.Ensure(home, "todo")
	if err != nil {
		t.Fatal(err)
	}
	if !first.Started || !first.Running || first.PID != 4242 || first.Port == 0 || !strings.Contains(first.LoginURL, "token=") || !strings.HasSuffix(first.URL, "#todo") || first.Waiting != 2 {
		t.Fatalf("first: %+v", first)
	}
	second, err := c.Ensure(home, "setup")
	if err != nil || second.Started || second.Port != first.Port || f.spawns != 1 {
		t.Fatalf("second: %+v %v (%d spawns)", second, err, f.spawns)
	}
	raw, err := os.ReadFile(filepath.Join(home, StateFile))
	var st State
	if err != nil || json.Unmarshal(raw, &st) != nil || st.Port != first.Port || st.Secret == "" {
		t.Fatalf("state %s %v", raw, err)
	}
	if fi, _ := os.Stat(filepath.Join(home, StateFile)); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 { // POSIX permissions
		t.Fatalf("state file mode %v", fi.Mode())
	}
	info, err := c.Status(home)
	if err != nil || !info.Running || info.LastRequest == "" || info.Port != first.Port {
		t.Fatalf("status %+v %v", info, err)
	}
	stopped, err := c.Stop(home)
	if err != nil || stopped.Running {
		t.Fatalf("stop %+v %v", stopped, err)
	}
	if info, _ := c.Status(home); info.Running {
		t.Fatal("still running after stop")
	}
	// Started again: the same port.
	again, err := c.Ensure(home, "")
	if err != nil || !again.Started || again.Port != first.Port || f.spawns != 2 {
		t.Fatalf("restart %+v %v", again, err)
	}
}

func TestEnsureMovesOffATakenPort(t *testing.T) {
	home := t.TempDir()
	busy, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	taken := busy.Addr().(*net.TCPAddr).Port
	if err := save(home, State{Port: taken, Secret: "s"}); err != nil {
		t.Fatal(err)
	}
	f := &fake{}
	info, err := Controller{Spawn: f.spawn(t), Wait: 2 * time.Second}.Ensure(home, "")
	if err != nil || info.Port == taken || f.ports[0] == taken {
		t.Fatalf("%+v %v ports %v", info, err, f.ports)
	}
	st, _ := load(home)
	if st.Port != info.Port || st.Secret != "s" {
		t.Fatalf("record not updated: %+v", st)
	}
}

func TestEnsureReportsAWorkbenchThatDoesNotStart(t *testing.T) {
	home := t.TempDir()
	f := &fake{dead: true}
	_, err := Controller{Spawn: f.spawn(t), Wait: 200 * time.Millisecond}.Ensure(home, "")
	if err == nil || !strings.Contains(err.Error(), LogFile) || f.spawns != 2 {
		t.Fatalf("%v after %d spawns", err, f.spawns)
	}
	boom := Controller{Spawn: func(string, int, string) error { return errors.New("no exec") }}
	if _, err := boom.Ensure(t.TempDir(), ""); err == nil {
		t.Fatal("a spawn error is reported")
	}
	// Status and Stop of a home that never ran one.
	if info, err := (Controller{}).Status(t.TempDir()); err != nil || info.Running {
		t.Fatalf("%+v %v", info, err)
	}
	if info, err := (Controller{}).Stop(t.TempDir()); err != nil || info.Running {
		t.Fatalf("%+v %v", info, err)
	}
}
