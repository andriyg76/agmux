package client

import (
	"errors"
	"os"
	"sort"
	"time"

	"github.com/andriyg76/agmux/internal/wire"
)

type Entry struct {
	Name   string
	Info   wire.Info
	Labels string
	Err    error // the probe failed; a refused probe has deleted the socket, as zmx does
}

// labelWait is how long a listing waits for a session's labels, as zmx's probeSession.
const labelWait = 50 * time.Millisecond

// List probes every session socket in Dir, sorted by name.
func List() ([]Entry, error) {
	ents, err := os.ReadDir(Dir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range ents {
		if ok, _ := SessionExists(e.Name()); !ok {
			continue
		}
		out = append(out, probeEntry(e.Name()))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func probeEntry(name string) Entry {
	c, info, err := Connect(SocketPath(name))
	if err != nil {
		if errors.Is(err, ErrRefused) {
			CleanupStale(name)
		}
		return Entry{Name: name, Err: err}
	}
	defer c.Close()
	e := Entry{Name: name, Info: info}
	if c.Send(wire.TagLabelGet, nil) == nil {
		if l, err := c.Reply(wire.TagLabelData, labelWait); err == nil {
			e.Labels = string(l)
		}
	}
	return e
}
