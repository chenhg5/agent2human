package uictl

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

// Spawn starts this executable as the background workbench (a2h ui
// --background) for home on port, detached from the caller's terminal and
// session, with its output in LogFile and the secret in ControlEnv.
func Spawn(home string, port int, secret string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	logf, err := os.OpenFile(filepath.Join(home, LogFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()
	cmd := exec.Command(exe, "ui", "--background", "--port", strconv.Itoa(port), "--format", "json")
	cmd.Env = append(os.Environ(), "A2H_HOME="+home, ControlEnv+"="+secret)
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.Dir = home
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
