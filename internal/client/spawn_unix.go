//go:build unix

package client

import "syscall"

// detachedAttr starts the daemon in its own session, so the attaching terminal's hangup never reaches it.
func detachedAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
