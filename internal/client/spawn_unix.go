//go:build unix

package client

import (
	"os"
	"os/exec"
	"syscall"
)

// startDetached starts the daemon in its own session, so the attaching terminal's hangup never reaches it.
func startDetached(cmd func() *exec.Cmd) (*os.Process, error) {
	c := cmd()
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return nil, err
	}
	return c.Process, nil
}
