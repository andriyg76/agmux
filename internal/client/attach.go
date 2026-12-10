package client

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"

	"github.com/andriyg76/zmx-win/internal/wire"
)

const (
	detachKey  = 0x1c // Ctrl-\ as the first byte of a read, as zmx's isCtrlBackslash; kitty/modifyOtherKeys forms TODO
	clearSeq   = "\x1b[0m\x1b[2J\x1b[H"
	restoreSeq = "\x1bc\x1b]110\x1b\\\x1b]111\x1b\\\x1b]112\x1b\\"
)

// Attach connects the controlling terminal to session name until Ctrl-\, stdin EOF or the daemon closes,
// creating the session through the active agmux generation when no daemon answers for it.
// An unmanaged client (no Manage/Identity): leadership follows upstream rules.
func Attach(name string, argv []string) error {
	if os.Getenv("ZMX_SESSION") != "" {
		return errors.New("inside a zmx session (ZMX_SESSION is set); switching is not implemented")
	}
	sesh, err := SessionName(name)
	if err != nil {
		return err
	}
	path := SocketPath(sesh)
	t, err := openTerm()
	if err != nil {
		return err
	}
	if _, err := Probe(path); err != nil {
		if _, err := create(sesh, argv, t.size()); err != nil {
			t.restore()
			return err
		}
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.restore()
		return fmt.Errorf("session %q does not answer: %w", sesh, err)
	}
	defer conn.Close()

	defer func() {
		t.restore()
		os.Stdout.WriteString(restoreSeq)
	}()
	os.Stdout.WriteString(clearSeq)

	var wmu sync.Mutex
	send := func(tag wire.Tag, p []byte) error {
		wmu.Lock()
		defer wmu.Unlock()
		return wire.WriteFrame(conn, tag, p)
	}
	if err := send(wire.TagInit, t.size().Bytes()); err != nil {
		return err
	}

	done := make(chan error, 3)
	stopResize := t.watchResize(func(r wire.Resize) { _ = send(wire.TagResize, r.Bytes()) })
	defer stopResize()

	noDetach := os.Getenv("ZMX_NO_DETACH_KEY") != ""
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				if !noDetach && buf[0] == detachKey {
					done <- send(wire.TagDetach, nil)
					return
				}
				if err := send(wire.TagInput, buf[:n]); err != nil {
					done <- err
					return
				}
			}
			if err != nil {
				done <- nil // stdin EOF detaches, as zmx
				return
			}
		}
	}()
	go func() {
		r := wire.NewReader(conn)
		for {
			f, err := r.Next()
			if err != nil {
				if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
					err = nil
				}
				done <- err
				return
			}
			switch f.Tag {
			case wire.TagOutput:
				os.Stdout.Write(f.Payload)
			case wire.TagResize: // the daemon asks its new leader for a size
				_ = send(wire.TagResize, t.size().Bytes())
			}
		}
	}()
	return <-done
}
