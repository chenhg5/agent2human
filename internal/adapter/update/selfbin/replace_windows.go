//go:build windows

package selfbin

// moveRunning: Windows cannot overwrite a running .exe, but it can rename
// it, so the old file moves aside to <name>.old.
const moveRunning = true
