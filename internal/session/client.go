package session

import (
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/andriyg76/agmux/internal/wire"
)

// Output a client has not read is held per client, never in the session loop, so one slow reader stalls nobody.
// Past its bound a terminal skips output and is redrawn from the screen state once it has read what it had
// (catchUp); a one-shot client (`run`, `tail`) needs the stream itself, so past its larger bound it is dropped.
// zmx holds without bound instead: a client that stops reading costs it memory, as much as the program writes.
const (
	terminalBacklog = 4 << 20
	queueSmall      = 64 // frames: the queue's capacity after a burst, see shrinkQueue
	streamBacklog   = 64 << 20
	// writeTimeout bounds delivering what is queued once a client is done with: a detached client that stopped
	// reading must not hold its writer. While attached a client may stall as long as it likes.
	writeTimeout = 2 * time.Second
	// catchUpSeq leaves an alternate screen and clears screen and scrollback: replay expects a fresh terminal.
	catchUpSeq = "\x1b[?1049l\x1b[0m\x1b[H\x1b[2J\x1b[3J"
)

type client struct {
	conn       net.Conn
	mu         sync.Mutex
	ready      *sync.Cond
	queue      []*frame
	spare      []*frame     // the writer's previous batch, reused as the next queue
	bigAt      time.Time    // the last batch longer than queueSmall
	shrink     *time.Timer  // armed while the queue's capacity is over queueSmall
	queued     int          // bytes of program output in queue, what lagging is judged by
	closed     bool         // no more frames: the writer ends the connection once the queue is out
	pending    atomic.Int64 // frames queued and not yet written
	writerDone chan struct{}
	// lagging is the session loop's: output is skipped until the writer reports the queue empty (evCatchUp)
	lagging     bool
	catchUpSent atomic.Bool

	terminal    bool // sent Init: a `zmx attach`, not a one-shot request
	managed     bool
	claimOnInit bool
	token       string
	reclaimFrom string
	told        int    // the role last sent, -1 for none
	env         string // tracked environment an attach reported (EnvSet), read back by print-env
}

func newClient(conn net.Conn) *client {
	c := &client{conn: conn, writerDone: make(chan struct{}), told: -1}
	c.ready = sync.NewCond(&c.mu)
	c.catchUpSent.Store(true) // armed only when the client starts lagging
	return c
}

// enqueue takes a reference of its own to f. Only program output counts toward the backlog: a reply or a
// redraw is what the client asked for, and a large redraw must not set it lagging again at once.
func (c *client) enqueue(f *frame, output bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	f.retain()
	c.queue = append(c.queue, f)
	if output {
		c.queued += f.size()
	}
	c.pending.Add(1)
	c.ready.Signal()
}

func (c *client) backlog() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.queued
}

// shrinkQueue gives back what a burst grew the queue to, once shrinkAfter passes without one. A queue still
// holding frames keeps its capacity; the next look comes after another shrinkAfter.
func (c *client) shrinkQueue() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	if d := shrinkAfter - time.Since(c.bigAt); d > 0 {
		c.shrink.Reset(d)
		return
	}
	if len(c.queue) == 0 && cap(c.queue) > queueSmall {
		c.queue = make([]*frame, 0, queueSmall)
	}
	if cap(c.spare) > queueSmall {
		c.spare = nil
	}
	if cap(c.queue) > queueSmall {
		c.shrink.Reset(shrinkAfter)
		return
	}
	c.shrink = nil
}

func (c *client) empty() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.queue) == 0
}

func (c *client) close() {
	c.mu.Lock()
	if c.shrink != nil {
		c.shrink.Stop()
	}
	c.closed = true
	c.ready.Signal()
	c.mu.Unlock()
}

// write sends the queue in batches; drained is called each time it empties.
func (c *client) write(drained func()) {
	defer close(c.writerDone)
	defer c.conn.Close()
	var bufs [][]byte
	for {
		c.mu.Lock()
		for len(c.queue) == 0 && !c.closed {
			c.ready.Wait()
		}
		batch, closed := c.queue, c.closed
		c.queue, c.spare, c.queued = c.spare[:0], nil, 0
		if len(batch) > queueSmall {
			c.bigAt = time.Now()
			if c.shrink == nil && !closed {
				c.shrink = time.AfterFunc(shrinkAfter, c.shrinkQueue)
			}
		}
		c.mu.Unlock()
		if len(batch) == 0 {
			return
		}
		if closed {
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		}
		bufs = bufs[:0]
		for _, f := range batch {
			bufs = append(bufs, f.b)
		}
		nb := net.Buffers(bufs) // WriteTo consumes its copy of the slice header, not bufs
		_, err := nb.WriteTo(c.conn)
		releaseAll(batch)
		c.pending.Add(-int64(len(batch)))
		c.mu.Lock()
		c.spare = batch[:0]
		if cap(batch) > queueSmall && c.shrink == nil && !c.closed { // grown while the timer had already run
			c.shrink = time.AfterFunc(shrinkAfter, c.shrinkQueue)
		}
		c.mu.Unlock()
		if err != nil {
			c.close()
			c.mu.Lock()
			c.pending.Add(-int64(len(c.queue)))
			releaseAll(c.queue)
			c.queue, c.queued = nil, 0
			c.mu.Unlock()
			return
		}
		if !closed {
			drained()
		}
	}
}

// releaseAll drops the references a batch holds and clears it, so a reused slice keeps no frame alive.
func releaseAll(fs []*frame) {
	for i, f := range fs {
		f.release()
		fs[i] = nil
	}
}

func (s *Session) send(c *client, tag wire.Tag, p []byte) {
	f := newFrame(tag, p)
	c.enqueue(f, false)
	f.release()
}

// broadcast is program output for every client, one frame shared by all.
func (s *Session) broadcast(p []byte) {
	f := newFrame(wire.TagOutput, p)
	s.broadcastFrame(f)
	f.release()
}

func (s *Session) broadcastFrame(f *frame) {
	for c := range s.clients { // one-shot clients too: `zmx run` and `tail` read the output
		s.output(c, f)
	}
}

// output queues f for c: skipped while c lags, dropped with c past a one-shot bound.
func (s *Session) output(c *client, f *frame) {
	if c.lagging {
		return
	}
	limit := streamBacklog
	if c.terminal {
		limit = terminalBacklog
	}
	if c.backlog()+f.size() <= limit {
		c.enqueue(f, true)
		return
	}
	if !c.terminal {
		s.log.Printf("client dropped: %d bytes of output unread", c.backlog())
		s.drop(c)
		return
	}
	c.lagging = true
	c.catchUpSent.Store(false)
}

// drained runs on c's writer: a lagging client that has read its queue asks the loop for a redraw, once.
func (s *Session) drained(c *client) {
	if c.empty() && !c.catchUpSent.Swap(true) {
		s.post(event{kind: evCatchUp, client: c})
	}
}

func (s *Session) catchUp(c *client) {
	if _, ok := s.clients[c]; !ok || !c.lagging {
		return
	}
	c.lagging = false
	s.send(c, wire.TagOutput, append([]byte(catchUpSeq), s.vt.Replay()...))
}
