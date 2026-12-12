// agmux is a session multiplexer with zmx's command line: agterm and agterm-win call it where they called zmx.
package main

import (
	"errors"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/andriyg76/agmux/internal/cli"
	"github.com/andriyg76/agmux/internal/client"
	"github.com/andriyg76/agmux/internal/daemon"
	"github.com/andriyg76/agmux/internal/gen"
	"github.com/andriyg76/agmux/internal/ptyhost"
)

const usage = `agmux's own commands:
  new [--shell SH] NAME [CMD...]
                            create a detached session (exit 1 if it answers); with no CMD, a login
                            shell: SH, else $SHELL
  gens                      daemon generations in the zmx socket directory: pid, version, role, sessions
  daemon                    run a generation in the foreground (normally spawned by a create)
`

func main() {
	os.Exit(cli.Main(os.Args[1:], own))
}

// own runs agmux's commands outside zmx's set.
func own(cmd string, args []string) (int, bool) {
	var err error
	switch cmd {
	case "new":
		shell := ""
		if len(args) > 1 && args[0] == "--shell" {
			args, shell = args[2:], args[1]
		}
		if len(args) < 1 {
			fmt.Fprint(os.Stderr, usage)
			return 2, true
		}
		err = client.New(args[0], args[1:], shell)
	case "gens":
		err = gens()
	case ptyhost.GateCommand:
		ptyhost.RunGate(args)
	case "daemon":
		if len(args) == 2 && args[0] == "--solo" {
			err = daemon.RunSolo(client.Dir(), args[1])
			break
		}
		err = daemon.Run(client.Dir())
		if errors.Is(err, daemon.ErrAlreadyActive) {
			err = nil
		}
	default:
		return 0, false
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agmux:", err)
		// a caller tells "exists, attach to it" (1) from a create that failed (3)
		if errors.Is(err, client.ErrSessionExists) {
			return 1, true
		}
		return 3, true
	}
	return 0, true
}

func gens() error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "PID\tVERSION\tROLE\tSESSIONS\tSUCCESSOR\tBINARY")
	for _, g := range gen.List(client.Dir()) {
		m := g.Meta
		succ := "-"
		if m.Successor != 0 {
			succ = fmt.Sprint(m.Successor)
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%d\t%s\t%s\n", m.PID, m.Version, m.Role, m.Sessions, succ, m.Binary)
	}
	return w.Flush()
}
