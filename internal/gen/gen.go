// Package gen is the generation protocol: the active.lock, the per-generation control socket and demote.
// The control socket speaks newline-delimited JSON, not zmx frames: no zmx client ever connects to it.
package gen

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Role int32

const (
	Starting Role = iota
	Active
	Draining
	Retired
)

func (r Role) String() string {
	return [...]string{"starting", "active", "draining", "retired"}[r]
}

// ErrRetired answers Create on a generation that is no longer active; Successor names the new one.
type ErrRetired struct{ Successor int }

func (e ErrRetired) Error() string {
	return fmt.Sprintf("retired; active generation is pid %d", e.Successor)
}

var ErrHeld = errors.New("active.lock is held")

// Dir is ZMX_DIR/.agmux, a dot directory that `zmx list` skips.
func Dir(zmxDir string) string      { return filepath.Join(zmxDir, ".agmux") }
func LockPath(zmxDir string) string { return filepath.Join(Dir(zmxDir), "active.lock") }
func CtlPath(zmxDir string, pid int) string {
	return filepath.Join(Dir(zmxDir), fmt.Sprintf("gen-%d.ctl", pid))
}
func MetaPath(zmxDir string, pid int) string {
	return filepath.Join(Dir(zmxDir), fmt.Sprintf("gen-%d.json", pid))
}

// Meta is gen-<pid>.json, informational: the lock, not this file, decides who is active.
type Meta struct {
	Version string `json:"version"`
	PID     int    `json:"pid"`
	Binary  string `json:"binary"`
	Role    string `json:"role"`
	Started int64  `json:"started"`
	// Sessions this generation owns, and the successor that demoted it; info only.
	Sessions  int `json:"sessions"`
	Successor int `json:"successor,omitempty"`
}

// Lock is the active role. The kernel drops it with the process, so a dead generation never holds it.
type Lock struct{ f *os.File }

// TryLock takes the role without waiting; ErrHeld when another generation has it.
func TryLock(zmxDir string) (*Lock, error) {
	if err := os.MkdirAll(Dir(zmxDir), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(LockPath(zmxDir), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := tryLock(f); err != nil {
		f.Close()
		return nil, err
	}
	return &Lock{f}, nil
}

func (l *Lock) Unlock() error {
	if l == nil || l.f == nil {
		return nil
	}
	unlock(l.f)
	err := l.f.Close()
	l.f = nil
	return err
}
