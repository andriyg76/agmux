# agterm app over zmx and over agmux: reliability

This test repeats the server reliability steps (`../server-reliability`) against the GUI app instead of agterm-server:

- On macOS, an agterm Debug build (agterm-win `feature/579-mac-server`, Live restore).
- On Windows, agterm-win 0.46.1 (Live restore, PowerShell sessions).

The app's `AGTERM_ZMX_PATH` points either at zmx 1.0.1 as shipped or at `cmd/zmxshim`, which has that zmx and agmux
beside it. Each side has its own state dir. Panes attach through the app, so every session has a live `zmx attach`
client reading its output. The restart step SIGTERMs the app (Windows: kills it) and starts it again.

The test is driven by `rel_app.py` on macOS and by `relapp.ps1`, `run-relapp.ps1` and `setup-app.ps1` on Windows.
`summarize.py` writes `tables.md`. Each side ran 3 rounds of 60 seq, 30 burst and 30 load sessions × 60 s.

Results:

- On macOS before 51cb337, agmux lost 27 of 90 sessions under load. zmx lost none.
  - The pane's attach client fell behind 30 panes of output. agmux dropped any client whose 1024-frame queue was
    full, which ended the pane, and agterm then closed the session.
  - zmx keeps buffering for a slow client instead, which is part of its 386 MiB under load.
- 51cb337 makes a full queue wait for the client, as a slow terminal holds back its program. A client that stops
  reading still fails its 2 s write deadline.
  - With it, macOS has 0 failures on both sides.
  - `session text` under load is slower with agmux: 268 vs 61 ms p50. The output now waits for the panes.
- On Windows, both sides lost no session, including over an app restart, and left no process.
  - With the old build, Windows never dropped a client.
  - Some burst sessions did not answer the probe in time on both sides: 8 with zmx and 5 with agmux. These are
    PowerShell sessions still starting while 30 start at once.
- Per 30 sessions, agmux runs 1 daemon against 30 for zmx.
  - Daemon memory under load: 40 vs 245 MiB on Windows, 51 vs 386 MiB on macOS.
  - On Windows, 30 parallel creates take 15 s with agmux against 27 s with zmx.
- One macOS agmux seq cycle out of 180 took 10 s to first output. The run before the fix had one too. Hold is not
  the cause: agterm sets it only for sessions with a command. The cause is not known.
