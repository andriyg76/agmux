//go:build windows

package ptyhost

import (
	"errors"
	"os"
	"sort"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// conPty runs one program under a pseudo console. The program starts suspended inside a kill-on-close job, so
// Kill ends its whole tree (the process group's role on unix) and a hold is simply a thread not yet resumed.
// ConPTY's output pipe stays open after the program exits, because conhost lives on: a waiter closes the
// pseudo console once the process is gone, which ends the reads with EOF.
type conPty struct {
	hpc     windows.Handle
	in, out *os.File
	proc    windows.Handle
	thread  windows.Handle
	job     windows.Handle
	pid     int

	exited     chan struct{}
	closeOnce  sync.Once
	unregister func() // ends the exit wait
}

func start(spec Spec) (Pty, error) {
	if len(spec.Argv) == 0 {
		return nil, errors.New("ptyhost: empty argv")
	}
	in, out, inR, outW, err := conPipes()
	if err != nil {
		return nil, err
	}
	p := &conPty{in: in, out: out, exited: make(chan struct{})}
	err = windows.CreatePseudoConsole(coord(spec.Cols, spec.Rows), inR, outW, 0, &p.hpc)
	// conhost holds its own duplicates of the far ends
	windows.CloseHandle(inR)
	windows.CloseHandle(outW)
	if err != nil {
		p.in.Close()
		p.out.Close()
		return nil, err
	}
	if err := p.spawn(spec); err != nil {
		p.Close()
		return nil, err
	}
	ready := make(chan struct{})
	unregister, err := onExit(p.proc, func() {
		<-ready
		p.unregister()
		p.exit()
	})
	if err != nil {
		p.Kill()
		p.Close()
		return nil, err
	}
	p.unregister = unregister
	close(ready)
	if spec.Gate == nil {
		windows.ResumeThread(p.thread)
		return p, nil
	}
	// the caller closes its Gate once Start returns, as it would after handing it to a child on Unix
	var gate windows.Handle
	self := windows.CurrentProcess()
	if err := windows.DuplicateHandle(self, windows.Handle(spec.Gate.Fd()), self, &gate, 0, false,
		windows.DUPLICATE_SAME_ACCESS); err != nil {
		p.Kill()
		p.Close()
		return nil, err
	}
	go p.hold(os.NewFile(uintptr(gate), "gate"))
	return p, nil
}

func (p *conPty) spawn(spec Spec) error {
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return err
	}
	defer attrs.Delete()
	// the attribute's value is the HPCON itself, not a pointer to it
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&p.hpc)),
		unsafe.Sizeof(p.hpc)); err != nil {
		return err
	}
	si := &windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(*si))
	si.Flags = windows.STARTF_USESTDHANDLES // no inherited std handles: the pseudo console is the only console

	cmdline, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(spec.Argv))
	if err != nil {
		return err
	}
	var dir *uint16
	if spec.Dir != "" {
		if dir, err = windows.UTF16PtrFromString(spec.Dir); err != nil {
			return err
		}
	}
	env, err := envBlock(spec.Env)
	if err != nil {
		return err
	}
	if p.job, err = windows.CreateJobObject(nil, nil); err != nil {
		return err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(p.job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return err
	}
	var pi windows.ProcessInformation
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_SUSPENDED)
	if err := windows.CreateProcess(nil, cmdline, nil, nil, false, flags, env, dir, &si.StartupInfo, &pi); err != nil {
		return err
	}
	p.proc, p.thread, p.pid = pi.Process, pi.Thread, int(pi.ProcessId)
	if err := windows.AssignProcessToJobObject(p.job, p.proc); err != nil {
		windows.TerminateProcess(p.proc, 1)
		return err
	}
	return nil
}

// hold resumes the program when the gate is released and ends it, never having run, when the gate closes.
func (p *conPty) hold(gate *os.File) {
	b := make([]byte, 1)
	n, _ := gate.Read(b)
	gate.Close()
	if n == 1 && b[0] == '1' {
		windows.ResumeThread(p.thread)
		return
	}
	windows.TerminateJobObject(p.job, 1)
}

// exit runs once the program is gone; closing the pseudo console ends the reads with EOF.
func (p *conPty) exit() {
	close(p.exited)
	p.closeConsole()
}

func (p *conPty) closeConsole() {
	p.closeOnce.Do(func() { windows.ClosePseudoConsole(p.hpc) })
}

func (p *conPty) Read(b []byte) (int, error) {
	n, err := p.out.Read(b)
	if err != nil && (errors.Is(err, windows.ERROR_BROKEN_PIPE) || errors.Is(err, os.ErrClosed)) {
		err = errEOF
	}
	return n, err
}

func (p *conPty) Write(b []byte) (int, error) { return p.in.Write(b) }
func (p *conPty) PID() int                    { return p.pid }

func (p *conPty) Resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return nil
	}
	return windows.ResizePseudoConsole(p.hpc, coord(cols, rows))
}

// Winch: a pseudo console tells its program about a resize itself, and a same-size one has nothing to say.
func (p *conPty) Winch() error { return nil }

func (p *conPty) Wait() (ExitStatus, error) {
	<-p.exited
	var code uint32
	if err := windows.GetExitCodeProcess(p.proc, &code); err != nil {
		return ExitStatus{}, err
	}
	return ExitStatus{Code: int(code)}, nil
}

// Kill ends the program and everything it started, which the job holds.
func (p *conPty) Kill() error { return windows.TerminateJobObject(p.job, 1) }

func (p *conPty) Close() error {
	if p.unregister != nil {
		p.unregister()
	}
	p.closeConsole()
	p.in.Close()
	p.out.Close()
	for _, h := range []windows.Handle{p.thread, p.proc, p.job} {
		if h != 0 {
			windows.CloseHandle(h)
		}
	}
	return nil
}

func coord(cols, rows uint16) windows.Coord {
	if cols == 0 || rows == 0 {
		cols, rows = 80, 24
	}
	return windows.Coord{X: int16(cols), Y: int16(rows)}
}

// envBlock is a CREATE_UNICODE_ENVIRONMENT block, sorted case-insensitively as Windows expects.
func envBlock(env []string) (*uint16, error) {
	if len(env) == 0 {
		return nil, nil
	}
	sorted := append([]string(nil), env...)
	sort.Slice(sorted, func(i, j int) bool { return strings.ToUpper(sorted[i]) < strings.ToUpper(sorted[j]) })
	var b []uint16
	for _, kv := range sorted {
		if strings.IndexByte(kv, 0) >= 0 {
			return nil, errors.New("ptyhost: NUL in environment")
		}
		b = append(b, windows.StringToUTF16(kv)...) // carries its own NUL
	}
	b = append(b, 0)
	return &b[0], nil
}
