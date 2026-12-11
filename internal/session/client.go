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
	queue      [][]byte
	queued     int          // bytes in queue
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

func (c *client) enqueue(frame []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.queue = append(c.queue, frame)
	c.queued += len(frame)
	c.pending.Add(1)
	c.ready.Signal()
}

func (c *client) backlog() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.queued
}

func (c *client) close() {
	c.mu.Lock()
	c.closed = true
	c.ready.Signal()
	c.mu.Unlock()
}

// write sends the queue in batches; drained is called each time it empties.
func (c *client) write(drained func()) {
	defer close(c.writerDone)
	defer c.conn.Close()
	for {
		c.mu.Lock()
		for len(c.queue) == 0 && !c.closed {
			c.ready.Wait()
		}
		batch, closed := c.queue, c.closed
		c.queue, c.queued = nil, 0
		c.mu.Unlock()
		if len(batch) == 0 {
			return
		}
		if closed {
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		}
		bufs := net.Buffers(batch)
		_, err := bufs.WriteTo(c.conn)
		c.pending.Add(-int64(len(batch)))
		if err != nil {
			c.close()
			c.mu.Lock()
			c.pending.Add(-int64(len(c.queue)))
			c.queue, c.queued = nil, 0
			c.mu.Unlock()
			return
		}
		if !closed {
			drained()
		}
	}
}

func (s *Session) send(c *client, tag wire.Tag, p []byte) {
	c.enqueue(wire.AppendFrame(nil, tag, p))
}

// output is program output for one client: skipped while it lags, dropped with it past a one-shot bound.
func (s *Session) output(c *client, p []byte) {
	if c.lagging {
		return
	}
	limit := streamBacklog
	if c.terminal {
		limit = terminalBacklog
	}
	if c.backlog()+len(p) <= limit {
		s.send(c, wire.TagOutput, p)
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
	if c.backlog() == 0 && !c.catchUpSent.Swap(true) {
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
