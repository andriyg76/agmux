// slowbench checks that a slow client does not slow anyone else (docs/perf-plan.md, stages 3 and 4).
//
// Per side (zmx, agmux), in a fresh ZMX_DIR: a flood session (`yes` behind `cat`) and N quiet sessions
// running `cat`. A baseline phase measures, with every client reading as fast as it can:
//   - echo: a marker typed into a session until its echo comes back, on the quiet sessions (other) and on the
//     flood session through a second, fast client (same);
//   - screen and list: `zmx screen flood` and `zmx list` run as commands.
//
// The slow phase repeats it while one more client on the flood session reads slowly (-mode throttle: 4 KiB
// every 100 ms) or stops reading for -stall and then reads again (-mode stall). It passes when every p95 stays
// within -ratio of the baseline (or under -floor), and the flood session and the slow client both survive.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/andriyg76/agmux/internal/wire"
)

var (
	zmxPath   = flag.String("zmx", "", "the real zmx (optional)")
	agmuxPath = flag.String("agmux", "", "agmux")
	n         = flag.Int("n", 10, "quiet sessions")
	mode      = flag.String("mode", "stall", "throttle | stall")
	stall     = flag.Duration("stall", 5*time.Second, "how long the slow client stops reading (stall mode)")
	phase     = flag.Duration("phase", 8*time.Second, "length of each measuring phase")
	ratio     = flag.Float64("ratio", 1.5, "allowed p95 growth over the baseline")
	floor     = flag.Duration("floor", 20*time.Millisecond, "a p95 under this passes whatever the ratio")
	outPath   = flag.String("out", "", "markdown report (default stdout only)")
)

type side struct {
	name, exe, dir string
}

func (s *side) cmd(args ...string) *exec.Cmd {
	c := exec.Command(s.exe, args...)
	env := []string{}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "ZMX_") {
			env = append(env, kv)
		}
	}
	c.Env = append(env, "ZMX_DIR="+s.dir, "SHELL=/bin/sh")
	return c
}

func (s *side) timed(args ...string) (time.Duration, error) {
	t := time.Now()
	out, err := s.cmd(args...).CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("%s %v: %v: %s", s.name, args, err, out)
	}
	return time.Since(t), nil
}

// conn is a raw client: Init sent, output scanned by a goroutine for the marker an echo waits for.
type conn struct {
	c      net.Conn
	mu     sync.Mutex
	want   []byte
	tail   []byte // the end of the last output, for a marker split across frames
	found  chan struct{}
	closed atomic.Bool
}

func dial(s *side, sesh string) (*conn, error) {
	c, err := net.Dial("unix", filepath.Join(s.dir, sesh))
	if err != nil {
		return nil, err
	}
	if err := wire.WriteFrame(c, wire.TagInit, wire.Resize{Rows: 24, Cols: 80}.Bytes()); err != nil {
		return nil, err
	}
	return &conn{c: c, found: make(chan struct{}, 1)}, nil
}

func (k *conn) readFast() {
	r := wire.NewReader(k.c)
	for {
		f, err := r.Next()
		if err != nil {
			k.closed.Store(true)
			return
		}
		if f.Tag != wire.TagOutput {
			continue
		}
		k.mu.Lock()
		if k.want != nil {
			hay := append(k.tail, f.Payload...)
			if bytes.Contains(hay, k.want) {
				k.want = nil
				k.found <- struct{}{}
			}
		}
		t := f.Payload
		if len(t) > 64 {
			t = t[len(t)-64:]
		}
		k.tail = append(k.tail[:0], t...)
		k.mu.Unlock()
	}
}

func (k *conn) echo(marker string, limit time.Duration) (time.Duration, error) {
	k.mu.Lock()
	k.want = []byte(marker)
	select {
	case <-k.found:
	default:
	}
	k.mu.Unlock()
	t := time.Now()
	if err := wire.WriteFrame(k.c, wire.TagInput, []byte(marker+"\r")); err != nil {
		return 0, err
	}
	select {
	case <-k.found:
		return time.Since(t), nil
	case <-time.After(limit):
		k.mu.Lock()
		k.want = nil
		k.mu.Unlock()
		return limit, fmt.Errorf("no echo of %s in %v", marker, limit)
	}
}

type samples map[string][]time.Duration

func (s samples) add(k string, d time.Duration) { s[k] = append(s[k], d) }

func p(ds []time.Duration, q float64) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	c := append([]time.Duration(nil), ds...)
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	return c[min(int(q*float64(len(c))), len(c)-1)]
}

// measure runs the probes for d: echo on each quiet session and on the flood's fast client in turn, and the
// screen and list commands from their own goroutine.
func measure(s *side, quiet []*conn, same *conn, d time.Duration) (samples, []string) {
	out := samples{}
	var errs []string
	var mu sync.Mutex
	stop := time.Now().Add(d)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for time.Now().Before(stop) {
			for _, c := range [][]string{{"screen", "flood"}, {"list"}} {
				t, err := s.timed(c...)
				mu.Lock()
				if err != nil {
					errs = append(errs, err.Error())
				} else {
					out.add(c[0], t)
				}
				mu.Unlock()
			}
			time.Sleep(200 * time.Millisecond)
		}
	}()
	seq := 0
	for time.Now().Before(stop) {
		for i, c := range append(quiet, same) {
			seq++
			key := "echo other"
			if c == same {
				key = "echo same"
			}
			t, err := c.echo(fmt.Sprintf("M%d-%d-Z", i, seq), 5*time.Second)
			mu.Lock()
			if err != nil {
				errs = append(errs, key+": "+err.Error())
			}
			out.add(key, t)
			mu.Unlock()
			time.Sleep(20 * time.Millisecond)
		}
	}
	wg.Wait()
	return out, errs
}

type result struct {
	side           string
	base, slow     samples
	errs           []string
	slowAlive      bool
	floodListed    bool
	slowReadMiB    float64
	slowMode       string
	verdict        bool
	verdictReasons []string
}

func run(s *side) (r result) {
	r.side, r.slowMode = s.name, *mode
	os.RemoveAll(s.dir)
	os.MkdirAll(s.dir, 0o700)
	defer func() { _, _ = s.timed("kill", "*", "--force") }()
	if _, err := s.timed("attach", "--detached", "flood", "/bin/sh", "-c", "yes 0123456789abcdefghijklmnopqrstuvwxyz & exec cat"); err != nil {
		r.errs = append(r.errs, err.Error())
		return r
	}
	var quiet []*conn
	for i := range *n {
		name := fmt.Sprintf("q%d", i)
		if _, err := s.timed("attach", "--detached", name, "cat"); err != nil {
			r.errs = append(r.errs, err.Error())
			return r
		}
	}
	time.Sleep(500 * time.Millisecond)
	for i := range *n {
		c, err := dial(s, fmt.Sprintf("q%d", i))
		if err != nil {
			r.errs = append(r.errs, err.Error())
			return r
		}
		defer c.c.Close()
		go c.readFast()
		quiet = append(quiet, c)
	}
	same, err := dial(s, "flood")
	if err != nil {
		r.errs = append(r.errs, err.Error())
		return r
	}
	defer same.c.Close()
	go same.readFast()
	time.Sleep(300 * time.Millisecond)

	r.base, r.errs = measure(s, quiet, same, *phase)

	slow, err := dial(s, "flood")
	if err != nil {
		r.errs = append(r.errs, err.Error())
		return r
	}
	defer slow.c.Close()
	var read atomic.Int64
	slowDone := make(chan error, 1)
	go func() {
		buf := make([]byte, 4096)
		start := time.Now()
		for {
			if *mode == "stall" && time.Since(start) < *stall {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			k, err := slow.c.Read(buf)
			read.Add(int64(k))
			if err != nil {
				slowDone <- err
				return
			}
			if *mode == "throttle" {
				time.Sleep(100 * time.Millisecond)
			}
		}
	}()
	time.Sleep(300 * time.Millisecond) // the flood fills the slow client's queue before the probes start
	d := *phase
	if *mode == "stall" {
		d = max(d, *stall+2*time.Second)
	}
	var errs []string
	r.slow, errs = measure(s, quiet, same, d)
	r.errs = append(r.errs, errs...)
	select {
	case err := <-slowDone:
		r.errs = append(r.errs, "slow client: "+err.Error())
	default:
		r.slowAlive = true
	}
	r.slowReadMiB = float64(read.Load()) / (1 << 20)
	out, _ := s.cmd("list", "--short").Output()
	r.floodListed = bytes.Contains(out, []byte("flood\n"))

	r.verdict = r.slowAlive && r.floodListed
	if !r.slowAlive {
		r.verdictReasons = append(r.verdictReasons, "the slow client was dropped")
	}
	if !r.floodListed {
		r.verdictReasons = append(r.verdictReasons, "the flood session ended")
	}
	for _, k := range keys() {
		b, sl := p(r.base[k], .95), p(r.slow[k], .95)
		if sl > *floor && float64(sl) > *ratio*float64(max(b, 1)) {
			r.verdict = false
			r.verdictReasons = append(r.verdictReasons, fmt.Sprintf("%s p95 %v against %v", k, sl.Round(time.Millisecond), b.Round(time.Millisecond)))
		}
	}
	return r
}

func keys() []string { return []string{"echo other", "echo same", "screen", "list"} }

func report(rs []result) string {
	var b strings.Builder
	what := "throttled to 4 KiB / 100 ms"
	if *mode == "stall" {
		what = fmt.Sprintf("stalled for %v", *stall)
	}
	fmt.Fprintf(&b, "## Slow client: one flood-session client %s, %d quiet sessions\n\n", what, *n)
	b.WriteString("| side | probe | baseline p50 / p95 / max | with slow client p50 / p95 / max |\n|---|---|---|---|\n")
	ms := func(d time.Duration) string { return fmt.Sprintf("%.1f", float64(d.Microseconds())/1000) }
	for _, r := range rs {
		for _, k := range keys() {
			fmt.Fprintf(&b, "| %s | %s | %s / %s / %s | %s / %s / %s |\n", r.side, k,
				ms(p(r.base[k], .5)), ms(p(r.base[k], .95)), ms(p(r.base[k], 1)),
				ms(p(r.slow[k], .5)), ms(p(r.slow[k], .95)), ms(p(r.slow[k], 1)))
		}
	}
	b.WriteString("\n")
	for _, r := range rs {
		v := "PASS"
		if !r.verdict {
			v = "FAIL: " + strings.Join(r.verdictReasons, "; ")
		}
		fmt.Fprintf(&b, "- **%s**: %s. Slow client alive: %v, read %.1f MiB; flood session listed after: %v.\n",
			r.side, v, r.slowAlive, r.slowReadMiB, r.floodListed)
		for i, e := range r.errs {
			if i == 5 {
				fmt.Fprintf(&b, "  - … %d more\n", len(r.errs)-5)
				break
			}
			fmt.Fprintf(&b, "  - %s\n", e)
		}
	}
	return b.String()
}

func main() {
	flag.Parse()
	if *agmuxPath == "" {
		fmt.Fprintln(os.Stderr, "slowbench: -agmux is required")
		os.Exit(2)
	}
	base, err := os.MkdirTemp("/tmp", "slowbench-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(base)
	var sides []*side
	if *zmxPath != "" {
		sides = append(sides, &side{"zmx", *zmxPath, filepath.Join(base, "z")})
	}
	sides = append(sides, &side{"agmux", *agmuxPath, filepath.Join(base, "a")})
	var rs []result
	ok := true
	for _, s := range sides {
		if abs, err := filepath.Abs(s.exe); err == nil {
			s.exe = abs
		}
		r := run(s)
		rs = append(rs, r)
		ok = ok && (r.verdict || s.name == "zmx")
	}
	rep := report(rs)
	fmt.Print(rep)
	if *outPath != "" {
		_ = os.WriteFile(*outPath, []byte(rep), 0o644)
	}
	if !ok {
		os.Exit(1)
	}
}
