# Performance plan

What agmux changes against zmx, measured apart from the API gate (`api.yml`).
The baseline is agterm's patched zmx (andriyg76/zmx-win, branch `windows`).
The priority is the process cost on Windows: processes, threads, handles and commit charge per session.

## What runs now

`perf.yml` (weekly and by hand) runs `cmd/zmxbench` at N=50 and N=100 on ubuntu-24.04, ubuntu-24.04-arm,
windows-2025 and windows-11-arm. Its phases are start, idle, load, teardown and burst. It reports each side's
processes by role, threads, handles, memory and CPU, plus create, list and screen latency. Nothing is gated yet.

## Stages

Each stage adds a scenario to `zmxbench` (or a script beside it), runs it on both sides, and posts its tables.

1. **macOS statistics.** `zmxbench` has no process statistics on macOS (`stats_other.go`). Add `stats_darwin.go`
   (proc_pidinfo: threads, resident, CPU; `lsof -p` for descriptors) and macos-15 to `perf.yml`.
2. **Windows at agterm scale.** N=30, 100, 300 with PowerShell and cmd.exe sessions, not benchgen alone. Count every
   process a pane costs: daemon, conhost, the shell, and the `zmx attach` client if agterm-win runs one per pane.
   Report private commit next to working set, since commit counts against the system's commit limit.
3. **One slow client.** One session floods output to an attach client that reads slowly. Measure, on that session,
   input-to-echo latency (a Ctrl-C while it floods) and `screen`/`text` latency, and on the other sessions their
   output latency and `zmx list`. Today the session loop waits on a full client queue (`internal/session/session.go`,
   `send`), the cause of `session text` at 268 ms against zmx's 61 ms under agterm on macOS.
4. **Stalled client.** Stop a pane's attach client (`SIGSTOP`, or suspend the thread on Windows) for 1, 5 and 30 s
   while its session prints. zmx keeps the session; agmux drops a client after a 2 s write deadline, and agterm then
   closes the session. Record the outcome and the daemon memory the stall costs.
5. **Throughput.** Bytes per second through one session and through all N at once, and daemon CPU per MiB of output.
6. **Churn and soak.** 10 000 create/close cycles, then 100 sessions for 8 h with a slow trickle of output. Report
   memory, handle and thread counts over time; any growth is a leak.
7. **Upgrade under load.** A new generation demotes the active one while N sessions print: the time until the new
   generation creates, and the memory the retired one keeps until its last session ends.
8. **In agterm.** `docs/results/issue-19/app-reliability` (`rel_app.py`, `relapp.ps1`) against agterm and
   agterm-win, with per-cycle timestamps and `logs/agmux.log` kept, so the 10 s first-output outlier (1 macOS cycle
   in 180) can be traced.

## Budgets

These are proposals. A stage becomes a gate in `perf.yml` once its numbers hold steady across three runs.

| measure | budget |
|---|---|
| daemon private commit, Windows, per session | at most 25% of zmx's |
| processes per session, Windows | conhost + shell + nothing per session from agmux |
| daemon threads, any OS | independent of N |
| create p50 | not above zmx's |
| `zmx list` p50 under load | at most 1.5 × zmx's |
| other sessions' output latency with one slow client (stage 3) | unchanged from no slow client |
| stalled client of 30 s (stage 4) | the session survives |
| churn and soak (stage 6) | no growth after warm-up |

## Results

Each run's tables go under `docs/results/perf/<date>-<sha>/`, with the runner, N and both versions in the file.
