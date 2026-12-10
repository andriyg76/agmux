// Package vt is the session's screen copy. Not safe for concurrent use: only the session loop owns one.
package vt

import "errors"

var ErrNoVT = errors.New("built without libghostty-vt (-tags ghosttyvt)")

// Cursor is zero-based in the active screen.
type Cursor struct{ X, Y int }
