// Package session is one session inside an agmux daemon: pty + vt + clients + leader, owned by a single loop
// goroutine. Leadership follows agterm's patched zmx: managed clients (0001) lead by claim or by filling a
// vacancy and take back a dropped lead (0008); unmanaged ones lead by typing, as upstream.
package session

import (
	"bytes"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/andriyg76/zmx-win/internal/listen"
	"github.com/andriyg76/zmx-win/internal/ptyhost"
	"github.com/andriyg76/zmx-win/internal/vt"
	"github.com/andriyg76/zmx-win/internal/wire"
)

const (
	clientQueue = 1024
	// writeTimeout bounds one write to a client; exitDrain bounds delivering what clients have not read
	// after the program exited (0007).
	writeTimeout = 2 * time.Second
	exitDrain    = 2 * time.Second
	ptyWriteMax  = 256 << 10 // zmx's PTY_WRITE_BUF_MAX: a Type that does not fit is rejected
)

type Config struct {
	Dir, Name string
	Spec      ptyhost.Spec
	ExitFile  string        // ZMX_EXIT_FILE: "exited" is recorded here when the program exits by itself (0005)
	Hold      time.Duration // hold the program until the first attach, at most this long (0013)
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

	clients    map[*client]struct{}
	leader     *client
	leaderGen  uint32
	leaderIdle bool // the leader only filled a vacancy and has not been used: a reconnect may take it back
	size       wire.Resize
	revision   uint64 // advances on every pty read and resize, carried in each ScreenHeader
	hadOutput  bool

	gate      *os.File // write end of the hold, nil once released or with no hold
	holdTimer *time.Timer

	exited   bool // the program ended by itself, not by Kill
	draining bool

	task task
	// `zmx write` input held back: each entry is typed once output shows writeReady, which it then sets to its own
	// await (a PowerShell reader's ready marker, or a paced POSIX line's done marker)
	writeHeld  []heldInput
	writeReady string
	writeCarry []byte
	labels     map[string]string
	in         *ptyInput
	cwd        string // OSC 7 URI form, as `zmx list` shows it
	log        *log.Logger
}

type client struct {
	conn        net.Conn
	out         chan []byte
	pending     atomic.Int64 // frames queued and not yet written
	writerDone  chan struct{}
	terminal    bool // sent Init: a `zmx attach`, not a one-shot request
	managed     bool
	claimOnInit bool
	token       string
	reclaimFrom string
	told        int    // the role last sent, -1 for none
	env         string // tracked environment an attach reported (EnvSet), read back by print-env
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
	evHoldExpired
	evTick
)

// Start publishes the session socket first, so a losing creator never starts a program, then the program.
func Start(cfg Config) (*Session, error) {
	ln, err := listen.Publish(cfg.Dir, cfg.Name)
	if err != nil {
		return nil, err
	}
	var gateR, gateW *os.File
	if cfg.Hold > 0 {
		if gateR, gateW, err = os.Pipe(); err != nil {
			ln.Close()
			_ = listen.Remove(cfg.Dir, cfg.Name)
			return nil, err
		}
		cfg.Spec.Gate = gateR
	}
	p, err := ptyhost.Start(cfg.Spec)
	if gateR != nil {
		gateR.Close()
	}
	if err != nil {
		if gateW != nil {
			gateW.Close()
		}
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
		gate:     gateW,
		labels:   map[string]string{},
		log:      sessionLog(cfg.Dir, cfg.Name),
		in:       newPtyInput(p),
		task:     task{code: -1},
	}
	if cfg.Spec.Dir != "" {
		s.setCwd(cfg.Spec.Dir)
	}
	if gateW != nil {
		s.holdTimer = time.AfterFunc(cfg.Hold, func() { s.post(event{kind: evHoldExpired}) })
	}
	go s.in.run(s.stopping)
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

// readPty copies only what each read returned: a program writing line by line makes thousands of small
// reads a second, and a fresh 32 KiB buffer per read was most of the daemon's CPU, in the garbage collector.
func (s *Session) readPty() {
	buf := make([]byte, 32<<10)
	for {
		n, err := s.pty.Read(buf)
		if n > 0 {
			if !s.post(event{kind: evPty, data: append([]byte(nil), buf[:n]...)}) {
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
		c := &client{conn: conn, out: make(chan []byte, clientQueue), writerDone: make(chan struct{}), told: -1}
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
				s.log.Printf("client: %v", err)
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
	defer close(c.writerDone)
	for b := range c.out {
		_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
		_, err := c.conn.Write(b)
		c.pending.Add(-1)
		if err != nil {
			break
		}
	}
	c.conn.Close()
	for range c.out { // a failed connection still lets the queue close
		c.pending.Add(-1)
	}
}

func (s *Session) send(c *client, tag wire.Tag, p []byte) {
	c.pending.Add(1)
	// a full queue holds the session back until the client reads, as a slow terminal holds back its program; zmx
	// loses no output either. A client that stops reading fails its write deadline, and its writer then drains.
	select {
	case c.out <- wire.AppendFrame(nil, tag, p):
	case <-c.writerDone:
		c.pending.Add(-1)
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
		s.leaderGen++
	}
	s.notifyRoles()
}

func (s *Session) hasTerminal() bool {
	for c := range s.clients {
		if c.terminal {
			return true
		}
	}
	return false
}

func (s *Session) unsent() bool {
	for c := range s.clients {
		if c.pending.Load() > 0 {
			return true
		}
	}
	return false
}

func (s *Session) loop() {
	defer close(s.done)
	var drainUntil time.Time
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for ev := range s.events {
		switch ev.kind {
		case evPty:
			s.revision++
			s.hadOutput = true
			replies := s.vt.Feed(ev.data)
			// an attached terminal answers the program's queries itself; two answers would reach it (0006)
			if len(replies) > 0 && !s.hasTerminal() {
				s.queueInput(replies)
			}
			s.trackCwd()
			s.scanTask(ev.data)
			if s.writeReady != "" {
				s.releaseWrite(ev.data)
			}
			for c := range s.clients { // one-shot clients too: `zmx run` and `tail` read the output
				s.send(c, wire.TagOutput, ev.data)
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
		case evHoldExpired:
			s.releaseHold()
		case evPtyEOF:
			s.exited = true
			s.draining = true
			drainUntil = time.Now().Add(exitDrain)
			tick.Reset(20 * time.Millisecond)
			go func() {
				for {
					select {
					case <-tick.C:
						if !s.post(event{kind: evTick}) {
							return
						}
					case <-s.stopping:
						return
					}
				}
			}()
		}
		if s.draining && (!s.unsent() || !time.Now().Before(drainUntil)) {
			if s.unsent() {
				s.log.Printf("exit drain deadline passed with output unsent")
			}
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
	if s.draining { // the program is gone: no new attach, input or command
		switch f.Tag {
		case wire.TagDetach, wire.TagDetachAll, wire.TagKill, wire.TagInfo:
		default:
			return false
		}
	}
	switch f.Tag {
	case wire.TagInit:
		s.init(c, f.Payload)
	case wire.TagInput:
		s.input(c, f.Payload)
	case wire.TagResize:
		if len(f.Payload) != 8 {
			break
		}
		if s.leader == nil && !c.managed { // a managed client's window changing size is not a claim
			s.setLeader(c)
		}
		if r, ok, _ := wire.ParseResize(f.Payload); ok && s.leader == c {
			s.resize(r)
		}
	case wire.TagManage:
		if len(f.Payload) == 1 {
			c.managed = true
			c.claimOnInit = f.Payload[0]&wire.ManageClaim != 0
		}
	case wire.TagIdentity:
		s.identity(c, f.Payload)
	case wire.TagType:
		s.typeKeys(c, f.Payload)
	case wire.TagSwitch:
		if s.leader != nil && !s.leader.managed {
			s.send(s.leader, wire.TagSwitch, f.Payload)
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
	case wire.TagRun:
		s.run(c, f.Payload)
	case wire.TagSend:
		s.queueInput(f.Payload)
	case wire.TagOutput:
		s.print(f.Payload)
	case wire.TagWrite:
		s.write(c, f.Payload)
	case wire.TagLabelGet:
		s.labelGet(c)
	case wire.TagLabelSet:
		s.labelSet(c, f.Payload)
	case wire.TagLabelClear:
		clear(s.labels)
		s.send(c, wire.TagAck, nil)
	case wire.TagEnvGet:
		s.envGet(c)
	case wire.TagEnvSet:
		c.env = string(f.Payload)
		s.send(c, wire.TagAck, nil)
	case wire.TagKill:
		s.cancelHold()
		_ = s.pty.Kill()
		return true
	case wire.TagAck, wire.TagTaskComplete, wire.TagLabelData, wire.TagEnvData, wire.TagRole, wire.TagUnsupported:
	default:
		s.send(c, wire.TagUnsupported, nil)
	}
	return false
}

func (s *Session) init(c *client, p []byte) {
	r, ok, _ := wire.ParseResize(p)
	if !ok || len(p) != 8 {
		return
	}
	c.terminal = true
	vacant := s.leader == nil
	if vacant || c.claimOnInit || s.yieldsTo(c) {
		s.setLeader(c)
		s.leaderIdle = vacant && !c.claimOnInit && c.reclaimFrom == ""
	}
	s.notifyRoles()
	if s.leader == c {
		s.resize(r)
	}
	if s.hadOutput {
		s.send(c, wire.TagOutput, s.vt.Replay())
	}
	if s.leader == c {
		if s.hadOutput {
			_ = s.pty.Winch()
		}
		s.releaseHold()
	}
}

func (s *Session) input(c *client, p []byte) {
	switch {
	case s.leader == c:
		if s.leaderIdle && isLeaderUse(p) {
			s.leaderIdle = false
		}
	case c.managed: // a managed client leads only by claiming: what it sends while following is not typing
		return
	case isUserInput(p):
		s.setLeader(c)
	default:
		return
	}
	s.queueInput(p)
}

func (s *Session) identity(c *client, p []byte) {
	if !c.managed {
		return
	}
	token, from, hasFrom := strings.Cut(string(p), "\n")
	if !isNonce(token) || hasFrom && !isNonce(from) {
		return
	}
	c.token, c.reclaimFrom = token, from
}

func isNonce(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// yieldsTo: c takes back a lead it lost with its link, held by its own earlier attach or only filled since.
func (s *Session) yieldsTo(c *client) bool {
	if c.reclaimFrom == "" || s.leader == nil {
		return false
	}
	return s.leaderIdle || s.leader.token != "" && s.leader.token == c.reclaimFrom
}

func (s *Session) setLeader(c *client) {
	s.leader = c
	s.leaderIdle = false
	s.leaderGen++
	s.send(c, wire.TagResize, nil) // state your size
	s.notifyRoles()
}

func (s *Session) notifyRoles() {
	for c := range s.clients {
		if !c.managed || !c.terminal {
			continue
		}
		role := wire.RoleUnowned
		if s.leader == c {
			role = wire.RoleLeader
		} else if s.leader != nil {
			role = wire.RoleFollower
		}
		if c.told == int(role) {
			continue
		}
		c.told = int(role)
		s.send(c, wire.TagRole, wire.RoleChange(s.leaderGen, role))
	}
}

func (s *Session) typeKeys(c *client, p []byte) {
	keys, err := s.vt.EncodeTyped(p)
	result := wire.TypeRejected
	if err == nil && len(keys) > 0 && s.in.queued()+len(keys) <= ptyWriteMax {
		s.queueInput(keys)
		result = wire.TypeAccepted
	}
	s.send(c, wire.TagType, []byte{byte(result)})
}

func (s *Session) releaseHold() {
	if s.gate == nil {
		return
	}
	_, _ = s.gate.Write([]byte("1"))
	s.cancelHold()
}

// cancelHold closes the gate unwritten, so a held program exits instead of running.
func (s *Session) cancelHold() {
	if s.gate == nil {
		return
	}
	s.holdTimer.Stop()
	s.gate.Close()
	s.gate = nil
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
	i := wire.Info{
		Clients:   uint64(len(s.clients) - 1), // the asking connection is not counted, as zmx
		PID:       int32(s.pty.PID()),
		Cmd:       strings.Join(s.cfg.Spec.Argv, " "),
		Cwd:       s.cwd,
		CreatedAt: uint64(s.created.Unix()),
	}
	if s.task.code >= 0 {
		i.TaskEndedAt, i.TaskExitCode = s.task.endedAt, uint8(s.task.code)
	}
	return i
}

// shutdown reaps the program and what it left in its process group, records an exit the program made by
// itself, then removes the socket: a reader never sees the session gone before its record. Queued client
// output is flushed, bounded by exitDrain in all; clients are not told a role on the way out.
func (s *Session) shutdown() {
	close(s.stopping)
	s.cancelHold()
	_, _ = s.pty.Wait()
	_ = s.pty.Kill() // a hangup-ignoring background worker the program left behind ends with the session
	_ = s.pty.Close()
	s.vt.Close()
	if s.exited && s.cfg.ExitFile != "" {
		writeExitRecord(s.cfg.ExitFile)
	}
	s.ln.Close() // only now: a refused probe lets `zmx list` remove the socket
	writers := make([]*client, 0, len(s.clients))
	for c := range s.clients {
		writers = append(writers, c)
		close(c.out)
	}
	s.clients, s.leader = map[*client]struct{}{}, nil
	_ = listen.Remove(s.cfg.Dir, s.cfg.Name)
	deadline := time.After(exitDrain)
	for _, c := range writers {
		select {
		case <-c.writerDone:
		case <-deadline:
			c.conn.Close()
		}
	}
}

// writeExitRecord publishes "exited" through a renamed sibling, so a reader never sees a partial record.
func writeExitRecord(path string) {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte("exited\n"), 0o600); err != nil {
		log.Printf("cannot open exit record %s: %v", tmp, err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		log.Printf("cannot publish exit record %s: %v", path, err)
	}
}

// sessionLog writes to ZMX_DIR/logs/<name>.log as zmx does, so what a test or a person greps there is the same.
func sessionLog(dir, name string) *log.Logger {
	logs := filepath.Join(dir, "logs")
	_ = os.MkdirAll(logs, 0o700)
	f, err := os.OpenFile(filepath.Join(logs, name+".log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return log.New(log.Writer(), name+": ", log.LstdFlags)
	}
	return log.New(f, "", log.LstdFlags)
}
