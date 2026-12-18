//go:build windows

package settingsui

import (
	"os"
	"os/exec"
	"path/filepath"
)

func launchAppWindow(targetURL string) error {
	for _, exe := range edgeCandidates() {
		if exe == "" {
			continue
		}
		if _, err := os.Stat(exe); err == nil {
			cmd := exec.Command(exe, "--app="+targetURL, "--window-size=1040,760")
			if err := cmd.Start(); err == nil {
				return nil
			}
		}
	}
	if exe, err := exec.LookPath("msedge.exe"); err == nil {
		cmd := exec.Command(exe, "--app="+targetURL, "--window-size=1040,760")
		if err := cmd.Start(); err == nil {
			return nil
		}
	}
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", targetURL).Start()
}

func edgeCandidates() []string {
	var paths []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		if base := os.Getenv(env); base != "" {
			paths = append(paths, filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"))
		}
	}
	return paths
}
