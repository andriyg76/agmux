package session

// maxTypedLine is the longest line typed ahead into a shell: while a command runs the tty is canonical, and macOS
// drops what a line typed then holds past MAX_CANON (1024) instead of blocking the writer, as Linux does.
const maxTypedLine = 1023
