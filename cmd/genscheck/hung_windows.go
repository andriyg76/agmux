package main

import (
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

var (
	ntdll            = windows.NewLazySystemDLL("ntdll.dll")
	ntSuspendProcess = ntdll.NewProc("NtSuspendProcess")
	ntResumeProcess  = ntdll.NewProc("NtResumeProcess")
)

// hungActive suspends the active generation: a newer client must neither steal the role nor hang.
func hungActive(dir string) {
	newSession(dir, *oldBin, "h1")
	gs := live(dir)
	if len(gs) != 1 {
		check("an active generation that does not answer the demote keeps the role", false, describe(gs))
		return
	}
	pid := gs[0].PID
	h, err := windows.OpenProcess(windows.PROCESS_SUSPEND_RESUME, false, uint32(pid))
	if err != nil {
		check("an active generation that does not answer the demote keeps the role", false, err.Error())
		return
	}
	defer windows.CloseHandle(h)
	ntSuspendProcess.Call(uintptr(h))
	t := time.Now()
	out, err := run(dir, *newBin, "new", "h2", self, "idle")
	took := time.Since(t)
	ntResumeProcess.Call(uintptr(h))
	gs = live(dir)
	check("an active generation that does not answer the demote keeps the role; the newer create fails, bounded",
		err != nil && took < 15*time.Second && len(gs) == 1 && gs[0].PID == pid && gs[0].Role == "active",
		took.Round(100*time.Millisecond).String()+"; "+strings.TrimSpace(out)+"; "+describe(gs))
	killAll(dir)
}
