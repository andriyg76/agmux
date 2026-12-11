//go:build windows

package client

import (
	"os"
	"time"

	"github.com/andriyg76/agmux/internal/wire"
	"golang.org/x/sys/windows"
)

type term struct {
	in, out         windows.Handle
	origIn, origOut uint32
	haveIn, haveOut bool
}

func openTerm() (*term, error) {
	t := &term{in: windows.Handle(os.Stdin.Fd()), out: windows.Handle(os.Stdout.Fd())}
	if windows.GetConsoleMode(t.in, &t.origIn) == nil {
		t.haveIn = true
		raw := t.origIn &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT)
		raw |= windows.ENABLE_VIRTUAL_TERMINAL_INPUT
		if err := windows.SetConsoleMode(t.in, raw); err != nil {
			return nil, err
		}
	}
	if windows.GetConsoleMode(t.out, &t.origOut) == nil {
		t.haveOut = true
		_ = windows.SetConsoleMode(t.out, t.origOut|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING|windows.DISABLE_NEWLINE_AUTO_RETURN)
	}
	return t, nil
}

func (t *term) restore() {
	if t.haveIn {
		_ = windows.SetConsoleMode(t.in, t.origIn)
	}
	if t.haveOut {
		_ = windows.SetConsoleMode(t.out, t.origOut)
	}
}

func (t *term) size() wire.Resize { return TermSize() }

// TermSize is the console window behind stdout, else stderr, else 24x120.
func TermSize() wire.Resize {
	for _, h := range []windows.Handle{windows.Handle(os.Stdout.Fd()), windows.Handle(os.Stderr.Fd())} {
		var info windows.ConsoleScreenBufferInfo
		if windows.GetConsoleScreenBufferInfo(h, &info) == nil {
			return wire.Resize{
				Rows: uint16(info.Window.Bottom - info.Window.Top + 1),
				Cols: uint16(info.Window.Right - info.Window.Left + 1),
			}
		}
	}
	return wire.Resize{Rows: 24, Cols: 120}
}

// watchResize polls: a console has no SIGWINCH, and WINDOW_BUFFER_SIZE_EVENT would need ReadConsoleInput
// in place of the byte stream stdin gives.
func (t *term) watchResize(fn func(wire.Resize)) (stop func()) {
	quit := make(chan struct{})
	go func() {
		last := t.size()
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				if s := t.size(); s != last {
					last = s
					fn(s)
				}
			case <-quit:
				return
			}
		}
	}()
	return func() { close(quit) }
}

var interruptSignals = []os.Signal{os.Interrupt}

// StdinIsTTY says whether stdin is a console.
func StdinIsTTY() bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(os.Stdin.Fd()), &mode) == nil
}
