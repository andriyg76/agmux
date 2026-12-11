// genscheck drives two agmux builds, OLD older than NEW, through the generation rules of docs/agmux-design.md
// (Roles, Demote) on the host it runs on, and writes one PASS/FAIL line per check.
//
//	genscheck -old AGMUX_OLD -new AGMUX_NEW [-zmx ZMX] -out DIR
//
// Every session runs this binary's idle mode, so the checks need no shell. ZMX, a real zmx client, lists the
// sessions of both generations side by side. Writes DIR/genscheck.md and DIR/genscheck.log.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/andriyg76/agmux/internal/gen"
)

var (
	oldBin = flag.String("old", "", "the older agmux")
	newBin = flag.String("new", "", "the newer agmux")
	zmxBin = flag.String("zmx", "", "a real zmx client (optional)")
	outDir = flag.String("out", "genscheck", "output directory")

	self   string
	logw   io.Writer
	report []string
	failed int
)

type genInfo struct {
	PID       int    `json:"pid"`
	Version   string `json:"version"`
	Role      string `json:"role"`
	Sessions  int    `json:"sessions"`
	Successor int    `json:"successor"`
}

func logf(format string, a ...any) { fmt.Fprintf(logw, format+"\n", a...) }

// run starts bin in dir and returns its combined output.
func run(dir, bin string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "ZMX_DIR="+dir)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	t := time.Now()
	err := cmd.Run()
	logf("$ %s %s  (%v, %v)\n%s", filepath.Base(filepath.Dir(bin))+"/"+filepath.Base(bin), strings.Join(args, " "),
		time.Since(t).Round(time.Millisecond), err, strings.TrimRight(out.String(), "\n"))
	return out.String(), err
}

func newSession(dir, bin, name string) error {
	_, err := run(dir, bin, "new", name, self, "idle")
	return err
}

// gens reads gen-*.json and keeps the generations whose control socket is still there.
func gens(dir string) []genInfo {
	files, _ := filepath.Glob(filepath.Join(dir, ".agmux", "gen-*.json"))
	var out []genInfo
	for _, f := range files {
		b, err := os.ReadFile(f)
		var g genInfo
		if err != nil || json.Unmarshal(b, &g) != nil {
			continue
		}
		if _, err := os.Stat(gen.CtlPath(dir, g.PID)); err == nil {
			out = append(out, g)
		}
	}
	return out
}

// live asks the newer binary, which reads every generation's control socket, for the live state.
func live(dir string) []genInfo {
	out, _ := run(dir, *newBin, "gens")
	var gs []genInfo
	for _, line := range strings.Split(out, "\n")[1:] {
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		var g genInfo
		fmt.Sscan(f[0], &g.PID)
		g.Version, g.Role = f[1], f[2]
		fmt.Sscan(f[3], &g.Sessions)
		fmt.Sscan(f[4], &g.Successor)
		gs = append(gs, g)
	}
	return gs
}

func describe(gs []genInfo) string {
	parts := make([]string, len(gs))
	for i, g := range gs {
		parts[i] = fmt.Sprintf("%d %s %s %d", g.PID, g.Version, g.Role, g.Sessions)
		if g.Successor != 0 {
			parts[i] += fmt.Sprintf(" →%d", g.Successor)
		}
	}
	return "[" + strings.Join(parts, "; ") + "]"
}

func check(name string, ok bool, detail string) {
	verdict := "PASS"
	if !ok {
		verdict = "FAIL"
		failed++
	}
	report = append(report, fmt.Sprintf("| %s | %s | %s |", verdict, name, strings.ReplaceAll(detail, "|", "\\|")))
	logf("== %s %s: %s", verdict, name, detail)
}

// eventually polls cond for up to d.
func eventually(d time.Duration, cond func() bool) bool {
	for deadline := time.Now().Add(d); ; time.Sleep(50 * time.Millisecond) {
		if cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

func byRole(gs []genInfo, role string) []genInfo {
	var out []genInfo
	for _, g := range gs {
		if g.Role == role {
			out = append(out, g)
		}
	}
	return out
}

func version(bin string) string {
	out, _ := exec.Command(bin, "version").Output()
	f := strings.Fields(string(out))
	if len(f) < 2 {
		return "?"
	}
	return strings.TrimSuffix(f[1], ",")
}

func freshDir(base, name string) string {
	d := filepath.Join(base, name)
	os.RemoveAll(d)
	os.MkdirAll(d, 0o700)
	return d
}

func killAll(dir string) {
	out, _ := run(dir, *newBin, "list")
	for _, line := range strings.Split(out, "\n")[1:] {
		if f := strings.Fields(line); len(f) > 0 {
			run(dir, *newBin, "kill", f[0])
		}
	}
	eventually(10*time.Second, func() bool { return len(gens(dir)) == 0 })
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "idle" {
		time.Sleep(24 * time.Hour)
		return
	}
	flag.Parse()
	for _, p := range []*string{oldBin, newBin, zmxBin} {
		if *p != "" {
			*p, _ = filepath.Abs(*p)
		}
	}
	self, _ = os.Executable()
	os.MkdirAll(*outDir, 0o755)
	lf, err := os.Create(filepath.Join(*outDir, "genscheck.log"))
	if err != nil {
		panic(err)
	}
	logw = io.MultiWriter(lf, os.Stderr)
	vOld, vNew := version(*oldBin), version(*newBin)
	base, _ := os.MkdirTemp("", "gc")
	defer os.RemoveAll(base)

	upgrade(freshDir(base, "u"), vOld, vNew)
	concurrent(freshDir(base, "c"), vOld, vNew)
	downgrade(freshDir(base, "d"), vNew)
	killedActive(freshDir(base, "k"), vNew)
	hungActive(freshDir(base, "h"))

	head := fmt.Sprintf("## generations, %s/%s: old agmux %s, new agmux %s", runtime.GOOS, runtime.GOARCH, vOld, vNew)
	md := head + "\n\n| | check | detail |\n|---|---|---|\n" + strings.Join(report, "\n") +
		fmt.Sprintf("\n\n%d of %d passed. Generations are written pid, version, role, sessions, →successor.\n",
			len(report)-failed, len(report))
	os.WriteFile(filepath.Join(*outDir, "genscheck.md"), []byte(md), 0o644)
	fmt.Print(md)
	if failed > 0 {
		os.Exit(1)
	}
}

func upgrade(dir, vOld, vNew string) {
	newSession(dir, *oldBin, "a")
	newSession(dir, *oldBin, "b")
	gs := live(dir)
	check("first create spawns the active generation; a second create reuses it",
		len(gs) == 1 && gs[0].Role == "active" && gs[0].Version == vOld && gs[0].Sessions == 2, describe(gs))
	oldPID := 0
	if len(gs) == 1 {
		oldPID = gs[0].PID
	}

	newSession(dir, *newBin, "c")
	gs = live(dir)
	act, ret := byRole(gs, "active"), byRole(gs, "retired")
	check("a newer client spawns its version, which demotes the older generation",
		len(act) == 1 && act[0].Version == vNew && act[0].Sessions == 1 &&
			len(ret) == 1 && ret[0].PID == oldPID && ret[0].Sessions == 2 && ret[0].Successor == act[0].PID, describe(gs))

	newSession(dir, *oldBin, "d")
	gs = live(dir)
	act = byRole(gs, "active")
	check("an older client creates in the newer active generation and spawns nothing",
		len(gs) == 2 && len(act) == 1 && act[0].Version == vNew && act[0].Sessions == 2, describe(gs))

	err := newSession(dir, *newBin, "a")
	check("a name the retired generation owns still answers: create reports it exists", err != nil, fmt.Sprint(err))

	if *zmxBin != "" {
		out, _ := run(dir, *zmxBin, "list", "--short")
		names := strings.Fields(out)
		check("zmx list shows the sessions of both generations", strings.Join(names, " ") == "a b c d", strings.Join(names, " "))
		out, err = run(dir, *zmxBin, "history", "a")
		check("the retired generation serves its session to a zmx client", err == nil, strings.TrimSpace(out))
	}

	run(dir, *newBin, "kill", "a")
	gs = live(dir)
	ret = byRole(gs, "retired")
	check("the retired generation stays while it has a session", len(ret) == 1 && ret[0].Sessions == 1, describe(gs))
	run(dir, *newBin, "kill", "b")
	ok := eventually(5*time.Second, func() bool {
		for _, g := range gens(dir) {
			if g.PID == oldPID {
				return false
			}
		}
		return true
	})
	gs = live(dir)
	check("the retired generation exits with its last session", ok && len(gs) == 1 && gs[0].Role == "active", describe(gs))

	out, _ := run(dir, *newBin, "daemon")
	gs = live(dir)
	check("a second daemon of the active version exits and changes nothing",
		len(gs) == 1 && gs[0].Role == "active" && gs[0].Sessions == 2, describe(gs)+" "+strings.TrimSpace(out))
	killAll(dir)
	check("the active generation exits with its last session", len(gens(dir)) == 0, describe(gens(dir)))
}

func concurrent(dir, vOld, vNew string) {
	newSession(dir, *oldBin, "x")
	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = newSession(dir, *newBin, fmt.Sprintf("y%d", i))
		}(i)
	}
	wg.Wait()
	nerr := 0
	for _, e := range errs {
		if e != nil {
			nerr++
		}
	}
	// the losing successors exit once they see the winner active; on a slow host some are still starting here. Only
	// the control sockets show a starting generation: it writes no gen-*.json before it holds the lock.
	t := time.Now()
	var gs []genInfo
	settled := eventually(10*time.Second, func() bool { gs = live(dir); return len(byRole(gs, "starting")) == 0 })
	act, ret := byRole(gs, "active"), byRole(gs, "retired")
	check(fmt.Sprintf("%d newer clients at once: one successor wins, every create lands, the losers exit", n),
		nerr == 0 && settled && len(gs) == 2 && len(act) == 1 && act[0].Version == vNew && act[0].Sessions == n &&
			len(ret) == 1 && ret[0].Version == vOld && ret[0].Sessions == 1 && ret[0].Successor == act[0].PID,
		fmt.Sprintf("%d failed; losers gone after %v; %s", nerr, time.Since(t).Round(10*time.Millisecond), describe(gs)))
	killAll(dir)
}

func downgrade(dir, vNew string) {
	newSession(dir, *newBin, "n")
	newSession(dir, *oldBin, "o")
	gs := live(dir)
	check("an older client never demotes a newer generation",
		len(gs) == 1 && gs[0].Version == vNew && gs[0].Role == "active" && gs[0].Sessions == 2, describe(gs))
	killAll(dir)
}

func killedActive(dir, vNew string) {
	newSession(dir, *oldBin, "k1")
	gs := live(dir)
	if len(gs) != 1 {
		check("a killed active generation frees the role", false, describe(gs))
		return
	}
	p, _ := os.FindProcess(gs[0].PID)
	p.Kill()
	p.Wait()
	err := newSession(dir, *newBin, "k2")
	gs = live(dir)
	check("a killed active generation frees the role: the next create spawns a new one at once",
		err == nil && len(gs) == 1 && gs[0].Version == vNew && gs[0].Role == "active", describe(gs))
	killAll(dir)
	files, _ := filepath.Glob(filepath.Join(dir, ".agmux", "gen-*"))
	for _, f := range files {
		os.Remove(f) // the killed generation's leftovers
	}
}
