// Package uictl starts, finds and stops the background workbench (a2h ui
// ensure, status, stop). The workbench runs as a separate process, detached
// from the terminal that asked for it, on a port remembered in A2H_HOME;
// this package talks to it over its loopback control endpoints with a
// secret kept in the same file.
package uictl

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/chenhg5/agent2human/internal/port"
)

// StateFile, in A2H_HOME, remembers the workbench's port and control
// secret (mode 0600).
const StateFile = "ui.json"

// SessionFile, in A2H_HOME, keeps signed-in browser sessions (hashes only).
const SessionFile = "ui_sessions.json"

// LogFile, in A2H_HOME, receives the background workbench's output.
const LogFile = "ui.log"

// ControlHeader carries the control secret (as httpapi.ControlHeader).
const ControlHeader = "X-A2H-Control"

// ControlEnv passes the control secret to the background process.
const ControlEnv = "A2H_UI_CONTROL"

// State is what StateFile holds.
type State struct {
	Port   int    `json:"port"`
	Secret string `json:"control_secret"`
}

// Info describes the background workbench.
type Info = port.UIInfo

// Controller manages the background workbench of an A2H_HOME; it
// implements port.UIControl.
type Controller struct {
	// Spawn starts the workbench for home on port with secret, detached
	// from the caller; nil uses this executable (a2h ui --background).
	Spawn func(home string, port int, secret string) error
	// Wait is how long Ensure waits for a new workbench (default 10s).
	Wait time.Duration
	// Client talks to the workbench (default: 2-second timeout).
	Client *http.Client
}

func (c Controller) client() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return &http.Client{Timeout: 2 * time.Second}
}

func load(home string) (State, error) {
	var st State
	raw, err := os.ReadFile(filepath.Join(home, StateFile))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return st, err
	}
	if err == nil {
		if err := json.Unmarshal(raw, &st); err != nil {
			st = State{}
		}
	}
	return st, nil
}

func save(home string, st State) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	raw, _ := json.MarshalIndent(st, "", "  ")
	path := filepath.Join(home, StateFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func base(port int) string { return "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

// call sends a control request; ok is false when nothing answers there.
func (c Controller) call(st State, method, path string, out any) (bool, error) {
	if st.Port == 0 || st.Secret == "" {
		return false, nil
	}
	req, err := http.NewRequest(method, base(st.Port)+path, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set(ControlHeader, st.Secret)
	res, err := c.client().Do(req)
	if err != nil {
		return false, nil // not running (or not reachable)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		// Something else answers on the port, or an older workbench.
		return false, nil
	}
	return true, json.NewDecoder(res.Body).Decode(out)
}

type status struct {
	PID         int    `json:"pid"`
	URL         string `json:"url"`
	StartedAt   string `json:"started_at"`
	LastRequest string `json:"last_request"`
	Waiting     int    `json:"waiting"`
}

// Status says whether the workbench runs, where and since when.
func (c Controller) Status(home string) (*Info, error) {
	st, err := load(home)
	if err != nil {
		return nil, err
	}
	var s status
	ok, err := c.call(st, http.MethodGet, "/_a2h/status", &s)
	if err != nil || !ok {
		return &Info{Running: false, Port: st.Port}, err
	}
	return &Info{Running: true, URL: s.URL, PID: s.PID, Port: st.Port, StartedAt: s.StartedAt, LastRequest: s.LastRequest, Waiting: s.Waiting}, nil
}

// Ensure returns a sign-in link to page ("" for the start page), starting
// the workbench first when it is not running. The port stays the same
// across starts unless another program took it.
func (c Controller) Ensure(home, page string) (*Info, error) {
	st, err := load(home)
	if err != nil {
		return nil, err
	}
	if st.Secret == "" {
		st.Secret = rand.Text()
	}
	info, err := c.Status(home)
	if err != nil {
		return nil, err
	}
	started := false
	if !info.Running {
		if err := c.start(home, &st); err != nil {
			return nil, err
		}
		started = true
	}
	var login struct {
		PID      int    `json:"pid"`
		URL      string `json:"url"`
		LoginURL string `json:"login_url"`
	}
	ok, err := c.call(st, http.MethodPost, "/_a2h/login?page="+url.QueryEscape(page), &login)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("the workbench did not answer")
	}
	out, _ := c.Status(home)
	out.URL, out.LoginURL, out.PID, out.Started = login.URL, login.LoginURL, login.PID, started
	return out, nil
}

// start picks the port (the remembered one if free), saves it and starts
// the workbench, trying another port once if the first does not come up.
func (c Controller) start(home string, st *State) error {
	for attempt := 0; attempt < 2; attempt++ {
		if st.Port == 0 || attempt > 0 || !free(st.Port) {
			p, err := freePort()
			if err != nil {
				return err
			}
			st.Port = p
		}
		if err := save(home, *st); err != nil {
			return err
		}
		spawn := c.Spawn
		if spawn == nil {
			spawn = Spawn
		}
		if err := spawn(home, st.Port, st.Secret); err != nil {
			return err
		}
		wait := c.Wait
		if wait <= 0 {
			wait = 10 * time.Second
		}
		for deadline := time.Now().Add(wait); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			if info, _ := c.Status(home); info != nil && info.Running {
				return nil
			}
		}
	}
	return fmt.Errorf("the workbench did not start; see %s", filepath.Join(home, LogFile))
}

// Stop asks the workbench to exit and waits until it has.
func (c Controller) Stop(home string) (*Info, error) {
	st, err := load(home)
	if err != nil {
		return nil, err
	}
	var s struct {
		PID int `json:"pid"`
	}
	ok, err := c.call(st, http.MethodPost, "/_a2h/stop", &s)
	if err != nil || !ok {
		return &Info{Running: false, Port: st.Port}, err
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if info, _ := c.Status(home); info != nil && !info.Running {
			break
		}
	}
	return &Info{Running: false, Port: st.Port, PID: s.PID}, nil
}

func free(port int) bool {
	l, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func freePort() (int, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
