// Package session is one session inside an agmux daemon (stage 2): pty + vt + clients + leader, owned by a
// single loop goroutine. See docs/agmux-design.md, "Session goroutines".
package session
