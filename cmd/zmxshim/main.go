// zmxshim stands in for the zmx binary and makes agmux own every session, for zmx's own suites. A command that
// would create a session (attach, run) has agmux create it first, then the real zmx client runs unchanged against
// the agmux daemon. A create agmux fails for any reason but "exists" stops the shim, or the real zmx would create
// the session on a zmx daemon and the suite would pass without agmux.
//
// The suites clear ZMX_* from the environment, so the binaries are found by their place: agmux at agmux/zmx[.exe]
// and the real client at real/zmx[.exe]. Both are named zmx, as a drop-in agmux would be, so the process tree a suite
// inspects reads as zmx's. AGMUX_SHIM_AGMUX and AGMUX_SHIM_ZMX override them. Each decision is appended to
// zmxshim.log next to the shim.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const exitExists = 1 // agmux new's code for a session that exists; other failures exit 3

var logf io.Writer = io.Discard

func main() {
	self, err := os.Executable()
	if err != nil {
		fail(err)
	}
	dir := filepath.Dir(self)
	if f, err := os.OpenFile(filepath.Join(dir, "zmxshim.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		logf = f
	}
	agmux, zmx := locate("AGMUX_SHIM_AGMUX", dir, filepath.Join("agmux", "zmx")), locate("AGMUX_SHIM_ZMX", dir, filepath.Join("real", "zmx"))
	args := os.Args[1:]
	logLine("argv %q ZMX_DIR=%q", args, os.Getenv("ZMX_DIR"))
	var stdin []byte
	if len(args) > 0 {
		switch args[0] {
		case "attach", "a", "run", "r":
			stdin = create(agmux, args)
		}
	}
	if stdin != nil {
		os.Exit(run(zmx, args, true, nil, stdin))
	}
	replace(zmx, args)
}

// create has agmux create the session an attach or run names. It returns the stdin it had to read, which zmx then
// gets in its place, or nil.
func create(agmux string, args []string) (stdin []byte) {
	isRun := args[0] == "run" || args[0] == "r"
	name, cmd, detached := "", []string(nil), false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--labels":
			i++
			continue
		case "--detached":
			detached = true
			continue
		case "-d":
			continue
		case "--help", "-h":
			return
		}
		name, cmd = args[i], args[i+1:]
		break
	}
	if name == "" || (!detached && os.Getenv("ZMX_SESSION") != "") {
		return nil
	}
	// `run NAME` with no command reads it from stdin and creates nothing when there is none
	if isRun && len(cmd) == 0 {
		if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice == 0 {
			stdin, _ = io.ReadAll(os.Stdin)
			if stdin == nil {
				stdin = []byte{}
			}
			if len(bytes.TrimSpace(stdin)) == 0 {
				logLine("run %q with no command on stdin: no create", name)
				return stdin
			}
		}
	}
	newArgs := []string{"new", name}
	switch {
	case !isRun:
		newArgs = append(newArgs, cmd...)
	case runtime.GOOS != "windows": // zmx's run sessions are a login bash whatever $SHELL is, so its lines parse alike
		newArgs = []string{"new", "--shell", "bash", name}
	}
	var stderr bytes.Buffer
	code := run(agmux, newArgs, detached, &stderr, nil)
	logLine("agmux %q: exit %d %s", newArgs, code, strings.TrimSpace(stderr.String()))
	switch {
	case detached: // a detached create is creation only, so agmux answers it whole, exists included
		os.Exit(code)
	case code == 0:
		fmt.Printf("session %q created\n", os.Getenv("ZMX_SESSION_PREFIX")+name) // what zmx prints when it creates
	case code != exitExists:
		fmt.Fprintf(os.Stderr, "zmxshim: agmux %s failed (exit %d)\n", strings.Join(newArgs, " "), code)
		os.Exit(code)
	}
	return stdin
}

func locate(env, dir, name string) string {
	if p := os.Getenv(env); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, name)
}

// run starts path with the shim's stdio when stdio is set, else with none; stderr also gets a copy of its stderr,
// and stdin, when not nil, replaces the shim's.
func run(path string, args []string, stdio bool, stderr *bytes.Buffer, stdin []byte) int {
	c := exec.Command(path, args...)
	if stdio {
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	}
	if stdin != nil {
		c.Stdin = bytes.NewReader(stdin)
	}
	if stderr != nil {
		if c.Stderr != nil {
			c.Stderr = io.MultiWriter(c.Stderr, stderr)
		} else {
			c.Stderr = stderr
		}
	}
	err := c.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		return exit.ExitCode()
	default:
		fail(err)
		return 2
	}
}

func logLine(format string, a ...any) {
	fmt.Fprintf(logf, "%s %d "+format+"\n", append([]any{time.Now().Format("15:04:05.000"), os.Getpid()}, a...)...)
}

func fail(err error) {
	logLine("fail: %v", err)
	fmt.Fprintln(os.Stderr, "zmxshim:", err)
	os.Exit(2)
}
