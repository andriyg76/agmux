package ptyhost

import (
	"bytes"
	"fmt"
	"unsafe"

	"golang.org/x/sys/unix"
)

// unlockpt is grantpt, unlockpt and ptsname: x/sys has no ptsname for darwin, and TIOCPTYGNAME fills a
// 128-byte buffer no typed ioctl helper takes.
func unlockpt(fd int) (string, error) {
	if err := unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0); err != nil {
		return "", fmt.Errorf("grantpt: %w", err)
	}
	if err := unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0); err != nil {
		return "", fmt.Errorf("unlockpt: %w", err)
	}
	var name [128]byte
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
		return "", fmt.Errorf("ptsname: %w", errno)
	}
	return string(name[:bytes.IndexByte(name[:], 0)]), nil
}
