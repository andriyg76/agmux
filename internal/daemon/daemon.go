// Package daemon is one generation process: its sessions, its role and the exit rule. Stage 2 runs active only
// (no demote yet) and exits once its last session ends, as zmx keeps no daemon without a session.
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

	"github.com/andriyg76/zmx-win/internal/gen"
	"github.com/andriyg76/zmx-win/internal/listen"
	"github.com/andriyg76/zmx-win/internal/ptyhost"
	"github.com/andriyg76/zmx-win/internal/session"
)

// Version is compared between generations by demote (stage 3).
var Version = "0.0.0-dev"

// idleGrace keeps a fresh daemon alive until its first Create arrives.
const idleGrace = 10 * time.Second

type Daemon struct {
	dir  string
	lock *gen.Lock
	ctl  net.Listener

	mu       sync.Mutex
	role     gen.Role
	sessions map[string]*session.Session
	empty    chan struct{} // signalled when the last session ends
}

// ErrAlreadyActive means another generation holds the role; the caller exits quietly.
var ErrAlreadyActive = errors.New("another agmux generation is active")

func Run(dir string) error {
	lock, err := gen.TryLock(dir)
	if errors.Is(err, gen.ErrHeld) {
		return ErrAlreadyActive
	}
	if err != nil {
		return err
	}
	defer lock.Unlock()

	pid := os.Getpid()
	ctlPath := gen.CtlPath(dir, pid)
	_ = os.Remove(ctlPath)
	ctl, err := net.Listen("unix", ctlPath)
	if err != nil {
		return err
	}
	d := &Daemon{dir: dir, lock: lock, ctl: ctl, role: gen.Active,
		sessions: map[string]*session.Session{}, empty: make(chan struct{}, 1)}
	defer d.cleanup()
	if err := d.writeMeta(); err != nil {
		return err
	}
	go d.serve()

	select {
	case <-d.empty:
	case <-time.After(idleGrace):
		if d.count() > 0 {
			<-d.empty
		}
	}
	return nil
}

func (d *Daemon) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.sessions)
}

func (d *Daemon) writeMeta() error {
	exe, _ := os.Executable()
	b, _ := json.Marshal(d.meta(exe))
	return os.WriteFile(gen.MetaPath(d.dir, os.Getpid()), b, 0o600)
}

func (d *Daemon) meta(exe string) *gen.Meta {
	return &gen.Meta{Version: Version, PID: os.Getpid(), Binary: exe, Role: d.role.String(), Started: time.Now().Unix()}
}

func (d *Daemon) cleanup() {
	d.ctl.Close()
	_ = os.Remove(gen.CtlPath(d.dir, os.Getpid()))
	_ = os.Remove(gen.MetaPath(d.dir, os.Getpid()))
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
		exe, _ := os.Executable()
		d.mu.Lock()
		m := d.meta(exe)
		d.mu.Unlock()
		return gen.Reply{OK: true, Meta: m}
	case "create":
		return d.create(req)
	}
	return gen.Reply{Error: fmt.Sprintf("unknown op %q", req.Op)}
}

func (d *Daemon) create(req gen.Request) gen.Reply {
	d.mu.Lock()
	if d.role != gen.Active {
		d.mu.Unlock()
		return gen.Reply{Retired: true, Error: "retired"}
	}
	d.mu.Unlock()

	env, exitFile := childEnv(req.Env, req.Name)
	s, err := session.Start(session.Config{Dir: d.dir, Name: req.Name, ExitFile: exitFile,
		Hold: time.Duration(req.Hold) * time.Second, Spec: ptyhost.Spec{
			Argv: req.Argv, Env: env, Dir: req.Dir, Cols: req.Cols, Rows: req.Rows,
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
		last := len(d.sessions) == 0
		d.mu.Unlock()
		if last {
			select {
			case d.empty <- struct{}{}:
			default:
			}
		}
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
