package client

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/andriyg76/agmux/internal/gen"
	"github.com/andriyg76/agmux/internal/wire"
)

// spawnWait bounds a spawned daemon's way to Active, a demote of the older generation included.
const spawnWait = 8 * time.Second

// usable is an active generation this client may create in: one of its own version or newer. An older one is
// left to the successor this client spawns, which demotes it.
func usable() (gen.Gen, bool) {
	a, ok := gen.FindActive(Dir())
	return a, ok && gen.Compare(a.Meta.Version, gen.Version) >= 0
}

// ensureActive returns the control socket of an active generation of this version or newer, spawning this
// binary's daemon when none runs or the active one is older.
func ensureActive() (string, error) {
	if a, ok := usable(); ok {
		return a.Ctl, nil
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
	// the spawned daemon may lose to a concurrent one of the same version; either way a usable one appears
	for deadline := time.Now().Add(spawnWait); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if a, ok := usable(); ok {
			return a.Ctl, nil
		}
	}
	return "", errors.New("no agmux daemon of version " + gen.Version + " or newer became active; see " +
		filepath.Join(logDir, "agmux.log"))
}

// Create is zmx's create: false when a daemon answers for the name. A socket whose daemon refuses is stale,
// so it is deleted and the session created; any other failure to connect counts as a session that exists.
func Create(name string, argv []string, shell string, hold uint32) (bool, error) {
	exists, err := SessionExists(name)
	if err != nil {
		return false, err
	}
	if exists {
		c, err := Dial(SocketPath(name))
		if err == nil {
			c.Close()
			return false, nil
		}
		if !errors.Is(err, ErrRefused) {
			return false, nil
		}
		CleanupStale(name)
	}
	return createHeld(name, argv, shell, TermSize(), hold)
}

// createHeld runs argv, or with none a login shell: shell, else $SHELL, else the platform's default.
func createHeld(name string, argv []string, shell string, size wire.Resize, hold uint32) (bool, error) {
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return false, err
	}
	login := len(argv) == 0
	if login {
		if shell == "" {
			shell = os.Getenv("SHELL")
		}
		if shell == "" {
			shell = defaultShell()
		}
		argv = []string{shell}
	}
	cwd, _ := os.Getwd()
	env := os.Environ()
	if os.Getenv("AGMUX_SOLO") == "1" {
		return createSolo(name, argv, login, env, cwd, size, hold)
	}
	for attempt := 0; attempt < 3; attempt++ {
		ctl, err := ensureActive()
		if err != nil {
			return false, err
		}
		rep, err := gen.Call(ctl, gen.Request{Op: "create", Name: name, Argv: argv, Login: login, Env: env, Dir: cwd,
			Cols: size.Cols, Rows: size.Rows, Hold: hold}, 10*time.Second)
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

type KillStatus int

const (
	Killed KillStatus = iota
	CleanedStale
)

// killWait bounds the wait for a killed daemon to hang up; zmx waits without one.
const killWait = 10 * time.Second

// Kill ends a session, whatever generation (or zmx daemon) owns it, and waits for its connection to close.
func Kill(name string, force bool) (KillStatus, error) {
	exists, err := SessionExists(name)
	if err != nil {
		return Killed, err
	}
	if !exists {
		return Killed, ErrNotFound
	}
	c, err := Dial(SocketPath(name))
	if err != nil {
		if force || errors.Is(err, ErrRefused) {
			CleanupStale(name)
			return CleanedStale, nil
		}
		return Killed, ErrUnresponsive
	}
	defer c.Close()
	if err := c.Send(wire.TagKill, nil); err != nil {
		return Killed, nil
	}
	_ = c.SetReadDeadline(time.Now().Add(killWait))
	_, _ = io.Copy(io.Discard, c.Conn)
	return Killed, nil
}

// ErrSessionExists is New's answer for a name a live session already holds.
var ErrSessionExists = errors.New("session already exists")

// New creates a detached session for `agmux new`; ZMX_HOLD_UNTIL_ATTACH applies as to attach --detached.
func New(name string, argv []string, shell string) error {
	name, err := SessionName(name)
	if err != nil {
		return err
	}
	hold, err := HoldFromEnv()
	if err != nil {
		return err
	}
	created, err := Create(name, argv, shell, hold)
	if err == nil && !created {
		err = fmt.Errorf("%w: %s", ErrSessionExists, name)
	}
	return err
}

// HoldFromEnv reads ZMX_HOLD_UNTIL_ATTACH: whole seconds above zero, or 0 when unset.
func HoldFromEnv() (uint32, error) {
	v, ok := os.LookupEnv("ZMX_HOLD_UNTIL_ATTACH")
	if !ok {
		return 0, nil
	}
	n, err := strconv.ParseUint(v, 10, 32)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("invalid ZMX_HOLD_UNTIL_ATTACH %q: want whole seconds above zero", v)
	}
	return uint32(n), nil
}

// createSolo is the zmx-like experiment: a daemon of its own for this one session, as zmx runs one per session.
func createSolo(name string, argv []string, login bool, env []string, cwd string, size wire.Resize, hold uint32) (bool, error) {
	if err := os.MkdirAll(gen.Dir(Dir()), 0o700); err != nil {
		return false, err
	}
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	ctl := filepath.Join(gen.Dir(Dir()), "solo-"+name+".ctl")
	logf, err := os.OpenFile(filepath.Join(Dir(), "logs", "agmux.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err == nil {
		defer logf.Close()
	}
	proc, err := startDetached(func() *exec.Cmd {
		cmd := exec.Command(exe, "daemon", "--solo", ctl)
		if logf != nil {
			cmd.Stdout, cmd.Stderr = logf, logf
		}
		return cmd
	})
	if err != nil {
		return false, err
	}
	_ = proc.Release()
	req := gen.Request{Op: "create", Name: name, Argv: argv, Login: login, Env: env, Dir: cwd,
		Cols: size.Cols, Rows: size.Rows, Hold: hold}
	for deadline := time.Now().Add(spawnWait); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		rep, err := gen.Call(ctl, req, 10*time.Second)
		if err != nil {
			continue
		}
		switch {
		case rep.OK:
			return true, nil
		case rep.Exists:
			return false, nil
		default:
			return false, fmt.Errorf("create %q: %s", name, rep.Error)
		}
	}
	return false, fmt.Errorf("create %q: the solo daemon did not answer", name)
}
