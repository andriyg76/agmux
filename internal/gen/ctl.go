package gen

import (
	"bufio"
	"encoding/json"
	"net"
	"path/filepath"
	"sort"
	"time"
)

// Control requests and replies, one JSON object per line on the control socket (CtlPath).

type Request struct {
	Op string `json:"op"` // "info" | "create" | "demote"

	// create
	Name string   `json:"name,omitempty"`
	Argv []string `json:"argv,omitempty"`
	Env  []string `json:"env,omitempty"`
	Dir  string   `json:"dir,omitempty"`
	Cols uint16   `json:"cols,omitempty"`
	Rows uint16   `json:"rows,omitempty"`
	Hold uint32   `json:"hold,omitempty"` // seconds the program waits for a first attach; 0 for none
	// Login runs Argv[0] as a login shell, "-name" for its argv[0], as zmx starts the shell it defaults to
	Login bool `json:"login,omitempty"`

	// demote
	SuccessorPID     int    `json:"successorPid,omitempty"`
	SuccessorVersion string `json:"successorVersion,omitempty"`
}

type Reply struct {
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	Retired   bool   `json:"retired,omitempty"`   // create refused: ask Successor
	Successor int    `json:"successor,omitempty"` // pid of the active generation
	Exists    bool   `json:"exists,omitempty"`    // create lost the publish race; attach instead
	Meta      *Meta  `json:"meta,omitempty"`      // info
}

// Call sends one request to a control socket and reads its reply.
func Call(path string, req Request, timeout time.Duration) (Reply, error) {
	c, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return Reply{}, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(timeout))
	b, _ := json.Marshal(req)
	if _, err := c.Write(append(b, '\n')); err != nil {
		return Reply{}, err
	}
	line, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil {
		return Reply{}, err
	}
	var rep Reply
	return rep, json.Unmarshal(line, &rep)
}

// Gen is a generation that answered info.
type Gen struct {
	Ctl  string
	Meta Meta
}

// List asks every generation in zmxDir for its info, oldest pid first. A control socket that does not answer
// (its generation died without cleaning up) is skipped.
func List(zmxDir string) []Gen {
	var paths []string
	for _, g := range ctlGlobs(zmxDir) {
		found, _ := filepath.Glob(g)
		paths = append(paths, found...)
	}
	var out []Gen
	for _, p := range paths {
		if rep, err := Call(p, Request{Op: "info"}, 2*time.Second); err == nil && rep.Meta != nil {
			out = append(out, Gen{p, *rep.Meta})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Meta.PID < out[j].Meta.PID })
	return out
}

// FindActive is the generation whose role is active, if any answers.
func FindActive(zmxDir string) (Gen, bool) {
	for _, g := range List(zmxDir) {
		if g.Meta.Role == Active.String() {
			return g, true
		}
	}
	return Gen{}, false
}
