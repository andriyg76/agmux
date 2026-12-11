package client

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"github.com/andriyg76/agmux/internal/wire"
)

const (
	clearSeq   = "\x1b[0m\x1b[2J\x1b[H"
	restoreSeq = "\x1bc\x1b]110\x1b\\\x1b]111\x1b\\\x1b]112\x1b\\"
	// A managed terminal keeps the session's last screen up after the client exits, which RIS would erase:
	// only the input reports a program may have left on are turned off.
	managedExitSeq = "\x1b[0m\x1b[?9l\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?1004l\x1b[?2004l" +
		"\x1b[?2031l\x1b[?2048l\x1b]110\x1b\\\x1b]111\x1b\\\x1b]112\x1b\\"
)

// DefaultTrackedEnv is zmx's tracked_envs, the variables an attach reports when ZMX_TRACK_ENV is unset.
const DefaultTrackedEnv = "DISPLAY,SSH_AUTH_SOCK,SSH_AGENT_PID,SSH_CONNECTION,WINDOWID,XAUTHORITY,KITTY_LISTEN_ON," +
	"KITTY_PID,KITTY_WINDOW_ID"

// TrackedEnv is the EnvSet payload for keys: KEY=VALUE for a set variable, -KEY for an unset one.
func TrackedEnv(keys string) string {
	var b strings.Builder
	for _, k := range strings.Split(keys, ",") {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if v, ok := os.LookupEnv(k); ok {
			fmt.Fprintf(&b, "%s=%s\n", k, v)
		} else {
			fmt.Fprintf(&b, "-%s\n", k)
		}
	}
	return b.String()
}

type AttachOptions struct {
	Argv       []string
	Shell      string
	Labels     string // applied once the session exists, as `zmx set` takes them
	TrackedEnv string
}

// Interrupted ends an attach on a signal; the caller restores nothing more and re-raises it.
type Interrupted struct{ Signal os.Signal }

func (i Interrupted) Error() string { return "interrupted by " + i.Signal.String() }

// Attach connects the terminal to session name, creating it when no daemon answers. Inside a session
// (ZMX_SESSION set) it asks that session's daemon to switch its clients to name instead.
func Attach(name string, o AttachOptions) error {
	if cur := os.Getenv("ZMX_SESSION"); cur != "" {
		target, err := SessionName(name)
		if err != nil {
			return err
		}
		c, _, err := Connect(SocketPath(cur))
		if err != nil {
			return err
		}
		defer c.Close()
		_ = c.Send(wire.TagSwitch, []byte(target))
		return nil
	}
	sesh, err := SessionName(name)
	if err != nil {
		return err
	}
	for {
		created, err := Create(sesh, o.Argv, o.Shell, 0)
		if err != nil {
			return err
		}
		if created {
			fmt.Printf("session \"%s\" created\n", sesh)
		}
		if o.Labels != "" {
			if _, err := RoundTrip(SocketPath(sesh), wire.TagLabelSet, []byte(o.Labels), wire.TagAck, time.Second); err != nil {
				return err
			}
		}
		target, cwd, err := attachOnce(sesh, o)
		if err != nil || target == "" {
			return err
		}
		os.Stdout.WriteString(restoreSeq)
		if cwd != "" {
			_ = os.Chdir(cwd) // the switched-to session is created in the directory the old one reported
		}
		sesh = target
	}
}

type frameOrErr struct {
	f   wire.Frame
	err error
}

// stdin is read by one goroutine for the life of the process, so a switch to another session loses no input.
var (
	stdinOnce sync.Once
	stdinCh   chan []byte // closed at EOF or a read error
)

func stdinPump() chan []byte {
	stdinOnce.Do(func() {
		stdinCh = make(chan []byte, 16)
		go func() {
			defer close(stdinCh)
			for {
				buf := make([]byte, 4096)
				n, err := os.Stdin.Read(buf)
				if n > 0 {
					stdinCh <- buf[:n]
				}
				if err != nil {
					return
				}
			}
		}()
	})
	return stdinCh
}

// attachOnce runs one client until it detaches, the session ends or the daemon switches it; a switch returns
// the target session and the directory it reported.
func attachOnce(sesh string, o AttachOptions) (target, cwd string, err error) {
	c, _, err := Connect(SocketPath(sesh))
	if err != nil {
		return "", "", err
	}
	defer c.Close()
	t, err := openTerm()
	if err != nil {
		return "", "", err
	}
	nonce := ManagedNonce()
	exitSeq := restoreSeq
	if nonce != "" {
		exitSeq = managedExitSeq
	}
	defer func() {
		t.restore()
		os.Stdout.WriteString(exitSeq)
	}()
	os.Stdout.WriteString(clearSeq)

	var wmu sync.Mutex
	send := func(tag wire.Tag, p []byte) {
		wmu.Lock()
		defer wmu.Unlock()
		_ = c.Send(tag, p) // a daemon that hung up is seen by the reader
	}
	if o.TrackedEnv != "" {
		send(wire.TagEnvSet, []byte(o.TrackedEnv))
	}
	var rl *relay
	if nonce != "" {
		rl = newRelay(nonce)
		var flags byte
		if _, claim := os.LookupEnv("ZMX_MANAGED_CLAIM"); claim {
			flags = wire.ManageClaim
		}
		send(wire.TagManage, []byte{flags})
		id := nonce
		if from := tokenEnv("ZMX_MANAGED_RECLAIM"); from != "" {
			id += "\n" + from
		}
		send(wire.TagIdentity, []byte(id))
	}
	send(wire.TagInit, t.size().Bytes())

	frames := make(chan frameOrErr, 64)
	go func() {
		for {
			f, err := c.Next()
			frames <- frameOrErr{f, err}
			if err != nil {
				return
			}
		}
	}()
	stopResize := t.watchResize(func(r wire.Resize) { send(wire.TagResize, r.Bytes()) })
	defer stopResize()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, interruptSignals...)
	defer signal.Stop(sigs)

	in := stdinPump()
	noDetach := detachKeyDisabled()
	var out []byte
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		if rl != nil {
			if d, ok := rl.wait(time.Now()); ok {
				timer.Reset(d)
			}
		}
		select {
		case b, ok := <-in:
			if !ok {
				return "", "", nil // stdin EOF detaches
			}
			if !noDetach && isCtrlBackslash(b) {
				send(wire.TagDetach, nil)
			} else {
				send(wire.TagInput, b)
			}
		case fe := <-frames:
			if fe.err != nil {
				return "", "", nil // EOF, a reset or a broken connection: the session ended or this client detached
			}
			switch fe.f.Tag {
			case wire.TagOutput:
				if rl != nil {
					out = rl.forward(out, fe.f.Payload)
				} else {
					out = append(out, fe.f.Payload...)
				}
			case wire.TagRole:
				if rl != nil && len(fe.f.Payload) == 8 {
					p := fe.f.Payload
					out = rl.roleChanged(out, roleChange{binary.LittleEndian.Uint32(p), p[4]}, time.Now())
				}
			case wire.TagResize: // the daemon asks its new leader for a size
				send(wire.TagResize, t.size().Bytes())
			case wire.TagSwitch:
				name, dir, _ := strings.Cut(string(fe.f.Payload), "\n")
				return name, dir, nil
			}
		case <-timer.C:
		case s := <-sigs:
			return "", "", Interrupted{s}
		}
		if rl != nil {
			out = rl.expire(out, time.Now())
		}
		if len(out) > 0 {
			os.Stdout.Write(out)
			out = out[:0]
		}
	}
}
