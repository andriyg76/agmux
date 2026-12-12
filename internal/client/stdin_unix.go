//go:build !windows

package client

import "os"

func readStdin(b []byte) (int, error) { return os.Stdin.Read(b) }
