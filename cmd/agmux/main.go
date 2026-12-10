package main

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/andriyg76/zmx-win/internal/client"
)

const usage = `usage: agmux <command>
  list | ls       sessions in the zmx socket directory
  attach NAME     attach to a running session (Ctrl-\ detaches)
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
		if len(os.Args) != 3 {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		err = client.Attach(os.Args[2])
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agmux:", err)
		os.Exit(1)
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
