//go:build windows

package client

import (
	"encoding/binary"
	"os"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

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
		raw |= windows.ENABLE_VIRTUAL_TERMINAL_INPUT | windows.ENABLE_WINDOW_INPUT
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

// watchResize sends a size on each WINDOW_BUFFER_SIZE_EVENT readStdin meets, as zmx-win does: a console has no
// SIGWINCH, and polling GetConsoleScreenBufferInfo costs a conhost round trip per call in every idle pane. Only a
// stdin that is not a console, where no such event can arrive, still polls.
func (t *term) watchResize(fn func(wire.Resize)) (stop func()) {
	quit := make(chan struct{})
	go func() {
		last := t.size()
		var poll <-chan time.Time
		if !consoleStdin() {
			tick := time.NewTicker(250 * time.Millisecond)
			defer tick.Stop()
			poll = tick.C
		}
		for {
			select {
			case <-resized:
			case <-poll:
			case <-quit:
				return
			}
			if s := t.size(); s != last {
				last = s
				fn(s)
			}
		}
	}()
	return func() { close(quit) }
}

var (
	procReadConsoleInputW = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW")
	resized               = make(chan struct{}, 1)
	consoleStdin          = sync.OnceValue(func() bool { return StdinIsTTY() })
	console               consoleInput
)

const (
	keyEvent        = 0x0001
	bufferSizeEvent = 0x0004
	vkMenu          = 0x12 // VK_MENU, the Alt key
)

// inputRecord is INPUT_RECORD: the event type, then a 16-byte union.
type inputRecord struct {
	eventType uint16
	_         uint16
	event     [16]byte
}

// consoleInput turns console input records into the bytes a terminal would send. With
// ENABLE_VIRTUAL_TERMINAL_INPUT on, the console turns every key into those characters, so only key-down
// characters are kept; one goroutine (stdinPump) reads it.
type consoleInput struct {
	records [128]inputRecord
	high    uint16 // a UTF-16 high surrogate waiting for its pair
	rest    []byte // converted bytes the caller's buffer had no room for
}

// readStdin reads a console stdin as input records, so a resize arrives as an event; any other stdin is read as
// bytes.
func readStdin(b []byte) (int, error) {
	if !consoleStdin() {
		return os.Stdin.Read(b)
	}
	c := &console
	for len(c.rest) == 0 {
		var got uint32
		r, _, err := procReadConsoleInputW.Call(os.Stdin.Fd(), uintptr(unsafe.Pointer(&c.records[0])),
			uintptr(len(c.records)), uintptr(unsafe.Pointer(&got)))
		if r == 0 {
			return 0, err
		}
		for _, rec := range c.records[:got] {
			switch rec.eventType {
			case keyEvent:
				c.rest = c.key(c.rest, rec.event[:])
			case bufferSizeEvent:
				select {
				case resized <- struct{}{}:
				default:
				}
			}
		}
	}
	n := copy(b, c.rest)
	c.rest = c.rest[n:]
	return n, nil
}

// key appends a KEY_EVENT_RECORD's character, once per repeat: bKeyDown at 0, wRepeatCount at 4,
// wVirtualKeyCode at 6, uChar at 10. A character the keyboard layout has no key for comes as an Alt+Numpad
// sequence whose character rides on the Alt key-up, as ReadConsoleW reads it; every other key-up is dropped.
func (c *consoleInput) key(out []byte, e []byte) []byte {
	ch := binary.LittleEndian.Uint16(e[10:])
	down := binary.LittleEndian.Uint32(e[0:]) != 0
	if ch == 0 || !down && binary.LittleEndian.Uint16(e[6:]) != vkMenu {
		return out
	}
	var r rune
	switch {
	case utf16.IsSurrogate(rune(ch)) && ch < 0xdc00:
		c.high = ch
		return out
	case utf16.IsSurrogate(rune(ch)):
		if c.high == 0 {
			return out
		}
		r, c.high = utf16.DecodeRune(rune(c.high), rune(ch)), 0
	default:
		r = rune(ch)
	}
	for n := max(binary.LittleEndian.Uint16(e[4:]), 1); n > 0; n-- {
		out = utf8.AppendRune(out, r)
	}
	return out
}

var interruptSignals = []os.Signal{os.Interrupt}

// StdinIsTTY says whether stdin is a console.
func StdinIsTTY() bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(os.Stdin.Fd()), &mode) == nil
}
