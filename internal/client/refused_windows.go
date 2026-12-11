//go:build windows

package client

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows"
)

// refused also takes WSAECONNREFUSED, which syscall.ECONNREFUSED does not match on Windows.
func refused(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, windows.WSAECONNREFUSED)
}
