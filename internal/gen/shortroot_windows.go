package gen

import (
	"os"
	"path/filepath"
)

// shortRoot is under the user's own TEMP, which other users cannot write.
func shortRoot() string { return filepath.Join(os.TempDir(), "agmux") }

func prepareShortRoot() error { return os.MkdirAll(shortRoot(), 0o700) }
