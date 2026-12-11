package client

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/andriyg76/agmux/internal/wire"
)

// RunCommand is the line `zmx run` sends: its arguments joined and quoted for the session's shell, ended
// with CR; with no arguments, stdin with its last newline made a CR. "" when there is nothing to run.
func RunCommand(args []string, stdin []byte) string {
	if len(args) > 0 {
		q := make([]string, len(args))
		for i, a := range args {
			switch {
			case runtime.GOOS == "windows":
				q[i] = windowsArg(a)
			case shellNeedsQuoting(a):
				q[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
			default:
				q[i] = a
			}
		}
		return strings.Join(q, " ") + "\r"
	}
	if len(stdin) == 0 {
		return ""
	}
	if stdin[len(stdin)-1] == '\n' {
		return string(stdin[:len(stdin)-1]) + "\r"
	}
	return string(stdin) + "\r"
}

func shellNeedsQuoting(a string) bool {
	return a == "" || strings.ContainsAny(a, " \t\"'\\$`!(){}[]|&;<>?*~#\n")
}

// windowsArg quotes an argument for cmd or PowerShell only when it holds a space or tab or is empty.
func windowsArg(a string) string {
	if a != "" && !strings.ContainsAny(a, " \t") {
		return a
	}
	return `"` + a + `"`
}

// Run sends cmd to a session in task mode and follows its output to stdout until the task completes,
// returning its exit code; detached returns once the daemon acknowledges the command.
func Run(sesh, cmd string, detached bool) (uint8, error) {
	c, _, err := Connect(SocketPath(sesh))
	if err != nil {
		return 0, err
	}
	defer c.Close()
	_ = c.Send(wire.TagResize, TermSize().Bytes())
	if err := c.Send(wire.TagRun, []byte(cmd)); err != nil {
		return 0, nil
	}
	return follow([]*Conn{c}, detached, true), nil
}

// Tail follows the plain-text output of sessions until each hangs up or one completes a task.
func Tail(seshs []string) (uint8, error) {
	var conns []*Conn
	defer func() {
		for _, c := range conns {
			c.Close()
		}
	}()
	for _, s := range seshs {
		c, err := Dial(SocketPath(s))
		if err != nil {
			return 0, err
		}
		conns = append(conns, c)
		// probed after subscribing, so a task that ends meanwhile still reaches c
		if _, err := Probe(SocketPath(s)); err != nil {
			return 0, err
		}
	}
	return follow(conns, false, false), nil
}

// follow is zmx's tailInternal: ANSI is stripped, and a run's echoed command line is dropped.
func follow(conns []*Conn, detached, isRun bool) uint8 {
	frames := make(chan frameOrErr, 64)
	for _, c := range conns {
		go func() {
			for {
				f, err := c.Next()
				frames <- frameOrErr{f, err}
				if err != nil {
					return
				}
			}
		}()
	}
	first := true
	for fe := range frames {
		if fe.err != nil {
			return 0
		}
		switch fe.f.Tag {
		case wire.TagAck:
			if detached {
				os.Stdout.WriteString("command sent!\n")
				return 0
			}
		case wire.TagOutput:
			p := fe.f.Payload
			if len(p) == 0 {
				continue
			}
			if !detached && isRun && first {
				first = false
				if i := bytes.IndexByte(p, '\n'); i >= 0 {
					p = p[i+1:]
				} else {
					p = nil
				}
			}
			if plain := StripANSI(p); len(plain) > 0 {
				os.Stdout.Write(plain)
			}
		case wire.TagTaskComplete:
			if len(fe.f.Payload) > 0 {
				return fe.f.Payload[0]
			}
			return 0
		}
	}
	return 0
}

// StripANSI keeps printable text and CR, LF, tab and backspace, as zmx's stripAnsi.
func StripANSI(d []byte) []byte {
	out := make([]byte, 0, len(d))
	for i := 0; i < len(d); {
		c := d[i]
		if c != 0x1b {
			switch {
			case c == '\r' || c == '\n' || c == '\t' || c == 0x08:
				out = append(out, c)
			case c >= 0x20 && c != 0x7f:
				out = append(out, c)
			}
			i++
			continue
		}
		i++
		if i >= len(d) {
			break
		}
		switch next := d[i]; {
		case next == '[':
			for i++; i < len(d); i++ {
				if d[i] >= 0x40 && d[i] <= 0x7e {
					i++
					break
				}
			}
		case next == ']' || next == 'P' || next == 'X' || next == '^' || next == '_':
			for i++; i < len(d); i++ {
				if d[i] == 0x07 {
					i++
					break
				}
				if d[i] == 0x1b && i+1 < len(d) && d[i+1] == '\\' {
					i += 2
					break
				}
			}
		default:
			i++
		}
	}
	return out
}

// Write sends content to path inside the session and waits for the daemon's Ack.
func Write(sesh, path string, content []byte) error {
	c, _, err := Connect(SocketPath(sesh))
	if err != nil {
		if errors.Is(err, ErrRefused) {
			CleanupStale(sesh)
		}
		return ErrUnresponsive
	}
	defer c.Close()
	p := make([]byte, 4, 4+len(path)+len(content))
	le32(p, uint32(len(path)))
	p = append(append(p, path...), content...)
	if err := c.Send(wire.TagWrite, p); err != nil {
		return nil
	}
	if _, err := c.Reply(wire.TagAck, 5*time.Minute); err != nil {
		return errNoAck
	}
	return nil
}

var errNoAck = errors.New("NoAckReceived")

func le32(b []byte, v uint32) { binary.LittleEndian.PutUint32(b, v) }
