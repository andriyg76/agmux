//go:build linux

package ptyhost

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

type linuxPty struct {
	master *os.File
	cmd    *exec.Cmd
}

func start(spec Spec) (Pty, error) {
	if len(spec.Argv) == 0 {
		return nil, errors.New("ptyhost: empty argv")
	}
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, err
	}
	fd := int(master.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		master.Close()
		return nil, fmt.Errorf("unlockpt: %w", err)
	}
	n, err := unix.IoctlGetUint32(fd, unix.TIOCGPTN)
	if err != nil {
		master.Close()
		return nil, fmt.Errorf("ptsname: %w", err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		return nil, err
	}
	defer slave.Close()
	p := &linuxPty{master: master}
	if err := p.Resize(spec.Cols, spec.Rows); err != nil {
		master.Close()
		return nil, err
	}

	cmd := exec.Command(spec.Argv[0], spec.Argv[1:]...)
	if spec.Gate != nil {
		self, err := os.Executable()
		if err != nil {
			master.Close()
			return nil, err
		}
		cmd = exec.Command(self, append([]string{GateCommand}, spec.Argv...)...)
		cmd.ExtraFiles = []*os.File{spec.Gate}
	}
	cmd.Env, cmd.Dir = spec.Env, spec.Dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		master.Close()
		return nil, err
	}
	p.cmd = cmd
	return p, nil
}

func (p *linuxPty) Read(b []byte) (int, error) {
	n, err := p.master.Read(b)
	if errors.Is(err, syscall.EIO) { // the slave's last holder is gone
		err = errEOF
	}
	return n, err
}

func (p *linuxPty) Write(b []byte) (int, error) { return p.master.Write(b) }
func (p *linuxPty) PID() int                    { return p.cmd.Process.Pid }

func (p *linuxPty) Resize(cols, rows uint16) error {
	if cols == 0 || rows == 0 {
		return nil
	}
	return unix.IoctlSetWinsize(int(p.master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: rows, Col: cols})
}

func (p *linuxPty) Wait() (ExitStatus, error) {
	err := p.cmd.Wait()
	st, _ := p.cmd.ProcessState.Sys().(syscall.WaitStatus)
	if st.Signaled() {
		return ExitStatus{Code: 128 + int(st.Signal()), Signaled: true}, nil
	}
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		return ExitStatus{}, err
	}
	return ExitStatus{Code: st.ExitStatus()}, nil
}

// Signal reaches the program's whole process group; it leads its own session (Setsid).
func (p *linuxPty) Signal(sig syscall.Signal) error { return syscall.Kill(-p.cmd.Process.Pid, sig) }

// Winch reaches the terminal's foreground job, which under an interactive shell is not the shell's group.
func (p *linuxPty) Winch() error {
	fg, err := unix.IoctlGetInt(int(p.master.Fd()), unix.TIOCGPGRP)
	if err != nil || fg <= 0 {
		return p.Signal(syscall.SIGWINCH)
	}
	return syscall.Kill(-fg, syscall.SIGWINCH)
}

func (p *linuxPty) Close() error { return p.master.Close() }

func (p *linuxPty) Kill() error {
	_ = p.Signal(syscall.SIGHUP)
	return p.Signal(syscall.SIGKILL)
}
