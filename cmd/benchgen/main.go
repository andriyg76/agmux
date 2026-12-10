// benchgen is the program every session runs in scripts/bench-windows.ps1, the same on both sides.
//
//	benchgen STARTFILE LOADFLAG
//
// It writes its start time (Unix ns) to STARTFILE, then idles, reading and dropping its input. While LOADFLAG exists it
// prints about 8.5 KB every 100 ms, the load scripts/bench.py's generator makes on Linux.
package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: benchgen STARTFILE LOADFLAG")
		os.Exit(2)
	}
	_ = os.WriteFile(os.Args[1], []byte(strconv.FormatInt(time.Now().UnixNano(), 10)), 0o644)
	go func() { _, _ = io.Copy(io.Discard, os.Stdin) }()
	line := strings.Repeat("0123456789abcdef", 5)
	var b strings.Builder
	for n := 0; ; n++ {
		time.Sleep(100 * time.Millisecond)
		if _, err := os.Stat(os.Args[2]); err != nil {
			continue
		}
		b.Reset()
		for i := 0; i < 100; i++ {
			fmt.Fprintf(&b, "%06d %s\r\n", n*100+i, line)
		}
		_, _ = os.Stdout.WriteString(b.String())
	}
}
