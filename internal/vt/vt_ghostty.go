//go:build ghosttyvt

package vt

// Headers and the static library come from scripts/fetch-ghostty-vt.sh: deps/ghostty-vt on Linux and macOS, the
// release's windows-gnu zip in deps/ghostty-vt-windows-<arch> on Windows.

/*
#cgo linux darwin CFLAGS: -I${SRCDIR}/../../deps/ghostty-vt/include
#cgo linux darwin LDFLAGS: ${SRCDIR}/../../deps/ghostty-vt/lib/libghostty-vt.a
#cgo windows,amd64 CFLAGS: -I${SRCDIR}/../../deps/ghostty-vt-windows-amd64/include -DGHOSTTY_STATIC
#cgo windows,amd64 LDFLAGS: ${SRCDIR}/../../deps/ghostty-vt-windows-amd64/lib/libghostty-vt.a
#cgo windows,arm64 CFLAGS: -I${SRCDIR}/../../deps/ghostty-vt-windows-arm64/include -DGHOSTTY_STATIC
#cgo windows,arm64 LDFLAGS: ${SRCDIR}/../../deps/ghostty-vt-windows-arm64/lib/libghostty-vt.a
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <ghostty/vt.h>

// cgo's export header declares it dllexport on Windows, and clang rejects a later declaration adding that.
#ifdef _WIN32
__declspec(dllexport)
#endif
extern void goWritePty(GhosttyTerminal, void*, uint8_t*, size_t);

static GhosttyResult agmux_install(GhosttyTerminal t, uintptr_t handle) {
	GhosttyResult r = ghostty_terminal_set(t, GHOSTTY_TERMINAL_OPT_USERDATA, (const void*)handle);
	if (r != GHOSTTY_SUCCESS) return r;
	return ghostty_terminal_set(t, GHOSTTY_TERMINAL_OPT_WRITE_PTY, (const void*)goWritePty);
}

// agmux_active selects the active area, or clears the selection (the whole terminal, scrollback included).
static GhosttyResult agmux_active(GhosttyTerminal t, GhosttyFormatter f, bool active, uint16_t cols, uint16_t rows) {
	if (!active) return ghostty_formatter_set(f, GHOSTTY_FORMATTER_OPT_SELECTION, NULL);
	GhosttyPoint a = {.tag = GHOSTTY_POINT_TAG_ACTIVE}, b = {.tag = GHOSTTY_POINT_TAG_ACTIVE};
	b.value.coordinate.x = cols - 1;
	b.value.coordinate.y = rows - 1;
	GhosttySelection sel = {0};
	GhosttyResult r = ghostty_terminal_grid_ref(t, a, &sel.start);
	if (r == GHOSTTY_SUCCESS) r = ghostty_terminal_grid_ref(t, b, &sel.end);
	if (r == GHOSTTY_SUCCESS) r = ghostty_formatter_set(f, GHOSTTY_FORMATTER_OPT_SELECTION, &sel);
	return r;
}

static GhosttyResult agmux_format(GhosttyFormatter f, GhosttyFormatterFormat emit, uint32_t extras, bool trim,
                                  uint8_t** out, size_t* len) {
	GhosttyResult r = ghostty_formatter_set(f, GHOSTTY_FORMATTER_OPT_EMIT, &emit);
	if (r == GHOSTTY_SUCCESS) r = ghostty_formatter_set(f, GHOSTTY_FORMATTER_OPT_EXTRAS, &extras);
	if (r == GHOSTTY_SUCCESS) r = ghostty_formatter_set(f, GHOSTTY_FORMATTER_OPT_TRIM, &trim);
	if (r == GHOSTTY_SUCCESS) r = ghostty_formatter_format_alloc(f, NULL, out, len);
	return r;
}

// agmux_key encodes one key event: text when key is UNIDENTIFIED, otherwise that key. Returns bytes written,
// or -1 on an error; *need holds the size wanted when buf was too small.
static long agmux_key(GhosttyTerminal t, GhosttyKey key, GhosttyKeyAction action, const uint8_t* text,
                      size_t n, uint8_t* buf, size_t cap, size_t* need) {
	GhosttyKeyEncoder enc;
	GhosttyKeyEvent ev;
	if (ghostty_key_encoder_new(NULL, &enc) != GHOSTTY_SUCCESS) return -1;
	if (ghostty_key_event_new(NULL, &ev) != GHOSTTY_SUCCESS) { ghostty_key_encoder_free(enc); return -1; }
	long ret = -1;
	size_t written = 0;
	GhosttyString s = {.ptr = text, .len = n};
	if (ghostty_key_encoder_set_from_terminal(enc, t) == GHOSTTY_SUCCESS &&
	    ghostty_key_event_set_key(ev, key) == GHOSTTY_SUCCESS &&
	    ghostty_key_event_set_action(ev, action) == GHOSTTY_SUCCESS &&
	    (n == 0 || ghostty_key_event_set_utf8(ev, s) == GHOSTTY_SUCCESS)) {
		GhosttyResult r = ghostty_key_encoder_encode(enc, ev, buf, cap, &written);
		if (r == GHOSTTY_SUCCESS) ret = (long)written;
		else if (r == GHOSTTY_OUT_OF_SPACE) { *need = written; ret = -2; }
	}
	ghostty_key_event_free(ev);
	ghostty_key_encoder_free(enc);
	return ret;
}
*/
import "C"

import (
	"bytes"
	"fmt"
	"runtime/cgo"
	"unsafe"
)

const Backend = "libghostty-vt 1.0.1"

// Terminal is one libghostty-vt terminal plus the replies it wrote to the pty during the last Feed.
type Terminal struct {
	t       C.GhosttyTerminal
	f       C.GhosttyFormatter
	handle  cgo.Handle
	replies []byte
}

//export goWritePty
func goWritePty(_ C.GhosttyTerminal, userdata unsafe.Pointer, data *C.uint8_t, n C.size_t) {
	t := cgo.Handle(uintptr(userdata)).Value().(*Terminal)
	t.replies = append(t.replies, C.GoBytes(unsafe.Pointer(data), C.int(n))...)
}

func New(cols, rows int) *Terminal {
	t := &Terminal{}
	if r := C.ghostty_terminal_new(nil, &t.t, C.uint16_t(cols), C.uint16_t(rows)); r != C.GHOSTTY_SUCCESS {
		panic(fmt.Sprintf("ghostty_terminal_new: %d", r))
	}
	t.handle = cgo.NewHandle(t)
	if r := C.agmux_install(t.t, C.uintptr_t(t.handle)); r != C.GHOSTTY_SUCCESS {
		panic(fmt.Sprintf("ghostty_terminal_set: %d", r))
	}
	if r := C.ghostty_formatter_terminal_new(nil, &t.f, t.t); r != C.GHOSTTY_SUCCESS {
		panic(fmt.Sprintf("ghostty_formatter_terminal_new: %d", r))
	}
	return t
}

// Feed parses program output and returns what the terminal answered (DA, DSR, DECRQM...) for the pty.
func (t *Terminal) Feed(p []byte) (replies []byte) {
	if len(p) == 0 {
		return nil
	}
	t.replies = nil
	C.ghostty_terminal_vt_write(t.t, (*C.uint8_t)(unsafe.Pointer(&p[0])), C.size_t(len(p)))
	replies, t.replies = t.replies, nil
	return replies
}

func (t *Terminal) Resize(cols, rows int) {
	C.ghostty_terminal_resize(t.t, C.uint16_t(cols), C.uint16_t(rows), 0, 0)
}

func (t *Terminal) format(emit C.GhosttyFormatterFormat, extras C.uint32_t, trim, active bool) []byte {
	var out *C.uint8_t
	var n C.size_t
	cols, rows := t.Size()
	if r := C.agmux_active(t.t, t.f, C.bool(active), C.uint16_t(cols), C.uint16_t(rows)); r != C.GHOSTTY_SUCCESS {
		return nil
	}
	if r := C.agmux_format(t.f, emit, extras, C.bool(trim), &out, &n); r != C.GHOSTTY_SUCCESS || out == nil {
		return nil
	}
	defer C.ghostty_free(nil, out, n)
	return C.GoBytes(unsafe.Pointer(out), C.int(n))
}

// replayExtras restores everything but the palette: the attaching terminal keeps its own colors.
const replayExtras = C.GHOSTTY_FORMATTER_EXTRAS_ALL &^ C.GHOSTTY_FORMATTER_EXTRA_PALETTE

// Replay is VT output that recreates scrollback, screen, cursor and modes on a freshly cleared terminal.
func (t *Terminal) Replay() []byte {
	return t.format(C.GHOSTTY_FORMATTER_FORMAT_VT, replayExtras, true, false)
}

// ScreenText is the visible screen as plain text, or scrollback followed by it when all is set.
func (t *Terminal) ScreenText(all bool) string {
	return string(t.format(C.GHOSTTY_FORMATTER_FORMAT_PLAIN, 0, true, !all))
}

// History is scrollback and screen in zmx's HistoryFormat: 0 plain, 1 VT (no extras), 2 HTML; nil for others.
func (t *Terminal) History(format uint8) []byte {
	emit, ok := map[uint8]C.GhosttyFormatterFormat{
		0: C.GHOSTTY_FORMATTER_FORMAT_PLAIN, 1: C.GHOSTTY_FORMATTER_FORMAT_VT, 2: C.GHOSTTY_FORMATTER_FORMAT_HTML,
	}[format]
	if !ok {
		return nil
	}
	return t.format(emit, 0, true, false)
}

func (t *Terminal) get16(d C.GhosttyTerminalData) int {
	var v C.uint16_t
	C.ghostty_terminal_get(t.t, d, unsafe.Pointer(&v))
	return int(v)
}

func (t *Terminal) Cursor() Cursor {
	return Cursor{X: t.get16(C.GHOSTTY_TERMINAL_DATA_CURSOR_X), Y: t.get16(C.GHOSTTY_TERMINAL_DATA_CURSOR_Y)}
}

func (t *Terminal) Size() (cols, rows int) {
	return t.get16(C.GHOSTTY_TERMINAL_DATA_COLS), t.get16(C.GHOSTTY_TERMINAL_DATA_ROWS)
}

func (t *Terminal) Alternate() bool {
	var s C.GhosttyTerminalScreen
	C.ghostty_terminal_get(t.t, C.GHOSTTY_TERMINAL_DATA_ACTIVE_SCREEN, unsafe.Pointer(&s))
	return s == C.GHOSTTY_TERMINAL_SCREEN_ALTERNATE
}

// Pwd is the last OSC 7 value the program reported, "" for none; it is the terminal's copy, never cached.
func (t *Terminal) Pwd() string {
	var s C.GhosttyString
	if C.ghostty_terminal_get(t.t, C.GHOSTTY_TERMINAL_DATA_PWD, unsafe.Pointer(&s)) != C.GHOSTTY_SUCCESS || s.len == 0 {
		return ""
	}
	return string(bytes.TrimRight(C.GoBytes(unsafe.Pointer(s.ptr), C.int(s.len)), "\x00"))
}

func (t *Terminal) Close() {
	C.ghostty_formatter_free(t.f)
	C.ghostty_terminal_free(t.t)
	t.handle.Delete()
}

// EncodeTyped turns typed text into the keys this terminal's keyboard mode expects, CR as a Return press and
// release, as zmx's terminal.encodeTyped.
func (t *Terminal) EncodeTyped(typed []byte) ([]byte, error) {
	var out []byte
	key := func(k C.GhosttyKey, a C.GhosttyKeyAction, text []byte) error {
		var p *C.uint8_t
		if len(text) > 0 {
			p = (*C.uint8_t)(C.CBytes(text))
			defer C.free(unsafe.Pointer(p))
		}
		buf := make([]byte, 64+4*len(text))
		for {
			var need C.size_t
			n := C.agmux_key(t.t, k, a, p, C.size_t(len(text)), (*C.uint8_t)(unsafe.Pointer(&buf[0])), C.size_t(len(buf)), &need)
			switch {
			case n >= 0:
				out = append(out, buf[:n]...)
				return nil
			case n == -2 && int(need) > len(buf):
				buf = make([]byte, need)
			default:
				return fmt.Errorf("key encode failed")
			}
		}
	}
	for len(typed) > 0 {
		run := bytes.IndexByte(typed, '\r')
		if run < 0 {
			run = len(typed)
		}
		if run > 0 {
			if err := key(C.GHOSTTY_KEY_UNIDENTIFIED, C.GHOSTTY_KEY_ACTION_PRESS, typed[:run]); err != nil {
				return nil, err
			}
		}
		if run == len(typed) {
			break
		}
		if err := key(C.GHOSTTY_KEY_ENTER, C.GHOSTTY_KEY_ACTION_PRESS, nil); err != nil {
			return nil, err
		}
		if err := key(C.GHOSTTY_KEY_ENTER, C.GHOSTTY_KEY_ACTION_RELEASE, nil); err != nil {
			return nil, err
		}
		typed = typed[run+1:]
	}
	return out, nil
}
