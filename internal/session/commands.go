package session

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/andriyg76/zmx-win/internal/wire"
)

// The one-shot commands of zmx 1.0 (run, send, print, write, labels, env) and the cwd its list reports.
// Each mirrors loop.zig's handler of the same name, in the session shell's syntax (shellkind.go).

const taskMarker = "ZMX_TASK_COMPLETED:"

type task struct {
	active  bool
	id      string
	code    int // -1 until the marker is seen
	endedAt uint64
	carry   []byte // the tail of the previous read, so a marker split across two reads is still found
}

func (s *Session) run(c *client, p []byte) {
	var id [2]byte
	_, _ = rand.Read(id[:])
	s.task = task{active: true, id: hex.EncodeToString(id[:]), code: -1}
	if len(p) == 0 {
		return
	}
	s.queueInput(taskLine(s.shell(), taskMarker+s.task.id+":", bytes.TrimSuffix(p, []byte("\r"))))
	s.send(c, wire.TagAck, nil)
}

// scanTask looks for the running task's exit marker in pty output, skipping the echoed "$?" form.
func (s *Session) scanTask(out []byte) {
	if !s.task.active || s.task.code >= 0 {
		return
	}
	buf := append(s.task.carry, out...)
	marker := []byte(taskMarker + s.task.id + ":")
	for from := 0; ; {
		i := bytes.Index(buf[from:], marker)
		if i < 0 {
			break
		}
		rest := buf[from+i+len(marker):]
		end := bytes.IndexAny(rest, "\r\n\x1b")
		if end < 0 {
			end = len(rest)
		}
		if n, err := strconv.ParseInt(string(rest[:end]), 10, 64); err == nil {
			code := 255
			if n >= 0 && n <= 255 {
				code = int(n)
			}
			s.task.code, s.task.endedAt = code, uint64(time.Now().Unix())
			for o := range s.clients {
				s.send(o, wire.TagTaskComplete, []byte{byte(code)})
			}
			break
		}
		from += i + len(marker)
	}
	if len(buf) > 32 {
		buf = buf[len(buf)-32:]
	}
	s.task.carry = append([]byte(nil), buf...)
}

// print injects text into the session's display as if the program wrote it.
func (s *Session) print(p []byte) {
	s.vt.Feed(p)
	s.trackCwd()
	s.hadOutput = true
	s.revision++
	for o := range s.clients {
		s.send(o, wire.TagOutput, p)
	}
	if len(s.clients) > 0 {
		_ = s.pty.Winch()
	}
}

// write types base64 chunks that rebuild the file through the session's shell, so it works over ssh too.
func (s *Session) write(c *client, p []byte) {
	if len(p) < 4 {
		return
	}
	n := int(binary.LittleEndian.Uint32(p))
	if len(p) < 4+n {
		return
	}
	path, content := string(p[4:4+n]), p[4+n:]
	var id [4]byte
	_, _ = rand.Read(id[:])
	kind, hexID := s.shell(), hex.EncodeToString(id[:])
	switch {
	case kind == posixShell && maxTypedLine > 0:
		for _, line := range pacedWriteLines(path, hexID, content) {
			s.writeHeld = append(s.writeHeld, heldInput{line, writeDone(hexID)})
		}
		s.feedHeld()
	case kind != powerShell:
		s.queueInput(writeLines(kind, path, hexID, content))
	case s.writeReady != "": // queued whole behind the held write, reader included, and released with it
		s.writeHeld = append(s.writeHeld, heldInput{append(writeReader(path, hexID), writeLines(kind, path, hexID, content)...), ""})
	default:
		s.queueInput(writeReader(path, hexID))
		s.writeHeld, s.writeReady, s.writeCarry = []heldInput{{writeLines(kind, path, hexID, content), ""}}, writeReady(hexID), nil
	}
	s.send(c, wire.TagAck, nil)
}

// heldInput is `zmx write` input typed once the marker before it shows; await is the marker it makes the next wait for.
type heldInput struct {
	data  []byte
	await string
}

// feedHeld types held input while nothing is awaited.
func (s *Session) feedHeld() {
	for s.writeReady == "" && len(s.writeHeld) > 0 {
		e := s.writeHeld[0]
		s.writeHeld = s.writeHeld[1:]
		s.queueInput(e.data)
		s.writeReady, s.writeCarry = e.await, nil
	}
}

// releaseWrite types the held input once output shows the awaited marker, which may straddle two reads.
func (s *Session) releaseWrite(out []byte) {
	buf := append(s.writeCarry, out...)
	if !bytes.Contains(buf, []byte(s.writeReady)) {
		if keep := len(s.writeReady) - 1; len(buf) > keep {
			buf = buf[len(buf)-keep:]
		}
		s.writeCarry = append([]byte(nil), buf...)
		return
	}
	s.writeReady, s.writeCarry = "", nil
	s.feedHeld()
}

func (s *Session) labelGet(c *client) {
	keys := make([]string, 0, len(s.labels))
	for k := range s.labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	kv := make([]string, len(keys))
	for i, k := range keys {
		kv[i] = k + "=" + s.labels[k]
	}
	s.send(c, wire.TagLabelData, []byte(strings.Join(kv, " ")))
}

// labelSet applies `k=v k2=v2`; an empty value removes the key. Keys are validated by the client, as zmx.
func (s *Session) labelSet(c *client, p []byte) {
	rest := string(p)
	for rest != "" {
		k, after, ok := strings.Cut(rest, "=")
		if !ok {
			break
		}
		v, next, _ := strings.Cut(after, " ")
		if v == "" {
			delete(s.labels, k)
		} else {
			s.labels[k] = v
		}
		rest = next
	}
	s.send(c, wire.TagAck, nil)
}

func (s *Session) envGet(c *client) {
	env := ""
	if s.leader != nil {
		env = s.leader.env
	}
	s.send(c, wire.TagEnvData, []byte(env))
}

// trackCwd follows the program's OSC 7, keeping zmx's form: a URI, with this host's name for a local path.
func (s *Session) trackCwd() {
	if pwd := s.vt.Pwd(); pwd != "" && pwd != s.cwd {
		s.setCwd(pwd)
	}
}

func (s *Session) setCwd(value string) {
	if filepath.IsAbs(value) {
		host, _ := os.Hostname()
		var b strings.Builder
		b.WriteString("file://" + host)
		value = filepath.ToSlash(value)
		if !strings.HasPrefix(value, "/") { // a drive-letter path: file://host/D:/dir, as zmx-win writes it
			value = "/" + value
		}
		for i := 0; i < len(value); i++ {
			if c := value[i]; c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
				strings.IndexByte("-._~/:@", c) >= 0 {
				b.WriteByte(c)
			} else {
				fmt.Fprintf(&b, "%%%02X", c)
			}
		}
		value = b.String()
	} else if u, err := url.Parse(value); err != nil || u.Scheme != "file" && u.Scheme != "kitty-shell-cwd" ||
		!strings.HasPrefix(u.Path, "/") { // a URI path, so not filepath.IsAbs, which wants a drive on Windows
		s.log.Printf("ignoring unusable cwd=%s", value)
		return
	}
	s.cwd = value
	s.log.Printf("set cwd=%s path=%s", value, localPath(value))
}

// localPath is the directory a cwd URI names on this host, "" for another host's.
func localPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return ""
	}
	host, _ := os.Hostname()
	short := func(h string) string { h, _, _ = strings.Cut(h, "."); return strings.ToLower(h) }
	if u.Host == "" || strings.EqualFold(u.Host, "localhost") || short(u.Host) == short(host) {
		if len(u.Path) > 2 && u.Path[2] == ':' { // /D:/dir
			return filepath.FromSlash(u.Path[1:])
		}
		return filepath.FromSlash(u.Path)
	}
	return ""
}
