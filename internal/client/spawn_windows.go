//go:build windows

package client

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// startDetached starts the daemon outside the caller's console, and outside its job when the job allows that, or
// closing agterm ends every session. A job without JOB_OBJECT_LIMIT_BREAKAWAY_OK (a CI runner's) refuses breakaway
// with access denied; the daemon then starts inside it, as zmx-win's daemonize does.
func startDetached(cmd func() *exec.Cmd) (*os.Process, error) {
	base := uint32(windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW)
	c := cmd()
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: base | windows.CREATE_BREAKAWAY_FROM_JOB}
	first := c.Start()
	if first == nil {
		return c.Process, nil
	}
	c = cmd()
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: base}
	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("%w (with breakaway: %v)", err, first)
	}
	return c.Process, nil
}
