package main

// stats is what zmxbench reads from the OS: stats_linux.go and stats_windows.go; stats_other.go refuses.
type stats interface {
	members(dir string) []proc       // the live processes of the side whose ZMX_DIR is dir
	killMembers(dir string)          // ends what a side left behind
	spawned() int64                  // processes created since start, exactly
	spawnedByName() map[string]int64 // the same by executable name, best effort for short-lived ones
	hostCPU() hostCPU
	hostProcs() int
	host() string
	warning() string
}
