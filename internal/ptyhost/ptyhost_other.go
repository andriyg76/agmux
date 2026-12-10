//go:build !linux && !windows

package ptyhost

import "syscall"

// TODO darwin: posix_openpt/grantpt/unlockpt (TIOCPTYGRANT, TIOCPTYUNLK, TIOCPTYGNAME).
func start(spec Spec) (Pty, error) { return nil, ErrNotImplemented }

var _ = syscall.SIGHUP
