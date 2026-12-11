//go:build !windows

package selfbin

// moveRunning: elsewhere a rename over the running file is fine; the
// process keeps the old inode.
const moveRunning = false
