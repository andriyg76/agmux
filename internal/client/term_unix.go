//go:build unix

package client

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/andriyg76/zmx-win/internal/wire"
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

func (t *term) size() wire.Resize {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Row == 0 || ws.Col == 0 {
		return wire.Resize{Rows: 24, Cols: 120}
	}
	return wire.Resize{Rows: ws.Row, Cols: ws.Col, XPixel: ws.Xpixel, YPixel: ws.Ypixel}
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
