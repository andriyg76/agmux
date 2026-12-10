package client

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/andriyg76/zmx-win/internal/gen"
	"github.com/andriyg76/zmx-win/internal/wire"
)

const spawnWait = 3 * time.Second

func ctlCall(path string, req gen.Request) (gen.Reply, error) {
	c, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return gen.Reply{}, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	b, _ := json.Marshal(req)
	if _, err := c.Write(append(b, '\n')); err != nil {
		return gen.Reply{}, err
	}
	line, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil {
		return gen.Reply{}, err
	}
	var rep gen.Reply
	return rep, json.Unmarshal(line, &rep)
}

// activeCtl finds the active generation's control socket, "" when none answers.
func activeCtl() string {
	paths, _ := filepath.Glob(filepath.Join(gen.Dir(Dir()), "gen-*.ctl"))
	for _, p := range paths {
		if rep, err := ctlCall(p, gen.Request{Op: "info"}); err == nil && rep.Meta != nil && rep.Meta.Role == gen.Active.String() {
			return p
		}
	}
	return ""
}

// ensureActive returns the active generation's control socket, spawning this binary's daemon when none runs.
func ensureActive() (string, error) {
	if p := activeCtl(); p != "" {
		return p, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	logDir := filepath.Join(Dir(), "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return "", err
	}
	logf, err := os.OpenFile(filepath.Join(logDir, "agmux.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return "", err
	}
	defer logf.Close()
	proc, err := startDetached(func() *exec.Cmd {
		cmd := exec.Command(exe, "daemon")
		cmd.Stdout, cmd.Stderr = logf, logf
		return cmd
	})
	if err != nil {
		return "", err
	}
	_ = proc.Release()
	// the spawned daemon may lose the lock to a concurrent one; either way an active one appears
	for deadline := time.Now().Add(spawnWait); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if p := activeCtl(); p != "" {
			return p, nil
		}
	}
	return "", errors.New("no agmux daemon became active; see " + filepath.Join(logDir, "agmux.log"))
}

// create asks the active generation for a session; false with nil error means it exists already.
func create(name string, argv []string, size wire.Resize) (bool, error) {
	return createHeld(name, argv, size, 0)
}

func createHeld(name string, argv []string, size wire.Resize, hold uint32) (bool, error) {
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return false, err
	}
	if len(argv) == 0 {
		sh := os.Getenv("SHELL")
		if sh == "" {
			sh = defaultShell()
		}
		argv = []string{sh}
	}
	cwd, _ := os.Getwd()
	env := os.Environ()
	for attempt := 0; attempt < 3; attempt++ {
		ctl, err := ensureActive()
		if err != nil {
			return false, err
		}
		rep, err := ctlCall(ctl, gen.Request{Op: "create", Name: name, Argv: argv, Env: env, Dir: cwd,
			Cols: size.Cols, Rows: size.Rows, Hold: hold})
		switch {
		case err != nil:
			continue // the daemon exited between info and create
		case rep.OK:
			return true, nil
		case rep.Exists:
			return false, nil
		case rep.Retired:
			continue
		default:
			return false, fmt.Errorf("create %q: %s", name, rep.Error)
		}
	}
	return false, fmt.Errorf("create %q: no active agmux daemon answered", name)
}

// Kill ends a session, whatever generation (or zmx daemon) owns it.
func Kill(name string) error {
	sesh, err := SessionName(name)
	if err != nil {
		return err
	}
	c, err := net.DialTimeout("unix", SocketPath(sesh), time.Second)
	if err != nil {
		return fmt.Errorf("session %q does not answer: %w", sesh, err)
	}
	defer c.Close()
	return wire.WriteFrame(c, wire.TagKill, nil)
}

// ErrSessionExists is New's answer for a name a live session already holds.
var ErrSessionExists = errors.New("session already exists")

// New creates a detached session, as zmx attach --detached does.
func New(name string, argv []string) error {
	name, err := SessionName(name)
	if err != nil {
		return err
	}
	if _, err := Probe(SocketPath(name)); err == nil {
		return fmt.Errorf("%w: %s", ErrSessionExists, name)
	}
	var hold uint32
	if v, ok := os.LookupEnv("ZMX_HOLD_UNTIL_ATTACH"); ok {
		n, perr := strconv.ParseUint(v, 10, 32)
		if perr != nil || n == 0 {
			return fmt.Errorf("invalid ZMX_HOLD_UNTIL_ATTACH %q: want whole seconds above zero", v)
		}
		hold = uint32(n)
	}
	created, err := createHeld(name, argv, wire.Resize{Rows: 24, Cols: 80}, hold)
	if err == nil && !created {
		err = fmt.Errorf("%w: %s", ErrSessionExists, name)
	}
	return err
}
