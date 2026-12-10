//go:build !windows

package main

import (
	"os"
	"syscall"
)

// replace execs zmx so that a signal sent to the shim's pid reaches the client and its exit status is the client's.
func replace(zmx string, args []string) {
	fail(syscall.Exec(zmx, append([]string{zmx}, args...), os.Environ()))
}
