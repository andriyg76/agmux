package client

import (
	"errors"
	"net"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/andriyg76/zmx-win/internal/wire"
)

type Entry struct {
	Name string
	Info wire.Info
	Err  error // set when the socket does not answer Info; zmx deletes such a socket, agmux only reports it
}

const probeTimeout = time.Second

// List probes every socket in Dir. Dot entries (.s, .agmux, logs) are skipped as zmx skips them.
func List() ([]Entry, error) {
	dir := Dir()
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range ents {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.Type()&os.ModeSocket == 0 && e.Type()&os.ModeIrregular == 0 {
			continue // windows reports an AF_UNIX socket as irregular
		}
		info, err := Probe(SocketPath(e.Name()))
		out = append(out, Entry{Name: e.Name(), Info: info, Err: err})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Probe asks one daemon for Info on its own connection; Output or TaskComplete may arrive first.
func Probe(path string) (wire.Info, error) {
	c, err := net.DialTimeout("unix", path, probeTimeout)
	if err != nil {
		return wire.Info{}, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(probeTimeout))
	if err := wire.WriteFrame(c, wire.TagInfo, nil); err != nil {
		return wire.Info{}, err
	}
	r := wire.NewReader(c)
	for {
		f, err := r.Next()
		if err != nil {
			return wire.Info{}, err
		}
		switch f.Tag {
		case wire.TagInfo:
			return wire.ParseInfo(f.Payload)
		case wire.TagOutput, wire.TagTaskComplete:
		default:
			return wire.Info{}, errors.New("unexpected reply to Info")
		}
	}
}
