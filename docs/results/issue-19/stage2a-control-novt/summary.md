# agmux Linux checks

- date: 2026-12-10T10:12:23Z
- host: Linux 6.18.44-fc-v1478 x86_64
- agmux: 3d5e86f (dirty), agmux 0.0.0-dev, vt none (built without -tags ghosttyvt)
- zmx: zmx 1.0.1
- result: 10/15 passed

| # | check | what | result |
|---|---|---|---|
| 01 | `zmx_list_matches` | agmux list shows the same sessions and pids as zmx list (zmx daemons) | **PASS** |
| 02 | `attach_zmx_session` | agmux attach into a zmx session: input, resize to 40x132, Ctrl-\ detach | **PASS** |
| 03 | `reattach_zmx_replay` | re-attach to a zmx session replays its screen | **PASS** |
| 04 | `agmux_create` | agmux attach creates a session through the agmux daemon | **PASS** |
| 05 | `zmx_list_sees_agmux` | zmx list shows the agmux session | **PASS** |
| 06 | `zmx_attach_into_agmux` | zmx attach into an agmux session: input and detach | **PASS** |
| 07 | `agmux_reattach_replay` | re-attach to an agmux session replays its screen (needs -tags ghosttyvt) | **FAIL** |
| 08 | `zmx_history_on_agmux` | zmx history reads an agmux session (needs -tags ghosttyvt) | **FAIL** |
| 09 | `zmx_screen_on_agmux` | zmx screen reads an agmux session's geometry and text (needs -tags ghosttyvt) | **FAIL** |
| 10 | `zmx_history_screen_on_agmux` | zmx history --screen and --vt read an agmux session (needs -tags ghosttyvt) | **FAIL** |
| 11 | `da_without_client` | a DA query with no client attached is answered by the daemon (needs -tags ghosttyvt) | **FAIL** |
| 12 | `kill_one_of_two` | agmux kill ends one session; the daemon keeps the other | **PASS** |
| 13 | `shell_exit_ends_daemon` | the last session's shell exits: session ends, daemon exits and cleans .agmux | **PASS** |
| 14 | `concurrent_create` | three concurrent creates (two of one name) start one daemon and two sessions | **PASS** |
| 15 | `missing_session` | a missing session is an error | **PASS** |

Each check's commands and output are in `NN-name.log`; what each pty showed is in `*.out`.
