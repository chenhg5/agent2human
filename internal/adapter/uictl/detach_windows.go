//go:build windows

package uictl

import (
	"os/exec"
	"syscall"
)

// detachedProcess is DETACHED_PROCESS: no console, not tied to the one
// that started it.
const detachedProcess = 0x00000008

// detach starts the workbench without a console in its own process group,
// so closing the terminal that started it does not stop it.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP, HideWindow: true}
}
