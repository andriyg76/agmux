//go:build windows

package client

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// detachedAttr starts the daemon outside the caller's console and job, or closing agterm ends every session.
func detachedAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB | windows.DETACHED_PROCESS |
		windows.CREATE_NEW_PROCESS_GROUP}
}
