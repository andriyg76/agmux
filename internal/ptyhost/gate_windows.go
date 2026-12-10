package ptyhost

import "os"

const GateCommand = "__gate"

// RunGate is unix-only for now: ConPTY hold comes with the Windows ptyhost.
func RunGate([]string) { os.Exit(1) }
