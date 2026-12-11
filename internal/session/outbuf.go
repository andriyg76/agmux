package session

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/andriyg76/agmux/internal/wire"
)

// A frame is built once and shared by every client it goes to; the last writer done with it returns it to the
// pool of its size class. get and put only take and return; a watcher goroutine sizes the pools (watchPools).
// A read frame holds a whole pty read, read into it in place; a read that fits a short frame is copied into the
// smallest that holds it, because a client's backlog is counted in what its frames hold and most reads are tens
// of bytes. A frame past the huge size (a long history or capture) is allocated alone and left to the collector.
const (
	ptyRead    = 32 << 10
	shortMin   = 64
	shortMax   = 4 << 10
	readFrame  = wire.HeaderLen + ptyRead
	largeFrame = 1 << 20
	hugeFrame  = 10 << 20
)

// framePools ascend by size: short frames 64 B to 4 KiB in powers of two, then read, large and huge.
var framePools = func() []*framePool {
	var ps []*framePool
	for size := shortMin; size <= shortMax; size *= 2 {
		ps = append(ps, &framePool{size: size, floor: 12})
	}
	ps = append(ps, &framePool{size: readFrame, floor: 12}, &framePool{size: largeFrame, floor: 12},
		&framePool{size: hugeFrame, floor: 3})
	for i, p := range ps {
		p.class = int8(i)
	}
	return ps
}()

type framePool struct {
	mu        sync.Mutex
	free      []*frame
	total     int // frames of this pool, in use or free
	size      int
	floor     int
	class     int8
	slackFrom time.Time // since when over half the pool has sat free; zero while it has not
}

// watchPools runs once per daemon. Every poolTick it tops a pool up to poolTarget free when under poolLow, and
// gives back down to poolTarget, never below the floor, once over half has sat free for poolSlack; the target
// is the same both ways, so a pool settles there rather than swing between the two bounds.
var (
	poolTick  = time.Second
	poolSlack = 30 * time.Second
	watchOnce sync.Once
)

const (
	poolLow    = 10 // percent free
	poolTarget = 30
)

func watchPools() {
	for range time.Tick(poolTick) {
		now := time.Now()
		for _, p := range framePools {
			p.tune(now)
		}
	}
}

// tune allocates outside the lock: frames of the huge class are 10 MiB.
func (p *framePool) tune(now time.Time) {
	p.mu.Lock()
	used, free := p.total-len(p.free), len(p.free)
	want := (poolTarget*used + 100 - poolTarget - 1) / (100 - poolTarget) // free/(used+free) >= poolTarget%
	grow := 0
	switch {
	case p.total > 0 && 100*free < poolLow*p.total:
		grow = want - free
		p.slackFrom = time.Time{}
	case 2*free <= p.total:
		p.slackFrom = time.Time{}
	case p.slackFrom.IsZero():
		p.slackFrom = now
	case now.Sub(p.slackFrom) >= poolSlack:
		keep := max(want, p.floor-used, 0)
		if keep < free {
			clear(p.free[keep:])
			p.free = p.free[:keep]
			p.total -= free - keep
		}
		p.slackFrom = time.Time{}
	}
	p.mu.Unlock()
	if grow <= 0 {
		return
	}
	fresh := make([]*frame, grow)
	for i := range fresh {
		fresh[i] = &frame{b: make([]byte, p.size), class: p.class}
	}
	p.mu.Lock()
	p.free = append(p.free, fresh...)
	p.total += grow
	p.mu.Unlock()
}

type frame struct {
	b     []byte
	refs  atomic.Int32
	class int8 // index in framePools, -1 for an oversized frame
}

func (p *framePool) get() *frame {
	watchOnce.Do(func() { go watchPools() })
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
	p.free = append(p.free, f)
	p.mu.Unlock()
}

// allocFrame is a frame for n bytes, header included, from the smallest class that holds it, held once by the
// caller.
func allocFrame(n int) *frame {
	f := &frame{class: -1}
	for _, p := range framePools {
		if n <= p.size {
			f = p.get()
			break
		}
	}
	if f.class < 0 {
		f.b = make([]byte, n)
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
