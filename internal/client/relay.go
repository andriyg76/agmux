package client

import (
	"fmt"
	"os"
	"runtime"
	"time"
)

// The managed-attach role report, zmx's role.zig: the daemon's Role frames become a title with a reserved
// prefix on the client's stdout, written where it cannot split an escape sequence or a UTF-8 character.
const (
	roleDeadline    = 250 * time.Millisecond // how long a role waits for a safe place before one is forced
	roleRepeatQuiet = 100 * time.Millisecond // how long output stays quiet before a role is written again on Windows
	nonceMax        = 64
)

// ManagedNonce is ZMX_MANAGED when it is a plain token, else "".
func ManagedNonce() string { return tokenEnv("ZMX_MANAGED") }

func tokenEnv(name string) string {
	v := os.Getenv(name)
	if len(v) == 0 || len(v) > nonceMax {
		return ""
	}
	for _, c := range []byte(v) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			return ""
		}
	}
	return v
}

type roleChange struct {
	generation uint32
	role       uint8
}

var roleNames = [...]string{"unowned", "leader", "follower"}

type relay struct {
	nonce   string
	vt      ground
	pending *roleChange
	due     time.Time
	// ConPTY sends one title per frame, so a role written just ahead of output that sets a title never reaches
	// the terminal; on Windows the last role is written once more after output has been quiet.
	repeats       bool
	repeat        *roleChange
	repeatDue     time.Time // zero: not scheduled yet
	repeatStalled bool      // output went quiet inside an escape sequence: wait for more output, not a timer
}

func newRelay(nonce string) *relay { return &relay{nonce: nonce, repeats: runtime.GOOS == "windows"} }

func (r *relay) forward(out []byte, output []byte) []byte {
	rest := output
	if r.pending != nil {
		n, ok := r.vt.untilGround(rest)
		if !ok {
			return append(out, rest...)
		}
		out = append(out, rest[:n]...)
		out = r.flush(out)
		rest = rest[n:]
	}
	r.vt.feed(rest)
	out = append(out, rest...)
	if len(output) > 0 {
		r.repeatDue, r.repeatStalled = time.Time{}, false
	}
	return out
}

func (r *relay) roleChanged(out []byte, c roleChange, now time.Time) []byte {
	if r.pending == nil {
		r.due = now.Add(roleDeadline)
	}
	r.pending = &c
	if r.vt.ground() {
		out = r.flush(out)
	}
	return out
}

// wait is how long the caller may block before expire is due; ok is false for no limit.
func (r *relay) wait(now time.Time) (time.Duration, bool) {
	if r.pending != nil {
		return min(max(r.due.Sub(now), 0), roleDeadline), true
	}
	if r.repeat == nil || r.repeatStalled {
		return 0, false
	}
	if r.repeatDue.IsZero() {
		return roleRepeatQuiet, true
	}
	return min(max(r.repeatDue.Sub(now), 0), roleRepeatQuiet), true
}

// expire forces a role a program stopped mid-sequence would hold back: CAN returns every parser to ground.
func (r *relay) expire(out []byte, now time.Time) []byte {
	if r.pending == nil {
		return r.repeatWhenQuiet(out, now)
	}
	if now.Before(r.due) {
		return out
	}
	out = append(out, 0x18)
	r.vt = ground{}
	return r.flush(out)
}

func (r *relay) repeatWhenQuiet(out []byte, now time.Time) []byte {
	if r.repeat == nil {
		return out
	}
	if r.repeatDue.IsZero() {
		r.repeatDue = now.Add(roleRepeatQuiet)
		return out
	}
	if now.Before(r.repeatDue) {
		return out
	}
	if !r.vt.ground() {
		r.repeatStalled = true
		return out
	}
	c := *r.repeat
	r.repeat = nil
	return r.write(out, c)
}

func (r *relay) flush(out []byte) []byte {
	if r.pending == nil {
		return out
	}
	c := *r.pending
	r.pending = nil
	if r.repeats {
		r.repeat, r.repeatDue, r.repeatStalled = &c, time.Time{}, false
	}
	return r.write(out, c)
}

func (r *relay) write(out []byte, c roleChange) []byte {
	name := "unknown"
	if int(c.role) < len(roleNames) {
		name = roleNames[c.role]
	}
	return fmt.Appendf(out, "\x1b]2;zmx-role;%s:%s:%d\x1b\\", r.nonce, name, c.generation)
}

// ground tracks just enough of the VT parser to say whether the output stands outside any escape sequence
// and UTF-8 character.
type ground struct {
	state uint8
	utf8  uint8 // continuation bytes still due
}

const (
	stGround = iota
	stEsc
	stEscInter
	stCSI
	stString // OSC, DCS, SOS, PM, APC
	stStringEsc
)

func (g *ground) ground() bool { return g.state == stGround && g.utf8 == 0 }

func (g *ground) feed(p []byte) {
	for _, b := range p {
		g.step(b)
	}
}

// untilGround feeds p up to the first byte after which the stream is at ground; ok is false when it never is.
func (g *ground) untilGround(p []byte) (int, bool) {
	if g.ground() {
		return 0, true
	}
	for i, b := range p {
		g.step(b)
		if g.ground() {
			return i + 1, true
		}
	}
	return len(p), false
}

func (g *ground) step(b byte) {
	if b == 0x18 || b == 0x1a { // CAN and SUB abort any sequence
		*g = ground{}
		return
	}
	switch g.state {
	case stGround:
		if g.utf8 > 0 {
			if b&0xc0 == 0x80 {
				g.utf8--
				return
			}
			g.utf8 = 0
		}
		switch {
		case b == 0x1b:
			g.state = stEsc
		case b >= 0xc0 && b < 0xe0:
			g.utf8 = 1
		case b >= 0xe0 && b < 0xf0:
			g.utf8 = 2
		case b >= 0xf0 && b < 0xf8:
			g.utf8 = 3
		}
	case stEsc:
		switch {
		case b == '[':
			g.state = stCSI
		case b == ']' || b == 'P' || b == 'X' || b == '^' || b == '_':
			g.state = stString
		case b >= 0x20 && b <= 0x2f:
			g.state = stEscInter
		case b >= 0x30 && b <= 0x7e:
			g.state = stGround
		}
	case stEscInter:
		switch {
		case b == 0x1b:
			g.state = stEsc
		case b >= 0x30 && b <= 0x7e:
			g.state = stGround
		}
	case stCSI:
		switch {
		case b == 0x1b:
			g.state = stEsc
		case b >= 0x40 && b <= 0x7e:
			g.state = stGround
		}
	case stString:
		switch b {
		case 0x07:
			g.state = stGround
		case 0x1b:
			g.state = stStringEsc
		}
	case stStringEsc:
		if b == '\\' {
			g.state = stGround
			return
		}
		g.state = stEsc
		g.step(b)
	}
}
