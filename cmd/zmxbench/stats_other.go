//go:build !linux && !windows

package main

import (
	"errors"
	"runtime"
)

type hostCPU struct{ total, idle float64 }

// newStats refuses: counting spawned processes exactly needs the OS's process events (Linux's proc connector,
// Windows' job accounting), which this OS has no counterpart for here.
func newStats() (stats, error) {
	return nil, errors.New("process accounting is not implemented on " + runtime.GOOS)
}
