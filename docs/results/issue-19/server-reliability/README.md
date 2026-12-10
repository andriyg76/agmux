# agterm-server over zmx and over agmux: reliability

agterm-server 0.46.2-agw.pre1 runs one side's sessions at a time. On the zmx side it uses zmx 1.0.1 as shipped. On the
agmux side the server's `zmx` is `cmd/zmxshim`, with that same zmx and agmux beside it. Each side has its own state
dir. `rel.ps1` (Windows) and `rel.py` (Linux, macOS) drive the server through `agtermctl`. `summarize.py` writes
`tables.md`.

Each round runs these steps, alternating sides:

- seq: 60 times, create a session, type a marker, wait for its output, close it.
- burst: 30 parallel creates, then every session gets a marker.
- load: 30 sessions print for 60 s while `session text` reads each in turn. Afterwards every session must answer.
- restart: the server is killed and started again with the 30 sessions live. Every session must be in the tree
  and must answer.
- cleanup: close all; no process of the side may stay.

Results, 3 rounds per platform; `tables.md` has the timings and resources:

- Windows, before the fix: agmux failed 2 of 180 seq creates with `agmux: session already exists`.
  - Cause: a daemon whose last session closed exited while a create was starting a session. The session's
    socket was already published, and the client's retry to the next generation met it.
  - A quick create loop reproduced it: 3 of 400 creates failed with the old build, 0 of 400 and 0 of 1200 with
    the fix (5abb543).
- With the fix, every platform is 0 failures on both sides: no session lost over a server restart, no process
  left after close.
- On macOS the zmx sessions ran `-zsh` and the agmux ones `zsh`: agmux did not start its default shell as a
  login shell. c1d1107 fixes that.
- The macOS server needed one fix of its own (agterm-win #579): Darwin's `dispatchMain` drains the main queue
  off the main thread, so the first `session new` trapped in `MainActor.assumeIsolated`. It now runs
  `RunLoop.main`.
- Per 30 sessions, agmux has one daemon against 30. Daemon memory under load: 38 vs 255 MiB on Windows, 39 vs
  388 MiB on Linux, 43 vs 413 MiB on macOS.
- Speed is about even on Windows, where conhost dominates. On Linux, `session text` under load has a p95 of
  710 ms with agmux vs 3089 ms with zmx, and every session answers 1.4 s after a server restart vs 3.1 s.
