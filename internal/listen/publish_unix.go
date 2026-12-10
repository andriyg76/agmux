//go:build unix

package listen

import (
	"errors"
	"os"
	"syscall"
)

func publish(tmp, final string) error {
	err := os.Link(tmp, final)
	if errors.Is(err, syscall.EEXIST) {
		return ErrExists
	}
	if err == nil {
		os.Remove(tmp)
	}
	return err
}
