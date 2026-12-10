// Package ptyhost runs one program under a pty: openpty on unix, ConPTY on Windows.
// A Windows HPCON is valid only in the creating process, which is why sessions never move between
// generations (docs/agmux-design.md).
package ptyhost

import (
	"errors"
	"io"
	"os"
)

var ErrNotImplemented = errors.New("ptyhost: not implemented on this platform yet")

// errEOF is what Read returns once the program and everything holding its pty are gone.
var errEOF = io.EOF

type Spec struct {
	Argv []string
	// Login starts Argv[0] with "-name" for its argv[0] where the OS has that convention (not Windows)
	Login      bool
	Env        []string
	Dir        string
	Cols, Rows uint16
	// Gate, when set, holds the program back until a byte arrives on it (zmx's hold until attach, 0013);
	// closing it unwritten ends the program before it runs.
	Gate *os.File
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
	// Winch tells the program its window changed even when the size did not (a same-size re-attach).
	Winch() error
	// Close ends the pty; on Windows ClosePseudoConsole, which ends the program's console.
	Close() error
}

func Start(spec Spec) (Pty, error) { return start(spec) }
