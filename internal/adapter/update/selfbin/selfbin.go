// Package selfbin replaces the running a2h executable (port.SelfBinary):
// on Unix by renaming a file written next to it, on Windows by moving the
// running file aside to <name>.old (removed on a later start).
package selfbin

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

// Binary implements port.SelfBinary for this process.
type Binary struct{}

// Path is os.Executable with symlinks resolved.
func (Binary) Path() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// Replace writes binary over path the way this OS allows.
func (Binary) Replace(path string, binary []byte) error {
	return ReplaceFile(path, binary, moveRunning)
}

// CleanupOld removes path.old, left by a Windows replace.
func (Binary) CleanupOld(path string) {
	os.Remove(path + ".old")
}

// BackgroundEnv is set in the background check's environment, so it does
// not start another one.
const BackgroundEnv = "A2H_UPDATE_BACKGROUND"

// CheckInBackground starts `a2h self-update --check` detached from the
// caller, its output discarded.
func (b Binary) CheckInBackground(home string) error {
	exe, err := b.Path()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "self-update", "--check", "--format", "json")
	cmd.Env = append(os.Environ(), "A2H_HOME="+home, BackgroundEnv+"=1")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, io.Discard, io.Discard
	cmd.Dir = home
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// ReplaceFile puts data in place of the file at path, keeping its mode.
//
// moveOld false (Unix): write a temporary file in the same directory, sync
// it, rename it over path; the running process keeps the old inode.
//
// moveOld true (Windows, where a running .exe cannot be overwritten but
// can be renamed): rename path to path.old, then write the new file as
// path; if that fails, rename path.old back.
//
// Either way, on error the old executable is left as it was.
func ReplaceFile(path string, data []byte, moveOld bool) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	mode := fi.Mode().Perm() | 0o100
	dir := filepath.Dir(path)
	if !moveOld {
		tmp, err := os.CreateTemp(dir, ".a2h-update-*")
		if err != nil {
			return fmt.Errorf("cannot write next to %s: %w", path, err)
		}
		name := tmp.Name()
		_, werr := tmp.Write(data)
		if werr == nil {
			werr = tmp.Sync()
		}
		if cerr := tmp.Close(); werr == nil {
			werr = cerr
		}
		if werr == nil {
			werr = os.Chmod(name, mode)
		}
		if werr == nil {
			werr = os.Rename(name, path)
		}
		if werr != nil {
			os.Remove(name)
			return werr
		}
		return nil
	}
	old := path + ".old"
	os.Remove(old)
	if err := os.Rename(path, old); err != nil {
		return fmt.Errorf("cannot move the running executable aside: %w", err)
	}
	if err := os.WriteFile(path, data, mode); err != nil {
		os.Remove(path)
		if rerr := os.Rename(old, path); rerr != nil {
			return fmt.Errorf("%v; restoring the old executable also failed: %v (it is at %s)", err, rerr, old)
		}
		return err
	}
	return nil
}
