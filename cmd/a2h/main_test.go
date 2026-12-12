package main

import "testing"

func TestBrowserLauncher(t *testing.T) {
	for _, tc := range []struct {
		goos, want string
		wsl        bool
	}{
		{"linux", "xdg-open", false},
		{"linux", "rundll32.exe", true},
		{"darwin", "open", false},
		{"windows", "rundll32.exe", false},
	} {
		if got := browserLauncher(tc.goos, tc.wsl); got != tc.want {
			t.Errorf("browserLauncher(%q, %v) = %q, want %q", tc.goos, tc.wsl, got, tc.want)
		}
	}
}

func TestWSLReleaseDetection(t *testing.T) {
	for _, tc := range []struct {
		release string
		want    bool
	}{
		{"6.18.40.1-microsoft-standard-WSL2", true},
		{"5.15.0-Microsoft", true},
		{"6.8.0-generic", false},
	} {
		if got := isWSLRelease(tc.release); got != tc.want {
			t.Errorf("isWSLRelease(%q) = %v, want %v", tc.release, got, tc.want)
		}
	}
}

func TestBrowserOpenRejectsRemoteShell(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "127.0.0.1 2222 127.0.0.1 22")
	if err := openBrowser("http://127.0.0.1:4321/?token=example"); err == nil {
		t.Fatal("remote shell should not try to open a local browser")
	}
}
