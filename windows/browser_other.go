//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

func exeSuffix() string {
	return ""
}

func openBrowser(targetURL string) error {
	cmd := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmd = "open"
	}
	return exec.Command(cmd, targetURL).Start()
}

func openFolder(dir string) error {
	cmd := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmd = "open"
	}
	return exec.Command(cmd, dir).Start()
}
