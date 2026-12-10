package session

import (
	"sync"

	"github.com/andriyg76/zmx-win/internal/ptyhost"
)

// ptyInput writes to the pty off the session loop. A program that stops reading its input while its output
// waits to be read would otherwise block the loop that reads that output: a large `zmx write` echoed back
// by the tty deadlocks the session (zmx keeps a non-blocking pty_write_buf for the same reason).
type ptyInput struct {
	pty   ptyhost.Pty
	mu    sync.Mutex
	queue [][]byte
	bytes int
	wake  chan struct{}
}

func newPtyInput(p ptyhost.Pty) *ptyInput {
	return &ptyInput{pty: p, wake: make(chan struct{}, 1)}
}

func (s *Session) queueInput(b []byte) {
	if len(b) == 0 {
		return
	}
	in := s.in
	in.mu.Lock()
	in.queue = append(in.queue, append([]byte(nil), b...))
	in.bytes += len(b)
	in.mu.Unlock()
	select {
	case in.wake <- struct{}{}:
	default:
	}
}

// queued is what was queued and not yet written, the measure a Type is rejected by.
func (in *ptyInput) queued() int {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.bytes
}

func (in *ptyInput) run(stop <-chan struct{}) {
	for {
		select {
		case <-in.wake:
		case <-stop:
			return
		}
		for {
			in.mu.Lock()
			if len(in.queue) == 0 {
				in.mu.Unlock()
				break
			}
			b := in.queue[0]
			in.queue = in.queue[1:]
			in.mu.Unlock()
			_, err := in.pty.Write(b)
			in.mu.Lock()
			in.bytes -= len(b)
			in.mu.Unlock()
			if err != nil {
				in.mu.Lock()
				in.queue, in.bytes = nil, 0
				in.mu.Unlock()
				break
			}
		}
	}
}
