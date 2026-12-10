//go:build !darwin

package session

// maxTypedLine is 0: the pty blocks the writer rather than drop a long line typed ahead.
const maxTypedLine = 0
