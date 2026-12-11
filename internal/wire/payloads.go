package wire

import (
	"encoding/binary"
	"fmt"
)

var le = binary.LittleEndian

// Resize is ipc.Resize (8 bytes), the payload of Init and Resize. The zmx 1.x client sends it once;
// ParseResize also takes the 4-byte form older clients appended.
type Resize struct{ Rows, Cols, XPixel, YPixel uint16 }

func (r Resize) Bytes() []byte {
	b := make([]byte, 8)
	le.PutUint16(b[0:], r.Rows)
	le.PutUint16(b[2:], r.Cols)
	le.PutUint16(b[4:], r.XPixel)
	le.PutUint16(b[6:], r.YPixel)
	return b
}

// ParseResize accepts both lengths; ok is false for an empty payload, the daemon's "state your size".
func ParseResize(p []byte) (r Resize, ok bool, err error) {
	switch len(p) {
	case 0:
		return Resize{}, false, nil
	case 4:
		return Resize{Rows: le.Uint16(p[0:]), Cols: le.Uint16(p[2:])}, true, nil
	case 8:
		return Resize{le.Uint16(p[0:]), le.Uint16(p[2:]), le.Uint16(p[4:]), le.Uint16(p[6:])}, true, nil
	}
	return Resize{}, false, fmt.Errorf("resize payload of %d bytes", len(p))
}

// Capture is ipc.Capture (8 bytes).
type Capture struct {
	Format uint8
	Rows   uint32
}

func (c Capture) Bytes() []byte {
	b := make([]byte, 8)
	b[0] = c.Format
	le.PutUint32(b[4:], c.Rows)
	return b
}

func ParseCapture(p []byte) (Capture, error) {
	if len(p) != 8 {
		return Capture{}, fmt.Errorf("capture payload of %d bytes", len(p))
	}
	return Capture{Format: p[0], Rows: le.Uint32(p[4:])}, nil
}

// ManageClaim is the claim bit of ipc.ManageFlags.
const ManageClaim = 1

type Role uint8

const (
	RoleUnowned  Role = 0
	RoleLeader   Role = 1
	RoleFollower Role = 2
)

// RoleChange is ipc.RoleChange: u32 generation, u8 role, padded to 8.
func RoleChange(generation uint32, role Role) []byte {
	b := make([]byte, 8)
	le.PutUint32(b, generation)
	b[4] = byte(role)
	return b
}

type TypeResult uint8

const (
	TypeAccepted TypeResult = 0
	TypeRejected TypeResult = 1
)

type ScreenMode uint8

const (
	ScreenActive ScreenMode = 0
	ScreenAll    ScreenMode = 1
)

// ScreenHeader is ipc.ScreenHeader: 17 bytes of fields padded to 24.
type ScreenHeader struct {
	Revision         uint64
	Cols, Rows       uint16
	CursorX, CursorY uint16
	Alternate        bool
}

const screenHeaderLen = 24

func (h ScreenHeader) Bytes() []byte {
	b := make([]byte, screenHeaderLen)
	le.PutUint64(b[0:], h.Revision)
	le.PutUint16(b[8:], h.Cols)
	le.PutUint16(b[10:], h.Rows)
	le.PutUint16(b[12:], h.CursorX)
	le.PutUint16(b[14:], h.CursorY)
	if h.Alternate {
		b[16] = 1
	}
	return b
}

// ParseScreen splits a Screen reply into its header and text; ok is false when it is too short.
func ParseScreen(p []byte) (h ScreenHeader, text []byte, ok bool) {
	if len(p) < screenHeaderLen {
		return h, nil, false
	}
	h = ScreenHeader{Revision: le.Uint64(p[0:]), Cols: le.Uint16(p[8:]), Rows: le.Uint16(p[10:]),
		CursorX: le.Uint16(p[12:]), CursorY: le.Uint16(p[14:]), Alternate: p[16] != 0}
	return h, p[screenHeaderLen:], true
}

const (
	maxCmdLen = 256
	maxCwdLen = 256
	infoLen   = 552
)

// Info is ipc.Info, a frozen 552-byte shape: `zmx list` breaks on any other size.
type Info struct {
	Clients      uint64
	PID          int32
	Cmd, Cwd     string
	CreatedAt    uint64
	TaskEndedAt  uint64
	TaskExitCode uint8
}

func (i Info) Bytes() []byte {
	b := make([]byte, infoLen)
	le.PutUint64(b[0:], i.Clients)
	le.PutUint32(b[8:], uint32(i.PID))
	cmd, cwd := truncate(i.Cmd, maxCmdLen), truncate(i.Cwd, maxCwdLen)
	le.PutUint16(b[12:], uint16(len(cmd)))
	le.PutUint16(b[14:], uint16(len(cwd)))
	copy(b[16:], cmd)
	copy(b[16+maxCmdLen:], cwd)
	le.PutUint64(b[528:], i.CreatedAt)
	le.PutUint64(b[536:], i.TaskEndedAt)
	b[544] = i.TaskExitCode
	b[545] = ProtocolVersion
	return b
}

func ParseInfo(p []byte) (Info, error) {
	if len(p) != infoLen {
		return Info{}, fmt.Errorf("info payload of %d bytes, want %d", len(p), infoLen)
	}
	if p[545] != ProtocolVersion {
		return Info{}, ErrVersion
	}
	cmdLen := min(int(le.Uint16(p[12:])), maxCmdLen)
	cwdLen := min(int(le.Uint16(p[14:])), maxCwdLen)
	return Info{
		Clients:      le.Uint64(p[0:]),
		PID:          int32(le.Uint32(p[8:])),
		Cmd:          string(p[16 : 16+cmdLen]),
		Cwd:          string(p[16+maxCmdLen : 16+maxCmdLen+cwdLen]),
		CreatedAt:    le.Uint64(p[528:]),
		TaskEndedAt:  le.Uint64(p[536:]),
		TaskExitCode: p[544],
	}, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
