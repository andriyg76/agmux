//go:build ghosttyvt

package vt

// Headers and libghostty-vt.a come from scripts/fetch-ghostty-vt.sh (deps/ghostty-vt).

/*
#cgo CFLAGS: -I${SRCDIR}/../../deps/ghostty-vt/include
#cgo LDFLAGS: ${SRCDIR}/../../deps/ghostty-vt/lib/libghostty-vt.a
#include <stdbool.h>
#include <stdint.h>
#include <ghostty/vt.h>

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
*/
import "C"

import (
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

func (t *Terminal) Close() {
	C.ghostty_formatter_free(t.f)
	C.ghostty_terminal_free(t.t)
	t.handle.Delete()
}
