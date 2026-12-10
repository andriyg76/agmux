// Package listen publishes a session socket only once it listens (patch 0003): bind and listen in
// ZMX_DIR/.s/<pid>-<n>, then give it the session name with an operation that fails when the name
// exists, so a losing creator never removes the winner's socket.
package listen

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
)

var ErrExists = errors.New("session socket already exists")

var seq atomic.Uint64

func Publish(zmxDir, name string) (net.Listener, error) {
	staging := filepath.Join(zmxDir, ".s")
	if err := os.MkdirAll(staging, 0o700); err != nil {
		return nil, err
	}
	tmp := filepath.Join(staging, fmt.Sprintf("%d-%d", os.Getpid(), seq.Add(1)))
	ln, err := net.Listen("unix", tmp)
	if err != nil {
		return nil, err
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	if err := publish(tmp, filepath.Join(zmxDir, name)); err != nil {
		ln.Close()
		os.Remove(tmp)
		return nil, err
	}
	return ln, nil
}

// Remove drops the session name; called by the owner only, after its last client is gone.
func Remove(zmxDir, name string) error { return os.Remove(filepath.Join(zmxDir, name)) }
