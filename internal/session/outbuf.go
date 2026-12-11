package session

import (
	"math/bits"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/andriyg76/agmux/internal/wire"
)

// A frame is built once and shared by every client it goes to; the last writer done with it returns it to the
// pool of its size class. A small or large pool gives memory back only when half its frames sit free, a third of
// them at a time, never below its floor: a burst of output does not leave the daemon reallocating as it ends.
// The huge pool holds what costs most, so it keeps fewer: once 30% of it is free, it frees all free frames beyond
// a third of those in use, largest first, keeping at least hugeFloor.
const (
	smallFrame = 4 << 10
	largeFrame = 64 << 10
	hugeFloor  = 3
)

var framePools = [3]*framePool{
	{size: smallFrame, floor: 12, class: 0},
	{size: largeFrame, floor: 12, class: 1},
	{floor: hugeFloor, class: 2}, // huge: replay, history, capture; sized per frame
}

type framePool struct {
	mu    sync.Mutex
	free  []*frame // huge: ascending capacity
	total int      // frames of this pool, in use or free
	size  int      // 0 for huge
	floor int
	class int8
}

type frame struct {
	b     []byte
	refs  atomic.Int32
	class int8
}

func (p *framePool) get(n int) *frame {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.size > 0 {
		if k := len(p.free); k > 0 {
			f := p.free[k-1]
			p.free[k-1] = nil
			p.free = p.free[:k-1]
			return f
		}
		p.total++
		return &frame{b: make([]byte, p.size), class: p.class}
	}
	if i := sort.Search(len(p.free), func(i int) bool { return cap(p.free[i].b) >= n }); i < len(p.free) {
		f := p.free[i]
		p.free = append(p.free[:i], p.free[i+1:]...)
		return f
	}
	p.total++
	return &frame{b: make([]byte, 1<<bits.Len(uint(n-1))), class: p.class}
}

func (p *framePool) put(f *frame) {
	f.b = f.b[:cap(f.b)]
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.size > 0 {
		p.free = append(p.free, f)
	} else {
		i := sort.Search(len(p.free), func(i int) bool { return cap(p.free[i].b) >= cap(f.b) })
		p.free = append(p.free, nil)
		copy(p.free[i+1:], p.free[i:])
		p.free[i] = f
	}
	keep := len(p.free)
	if p.size > 0 {
		if 2*len(p.free) >= p.total && p.total > p.floor {
			keep -= min(max(p.total/3, 1), p.total-p.floor, len(p.free))
		}
	} else if 10*len(p.free) >= 3*p.total {
		keep = min(keep, max((p.total-len(p.free)+2)/3, p.floor))
	}
	p.total -= len(p.free) - keep
	clear(p.free[keep:]) // the largest go first: the tail, for huge
	p.free = p.free[:keep]
}

// newFrame is a frame with p as its payload, held once by the caller.
func newFrame(tag wire.Tag, p []byte) *frame {
	n := wire.HeaderLen + len(p)
	pool := framePools[2]
	switch {
	case n <= smallFrame:
		pool = framePools[0]
	case n <= largeFrame:
		pool = framePools[1]
	}
	f := pool.get(n)
	f.b = f.b[:n]
	wire.PutHeader(f.b, tag, len(p))
	copy(f.b[wire.HeaderLen:], p)
	f.refs.Store(1)
	return f
}

func (f *frame) retain() { f.refs.Add(1) }

func (f *frame) release() {
	if f.refs.Add(-1) == 0 {
		framePools[f.class].put(f)
	}
}
