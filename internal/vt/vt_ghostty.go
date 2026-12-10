//go:build ghosttyvt

package vt

// TODO: bind libghostty-vt's C API. Headers and the static library come per target (agterm-windows'
// scripts/fetch-ghostty-vt.ps1 for Windows, a musl build for Linux); point CGO_CFLAGS/CGO_LDFLAGS at them.

/*
#cgo LDFLAGS: -lghostty-vt
#include <ghostty/vt.h>
*/
import "C"

type Terminal struct{ h C.GhosttyTerminal }

func New(cols, rows int) *Terminal                 { panic("TODO") }
func (t *Terminal) Feed(p []byte) (replies []byte) { panic("TODO") }
func (t *Terminal) Resize(cols, rows int)          { panic("TODO") }
func (t *Terminal) Replay() []byte                 { panic("TODO") }
func (t *Terminal) ScreenText(all bool) string     { panic("TODO") }
func (t *Terminal) Cursor() Cursor                 { panic("TODO") }
func (t *Terminal) Alternate() bool                { panic("TODO") }
func (t *Terminal) Close()                         { panic("TODO") }
