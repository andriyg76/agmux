package client

import (
	"errors"
	"net"
	"os"
	"runtime"
	"time"

	"github.com/andriyg76/agmux/internal/wire"
)

// The zmx error names the CLI prints, so its messages read as zmx's.
var (
	ErrRefused      = errors.New("ConnectionRefused")
	ErrTimeout      = errors.New("Timeout")
	ErrUnexpected   = errors.New("Unexpected")
	ErrUnsupported  = errors.New("Unsupported")
	ErrNotFound     = errors.New("SessionNotFound")
	ErrUnresponsive = errors.New("SessionUnresponsive")
)

// probeWait is zmx's per-read wait in a probe.
const probeWait = time.Second

// Conn is one connection to a session daemon.
type Conn struct {
	net.Conn
	r *wire.Reader
}

func (c *Conn) Send(tag wire.Tag, payload []byte) error { return wire.WriteFrame(c.Conn, tag, payload) }

func (c *Conn) Next() (wire.Frame, error) { return c.r.Next() }

// Dial connects without a probe, as zmx's connectSession: a refusal is ErrRefused, anything else ErrUnexpected.
func Dial(path string) (*Conn, error) {
	c, err := net.DialTimeout("unix", path, probeWait)
	if err != nil {
		if refused(err) {
			return nil, ErrRefused
		}
		return nil, ErrUnexpected
	}
	return &Conn{Conn: c, r: wire.NewReader(c)}, nil
}

// Connect probes the daemon with Info and returns a fresh connection nothing has read from, as zmx's
// connectProtocol does for a current daemon.
func Connect(path string) (*Conn, wire.Info, error) {
	info, err := Probe(path)
	if err != nil {
		return nil, info, err
	}
	c, err := Dial(path)
	return c, info, err
}

// Probe asks one daemon for Info on its own connection; Output or TaskComplete may arrive first.
func Probe(path string) (wire.Info, error) {
	c, err := Dial(path)
	if err != nil {
		return wire.Info{}, err
	}
	defer c.Close()
	if err := c.Send(wire.TagInfo, nil); err != nil {
		return wire.Info{}, ErrUnexpected
	}
	for {
		_ = c.SetReadDeadline(time.Now().Add(probeWait))
		f, err := c.Next()
		if err != nil {
			return wire.Info{}, readErr(err)
		}
		switch f.Tag {
		case wire.TagInfo:
			info, err := wire.ParseInfo(f.Payload)
			if err != nil {
				return info, ErrUnexpected
			}
			return info, nil
		case wire.TagOutput, wire.TagTaskComplete:
		default:
			return wire.Info{}, ErrUnexpected
		}
	}
}

// Reply waits up to timeout between reads for a frame tagged want.
func (c *Conn) Reply(want wire.Tag, timeout time.Duration) ([]byte, error) {
	for {
		_ = c.SetReadDeadline(time.Now().Add(timeout))
		f, err := c.Next()
		if err != nil {
			return nil, readErr(err)
		}
		switch f.Tag {
		case wire.TagUnsupported:
			return nil, ErrUnsupported
		case want:
			_ = c.SetReadDeadline(time.Time{})
			return f.Payload, nil
		}
	}
}

// RoundTrip sends one request on a probed connection and waits for its reply, as zmx's roundTripLarge.
func RoundTrip(path string, tag wire.Tag, payload []byte, want wire.Tag, timeout time.Duration) ([]byte, error) {
	c, _, err := Connect(path)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if err := c.Send(tag, payload); err != nil {
		return nil, ErrUnexpected
	}
	return c.Reply(want, timeout)
}

func readErr(err error) error {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return ErrTimeout
	}
	return ErrUnexpected
}

// SessionExists is zmx's sessionExists: a socket at the name, or on Windows anything but a directory there.
func SessionExists(name string) (bool, error) {
	fi, err := os.Lstat(SocketPath(name))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if isSocket(fi) {
		return true, nil
	}
	return false, errors.New("FileNotUnixSocket")
}

func isSocket(fi os.FileInfo) bool {
	if runtime.GOOS == "windows" {
		return !fi.IsDir()
	}
	return fi.Mode()&os.ModeSocket != 0
}

// CleanupStale deletes the socket of a daemon that refused a connection.
func CleanupStale(name string) { _ = os.Remove(SocketPath(name)) }
