# zmx 1.0.1 vs agmux: host cost under the same load

`scripts/bench.py ZMX AGMUX N OUT` on a 4-core, 16 GiB Linux VM. Every session runs the same fork-free bash
program, idle first, then printing ~8.5 KB every 0.1 s (~85 KB/s per session); the real zmx client does list,
screen and kill on both sides, so only the daemon differs. Spawned processes come from the kernel's proc
connector (process forks, not threads).

Final numbers: [`agmux-2d/bench-100.md`](agmux-2d/bench-100.md), [`agmux-2d/bench-300.md`](agmux-2d/bench-300.md).

| N = 300 | zmx | agmux |
|---|---|---|
| processes on the host (baseline ~86) | 686 | 391 |
| daemon processes / threads | 300 / 300 | 1 / 7 (21 under load) |
| processes spawned per create | 3 (client, daemon, program) | 2 (client, program) |
| daemon PSS idle / under load | 534 / 3055 MiB | 54 / 284 MiB |
| daemon CPU under load (% of one core) | 63% | 40% |
| create command p50 / program exec p50 | 11.8 / 3.4 ms | 5.3 / 5.8 ms |
| burst of 300 creates, until all exec'd | 0.46 s | 0.79 s |
| `zmx list` p50 idle / under load | 75 / 484 ms | 91 / 660 ms |

- Memory is the clearest gap: one vt per session either way, but zmx pays a process, its heap and its
  allocator per session.
- agmux's create returns faster (no fork of a daemon) but its program execs ~2 ms later: the request goes
  through the generation's control socket. The first create also spawns the daemon (~58 ms).
- Under saturation one process is one scheduler share. Linux autogroup gives each `setsid` session its own
  group, so 300 zmx daemons hold 300 shares against their 300 programs, the agmux daemon one. At N = 300
  `zmx list` (an Info round trip to every session) is ~35% slower on agmux; screen of one session is even.

## Measurement traps met on the way

- `agmux-2c/`: the first runs. The generator forked per line, and daemon CPU came from `/proc/pid/stat` ticks,
  which round each lightly used zmx daemon down to zero while agmux's single process shows its whole cost.
  They also exposed two agmux bugs, fixed in `agmux-2d`:
  - a fresh 32 KiB buffer per pty read made most of the daemon's CPU in the garbage collector;
  - `os.File.Fd()` on the pty master switched it to blocking mode, one OS thread per session (308 threads at
    N = 300) and, with the host saturated, `zmx list` took 175 s and `kill` 294 s.
- CPU is summed over `/proc/pid/task/*/schedstat` (ns, per thread); the process's own schedstat is only its
  main thread.
- `/proc/stat`'s `processes` counts every clone, threads included; the proc connector tells them apart.
- The 1-minute loadavg carries one side's load into the other's, so each side starts below 0.3.
