package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/andriyg76/zmx-win/internal/client"
	"github.com/andriyg76/zmx-win/internal/daemon"
	"github.com/andriyg76/zmx-win/internal/gen"
	"github.com/andriyg76/zmx-win/internal/ptyhost"
	"github.com/andriyg76/zmx-win/internal/vt"
)

const usage = `usage: agmux <command>
  list | ls                 sessions in the zmx socket directory
  attach NAME [CMD...]      attach, creating the session with CMD (default $SHELL) if none answers;
                            Ctrl-\ detaches
  new [--shell SH] NAME [CMD...]
                            create a detached session (no-op if it answers); with no CMD, a login
                            shell: SH, else $SHELL
  kill NAME                 end a session
  version                   agmux version and screen backend
  gens                      daemon generations in the zmx socket directory: pid, version, role, sessions
  daemon                    run a generation in the foreground (normally spawned by attach)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "list", "ls":
		err = list()
	case "attach", "a":
		if len(os.Args) < 3 {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		err = client.Attach(os.Args[2], os.Args[3:])
	case "new":
		args, shell := os.Args[2:], ""
		if len(args) > 1 && args[0] == "--shell" {
			args, shell = args[2:], args[1]
		}
		if len(args) < 1 {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		err = client.New(args[0], args[1:], shell)
	case "kill", "k":
		if len(os.Args) != 3 {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		err = client.Kill(os.Args[2])
	case "gens":
		err = gens()
	case "version":
		fmt.Printf("agmux %s, vt %s\n", gen.Version, vt.Backend)
	case ptyhost.GateCommand:
		ptyhost.RunGate(os.Args[2:])
	case "daemon":
		err = daemon.Run(client.Dir())
		if errors.Is(err, daemon.ErrAlreadyActive) {
			err = nil
		}
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agmux:", err)
		// zmx exits 1 for a session that exists; anything else gets a code of its own, so cmd/zmxshim can tell
		// "exists, attach to it" from a create that failed
		if errors.Is(err, client.ErrSessionExists) {
			os.Exit(1)
		}
		os.Exit(3)
	}
}

func list() error {
	entries, err := client.List()
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tPID\tCLIENTS\tCMD\tCWD")
	for _, e := range entries {
		if e.Err != nil {
			fmt.Fprintf(w, "%s\t-\t-\tunreachable: %v\t\n", e.Name, e.Err)
			continue
		}
		fmt.Fprintf(w, "%s\t%d\t%d\t%s\t%s\n", e.Name, e.Info.PID, e.Info.Clients,
			strings.TrimSpace(e.Info.Cmd), e.Info.Cwd)
	}
	return w.Flush()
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
