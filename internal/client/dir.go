// Package client is the CLI side. Stage 1: list and attach against running zmx daemons.
package client

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Dir is zmx's socket directory, resolved as zmx-win's cfg.zig does.
func Dir() string {
	if d := os.Getenv("ZMX_DIR"); d != "" {
		return d
	}
	if runtime.GOOS == "windows" {
		base := strings.TrimRight(os.Getenv("TEMP"), `/\`)
		if base == "" {
			base = "C:/Windows/Temp"
		}
		user := os.Getenv("USERNAME")
		if user == "" {
			user = "user"
		}
		return strings.ReplaceAll(base+"/zmx-"+user, `\`, "/")
	}
	if x := os.Getenv("XDG_RUNTIME_DIR"); x != "" {
		return x + "/zmx"
	}
	tmp := strings.TrimRight(os.Getenv("TMPDIR"), "/")
	if tmp == "" {
		tmp = "/tmp"
	}
	return fmt.Sprintf("%s/zmx-%d", tmp, os.Getuid())
}

// SessionName applies ZMX_SESSION_PREFIX and refuses names that would leave Dir, as zmx's getSeshName.
func SessionName(name string) (string, error) {
	full := os.Getenv("ZMX_SESSION_PREFIX") + name
	if full == "" {
		return "", errors.New("session name required")
	}
	if strings.ContainsAny(full, "/\x00") || full == "." || full == ".." {
		return "", fmt.Errorf("invalid session name %q", full)
	}
	return full, nil
}

func SocketPath(name string) string { return filepath.Join(Dir(), name) }
