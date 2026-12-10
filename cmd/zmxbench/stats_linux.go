//go:build linux

package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type hostCPU struct{ total, idle float64 }

// linuxStats counts spawned processes from the kernel's proc connector, which needs root. /proc/stat's `processes`
// counts every clone, threads included, and would charge a Go client's runtime threads as processes.
type linuxStats struct {
	mu     sync.Mutex
	forks  int64
	byName map[string]int64
	lost   int
}

func newStats() (stats, error) {
	s := &linuxStats{byName: map[string]int64{}}
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_DGRAM, 11) // NETLINK_CONNECTOR
	if err != nil {
		return nil, err
	}
	_ = syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, 33, 16<<20) // SO_RCVBUFFORCE: a burst must not overrun it
	if err := syscall.Bind(fd, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK, Groups: 1, Pid: uint32(os.Getpid())}); err != nil {
		return nil, fmt.Errorf("proc connector (run as root): %w", err)
	}
	var msg bytes.Buffer
	binary.Write(&msg, binary.LittleEndian, []uint32{16 + 20 + 4})            // nlmsghdr.len
	binary.Write(&msg, binary.LittleEndian, []uint16{3, 0})                   // NLMSG_DONE, flags
	binary.Write(&msg, binary.LittleEndian, []uint32{0, uint32(os.Getpid())}) // seq, pid
	binary.Write(&msg, binary.LittleEndian, []uint32{1, 1, 0, 0})             // CN_IDX_PROC, CN_VAL_PROC, seq, ack
	binary.Write(&msg, binary.LittleEndian, []uint16{4, 0})                   // len, flags
	binary.Write(&msg, binary.LittleEndian, []uint32{1})                      // PROC_CN_MCAST_LISTEN
	if err := syscall.Sendto(fd, msg.Bytes(), 0, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return nil, fmt.Errorf("proc connector (run as root): %w", err)
	}
	go s.read(fd)
	return s, nil
}

func (s *linuxStats) read(fd int) {
	buf := make([]byte, 4096)
	for {
		n, _, err := syscall.Recvfrom(fd, buf, 0)
		if err != nil { // ENOBUFS: events were dropped
			s.mu.Lock()
			s.lost++
			s.mu.Unlock()
			continue
		}
		if n < 68 {
			continue
		}
		what := binary.LittleEndian.Uint32(buf[36:])
		switch what {
		case 1: // PROC_EVENT_FORK: a process, not a thread, has child_pid == child_tgid
			if binary.LittleEndian.Uint32(buf[60:]) == binary.LittleEndian.Uint32(buf[64:]) {
				s.mu.Lock()
				s.forks++
				s.mu.Unlock()
			}
		case 2: // PROC_EVENT_EXEC: named now, while it most likely still runs
			pid := binary.LittleEndian.Uint32(buf[52:])
			name := "?"
			if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid)); err == nil {
				name = strings.TrimSpace(string(b))
			}
			s.mu.Lock()
			s.byName[name]++
			s.mu.Unlock()
		}
	}
}

func (s *linuxStats) spawned() int64 {
	time.Sleep(50 * time.Millisecond) // let events already sent be read
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.forks
}

func (s *linuxStats) spawnedByName() map[string]int64 {
	time.Sleep(50 * time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	m := make(map[string]int64, len(s.byName))
	for k, v := range s.byName {
		m[k] = v
	}
	return m
}

func (s *linuxStats) warning() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lost > 0 {
		return fmt.Sprintf("the proc connector overran %d times, spawn counts are low", s.lost)
	}
	return ""
}

func pids() []int {
	ents, _ := os.ReadDir("/proc")
	var out []int
	for _, e := range ents {
		if pid, err := strconv.Atoi(e.Name()); err == nil {
			out = append(out, pid)
		}
	}
	return out
}

// members are the processes that carry this ZMX_DIR: the daemons and the programs under them.
func (s *linuxStats) members(dir string) []proc {
	want := []byte("ZMX_DIR=" + dir)
	var out []proc
	for _, pid := range pids() {
		env, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
		if err != nil {
			continue
		}
		found := false
		for _, kv := range bytes.Split(env, []byte{0}) {
			if bytes.Equal(kv, want) {
				found = true
				break
			}
		}
		if !found {
			continue
		}
		if p, ok := stat(pid); ok {
			out = append(out, p)
		}
	}
	return out
}

func stat(pid int) (proc, bool) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return proc{}, false
	}
	i := bytes.LastIndexByte(b, ')')
	if i < 0 {
		return proc{}, false
	}
	f := strings.Fields(string(b[i+1:]))
	if len(f) < 22 {
		return proc{}, false
	}
	p := proc{PID: pid, Commit: -1}
	p.Name, _ = readTrim(fmt.Sprintf("/proc/%d/comm", pid))
	p.Threads, _ = strconv.Atoi(f[17])
	rss, _ := strconv.ParseInt(f[21], 10, 64)
	p.Resident = rss * int64(os.Getpagesize())
	// schedstat is in ns and per thread; utime+stime are whole ticks per process, which rounds each of zmx's many
	// lightly used daemons down to zero
	tasks, _ := os.ReadDir(fmt.Sprintf("/proc/%d/task", pid))
	for _, t := range tasks {
		if v, err := readTrim(fmt.Sprintf("/proc/%d/task/%s/schedstat", pid, t.Name())); err == nil {
			ns, _ := strconv.ParseFloat(strings.Fields(v)[0], 64)
			p.CPU += ns / 1e9
		}
	}
	if fd, err := os.Open(fmt.Sprintf("/proc/%d/smaps_rollup", pid)); err == nil {
		sc := bufio.NewScanner(fd)
		for sc.Scan() {
			l := sc.Text()
			if strings.HasPrefix(l, "Private_Clean:") || strings.HasPrefix(l, "Private_Dirty:") {
				kb, _ := strconv.ParseInt(strings.Fields(l)[1], 10, 64)
				p.Private += kb << 10
			}
		}
		fd.Close()
	} else {
		p.Private = -1
	}
	fds, _ := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
	p.Handles = len(fds)
	return p, true
}

func readTrim(path string) (string, error) {
	b, err := os.ReadFile(path)
	return strings.TrimSpace(string(b)), err
}

func (s *linuxStats) killMembers(dir string) {
	for _, p := range s.members(dir) {
		_ = syscall.Kill(p.PID, syscall.SIGKILL)
	}
}

func (s *linuxStats) hostCPU() hostCPU {
	l, _ := readTrim("/proc/stat")
	f := strings.Fields(strings.SplitN(l, "\n", 2)[0])[1:]
	var h hostCPU
	for i, x := range f {
		v, _ := strconv.ParseFloat(x, 64)
		h.total += v
		if i == 3 || i == 4 { // idle, iowait
			h.idle += v
		}
	}
	return h
}

func (s *linuxStats) hostProcs() int { return len(pids()) }

func (s *linuxStats) host() string {
	model := "?"
	if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "model name") {
				model = strings.TrimSpace(strings.SplitN(l, ":", 2)[1])
				break
			}
		}
	}
	var si syscall.Sysinfo_t
	_ = syscall.Sysinfo(&si)
	return fmt.Sprintf("%d cores (%s), %.1f GiB", runtime.NumCPU(), model, float64(si.Totalram)*float64(si.Unit)/(1<<30))
}
