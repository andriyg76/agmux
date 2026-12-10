# Stage 3 (generations) and Linux/Windows parity

CI run [48575058435](https://github.com/andriyg76/zmx-win/actions/runs/48575058435) on 6e9241a: every job passed.
`report.md` is that run's report job output, unedited: test summaries, generation checks, bench tables.

- Generations (`cmd/genscheck`, builds versioned 0.1.0 and 0.2.0): 14/14 on Linux amd64 and arm64 and on all six
  Windows jobs (2022, 2025, 11-arm × powershell, cmd).
- zmx-win's own suite, against zmx-win's zmx and against agmux running as `zmx` behind `cmd/zmxshim`:
  - Linux amd64 and arm64: bats 79/79 on both sides.
  - Windows: Pester identical on both sides in five jobs. On 11-arm/powershell the reference zmx failed one ssh test
    that agmux passed ("attaches with agterm's attach line passed as one word").
- The process-name test now passes: agmux runs as `zmx.exe`.
- Named pipes (7ad27e9): an agmux daemon serving 100 sessions holds 9–11 threads on Windows, down from 206.

Earlier runs, kept for the record:

- 48571184001 (2e9c94a): Windows generation results were not uploaded. On windows-2022 the concurrency check
  failed: a losing successor was still `starting` at the snapshot. genscheck now waits for losers to exit and
  reports how long that took: 0–20 ms in the run above. On Linux arm64, the reference zmx failed 6 bats tests
  (labels, wait, kill_run_race) that passed in the next run.
- 48567037519 (35b9f00): the Linux test jobs did not run because `npm install -g` was refused.
