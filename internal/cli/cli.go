// Package cli is agmux's command line: zmx's commands, arguments, output and exit codes, as agterm and
// agterm-win call them, plus agmux's own (new, gens, daemon). zmx-win's src/main.zig is the reference.
package cli

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/andriyg76/agmux/internal/client"
	"github.com/andriyg76/agmux/internal/gen"
	"github.com/andriyg76/agmux/internal/vt"
	"github.com/andriyg76/agmux/internal/wire"
)

//go:embed text/help.txt
var helpText string

// exit ends the command with a code once deferred work is done; Main turns it into the process exit.
type exit int

// fail is zmx's printError: "error: ..." on stderr and exit 1.
func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", a...)
	panic(exit(1))
}

func isHelp(a string) bool { return a == "--help" || a == "-h" }

func help() { os.Stdout.WriteString(helpText) }

// Main runs one command and returns the process exit code. Extra handles commands outside zmx's set; it
// reports whether it knew the command.
func Main(args []string, extra func(cmd string, args []string) (int, bool)) (code int) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(exit)
			if !ok {
				panic(r)
			}
			code = int(e)
		}
	}()
	if len(args) == 0 {
		list(false)
		return 0
	}
	cmd, rest := args[0], args[1:]
	if c, ok := extra(cmd, rest); ok {
		return c
	}
	switch cmd {
	case "version", "v", "-v", "--version":
		version()
	case "help", "h", "-h":
		help()
	case "list", "l", "ls":
		short := false
		for _, a := range rest {
			if isHelp(a) {
				help()
				return 0
			}
			short = short || a == "--short"
		}
		list(short)
	case "get", "g", "set", "clear", "cl":
		labelCmd(cmd, rest)
	case "completions", "c":
		completions(rest)
	case "detach", "d":
		detach()
	case "history", "hi":
		history(rest)
	case "attach", "a":
		attach(rest)
	case "run", "r":
		return run(rest)
	case "send", "s":
		sendOrPrint(rest, wire.TagSend)
	case "print", "p":
		sendOrPrint(rest, wire.TagOutput)
	case "screen", "type":
		screenOrType(cmd, rest)
	case "kill", "k":
		kill(rest)
	case "wait", "w":
		return wait(rest)
	case "tail", "t":
		tail(rest)
	case "write", "wr":
		write(rest)
	case "print-env":
		printEnv(rest)
	default:
		fail("unknown command \"%s\"", cmd)
	}
	return 0
}

// sesh is zmx's getSeshName; zmx returns its error from main, which prints the name and exits 1.
func sesh(name string) string {
	s, err := client.SessionName(name)
	if err != nil {
		if name == "" && os.Getenv("ZMX_SESSION_PREFIX") == "" {
			fail("SessionNameRequired")
		}
		fail("InvalidSessionName")
	}
	return s
}

// seshOrEnv is zmx's resolveSessionOrEnv: "." or no name means the session this runs in.
func seshOrEnv(name string, given bool) string {
	env := os.Getenv("ZMX_SESSION")
	switch {
	case given && name == ".":
		if env == "" {
			fmt.Fprintln(os.Stderr, "error: \".\" requires ZMX_SESSION (are you inside a zmx session?)")
			fail("SessionNameRequired")
		}
		name = env
	case !given:
		if env == "" {
			fail("SessionNameRequired")
		}
		name = env
	}
	return sesh(name)
}

func version() {
	fmt.Printf("agmux\t\t%s\nghostty_vt\t%s\nsocket_dir\t%s\nlog_dir\t\t%s\n",
		gen.Version, vt.Backend, client.Dir(), client.Dir()+"/logs")
}

func list(short bool) {
	entries, err := client.List()
	if err != nil {
		fail("%v", err)
	}
	if len(entries) == 0 {
		if !short {
			fmt.Fprintf(os.Stderr, "no sessions found in %s\n", client.Dir())
		}
		return
	}
	cur := os.Getenv("ZMX_SESSION")
	var b strings.Builder
	for _, e := range entries {
		if short {
			if e.Err == nil {
				b.WriteString(e.Name + "\n")
			}
			continue
		}
		prefix := "  "
		if e.Name == cur {
			prefix = "→ "
		}
		if e.Err != nil {
			status := "unreachable"
			if errors.Is(e.Err, client.ErrRefused) {
				status = "cleaning up"
			}
			fmt.Fprintf(&b, "%sname=%s\terr=%s\tstatus=%s\n", prefix, e.Name, e.Err, status)
			continue
		}
		i := e.Info
		fmt.Fprintf(&b, "%sname=%s\tpid=%d\tclients=%d\tcreated=%d", prefix, e.Name, i.PID, i.Clients, i.CreatedAt)
		if i.Cwd != "" {
			fmt.Fprintf(&b, "\tcwd=%s", i.Cwd)
		}
		if i.Cmd != "" {
			fmt.Fprintf(&b, "\tcmd=%s", i.Cmd)
		}
		if i.TaskEndedAt > 0 {
			fmt.Fprintf(&b, "\tended=%d\texit_code=%d", i.TaskEndedAt, i.TaskExitCode)
		}
		for _, kv := range labelPairs(e.Labels) {
			fmt.Fprintf(&b, "\t%s=%s", kv[0], kv[1])
		}
		b.WriteString("\n")
	}
	os.Stdout.WriteString(b.String())
}

// parseAttachArgs is zmx's: flags only before the session name; everything after it is the command.
type attachArgs struct {
	name          string
	command       []string
	labels        string
	haveLabels    bool
	detached      bool
	help          bool
	missingLabels bool
}

func parseAttachArgs(argv []string) (p attachArgs) {
	i := 0
	for ; i < len(argv); i++ {
		a := argv[i]
		switch {
		case isHelp(a):
			p.help = true
			return p
		case a == "--detached":
			p.detached = true
			continue
		case strings.HasPrefix(a, "--labels="):
			p.labels, p.haveLabels = a[len("--labels="):], true
			continue
		case a == "--labels":
			if i+1 >= len(argv) {
				p.missingLabels = true
				return p
			}
			i++
			p.labels, p.haveLabels = argv[i], true
			continue
		}
		p.name = a
		i++
		break
	}
	if i < len(argv) {
		p.command = argv[i:]
	}
	return p
}

func attach(args []string) {
	p := parseAttachArgs(args)
	if p.help {
		help()
		return
	}
	if p.missingLabels {
		fail("--labels requires \"key=value ...\"")
	}
	if p.haveLabels {
		assertLabels(p.labels)
	}
	shell := os.Getenv("SHELL")
	if p.detached {
		hold, err := client.HoldFromEnv()
		if err != nil {
			fail("invalid ZMX_HOLD_UNTIL_ATTACH \"%s\": want whole seconds above zero", os.Getenv("ZMX_HOLD_UNTIL_ATTACH"))
		}
		s := sesh(p.name)
		created, err := client.Create(s, p.command, shell, hold)
		if err != nil {
			fail("cannot create session \"%s\": %s", p.name, errName(err))
		}
		if !created {
			fail("session \"%s\" exists", p.name)
		}
		fmt.Printf("session \"%s\" created\n", s)
		if p.haveLabels {
			setLabels(s, p.labels)
		}
		return
	}
	track, ok := os.LookupEnv("ZMX_TRACK_ENV")
	if !ok {
		track = client.DefaultTrackedEnv
	}
	if p.name == "" && os.Getenv("ZMX_SESSION_PREFIX") == "" {
		fail("SessionNameRequired")
	}
	err := client.Attach(p.name, client.AttachOptions{Argv: p.command, Shell: shell, Labels: p.labels,
		TrackedEnv: client.TrackedEnv(track)})
	var intr client.Interrupted
	if errors.As(err, &intr) {
		reraise(intr.Signal)
	}
	if err != nil {
		fail("cannot connect to session \"%s\": %s", p.name, errName(err))
	}
}

func run(args []string) int {
	name := ""
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	if isHelp(name) {
		help()
		return 0
	}
	var cmd []string
	detached := false
	for _, a := range args {
		// once the command has started, -d belongs to it
		if len(cmd) == 0 && strings.HasPrefix(a, "-d") {
			detached = true
		} else {
			cmd = append(cmd, a)
		}
	}
	var stdin []byte
	if len(cmd) == 0 && !client.StdinIsTTY() {
		stdin, _ = io.ReadAll(os.Stdin)
	}
	if len(cmd) == 0 && len(stdin) == 0 {
		fail("run requires a command (or pipe input via stdin)")
	}
	s, err := client.SessionName(name)
	if err != nil {
		fail("session not ready: %s", errName(err))
	}
	// a run session is a login bash whatever $SHELL is, so its lines parse alike; Windows keeps its shell
	shell := os.Getenv("SHELL")
	if runtime.GOOS != "windows" {
		shell = "bash"
	}
	created, err := client.Create(s, nil, shell, 0)
	if err != nil {
		fail("session not ready: %s", errName(err))
	}
	if created {
		fmt.Printf("session \"%s\" created\n", s)
	}
	line := client.RunCommand(cmd, stdin)
	if line == "" {
		fail("run requires a command (or pipe input via stdin)")
	}
	code, err := client.Run(s, line, detached)
	if err != nil {
		fail("session not ready: %s", errName(err))
	}
	return int(code)
}

// unresponsive is zmx's message for a daemon that did not answer, then exit 1.
func unresponsive(s string) {
	fmt.Fprintf(os.Stderr, "session %s is unresponsive\ndaemon may be busy: try again\n", s)
	panic(exit(1))
}

func sendOrPrint(args []string, tag wire.Tag) {
	name := ""
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	if isHelp(name) {
		help()
		return
	}
	if name == "" {
		fail("session name required")
	}
	var payload []byte
	if len(args) > 0 {
		payload = []byte(strings.Join(args, " "))
	} else if !client.StdinIsTTY() {
		payload, _ = io.ReadAll(os.Stdin)
		// the caller adds \r to submit; print's bytes are exact
		if tag != wire.TagOutput && len(payload) > 0 && payload[len(payload)-1] == '\n' {
			payload = payload[:len(payload)-1]
		}
	}
	if len(payload) == 0 {
		fail("text argument required (or pipe input via stdin)")
	}
	s := sesh(name)
	c, _, err := client.Connect(client.SocketPath(s))
	if err != nil {
		if errors.Is(err, client.ErrRefused) {
			client.CleanupStale(s)
		}
		unresponsive(s)
	}
	defer c.Close()
	_ = c.Send(tag, payload)
}

// queryWait is how long screen and type wait: a daemon older than these tags ignores them.
const queryWait = 2 * time.Second

func screenOrType(cmd string, args []string) {
	name, mode := "", byte(0)
	for _, a := range args {
		switch {
		case isHelp(a):
			help()
			return
		case a == "--all":
			mode = 1
		case name == "":
			name = a
		}
	}
	if name == "" {
		fail("session name required")
	}
	s := sesh(name)
	path := client.SocketPath(s)
	if cmd == "screen" {
		reply, err := client.RoundTrip(path, wire.TagScreen, []byte{mode}, wire.TagScreen, queryWait)
		if err != nil {
			fail("screen failed for \"%s\": %s", s, errName(err))
		}
		h, text, ok := wire.ParseScreen(reply)
		if !ok {
			fail("screen failed for \"%s\": malformed reply", s)
		}
		alt := 0
		if h.Alternate {
			alt = 1
		}
		fmt.Printf("%d %d %d %d %d %d\n", h.Revision, h.Cols, h.Rows, h.CursorX, h.CursorY, alt)
		os.Stdout.Write(text)
		return
	}
	payload, _ := io.ReadAll(os.Stdin)
	if len(payload) == 0 {
		fail("type reads the bytes to queue from stdin")
	}
	reply, err := client.RoundTrip(path, wire.TagType, payload, wire.TagType, queryWait)
	if err != nil {
		fail("type failed for \"%s\": %s", s, errName(err))
	}
	if len(reply) != 1 || reply[0] != 0 {
		fail("type rejected by \"%s\": input queue is full", s)
	}
}

type match struct {
	name   string
	prefix bool
}

func (m match) matches(n string) bool {
	if m.prefix {
		return strings.HasPrefix(n, m.name)
	}
	return n == m.name
}

// parseMatch is zmx's parseSessionArg: a trailing * matches by prefix.
func parseMatch(raw string) match {
	if strings.HasSuffix(raw, "*") {
		p := strings.TrimSuffix(raw, "*")
		if p == "" && os.Getenv("ZMX_SESSION_PREFIX") == "" {
			return match{"", true}
		}
		return match{sesh(p), true}
	}
	return match{sesh(raw), false}
}

func kill(args []string) {
	var ms []match
	force := false
	for _, a := range args {
		switch {
		case isHelp(a):
			help()
			return
		case a == "--force":
			force = true
		default:
			ms = append(ms, parseMatch(a))
		}
	}
	if len(ms) == 0 {
		fail("session name required")
	}
	entries, _ := client.List()
	killed := false
	for _, e := range entries {
		for _, m := range ms {
			if !m.matches(e.Name) {
				continue
			}
			if err := killOne(e.Name, force); err != nil && !(force && errors.Is(err, client.ErrNotFound)) {
				fmt.Fprintf(os.Stderr, "failed to kill session=%s: %s\n", e.Name, errName(err))
			}
			killed = true
			break
		}
	}
	if killed {
		return
	}
	for _, m := range ms {
		if m.prefix {
			continue
		}
		if err := killOne(m.name, force); err != nil && !(force && errors.Is(err, client.ErrNotFound)) {
			fail("failed to kill session=%s: %s", m.name, errName(err))
		}
		killed = true
	}
	if !killed {
		fail("no matching sessions found")
	}
}

func killOne(name string, force bool) error {
	st, err := client.Kill(name, force)
	if err != nil {
		return err
	}
	if st == client.CleanedStale {
		fmt.Fprintf(os.Stderr, "cleaned up stale session %s\n", name)
		return nil
	}
	fmt.Printf("killed session %s\n", name)
	return nil
}

func detach() {
	s := os.Getenv("ZMX_SESSION")
	if s == "" {
		fail("not inside a zmx session (ZMX_SESSION not set)")
	}
	s = sesh(s)
	c, err := client.Dial(client.SocketPath(s))
	if err != nil {
		if errors.Is(err, client.ErrRefused) {
			client.CleanupStale(s)
		}
		fail("SessionUnresponsive")
	}
	defer c.Close()
	_ = c.Send(wire.TagDetachAll, nil)
}

func history(args []string) {
	name, format := "", byte(0)
	var rows *uint32
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case isHelp(a):
			help()
			return
		case a == "--vt":
			format = 1
		case a == "--html":
			format = 2
		case a == "--screen" || a == "--scrollback":
			if rows != nil {
				fail("--screen and --scrollback may only be specified once")
			}
			var n uint32
			if a == "--scrollback" {
				i++
				if i >= len(args) {
					fail("--scrollback requires a row count")
				}
				v, err := strconv.ParseUint(args[i], 10, 32)
				if err != nil {
					fail("invalid scrollback row count: %s", args[i])
				}
				n = uint32(v)
			}
			rows = &n
		case name == "":
			name = a
		}
	}
	if name == "" {
		name = os.Getenv("ZMX_SESSION")
		if name == "" {
			fail("session name required (or run inside a zmx session)")
		}
	}
	s := sesh(name)
	if ok, err := client.SessionExists(s); err != nil {
		fail("%v", err)
	} else if !ok {
		fail("session \"%s\" does not exist", s)
	}
	c, _, err := client.Connect(client.SocketPath(s))
	if err != nil {
		if errors.Is(err, client.ErrRefused) {
			client.CleanupStale(s)
		}
		fail("session \"%s\" is unresponsive (SessionUnresponsive)", s)
	}
	defer c.Close()
	want := wire.TagHistory
	if rows != nil {
		want = wire.TagCapture
		_ = c.Send(wire.TagCapture, wire.Capture{Format: format, Rows: *rows}.Bytes())
		_ = c.Send(wire.TagInfo, nil)
	} else {
		_ = c.Send(wire.TagHistory, []byte{format})
	}
	for {
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		f, err := c.Next()
		if err != nil {
			return // a timeout or a closed connection prints nothing, as zmx
		}
		if f.Tag == want {
			os.Stdout.Write(f.Payload)
			return
		}
		if rows != nil && f.Tag == wire.TagInfo {
			fail("session \"%s\" does not support --screen/--scrollback (daemon too old?)", s)
		}
	}
}

func wait(args []string) int {
	var ms []match
	for _, a := range args {
		if isHelp(a) {
			help()
			return 0
		}
		ms = append(ms, parseMatch(a))
	}
	if len(ms) == 0 {
		fail("session name required")
	}
	maxSeen, zeroIters, prevDone := 0, 0, 0
	var lastPrint int64
	var agg uint8
	for {
		agg = 0
		entries, _ := client.List()
		total, done := 0, 0
		for _, e := range entries {
			if !matchesAny(ms, e.Name) {
				continue
			}
			total++
			now := time.Now().Unix()
			if e.Err != nil {
				fmt.Fprintf(os.Stderr, "[%d] task unreachable: %s (%s)\n", now, e.Name, e.Err)
				agg = 1
				done++
				continue
			}
			if e.Info.TaskEndedAt == 0 {
				if now-lastPrint >= 5 {
					fmt.Printf("[%d] waiting task=%s\n", now, e.Name)
					lastPrint = now
				}
				continue
			}
			if done >= prevDone {
				fmt.Printf("[%d] completed task=%s exit_code=%d\n", e.Info.TaskEndedAt, e.Name, e.Info.TaskExitCode)
			}
			if e.Info.TaskExitCode != 0 {
				agg = e.Info.TaskExitCode
			}
			done++
		}
		// disappearance first: N-1 done of N with one crashed would otherwise read as success
		if total < maxSeen {
			fmt.Fprintf(os.Stderr, "error: %d session(s) disappeared before completing\n", maxSeen-total)
			return 1
		}
		maxSeen = total
		if total > 0 && total == done {
			break
		}
		if maxSeen == 0 {
			if zeroIters++; zeroIters >= 3 {
				fmt.Fprintln(os.Stderr, "error: no matching sessions found")
				return 2
			}
		}
		prevDone = done
		time.Sleep(time.Second)
	}
	if agg == 0 {
		fmt.Println("task(s) completed!")
	} else {
		fmt.Println("task(s) failed!")
	}
	entries, _ := client.List()
	for _, e := range entries {
		if !matchesAny(ms, e.Name) || e.Err != nil || e.Info.TaskExitCode == 0 {
			continue
		}
		fmt.Printf("---\n[%d] failed task=%s exit_status=%d\n", e.Info.TaskEndedAt, e.Name, e.Info.TaskExitCode)
		if text, err := historyText(e.Name); err == nil {
			lines := strings.Split(string(text), "\n")
			lines = lines[max(len(lines)-20, 0):]
			fmt.Printf("\nLast %d lines of %s history:\n%s\n", 20, e.Name, strings.Join(lines, "\n"))
		}
		fmt.Printf("\nSee the logs:\nzmx history %s\nzmx attach %s\n", e.Name, e.Name)
	}
	return int(agg)
}

func matchesAny(ms []match, n string) bool {
	for _, m := range ms {
		if m.matches(n) {
			return true
		}
	}
	return false
}

func historyText(s string) ([]byte, error) {
	c, _, err := client.Connect(client.SocketPath(s))
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if err := c.Send(wire.TagHistory, []byte{0}); err != nil {
		return nil, err
	}
	return c.Reply(wire.TagHistory, 5*time.Second)
}

func tail(args []string) {
	var ms []match
	for _, a := range args {
		if isHelp(a) {
			help()
			return
		}
		ms = append(ms, parseMatch(a))
	}
	if len(ms) == 0 {
		fail("session name required")
	}
	var names []string
	for _, m := range ms {
		if m.prefix {
			entries, _ := client.List()
			for _, e := range entries {
				if matchesAny(ms, e.Name) {
					names = append(names, e.Name)
				}
			}
			break
		}
	}
	for _, m := range ms {
		if !m.prefix {
			names = append(names, m.name)
		}
	}
	if len(names) == 0 {
		fail("no matching sessions found")
	}
	if _, err := client.Tail(names); err != nil {
		fail("%s", errName(err))
	}
}

func write(args []string) {
	name, path := "", ""
	if len(args) > 0 {
		name = args[0]
	}
	if isHelp(name) {
		help()
		return
	}
	if name == "" {
		fail("session name required")
	}
	if len(args) > 1 {
		path = args[1]
	}
	if isHelp(path) {
		help()
		return
	}
	if path == "" {
		fail("file path required")
	}
	s := sesh(name)
	created, err := client.Create(s, nil, os.Getenv("SHELL"), 0)
	if err != nil {
		fail("%s", errName(err))
	}
	if created {
		fmt.Printf("session \"%s\" created\n", s)
	}
	content, _ := io.ReadAll(os.Stdin)
	if err := client.Write(s, path, content); err != nil {
		if errors.Is(err, client.ErrUnresponsive) {
			fmt.Fprintf(os.Stderr, "session %s is unresponsive\ndaemon may be busy: try again\n", s)
		}
		fail("%s", errName(err))
	}
	fmt.Printf("file created %s\n", path)
}

func printEnv(args []string) {
	shellMode, name, key, given := false, "", "", false
	for _, a := range args {
		switch {
		case isHelp(a):
			help()
			return
		case a == "-s" || a == "--shell":
			shellMode = true
		case !given:
			name, given = a, true
		case key == "":
			key = a
		}
	}
	if !given {
		fail("session name required (or run inside a zmx session)")
	}
	s := seshOrEnv(name, true)
	payload, err := client.RoundTrip(client.SocketPath(s), wire.TagEnvGet, nil, wire.TagEnvData, time.Second)
	if err != nil {
		fail("could not communicate with session \"%s\" err=%s", s, errName(err))
	}
	if key != "" {
		for _, line := range strings.Split(string(payload), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok && k == key {
				fmt.Println(v)
				return
			}
		}
		fail("environment variable not found")
	}
	if len(payload) == 0 {
		return
	}
	if !shellMode {
		os.Stdout.Write(payload)
		return
	}
	var b strings.Builder
	for _, line := range strings.Split(string(payload), "\n") {
		switch {
		case line == "":
		case line[0] == '-':
			fmt.Fprintf(&b, "unset %s;\n", line[1:])
		default:
			if k, v, ok := strings.Cut(line, "="); ok {
				fmt.Fprintf(&b, "export %s='%s';\n", k, strings.ReplaceAll(v, "'", `'\''`))
			}
		}
	}
	os.Stdout.WriteString(b.String())
}

// errName is the zmx error name a message carries for err.
func errName(err error) string {
	for _, e := range []error{client.ErrRefused, client.ErrTimeout, client.ErrUnexpected, client.ErrUnsupported,
		client.ErrNotFound, client.ErrUnresponsive} {
		if errors.Is(err, e) {
			return e.Error()
		}
	}
	return err.Error()
}
