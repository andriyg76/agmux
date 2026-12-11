//go:build unix

package cli

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

// reraise ends the process by the signal that interrupted it, as zmx does, so the caller sees the signal.
func reraise(s os.Signal) {
	signal.Reset(s)
	if sig, ok := s.(syscall.Signal); ok {
		_ = syscall.Kill(os.Getpid(), sig)
		time.Sleep(time.Second) // delivery is asynchronous: the exit below must not win
	}
	panic(exit(128 + int(s.(syscall.Signal))))
}
