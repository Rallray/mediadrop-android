//go:build windows

package main

import (
	"os/exec"
)

func exeSuffix() string {
	return ".exe"
}

func openBrowser(targetURL string) error {
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL).Start(); err == nil {
		return nil
	}
	return exec.Command("cmd", "/c", "start", "", targetURL).Start()
}

func openFolder(dir string) error {
	return exec.Command("explorer.exe", dir).Start()
}
