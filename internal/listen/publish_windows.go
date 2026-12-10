//go:build windows

package listen

import (
	"errors"

	"golang.org/x/sys/windows"
)

// TODO: verify on Windows that an AF_UNIX socket (a reparse point) survives a rename with clients still
// able to connect; a hard link may not work for it.
func publish(tmp, final string) error {
	from, _ := windows.UTF16PtrFromString(tmp)
	to, _ := windows.UTF16PtrFromString(final)
	err := windows.MoveFileEx(from, to, 0)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) {
		return ErrExists
	}
	return err
}
