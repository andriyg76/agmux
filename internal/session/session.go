// Package session is one session inside an agmux daemon: pty + vt + clients + leader, owned by a single loop
// goroutine. Leadership follows upstream zmx for now (Init with no leader leads; a follower's input takes the
// lead and is asked for its size); agterm's managed leadership (0001, 0008) comes later.
package session

import (
	"bytes"
	"errors"
	"io"
	"log"
	"net"
	"strings"
	"time"

	"github.com/andriyg76/zmx-win/internal/listen"
	"github.com/andriyg76/zmx-win/internal/ptyhost"
	"github.com/andriyg76/zmx-win/internal/vt"
	"github.com/andriyg76/zmx-win/internal/wire"
)

const (
	clientQueue  = 1024
	drainTimeout = 2 * time.Second
)

type Config struct {
	Dir, Name string
	Spec      ptyhost.Spec
}

type Session struct {
	cfg     Config
	pty     ptyhost.Pty
	vt      *vt.Terminal
	ln      net.Listener
	created time.Time

	events   chan event
	stopping chan struct{} // closed when shutdown starts; producers stop posting
	done     chan struct{}

	clients  map[*client]struct{}
	leader   *client
	size     wire.Resize
	revision uint64 // advances on every pty read and resize, carried in each ScreenHeader
}

type client struct {
	conn     net.Conn
	out      chan []byte
	terminal bool // sent Init: a `zmx attach`, not a one-shot request
}

type event struct {
	kind   int
	data   []byte
	client *client
	frame  wire.Frame
}

const (
	evPty = iota
	evPtyEOF
	evJoin
	evFrame
	evGone
)

// Start publishes the session socket first, so a losing creator never starts a program, then the program.
func Start(cfg Config) (*Session, error) {
	ln, err := listen.Publish(cfg.Dir, cfg.Name)
	if err != nil {
		return nil, err
	}
	p, err := ptyhost.Start(cfg.Spec)
	if err != nil {
		ln.Close()
		_ = listen.Remove(cfg.Dir, cfg.Name)
		return nil, err
	}
	s := &Session{
		cfg: cfg, pty: p, ln: ln, created: time.Now(),
		vt:       vt.New(int(cfg.Spec.Cols), int(cfg.Spec.Rows)),
		events:   make(chan event, 64),
		stopping: make(chan struct{}),
		done:     make(chan struct{}),
		clients:  map[*client]struct{}{},
		size:     wire.Resize{Rows: cfg.Spec.Rows, Cols: cfg.Spec.Cols},
	}
	go s.readPty()
	go s.accept()
	go s.loop()
	return s, nil
}

func (s *Session) Name() string          { return s.cfg.Name }
func (s *Session) Done() <-chan struct{} { return s.done }

func (s *Session) post(ev event) bool {
	select {
	case s.events <- ev:
		return true
	case <-s.stopping:
		return false
	}
}

func (s *Session) readPty() {
	for {
		buf := make([]byte, 32<<10)
		n, err := s.pty.Read(buf)
		if n > 0 {
			if !s.post(event{kind: evPty, data: buf[:n]}) {
				return
			}
		}
		if err != nil {
			s.post(event{kind: evPtyEOF})
			return
		}
	}
}

func (s *Session) accept() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		c := &client{conn: conn, out: make(chan []byte, clientQueue)}
		go c.write()
		if !s.post(event{kind: evJoin, client: c}) {
			close(c.out)
			return
		}
		go s.readClient(c)
	}
}

func (s *Session) readClient(c *client) {
	r := wire.NewReader(c.conn)
	for {
		f, err := r.Next()
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				log.Printf("%s: client: %v", s.cfg.Name, err)
			}
			s.post(event{kind: evGone, client: c})
			return
		}
		if !s.post(event{kind: evFrame, client: c, frame: f}) {
			return
		}
	}
}

// write drains the queue; a closed queue ends the connection once what was queued is out.
func (c *client) write() {
	for b := range c.out {
		_ = c.conn.SetWriteDeadline(time.Now().Add(drainTimeout))
		if _, err := c.conn.Write(b); err != nil {
			break
		}
	}
	c.conn.Close()
}

func (s *Session) send(c *client, tag wire.Tag, p []byte) {
	select {
	case c.out <- wire.AppendFrame(nil, tag, p):
	default: // a client this far behind is dropped rather than stalling the session
		log.Printf("%s: dropping a client that stopped reading", s.cfg.Name)
		s.drop(c)
	}
}

func (s *Session) drop(c *client) {
	if _, ok := s.clients[c]; !ok {
		return
	}
	delete(s.clients, c)
	close(c.out)
	if s.leader == c {
		s.leader = nil
	}
}

func (s *Session) loop() {
	defer close(s.done)
	for ev := range s.events {
		switch ev.kind {
		case evPty:
			s.revision++
			if replies := s.vt.Feed(ev.data); len(replies) > 0 {
				_, _ = s.pty.Write(replies)
			}
			for c := range s.clients {
				if c.terminal {
					s.send(c, wire.TagOutput, ev.data)
				}
			}
		case evJoin:
			s.clients[ev.client] = struct{}{}
		case evGone:
			s.drop(ev.client)
		case evFrame:
			if s.handle(ev.client, ev.frame) {
				s.shutdown()
				return
			}
		case evPtyEOF:
			s.shutdown()
			return
		}
	}
}

// handle runs one client frame; true ends the session.
func (s *Session) handle(c *client, f wire.Frame) bool {
	if _, ok := s.clients[c]; !ok {
		return false
	}
	switch f.Tag {
	case wire.TagInit:
		c.terminal = true
		if r, ok, _ := wire.ParseResize(f.Payload); ok && s.leader == nil {
			s.leader = c
			s.resize(r)
		}
		if replay := s.vt.Replay(); len(replay) > 0 {
			s.send(c, wire.TagOutput, replay)
		}
	case wire.TagInput:
		if c.terminal && s.leader != c {
			s.leader = c
			s.send(c, wire.TagResize, nil) // state your size
		}
		_, _ = s.pty.Write(f.Payload)
	case wire.TagResize:
		if r, ok, _ := wire.ParseResize(f.Payload); ok && s.leader == c {
			s.resize(r)
		}
	case wire.TagDetach:
		s.drop(c)
	case wire.TagDetachAll:
		for o := range s.clients {
			if o.terminal {
				s.drop(o)
			}
		}
	case wire.TagInfo:
		s.send(c, wire.TagInfo, s.info().Bytes())
	case wire.TagHistory:
		format := uint8(0)
		if len(f.Payload) > 0 {
			format = f.Payload[0]
		}
		s.send(c, wire.TagHistory, s.vt.History(format))
	case wire.TagCapture:
		if req, err := wire.ParseCapture(f.Payload); err == nil {
			s.send(c, wire.TagCapture, s.capture(req))
		}
	case wire.TagScreen:
		s.screen(c, f.Payload)
	case wire.TagKill:
		_ = s.pty.Kill()
		return true
	default:
		s.send(c, wire.TagUnsupported, nil)
	}
	return false
}

// capture is the screen plus req.Rows scrollback rows above it, cut from the full history by line count.
func (s *Session) capture(req wire.Capture) []byte {
	full := s.vt.History(req.Format)
	if full == nil || req.Format == 2 { // HTML cannot be cut by lines
		return full
	}
	_, rows := s.vt.Size()
	keep := rows + int(req.Rows)
	lines := bytes.Split(full, []byte("\n"))
	if len(lines) > keep {
		lines = lines[len(lines)-keep:]
	}
	return bytes.Join(lines, []byte("\n"))
}

func (s *Session) screen(c *client, p []byte) {
	mode := wire.ScreenActive
	if len(p) == 1 {
		mode = wire.ScreenMode(p[0])
	}
	if mode != wire.ScreenActive && mode != wire.ScreenAll {
		s.send(c, wire.TagScreen, nil)
		return
	}
	cols, rows := s.vt.Size()
	cur := s.vt.Cursor()
	h := wire.ScreenHeader{Revision: s.revision, Cols: uint16(cols), Rows: uint16(rows),
		CursorX: uint16(cur.X), CursorY: uint16(cur.Y), Alternate: s.vt.Alternate()}
	s.send(c, wire.TagScreen, append(h.Bytes(), s.vt.ScreenText(mode == wire.ScreenAll)...))
}

func (s *Session) resize(r wire.Resize) {
	s.revision++
	s.size = r
	_ = s.pty.Resize(r.Cols, r.Rows)
	s.vt.Resize(int(r.Cols), int(r.Rows))
}

func (s *Session) info() wire.Info {
	return wire.Info{
		Clients:   uint64(len(s.clients) - 1), // the asking connection is not counted, as zmx
		PID:       int32(s.pty.PID()),
		Cmd:       strings.Join(s.cfg.Spec.Argv, " "),
		Cwd:       s.cfg.Spec.Dir,
		CreatedAt: uint64(s.created.Unix()),
	}
}

// shutdown drains what was queued to each client (bounded by drainTimeout per write), then removes the
// socket. The program is reaped first so its exit is final before the name disappears.
func (s *Session) shutdown() {
	close(s.stopping)
	s.ln.Close()
	_, _ = s.pty.Wait()
	_ = s.pty.Close()
	s.vt.Close()
	for c := range s.clients {
		s.drop(c)
	}
	_ = listen.Remove(s.cfg.Dir, s.cfg.Name)
}
