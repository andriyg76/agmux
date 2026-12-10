//go:build !windows

package ptyhost

import (
	"os"
	"os/exec"
	"syscall"
)

// GateCommand is the hidden agmux subcommand a held program starts as: it keeps the pid, session and
// controlling tty, so the exec that ends the hold changes nothing a client can see but the program.
const GateCommand = "__gate"

// RunGate waits on fd 3 and, when released, execs args[1] with args[0] for its argv[0] and the rest for its arguments;
// a gate closed unwritten exits instead.
func RunGate(args []string) {
	gate := os.NewFile(3, "gate")
	b := make([]byte, 1)
	n, _ := gate.Read(b)
	gate.Close()
	if n != 1 || b[0] != '1' || len(args) < 2 {
		os.Exit(1)
	}
	path, err := exec.LookPath(args[1])
	if err == nil {
		err = syscall.Exec(path, append([]string{args[0]}, args[2:]...), os.Environ())
	}
	os.Stderr.WriteString("agmux: " + err.Error() + "\n")
	os.Exit(127)
}
