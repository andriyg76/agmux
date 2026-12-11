package session

import (
	"sync"
	"sync/atomic"

	"github.com/andriyg76/agmux/internal/wire"
)

// A frame is built once and shared by every client it goes to; the last writer done with it returns it to the
// pool of its size class. A pool gives memory back only when half its frames sit free, a quarter of the pool at a
// time and never below its floor, so a burst of output does not leave the daemon reallocating as it ends.
// A small frame holds a whole pty read, which is read into it in place. A frame past the huge size (a long
// history or capture) is allocated alone and left to the collector.
const (
	ptyRead    = 32 << 10
	smallFrame = wire.HeaderLen + ptyRead
	largeFrame = 1 << 20
	hugeFrame  = 10 << 20
)

var framePools = [3]*framePool{
	{size: smallFrame, floor: 12, class: 0},
	{size: largeFrame, floor: 12, class: 1},
	{size: hugeFrame, floor: 3, class: 2},
}

type framePool struct {
	mu    sync.Mutex
	free  []*frame
	total int // frames of this pool, in use or free
	size  int
	floor int
	class int8
}

type frame struct {
	b     []byte
	refs  atomic.Int32
	class int8 // index in framePools, -1 for an oversized frame
}

func (p *framePool) get() *frame {
	p.mu.Lock()
	defer p.mu.Unlock()
	if k := len(p.free); k > 0 {
		f := p.free[k-1]
		p.free[k-1] = nil
		p.free = p.free[:k-1]
		return f
	}
	p.total++
	return &frame{b: make([]byte, p.size), class: p.class}
}

func (p *framePool) put(f *frame) {
	f.b = f.b[:cap(f.b)]
	p.mu.Lock()
	defer p.mu.Unlock()
	p.free = append(p.free, f)
	if 2*len(p.free) < p.total || p.total <= p.floor {
		return
	}
	k := min(max(p.total/4, 1), p.total-p.floor)
	keep := len(p.free) - k
	clear(p.free[keep:])
	p.free = p.free[:keep]
	p.total -= k
}

// allocFrame is a frame for n bytes, header included, held once by the caller.
func allocFrame(n int) *frame {
	var f *frame
	switch {
	case n <= smallFrame:
		f = framePools[0].get()
	case n <= largeFrame:
		f = framePools[1].get()
	case n <= hugeFrame:
		f = framePools[2].get()
	default:
		f = &frame{b: make([]byte, n), class: -1}
	}
	f.b = f.b[:n]
	f.refs.Store(1)
	return f
}

// newFrame is a frame with p as its payload, held once by the caller.
func newFrame(tag wire.Tag, p []byte) *frame {
	f := allocFrame(wire.HeaderLen + len(p))
	wire.PutHeader(f.b, tag, len(p))
	copy(f.b[wire.HeaderLen:], p)
	return f
}

// size is what f keeps allocated, which a client's backlog is counted in: a short read still holds a small frame.
func (f *frame) size() int { return cap(f.b) }

func (f *frame) retain() { f.refs.Add(1) }

func (f *frame) release() {
	if f.refs.Add(-1) == 0 && f.class >= 0 {
		framePools[f.class].put(f)
	}
}
