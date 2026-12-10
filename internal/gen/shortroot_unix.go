//go:build unix

package gen

import (
	"fmt"
	"os"
	"syscall"
)

func shortRoot() string { return fmt.Sprintf("/tmp/agmux-%d", os.Getuid()) }

// prepareShortRoot refuses a root another user made or opened up: /tmp is shared, and whoever owns the root could
// stand in for a generation's control socket.
func prepareShortRoot() error {
	root := shortRoot()
	if err := os.Mkdir(root, 0o700); err != nil && !os.IsExist(err) {
		return err
	}
	fi, err := os.Lstat(root)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.IsDir() || !ok || int(st.Uid) != os.Getuid() || fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s is not a private directory of this user", root)
	}
	return nil
}
