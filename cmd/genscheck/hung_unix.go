//go:build unix

package main

import (
	"strings"
	"syscall"
	"time"
)

// hungActive stops the active generation: a newer client must neither steal the role nor hang.
func hungActive(dir string) {
	newSession(dir, *oldBin, "h1")
	gs := live(dir)
	if len(gs) != 1 {
		check("an active generation that does not answer the demote keeps the role", false, describe(gs))
		return
	}
	pid := gs[0].PID
	syscall.Kill(pid, syscall.SIGSTOP)
	t := time.Now()
	out, err := run(dir, *newBin, "new", "h2", self, "idle")
	took := time.Since(t)
	syscall.Kill(pid, syscall.SIGCONT)
	gs = live(dir)
	check("an active generation that does not answer the demote keeps the role; the newer create fails, bounded",
		err != nil && took < 15*time.Second && len(gs) == 1 && gs[0].PID == pid && gs[0].Role == "active",
		took.Round(100*time.Millisecond).String()+"; "+strings.TrimSpace(out)+"; "+describe(gs))
	killAll(dir)
}
