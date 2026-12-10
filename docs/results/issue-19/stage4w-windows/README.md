# Stage 4w: agmux on Windows

GitHub-hosted runners, workflow `.github/workflows/agmux-windows.yml`, run
[48559548783](https://github.com/andriyg76/zmx-win/actions/runs/48559548783) on `f7cc204`.
zmx-win is built from the `windows` branch, agmux on Linux with `zig cc` against libghostty-vt 1.0.1's windows-gnu
build (amd64 and arm64).

## zmx-win's Pester suite (`test/windows`)

The same 81 tests against zmx.exe, and against agmux daemons behind `cmd/zmxshim`. The shim has agmux create every
session, then runs zmx.exe for the rest. `pester/*.xml` holds the JUnit results; `pester/zmxshim-*.log` is the shim's
log for one configuration, with every create agmux answered. All its non-zero codes are expected: a session that
already exists, an invalid `ZMX_HOLD_UNTIL_ATTACH` under test, and a program that does not exist.

| runner | shell | zmx: failed / skipped | agmux: failed / skipped |
|---|---|---|---|
| windows-2022 | powershell | 0 / 1 | 1 / 1 |
| windows-2022 | cmd | 0 / 2 | 1 / 2 |
| windows-2025 | powershell | 0 / 0 | 1 / 0 |
| windows-2025 | cmd | 0 / 1 | 1 / 1 |
| windows-11-arm | powershell | 0 / 0 | 1 / 0 |
| windows-11-arm | cmd | 0 / 1 | 2 / 1 |

- On all six configurations: *attach from another process finds the shell an earlier attach started* asserts that
  the shell's parent process is named `zmx.exe`. agmux's daemon is `agmux.exe`. Everything else in that test passes up
  to that assertion. This is a naming difference, not a behavior difference.
- On windows-11-arm with cmd, once: *zmx behind sshd keeps the session when the ssh client is gone* timed out after
  30 s waiting for the first ssh client to attach. It passed on the other five configurations and in the previous run.

### How it got there

| run | agmux result | what it showed |
|---|---|---|
| [48552317737](https://github.com/andriyg76/zmx-win/actions/runs/48552317737) | 69/81 | **Not agmux.** No agmux daemon could start (below). The first shim ignored a failed `agmux new`, so zmx.exe created those sessions on zmx-win daemons. The shims (Go and bash) now stop when a create fails for any reason other than "exists". |
| 48554898708 | cancelled | The bench showed `fork/exec agmux.exe: Access is denied`: the runner's job refuses `CREATE_BREAKAWAY_FROM_JOB`. The daemon now starts inside the job when breakaway is refused, as zmx-win does. |
| [48556931521](https://github.com/andriyg76/zmx-win/actions/runs/48556931521) | 72–74/81 | The first real one. Failures: hold (the gate handle was closed under the hold goroutine), drive-letter cwd URI, OSC 7 cwds dropped by `filepath.IsAbs`, and the shim creating a session for `run` with no command. |
| [48559548783](https://github.com/andriyg76/zmx-win/actions/runs/48559548783) | 80/81 (79/81 once) | this page |

## Bench (`scripts/bench-windows.ps1`)

N sessions, each running `benchgen.exe`: it idles, then prints about 8.5 KB every 100 ms. zmx creates with
`attach --detached`, agmux with `agmux new`; zmx.exe lists, reads history and kills on both sides. Spawned processes
come from WMI's `Win32_ProcessStartTrace`. Each runner has 4 vCPUs and 16 GiB. Full tables are in `bench/*.md`, raw
numbers in `bench/*.json`.

N=100, windows-2025 (AMD EPYC 9V45), the daemons alone:

| | zmx | agmux |
|---|---|---|
| daemon processes / threads | 100 / 601 | 1 / 206 |
| daemon private bytes, idle / load | 5175 / 6048 MiB | 191 / 200 MiB |
| daemon working set, idle / load | 772 / 1631 MiB | 33 / 118 MiB |
| daemon CPU under load (% of a core) | 13.5% | 7.4% |

The whole side, programs and ConPTY hosts included:

| | zmx | agmux |
|---|---|---|
| processes per session | 3: zmx daemon, conhost, program | 2: conhost, program; plus one daemon |
| side processes at N=100 | 300 | 201 |
| processes spawned by 100 creates | 400: zmx 200 (client + daemon), conhost 100, program 100 | 301: agmux 101 (100 clients + daemon), conhost 100, program 100 |
| conhost per session | 7.7 MiB working set, 1.5 MiB private | the same |
| conhost CPU under load | 56.7% | 76.7% |
| create p50 / p90 | 45.1 / 46.3 ms | 15.0 / 16.3 ms (first 89.9 ms: it spawns the daemon) |
| program start p50 | 27.5 ms | 23.5 ms |
| `zmx list` under load | 40.2 ms | 42.6 ms |
| `zmx history` under load | 31.7 ms | 29.5 ms |
| kill all, until every process is gone | 585 ms | 109 ms |

- **ConPTY.** Each session has one `conhost.exe` on both sides. It is the largest CPU cost under load, because it
  renders the output stream again. agmux does not remove it; it removes the per-session daemon process.
- **Memory.** A zmx-win daemon commits about 52 MiB; agmux commits about 1.9 MiB a session. The process count drops by
  a third (3N to 2N+1).
- **Saturated host.** On windows-2022 (EPYC 7763) all four cores were saturated under load. There, zmx's daemons took
  75% of a core and agmux's 20%, and conhost got the difference: 180% vs 318%.
- **Threads.** agmux holds about two OS threads a session on Windows (206 for 100). ConPTY's anonymous pipes only
  read blocking, so each read holds a thread. Overlapped named pipes would remove that; it is not done yet.
