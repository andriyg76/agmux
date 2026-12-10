//go:build windows

package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

type hostCPU struct{ total, idle float64 }

// windowsStats puts zmxbench in a job of its own: every process a client spawns joins it, daemons included, since
// the job refuses breakaway and both zmx-win and agmux then start their daemon inside the caller's job. The job's
// accounting counts every process exactly; its completion port names them, best effort for short-lived ones.
type windowsStats struct {
	job    windows.Handle
	base   uint32
	mu     sync.Mutex
	byName map[string]int64
}

var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	procMemInfo      = kernel32.NewProc("K32GetProcessMemoryInfo")
	procHandleCount  = kernel32.NewProc("GetProcessHandleCount")
	procSystemTimes  = kernel32.NewProc("GetSystemTimes")
	procMemoryStatus = kernel32.NewProc("GlobalMemoryStatusEx")
)

const (
	jobBasicAccounting  = 1
	jobBasicProcessList = 3
	jobAssociatePort    = 7
	jobMsgNewProcess    = 6
)

type jobAccounting struct {
	TotalUserTime, TotalKernelTime, ThisPeriodUserTime, ThisPeriodKernelTime int64
	TotalPageFaultCount, TotalProcesses, ActiveProcesses, TotalTerminated    uint32
}

func newStats() (stats, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	port, err := windows.CreateIoCompletionPort(windows.InvalidHandle, 0, 0, 1)
	if err != nil {
		return nil, err
	}
	assoc := struct {
		Key  uintptr
		Port windows.Handle
	}{1, port}
	if _, err := windows.SetInformationJobObject(job, jobAssociatePort, uintptr(unsafe.Pointer(&assoc)),
		uint32(unsafe.Sizeof(assoc))); err != nil {
		return nil, err
	}
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		return nil, fmt.Errorf("zmxbench cannot join a job of its own: %w", err)
	}
	s := &windowsStats{job: job, byName: map[string]int64{}}
	s.base = s.accounting().TotalProcesses
	go s.read(port)
	return s, nil
}

func (s *windowsStats) read(port windows.Handle) {
	for {
		var msg uint32
		var key uintptr
		var ov *windows.Overlapped
		if err := windows.GetQueuedCompletionStatus(port, &msg, &key, &ov, windows.INFINITE); err != nil {
			continue
		}
		if msg != jobMsgNewProcess {
			continue
		}
		name := imageName(uint32(uintptr(unsafe.Pointer(ov))))
		s.mu.Lock()
		s.byName[name]++
		s.mu.Unlock()
	}
}

func imageName(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "?"
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return "?"
	}
	path := windows.UTF16ToString(buf[:n])
	name := path[strings.LastIndexAny(path, `\/`)+1:]
	return strings.TrimSuffix(strings.ToLower(name), ".exe")
}

func (s *windowsStats) accounting() jobAccounting {
	var a jobAccounting
	_ = windows.QueryInformationJobObject(s.job, jobBasicAccounting, uintptr(unsafe.Pointer(&a)),
		uint32(unsafe.Sizeof(a)), nil)
	return a
}

func (s *windowsStats) spawned() int64 { return int64(s.accounting().TotalProcesses - s.base) }

func (s *windowsStats) spawnedByName() map[string]int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := make(map[string]int64, len(s.byName))
	for k, v := range s.byName {
		m[k] = v
	}
	return m
}

func (s *windowsStats) warning() string { return "" }

type entry struct {
	ppid    uint32
	name    string
	threads int
}

func processes() map[uint32]entry {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	m := map[uint32]entry{}
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err := windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		m[pe.ProcessID] = entry{pe.ParentProcessID, windows.UTF16ToString(pe.ExeFile[:]), int(pe.Threads)}
	}
	return m
}

func (s *windowsStats) jobPIDs() map[uint32]bool {
	buf := make([]byte, 8+8*8192)
	_ = windows.QueryInformationJobObject(s.job, jobBasicProcessList, uintptr(unsafe.Pointer(&buf[0])), uint32(len(buf)), nil)
	count := *(*uint32)(unsafe.Pointer(&buf[4]))
	ids := unsafe.Slice((*uintptr)(unsafe.Pointer(&buf[8])), count)
	m := make(map[uint32]bool, count)
	self := uint32(os.Getpid())
	for _, id := range ids {
		if uint32(id) != self {
			m[uint32(id)] = true
		}
	}
	return m
}

// members are the job's processes but zmxbench, and a ConPTY host whose parent is one of them should Windows have
// started it outside the job. Only one side runs at a time, so dir is not needed to tell them apart.
func (s *windowsStats) members(dir string) []proc {
	in := s.jobPIDs()
	all := processes()
	var out []proc
	for pid, e := range all {
		if !in[pid] && !(in[e.ppid] && role(e.name) == "conpty") {
			continue
		}
		out = append(out, procInfo(pid, e))
	}
	return out
}

type memCounters struct {
	Cb, PageFaultCount                                 uint32
	PeakWorkingSetSize, WorkingSetSize                 uintptr
	QuotaPeakPagedPoolUsage, QuotaPagedPoolUsage       uintptr
	QuotaPeakNonPagedPoolUsage, QuotaNonPagedPoolUsage uintptr
	PagefileUsage, PeakPagefileUsage, PrivateUsage     uintptr
	PrivateWorkingSetSize                              uintptr // PROCESS_MEMORY_COUNTERS_EX2 only
	SharedCommitUsage                                  uint64
}

func procInfo(pid uint32, e entry) proc {
	p := proc{PID: int(pid), Name: strings.TrimSuffix(strings.ToLower(e.name), ".exe"), Threads: e.threads,
		Private: -1, Commit: -1}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, pid)
	if err != nil {
		return p
	}
	defer windows.CloseHandle(h)
	var c, ex, k, u windows.Filetime
	if windows.GetProcessTimes(h, &c, &ex, &k, &u) == nil {
		p.CPU = (ft(k) + ft(u)) / 1e7 // 100 ns units
	}
	var hc uint32
	if r, _, _ := procHandleCount.Call(uintptr(h), uintptr(unsafe.Pointer(&hc))); r != 0 {
		p.Handles = int(hc)
	}
	var m memCounters
	m.Cb = uint32(unsafe.Sizeof(m))
	if r, _, _ := procMemInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.Cb)); r != 0 {
		p.Private = int64(m.PrivateWorkingSetSize)
	} else { // before EX2: no private working set
		m = memCounters{}
		m.Cb = uint32(unsafe.Offsetof(m.PrivateWorkingSetSize))
		if r, _, _ := procMemInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.Cb)); r == 0 {
			return p
		}
	}
	p.Resident, p.Commit = int64(m.WorkingSetSize), int64(m.PrivateUsage)
	return p
}

func (s *windowsStats) killMembers(dir string) {
	for _, p := range s.members(dir) {
		if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(p.PID)); err == nil {
			windows.TerminateProcess(h, 1)
			windows.CloseHandle(h)
		}
	}
}

func ft(f windows.Filetime) float64 { return float64(int64(f.HighDateTime)<<32 | int64(f.LowDateTime)) }

func (s *windowsStats) hostCPU() hostCPU {
	var idle, kernel, user windows.Filetime
	procSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	return hostCPU{total: ft(kernel) + ft(user), idle: ft(idle)} // kernel time includes idle time
}

func (s *windowsStats) hostProcs() int { return len(processes()) }

func (s *windowsStats) host() string {
	var ms struct {
		Length, MemoryLoad                     uint32
		TotalPhys, AvailPhys, TotalPageFile    uint64
		AvailPageFile, TotalVirtual, AvailVirt uint64
		AvailExtendedVirtual                   uint64
	}
	ms.Length = uint32(unsafe.Sizeof(ms))
	procMemoryStatus.Call(uintptr(unsafe.Pointer(&ms)))
	v := windows.RtlGetVersion()
	return fmt.Sprintf("Windows %d.%d.%d, %d cores (%s), %.1f GiB", v.MajorVersion, v.MinorVersion, v.BuildNumber,
		runtime.NumCPU(), os.Getenv("PROCESSOR_IDENTIFIER"), float64(ms.TotalPhys)/(1<<30))
}
