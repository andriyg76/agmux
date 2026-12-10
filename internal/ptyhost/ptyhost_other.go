//go:build !linux && !darwin && !windows

package ptyhost

import "syscall"

func start(spec Spec) (Pty, error) { return nil, ErrNotImplemented }

var _ = syscall.SIGHUP
