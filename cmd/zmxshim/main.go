// zmxshim stands in for the zmx binary and makes agmux own every session, as scripts/zmx-shim.sh does for the bats
// suite. A command that would create a session (attach, run) has agmux create it first, then the real zmx client
// runs unchanged against the agmux daemon.
//
// The suites clear ZMX_* from the environment, so the two binaries are found next to the shim: agmux[.exe] and
// zmx-real[.exe]. AGMUX_SHIM_AGMUX and AGMUX_SHIM_ZMX override them.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func main() {
	agmux, zmx := sibling("AGMUX_SHIM_AGMUX", "agmux"), sibling("AGMUX_SHIM_ZMX", "zmx-real")
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "attach", "a", "run", "r":
			create(agmux, args)
		}
	}
	replace(zmx, args)
}

func create(agmux string, args []string) {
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
	if name == "" {
		return
	}
	// a detached create is creation only, so agmux answers it whole, exists included
	if detached {
		os.Exit(run(agmux, append([]string{"new", name}, cmd...), true))
	}
	if os.Getenv("ZMX_SESSION") != "" {
		return
	}
	newArgs := []string{"new", name}
	if !isRun {
		newArgs = append(newArgs, cmd...)
	}
	if run(agmux, newArgs, false) == 0 {
		fmt.Printf("session %q created\n", os.Getenv("ZMX_SESSION_PREFIX")+name) // what zmx prints when it creates
	}
}

func sibling(env, name string) string {
	if p := os.Getenv(env); p != "" {
		return p
	}
	self, err := os.Executable()
	if err != nil {
		fail(err)
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(filepath.Dir(self), name)
}

func run(path string, args []string, stdio bool) int {
	c := exec.Command(path, args...)
	if stdio {
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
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

func fail(err error) {
	fmt.Fprintln(os.Stderr, "zmxshim:", err)
	os.Exit(2)
}
