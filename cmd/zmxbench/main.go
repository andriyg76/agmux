// zmxbench measures the host cost of zmx daemons against agmux under the same load, with the same phases and the
// same measurements on Linux and Windows; only the process statistics are read per platform (stats_*.go).
//
//	zmxbench -zmx ZMX -agmux AGMUX -gen BENCHGEN -n N -out DIR [-idle 10s] [-load 15s] [-burst-workers 16]
//
// For each side, in a fresh ZMX_DIR, every session runs benchgen (cmd/benchgen):
//
//	start     N sequential creates: the create command's wall time, and the time until the program started
//	idle      the side's processes by role, their threads, handles, memory and CPU over a window, list and
//	          screen latency probed during it
//	load      every program prints about 8.5 KB each 100 ms; the same measurements
//	teardown  one `zmx kill` of every session, then the time until every process of the side is gone
//	burst     N creates from W parallel workers in a fresh ZMX_DIR, until every program has started
//
// zmx creates with `zmx attach --detached`, agmux with `agmux new`; the real zmx client lists, reads screens and
// kills on both sides, so only the daemon differs. ZMX may be zmx-win's zmx; AGMUX may be agmux under the name zmx.
// Writes DIR/bench-<os>-N.json and DIR/bench-<os>-N.md.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	zmxPath   = flag.String("zmx", "", "the real zmx")
	agmuxPath = flag.String("agmux", "", "agmux")
	genPath   = flag.String("gen", "", "benchgen")
	n         = flag.Int("n", 100, "sessions")
	outDir    = flag.String("out", "bench", "output directory")
	idleFor   = flag.Duration("idle", 10*time.Second, "idle window")
	loadFor   = flag.Duration("load", 15*time.Second, "load window")
	workers   = flag.Int("burst-workers", 16, "parallel creates in the burst")
)

// role is what a process of a side is, by its executable's name: both daemons are named zmx.
func role(name string) string {
	switch strings.ToLower(strings.TrimSuffix(strings.ToLower(name), ".exe")) {
	case "zmx", "agmux":
		return "daemon"
	case "conhost", "openconsole":
		return "conpty"
	case "benchgen":
		return "program"
	}
	return "other"
}

var roles = []string{"daemon", "conpty", "program", "other"}

type proc struct {
	PID      int
	Name     string
	Threads  int
	Handles  int     // fds on Linux
	CPU      float64 // seconds, user and system
	Resident int64   // bytes: RSS, or the working set
	Private  int64   // bytes resident and not shared: Private_Clean+Private_Dirty, or the private working set; -1 if unknown
	Commit   int64   // bytes of private commit (Windows' private bytes); -1 where the OS has no such figure
}

type group struct {
	Count    int     `json:"count"`
	Threads  int     `json:"threads"`
	Handles  int     `json:"handles"`
	Resident float64 `json:"resident_mib"`
	Private  float64 `json:"private_mib"`
	Commit   float64 `json:"commit_mib"`
	CPUPct   float64 `json:"cpu_pct"`
}

type dist struct {
	N   int     `json:"n"`
	P50 float64 `json:"p50_ms"`
	P95 float64 `json:"p95_ms"`
	Max float64 `json:"max_ms"`
}

func mkdist(xs []float64) dist {
	if len(xs) == 0 {
		return dist{}
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	at := func(p float64) float64 {
		k := float64(len(s)-1) * p
		lo := int(k)
		hi := min(lo+1, len(s)-1)
		return s[lo] + (s[hi]-s[lo])*(k-float64(lo))
	}
	return dist{len(s), at(0.5), at(0.95), s[len(s)-1]}
}

type window struct {
	Groups       map[string]*group `json:"groups"`
	HostProcs    int               `json:"host_procs"`
	HostBusyPct  float64           `json:"host_busy_pct"`
	SpawnedProbe float64           `json:"spawned_per_probe"`
	List         dist              `json:"list"`
	Screen       dist              `json:"screen"`
}

type sideResult struct {
	Side       string           `json:"side"`
	Create     dist             `json:"create"`
	Exec       dist             `json:"exec"`
	FirstMs    float64          `json:"first_create_ms"`
	Spawned    map[string]int64 `json:"spawned_by_creates"`
	Idle       window           `json:"idle"`
	Load       window           `json:"load"`
	KillMs     float64          `json:"kill_ms"`
	GoneMs     float64          `json:"gone_ms"`
	KillSpawn  int64            `json:"spawned_by_kill"`
	BurstMs    float64          `json:"burst_all_started_ms"`
	BurstSpawn int64            `json:"spawned_by_burst"`
	BurstProcs int              `json:"burst_procs"`
}

type side struct {
	name string
	dir  string
	env  []string
}

func newSide(name, base string) *side {
	dir := filepath.Join(base, name)
	os.RemoveAll(dir)
	must(os.MkdirAll(filepath.Join(dir, "m"), 0o700))
	env := []string{"ZMX_DIR=" + dir}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "ZMX_") && !strings.HasPrefix(kv, "SHELL=") {
			env = append(env, kv)
		}
	}
	return &side{name, dir, env}
}

func (s *side) run(exe string, args ...string) (time.Duration, error) {
	c := exec.Command(exe, args...)
	c.Env = s.env
	t0 := time.Now()
	out, err := c.CombinedOutput()
	if err != nil {
		err = fmt.Errorf("%s %s: %v: %s", filepath.Base(exe), strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return time.Since(t0), err
}

func (s *side) create(name string) (start time.Time, took time.Duration, marker string, err error) {
	marker = filepath.Join(s.dir, "m", name)
	prog := []string{*genPath, marker, filepath.Join(s.dir, "go")}
	start = time.Now()
	if s.name == "zmx" {
		took, err = s.run(*zmxPath, append([]string{"attach", "--detached", name}, prog...)...)
	} else {
		took, err = s.run(*agmuxPath, append([]string{"new", name}, prog...)...)
	}
	return start, took, marker, err
}

// started reads the Unix ns benchgen wrote when it started.
func started(marker string, wait time.Duration) (time.Time, bool) {
	for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if b, err := os.ReadFile(marker); err == nil && len(b) > 0 {
			if ns, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err == nil {
				return time.Unix(0, ns), true
			}
		}
	}
	return time.Time{}, false
}

func (s *side) snapshot(st stats) map[int]proc {
	m := map[int]proc{}
	for _, p := range st.members(s.dir) {
		m[p.PID] = p
	}
	return m
}

func groups(a, b map[int]proc, secs float64) map[string]*group {
	g := map[string]*group{}
	for _, r := range roles {
		g[r] = &group{}
	}
	for pid, p := range b {
		x := g[role(p.Name)]
		x.Count++
		x.Threads += p.Threads
		x.Handles += p.Handles
		x.Resident += float64(p.Resident) / (1 << 20)
		if p.Private >= 0 && x.Private >= 0 {
			x.Private += float64(p.Private) / (1 << 20)
		} else {
			x.Private = -1
		}
		if p.Commit >= 0 && x.Commit >= 0 {
			x.Commit += float64(p.Commit) / (1 << 20)
		} else {
			x.Commit = -1
		}
		if old, ok := a[pid]; ok && secs > 0 {
			x.CPUPct += 100 * (p.CPU - old.CPU) / secs
		}
	}
	return g
}

func (s *side) window(st stats, d time.Duration) window {
	a, h0, sp0 := s.snapshot(st), st.hostCPU(), st.spawned()
	t0 := time.Now()
	var lists, screens []float64
	for time.Since(t0) < d {
		if t, err := s.run(*zmxPath, "list"); err == nil {
			lists = append(lists, ms(t))
		}
		if t, err := s.run(*zmxPath, "screen", "s0"); err == nil {
			screens = append(screens, ms(t))
		}
		step := d / 8
		time.Sleep(step - time.Since(t0)%step)
	}
	spawned := st.spawned() - sp0
	b, h1 := s.snapshot(st), st.hostCPU()
	secs := time.Since(t0).Seconds()
	probes := 2 * len(lists)
	return window{
		Groups:       groups(a, b, secs),
		HostProcs:    st.hostProcs(),
		HostBusyPct:  busy(h0, h1),
		SpawnedProbe: float64(spawned) / math.Max(1, float64(probes)),
		List:         mkdist(lists),
		Screen:       mkdist(screens),
	}
}

func (s *side) gone(st stats, limit time.Duration) float64 {
	t0 := time.Now()
	for time.Since(t0) < limit {
		if len(st.members(s.dir)) == 0 {
			return ms(time.Since(t0))
		}
		time.Sleep(50 * time.Millisecond)
	}
	return -1
}

func runSide(st stats, name, base string) sideResult {
	s := newSide(name, base)
	names := make([]string, *n)
	for i := range names {
		names[i] = fmt.Sprintf("s%d", i)
	}
	res := sideResult{Side: name}
	var creates, execs []float64
	byName0 := st.spawnedByName()
	for _, nm := range names {
		t0, took, marker, err := s.create(nm)
		must(err)
		creates = append(creates, ms(took))
		if at, ok := started(marker, 30*time.Second); ok {
			execs = append(execs, ms(at.Sub(t0)))
		}
	}
	res.Create, res.Exec, res.FirstMs = mkdist(creates), mkdist(execs), creates[0]
	res.Spawned = diffNames(byName0, st.spawnedByName())
	time.Sleep(3 * time.Second)
	res.Idle = s.window(st, *idleFor)

	must(os.WriteFile(filepath.Join(s.dir, "go"), nil, 0o644))
	time.Sleep(3 * time.Second)
	res.Load = s.window(st, *loadFor)

	sp0 := st.spawned()
	t, err := s.run(*zmxPath, append([]string{"kill", "--force"}, names...)...)
	must(err)
	res.KillMs, res.GoneMs, res.KillSpawn = ms(t), s.gone(st, 60*time.Second), st.spawned()-sp0
	st.killMembers(s.dir)

	s = newSide(name, base)
	sp0 = st.spawned()
	t0 := time.Now()
	work := make(chan string)
	var wg sync.WaitGroup
	var markers sync.Map
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for nm := range work {
				_, _, marker, err := s.create(nm)
				must(err)
				markers.Store(nm, marker)
			}
		}()
	}
	for _, nm := range names {
		work <- nm
	}
	close(work)
	wg.Wait()
	var last time.Time
	markers.Range(func(_, v any) bool {
		if at, ok := started(v.(string), 30*time.Second); ok && at.After(last) {
			last = at
		}
		return true
	})
	res.BurstMs, res.BurstSpawn, res.BurstProcs = ms(last.Sub(t0)), st.spawned()-sp0, len(st.members(s.dir))
	_, _ = s.run(*zmxPath, append([]string{"kill", "--force"}, names...)...)
	s.gone(st, 60*time.Second)
	st.killMembers(s.dir)
	os.RemoveAll(base)
	return res
}

func diffNames(a, b map[string]int64) map[string]int64 {
	d := map[string]int64{}
	for k, v := range b {
		if x := v - a[k]; x > 0 {
			d[k] = x
		}
	}
	return d
}

// settle waits until the host is quiet, so one side's load is not charged to the other: the same rule on every OS.
func settle(st stats) {
	for end := time.Now().Add(4 * time.Minute); time.Now().Before(end); {
		h0 := st.hostCPU()
		time.Sleep(2 * time.Second)
		if busy(h0, st.hostCPU()) < 15 {
			return
		}
	}
}

func busy(a, b hostCPU) float64 {
	total := b.total - a.total
	if total <= 0 {
		return 0
	}
	return 100 * (1 - (b.idle-a.idle)/total)
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "zmxbench:", err)
		os.Exit(1)
	}
}

func version(exe string) string {
	out, _ := exec.Command(exe, "version").Output()
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return strings.Join(strings.Fields(line), " ")
}

func main() {
	flag.Parse()
	for _, p := range []*string{zmxPath, agmuxPath, genPath} {
		abs, err := filepath.Abs(*p)
		must(err)
		*p = abs
	}
	st, err := newStats()
	must(err)
	must(os.MkdirAll(*outDir, 0o755))
	base := filepath.Join(os.TempDir(), fmt.Sprintf("zb%d", os.Getpid()))
	results := map[string]sideResult{}
	for _, name := range []string{"zmx", "agmux"} {
		settle(st)
		fmt.Fprintf(os.Stderr, "== %s, N=%d\n", name, *n)
		results[name] = runSide(st, name, base)
	}
	host := st.host()
	head := fmt.Sprintf("%s/%s; %s. zmx: `%s`; agmux: `%s`.", runtime.GOOS, runtime.GOARCH, host,
		version(*zmxPath), version(*agmuxPath))
	if w := st.warning(); w != "" {
		head += " WARNING: " + w
	}
	stem := filepath.Join(*outDir, fmt.Sprintf("bench-%s-%d", runtime.GOOS, *n))
	j, _ := json.MarshalIndent(map[string]any{"os": runtime.GOOS, "arch": runtime.GOARCH, "n": *n, "host": head,
		"results": results}, "", " ")
	must(os.WriteFile(stem+".json", j, 0o644))
	md := report(head, results["zmx"], results["agmux"])
	must(os.WriteFile(stem+".md", []byte(md), 0o644))
	fmt.Print(md)
}

func report(head string, z, a sideResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s, N = %d sessions\n\n%s\n\n| metric | zmx | agmux |\n|---|---|---|\n", runtime.GOOS, *n, head)
	row := func(label, zv, av string) { fmt.Fprintf(&b, "| %s | %s | %s |\n", label, zv, av) }
	d := func(x dist, p string) string {
		if x.N == 0 {
			return "—"
		}
		v := map[string]float64{"p50": x.P50, "p95": x.P95, "max": x.Max}[p]
		return f1(v) + " ms"
	}
	row("**start**", "", "")
	for _, p := range []string{"p50", "p95", "max"} {
		row("create command "+p, d(z.Create, p), d(a.Create, p))
	}
	for _, p := range []string{"p50", "p95", "max"} {
		row("create → program started "+p, d(z.Exec, p), d(a.Exec, p))
	}
	row("first create (agmux: spawns the daemon)", f1(z.FirstMs)+" ms", f1(a.FirstMs)+" ms")
	row(fmt.Sprintf("processes spawned by %d sequential creates", *n), names(z.Spawned), names(a.Spawned))
	row(fmt.Sprintf("burst: %d creates, %d workers, until all started", *n, *workers), f1(z.BurstMs)+" ms", f1(a.BurstMs)+" ms")
	row("processes spawned by the burst", fmt.Sprint(z.BurstSpawn), fmt.Sprint(a.BurstSpawn))
	for _, ph := range []struct {
		name string
		z, a window
	}{{"idle", z.Idle, a.Idle}, {"load", z.Load, a.Load}} {
		row("**"+ph.name+"**", "", "")
		for _, r := range roles {
			zg, ag := ph.z.Groups[r], ph.a.Groups[r]
			if zg.Count == 0 && ag.Count == 0 {
				continue
			}
			row(r+" processes", fmt.Sprint(zg.Count), fmt.Sprint(ag.Count))
			row(r+" threads", fmt.Sprint(zg.Threads), fmt.Sprint(ag.Threads))
			row(r+" handles (fds)", fmt.Sprint(zg.Handles), fmt.Sprint(ag.Handles))
			row(r+" resident", mib(zg.Resident), mib(ag.Resident))
			row(r+" private resident", mib(zg.Private), mib(ag.Private))
			row(r+" private commit", mib(zg.Commit), mib(ag.Commit))
			row(r+" CPU (% of one core)", f1(zg.CPUPct)+"%", f1(ag.CPUPct)+"%")
		}
		row("processes on the host", fmt.Sprint(ph.z.HostProcs), fmt.Sprint(ph.a.HostProcs))
		row("host CPU busy (all cores)", f1(ph.z.HostBusyPct)+"%", f1(ph.a.HostBusyPct)+"%")
		row("processes spawned per list/screen probe", f1(ph.z.SpawnedProbe), f1(ph.a.SpawnedProbe))
		row("`zmx list` p50 / max", d(ph.z.List, "p50")+" / "+d(ph.z.List, "max"), d(ph.a.List, "p50")+" / "+d(ph.a.List, "max"))
		row("`zmx screen` p50 / max", d(ph.z.Screen, "p50")+" / "+d(ph.z.Screen, "max"), d(ph.a.Screen, "p50")+" / "+d(ph.a.Screen, "max"))
	}
	row("**teardown**", "", "")
	row("`zmx kill` of all", f1(z.KillMs)+" ms", f1(a.KillMs)+" ms")
	row("until every process is gone", f1(z.GoneMs)+" ms", f1(a.GoneMs)+" ms")
	row("processes spawned by the kill", fmt.Sprint(z.KillSpawn), fmt.Sprint(a.KillSpawn))
	b.WriteString("\nResident is RSS on Linux and the working set on Windows; private resident is Private_Clean+Private_Dirty " +
		"on Linux and the private working set on Windows; private commit is Windows' private bytes, which Linux does not " +
		"account per process.\n")
	return b.String()
}

func names(m map[string]int64) string {
	var total int64
	keys := make([]string, 0, len(m))
	for k, v := range m {
		total += v
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s %d", k, m[k])
	}
	return fmt.Sprintf("%d (%s)", total, strings.Join(parts, ", "))
}

func f1(v float64) string {
	if v < 0 {
		return "—"
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}

func mib(v float64) string {
	if v < 0 {
		return "—"
	}
	return f1(v) + " MiB"
}
