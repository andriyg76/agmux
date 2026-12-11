//go:build unix

package client

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/andriyg76/agmux/internal/wire"
	"golang.org/x/sys/unix"
)

type term struct {
	fd   int
	orig *unix.Termios
}

func openTerm() (*term, error) {
	t := &term{fd: int(os.Stdin.Fd())}
	orig, err := unix.IoctlGetTermios(t.fd, ioctlGetTermios)
	if err != nil {
		return t, nil // not a tty: pipe mode
	}
	raw := *orig
	raw.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	raw.Oflag &^= unix.OPOST
	raw.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	raw.Cflag &^= unix.CSIZE | unix.PARENB
	raw.Cflag |= unix.CS8
	raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 1, 0
	if err := unix.IoctlSetTermios(t.fd, ioctlSetTermios, &raw); err != nil {
		return nil, err
	}
	t.orig = orig
	return t, nil
}

func (t *term) restore() {
	if t.orig != nil {
		_ = unix.IoctlSetTermios(t.fd, ioctlSetTermios, t.orig)
	}
}

func (t *term) size() wire.Resize { return TermSize() }

// TermSize is zmx's getTerminalSize: stdout's window, else stdin's or stderr's, else /dev/tty's, else 24x120.
func TermSize() wire.Resize {
	for _, fd := range []int{int(os.Stdout.Fd()), int(os.Stdin.Fd()), int(os.Stderr.Fd())} {
		if ws, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ); err == nil && ws.Row > 0 && ws.Col > 0 {
			return wire.Resize{Rows: ws.Row, Cols: ws.Col, XPixel: ws.Xpixel, YPixel: ws.Ypixel}
		}
	}
	if f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0); err == nil {
		defer f.Close()
		if ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ); err == nil && ws.Row > 0 && ws.Col > 0 {
			return wire.Resize{Rows: ws.Row, Cols: ws.Col, XPixel: ws.Xpixel, YPixel: ws.Ypixel}
		}
	}
	return wire.Resize{Rows: 24, Cols: 120}
}

func (t *term) watchResize(fn func(wire.Resize)) (stop func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGWINCH)
	quit := make(chan struct{})
	go func() {
		for {
			select {
			case <-ch:
				fn(t.size())
			case <-quit:
				return
			}
		}
	}()
	return func() { signal.Stop(ch); close(quit) }
}

var interruptSignals = []os.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT}

// StdinIsTTY says whether stdin is a terminal.
func StdinIsTTY() bool {
	_, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), ioctlGetTermios)
	return err == nil
}
