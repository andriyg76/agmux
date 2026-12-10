//go:build unix

package ptyhost

// TODO: posix_openpt/grantpt/unlockpt via x/sys/unix, child through os/exec with
// SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}, TIOCSWINSZ for Resize.
func start(spec Spec) (Pty, error) { return nil, ErrNotImplemented }
