// Package daemon is one generation process: its sessions, its role and the exit rule.
//
// A generation starts as Starting and becomes Active by taking active.lock; when an older version holds it, the new
// one demotes that one first (docs/agmux-design.md, Demote). A demoted generation is Retired for good: it keeps
// serving its own sessions, refuses Create, and exits with its last session. An active one also exits with its last
// session, as zmx keeps no daemon without one.
package daemon

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/andriyg76/agmux/internal/gen"
	"github.com/andriyg76/agmux/internal/listen"
	"github.com/andriyg76/agmux/internal/ptyhost"
	"github.com/andriyg76/agmux/internal/session"
)

const (
	// idleGrace keeps a fresh daemon alive until its first Create arrives.
	idleGrace = 10 * time.Second
	// startWait bounds the way to Active: demoting the older generation and taking the lock it released.
	startWait = 5 * time.Second
	// demoteWait is T in the design: an active generation that does not answer within it keeps the role.
	demoteWait = 3 * time.Second
)

type Daemon struct {
	dir     string
	pid     int
	exe     string
	started int64
	ctl     net.Listener
	ctlPath string

	mu        sync.Mutex
	role      gen.Role
	lock      *gen.Lock
	successor int
	sessions  map[string]*session.Session
	wake      chan struct{} // a session ended or the role changed; Run re-checks the exit rule

	// creating is held shared by every Create while it starts its session and exclusively by a demote, so a
	// Create in flight when Draining begins finishes in this generation before the lock is released.
	creating sync.RWMutex
}

// ErrAlreadyActive means a generation of this version or newer is active; the caller exits quietly.
var ErrAlreadyActive = errors.New("an agmux generation of this version or newer is active")

// RunSolo is the zmx-like experiment (AGMUX_SOLO=1): a daemon for one session, outside the generations. It takes
// no lock and writes no meta, so no client finds it as the active generation; its control socket is ctlPath, which
// the creating client chose, and it exits with its session.
func RunSolo(dir, ctlPath string) error {
	d := &Daemon{dir: dir, pid: os.Getpid(), started: time.Now().Unix(), role: gen.Active, ctlPath: ctlPath,
		sessions: map[string]*session.Session{}, wake: make(chan struct{}, 1)}
	d.exe, _ = os.Executable()
	_ = os.Remove(ctlPath)
	ctl, err := net.Listen("unix", ctlPath)
	if err != nil {
		return err
	}
	d.ctl = ctl
	defer d.cleanup()
	go d.serve()
	idle := time.After(idleGrace)
	for {
		select {
		case <-d.wake:
		case <-idle:
			idle = nil
		}
		d.mu.Lock()
		n := len(d.sessions)
		d.mu.Unlock()
		if n == 0 && idle == nil {
			return nil
		}
	}
}

func Run(dir string) error {
	if err := os.MkdirAll(gen.Dir(dir), 0o700); err != nil {
		return err
	}
	d := &Daemon{dir: dir, pid: os.Getpid(), started: time.Now().Unix(), role: gen.Starting,
		sessions: map[string]*session.Session{}, wake: make(chan struct{}, 1)}
	d.exe, _ = os.Executable()
	ctlPath := gen.CtlPath(dir, d.pid)
	if err := gen.PrepareCtl(ctlPath); err != nil {
		return err
	}
	_ = os.Remove(ctlPath)
	ctl, err := net.Listen("unix", ctlPath)
	if err != nil {
		return err
	}
	d.ctl = ctl
	defer d.cleanup()
	go d.serve()

	if err := d.becomeActive(); err != nil {
		return err
	}
	log.Printf("generation %d active, version %s", d.pid, gen.Version)

	idle := time.After(idleGrace)
	for {
		select {
		case <-d.wake:
		case <-idle:
			idle = nil
		}
		d.mu.Lock()
		n, role := len(d.sessions), d.role
		d.mu.Unlock()
		if n == 0 && (role == gen.Retired || idle == nil) && d.drainIdle(role) {
			log.Printf("generation %d exits: %s, no sessions", d.pid, role)
			return nil
		}
	}
}

// drainIdle says whether a generation with no sessions may exit. An active one first turns new Creates away to a
// successor, then lets in-flight ones finish: a session one of them started keeps it active, since its socket is
// already published.
func (d *Daemon) drainIdle(role gen.Role) bool {
	if role != gen.Active {
		return true
	}
	d.mu.Lock()
	d.role = gen.Draining
	d.mu.Unlock()
	d.creating.Lock()
	d.creating.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.sessions) > 0 {
		d.role = gen.Active
		return false
	}
	return true
}

// becomeActive takes active.lock, demoting an older active generation that holds it. A generation of this
// version or newer keeps the role and this one exits; one that does not answer the demote keeps it too.
func (d *Daemon) becomeActive() error {
	demoted := map[int]bool{}
	for deadline := time.Now().Add(startWait); ; time.Sleep(20 * time.Millisecond) {
		lock, err := gen.TryLock(d.dir)
		if err == nil {
			d.mu.Lock()
			d.lock, d.role = lock, gen.Active
			d.mu.Unlock()
			go d.claimSuccession()
			return d.writeMeta()
		}
		if !errors.Is(err, gen.ErrHeld) {
			return err
		}
		if a, ok := gen.FindActive(d.dir); ok && a.Meta.PID != d.pid {
			if gen.Compare(gen.Version, a.Meta.Version) <= 0 {
				return ErrAlreadyActive
			}
			if !demoted[a.Meta.PID] {
				rep, err := gen.Call(a.Ctl, gen.Request{Op: "demote", SuccessorPID: d.pid, SuccessorVersion: gen.Version}, demoteWait)
				if err == nil && !rep.OK {
					err = errors.New(rep.Error)
				}
				if err != nil {
					return fmt.Errorf("active generation %d (version %s) did not demote: %w", a.Meta.PID, a.Meta.Version, err)
				}
				log.Printf("demoted generation %d (version %s)", a.Meta.PID, a.Meta.Version)
				demoted[a.Meta.PID] = true
			}
		}
		// held with no active answering: a generation between start and lock, or one draining for another
		// successor; the lock settles within the wait
		if time.Now().After(deadline) {
			return errors.New("active.lock stays held and no generation demoted")
		}
	}
}

// demote is the older side: stop taking Create, let those in flight finish, release the lock, retire.
func (d *Daemon) demote(req gen.Request) gen.Reply {
	d.mu.Lock()
	role := d.role
	switch {
	case role == gen.Draining || role == gen.Retired:
		d.mu.Unlock()
		return gen.Reply{OK: true} // a second successor races the first for the lock
	case role != gen.Active:
		d.mu.Unlock()
		return gen.Reply{Error: "not active"}
	case gen.Compare(req.SuccessorVersion, gen.Version) <= 0:
		d.mu.Unlock()
		return gen.Reply{Error: fmt.Sprintf("version %s is not newer than %s", req.SuccessorVersion, gen.Version)}
	}
	d.role, d.successor = gen.Draining, req.SuccessorPID
	d.mu.Unlock()

	d.creating.Lock() // in-flight Creates finish here; their sessions are this generation's
	d.creating.Unlock()

	d.mu.Lock()
	_ = d.lock.Unlock()
	d.lock, d.role = nil, gen.Retired
	n := len(d.sessions)
	d.mu.Unlock()
	_ = d.writeMeta()
	log.Printf("generation %d retired for %d (version %s), %d sessions left", d.pid, req.SuccessorPID, req.SuccessorVersion, n)
	d.signal()
	return gen.Reply{OK: true}
}

// claimSuccession names this generation the successor of those it replaced: several successors can demote one
// generation at once, and the lock it releases goes to any of them, not to the first that asked.
func (d *Daemon) claimSuccession() {
	for _, g := range gen.List(d.dir) {
		if g.Meta.PID != d.pid && g.Meta.Successor != d.pid &&
			(g.Meta.Role == gen.Retired.String() || g.Meta.Role == gen.Draining.String()) {
			_, _ = gen.Call(g.Ctl, gen.Request{Op: "successor", SuccessorPID: d.pid}, time.Second)
		}
	}
}

func (d *Daemon) succeededBy(req gen.Request) gen.Reply {
	d.mu.Lock()
	if d.role != gen.Draining && d.role != gen.Retired {
		d.mu.Unlock()
		return gen.Reply{Error: "not retiring"}
	}
	d.successor = req.SuccessorPID
	d.mu.Unlock()
	_ = d.writeMeta()
	return gen.Reply{OK: true}
}

func (d *Daemon) signal() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *Daemon) writeMeta() error {
	b, _ := json.Marshal(d.meta())
	return os.WriteFile(gen.MetaPath(d.dir, d.pid), b, 0o600)
}

func (d *Daemon) meta() *gen.Meta {
	d.mu.Lock()
	defer d.mu.Unlock()
	return &gen.Meta{Version: gen.Version, PID: d.pid, Binary: d.exe, Role: d.role.String(), Started: d.started,
		Sessions: len(d.sessions), Successor: d.successor}
}

// cleanup keeps the lock until the control socket is gone, so no client finds an active generation that exits.
func (d *Daemon) cleanup() {
	d.ctl.Close()
	if d.ctlPath != "" {
		_ = os.Remove(d.ctlPath)
		return
	}
	_ = os.Remove(gen.CtlPath(d.dir, d.pid))
	_ = os.Remove(gen.MetaPath(d.dir, d.pid))
	d.mu.Lock()
	_ = d.lock.Unlock()
	d.mu.Unlock()
}

func (d *Daemon) serve() {
	for {
		conn, err := d.ctl.Accept()
		if err != nil {
			return
		}
		go d.handle(conn)
	}
}

func (d *Daemon) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	var req gen.Request
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err == nil {
		err = json.Unmarshal(line, &req)
	}
	var rep gen.Reply
	if err != nil {
		rep.Error = err.Error()
	} else {
		rep = d.do(req)
	}
	b, _ := json.Marshal(rep)
	_, _ = conn.Write(append(b, '\n'))
}

func (d *Daemon) do(req gen.Request) gen.Reply {
	switch req.Op {
	case "info":
		return gen.Reply{OK: true, Meta: d.meta()}
	case "create":
		return d.create(req)
	case "demote":
		return d.demote(req)
	case "successor":
		return d.succeededBy(req)
	}
	return gen.Reply{Error: fmt.Sprintf("unknown op %q", req.Op)}
}

func (d *Daemon) create(req gen.Request) gen.Reply {
	d.creating.RLock()
	defer d.creating.RUnlock()
	d.mu.Lock()
	if d.role != gen.Active {
		succ := d.successor
		d.mu.Unlock()
		return gen.Reply{Retired: true, Successor: succ, Error: gen.ErrRetired{Successor: succ}.Error()}
	}
	d.mu.Unlock()

	env, exitFile := childEnv(req.Env, req.Name)
	s, err := session.Start(session.Config{Dir: d.dir, Name: req.Name, ExitFile: exitFile,
		Hold: time.Duration(req.Hold) * time.Second, Spec: ptyhost.Spec{
			Argv: req.Argv, Login: req.Login, Env: env, Dir: req.Dir, Cols: req.Cols, Rows: req.Rows,
		}})
	if errors.Is(err, listen.ErrExists) {
		return gen.Reply{Exists: true, Error: err.Error()}
	}
	if err != nil {
		return gen.Reply{Error: err.Error()}
	}
	d.mu.Lock()
	d.sessions[req.Name] = s
	d.mu.Unlock()
	log.Printf("session %s started: %v", req.Name, req.Argv)
	go func() {
		<-s.Done()
		log.Printf("session %s ended", req.Name)
		d.mu.Lock()
		delete(d.sessions, req.Name)
		d.mu.Unlock()
		d.signal()
	}()
	return gen.Reply{OK: true}
}

// childEnv is the creator's environment as zmx's daemonize leaves it for the program: the record path and
// hold are the daemon's, and the managed opt-in must not leak into a nested attach. It returns the record
// path, ZMX_EXIT_FILE, separately.
func childEnv(in []string, name string) (env []string, exitFile string) {
	term := ""
	for _, kv := range in {
		k, v, _ := strings.Cut(kv, "=")
		switch k {
		case "ZMX_EXIT_FILE":
			exitFile = v
			continue
		case "ZMX_HOLD_UNTIL_ATTACH", "ZMX_MANAGED", "ZMX_MANAGED_CLAIM", "ZMX_SESSION", "TERM":
			if k == "TERM" {
				term = v
			}
			continue
		}
		env = append(env, kv)
	}
	if term == "" || term == "dumb" {
		term = "xterm-256color"
	}
	return append(env, "TERM="+term, "ZMX_SESSION="+name), exitFile
}
