//go:build windows

package main

import (
	"os"
	"os/signal"
)

// replace runs zmx and exits with its code: Windows has no exec. The console's Ctrl+C reaches the child as well.
func replace(zmx string, args []string) {
	signal.Ignore(os.Interrupt)
	os.Exit(run(zmx, args, true, nil, nil))
}
