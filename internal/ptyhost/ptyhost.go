// Package ptyhost runs one program under a pty: openpty on unix, ConPTY on Windows.
// A Windows HPCON is valid only in the creating process, which is why sessions never move between
// generations (docs/agmux-design.md).
package ptyhost

import (
	"errors"
	"io"
)

var ErrNotImplemented = errors.New("ptyhost: not implemented on this platform yet")

// errEOF is what Read returns once the program and everything holding its pty are gone.
var errEOF = io.EOF

type Spec struct {
	Argv       []string
	Env        []string
	Dir        string
	Cols, Rows uint16
}

type ExitStatus struct {
	Code     int
	Signaled bool
}

type Pty interface {
	io.ReadWriter
	Resize(cols, rows uint16) error
	PID() int
	// Wait blocks until the program exits. unix: Wait4 (the daemon is its parent);
	// windows: WaitForSingleObject + GetExitCodeProcess.
	Wait() (ExitStatus, error)
	// Kill ends the program: unix SIGHUP then SIGKILL to its process group; windows TerminateProcess.
	Kill() error
	// Close ends the pty; on Windows ClosePseudoConsole, which ends the program's console.
	Close() error
}

func Start(spec Spec) (Pty, error) { return start(spec) }
