//go:build windows

package client

import (
	"os"
	"os/exec"
)

// defaultShell is zmx-win's: PowerShell when it is on the search path, else ComSpec.
func defaultShell() string {
	if p, err := exec.LookPath("powershell.exe"); err == nil {
		return p
	}
	if c := os.Getenv("ComSpec"); c != "" {
		return c
	}
	return "cmd.exe"
}
