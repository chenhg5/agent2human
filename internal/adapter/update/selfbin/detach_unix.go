//go:build !windows

package selfbin

import (
	"os/exec"
	"syscall"
)

// detach puts the check in its own session, so closing the terminal
// that started it does not stop it.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
