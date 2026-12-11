//go:build windows

package cli

import "os"

func reraise(os.Signal) { panic(exit(130)) }
