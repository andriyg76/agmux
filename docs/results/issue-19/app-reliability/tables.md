# agterm app over zmx and over agmux: tables

### Windows (agterm-win 0.46.1, PowerShell)

| | zmx | agmux |
|---|---|---|
| **failures** |  |  |
| seq: create → output → close, 180 cycles | 0 failed | 0 failed |
| burst: 90 parallel creates | 0 failed, 8 unresponsive, 0 close failed | 0 failed, 5 unresponsive, 0 close failed |
| load: 90 sessions × 60 s output | 0 unresponsive after, 0 of 270 text reads without output | 0 unresponsive after, 0 of 360 text reads without output |
| server restart with 90 live sessions | 0 lost, 0 unresponsive | 0 lost, 0 unresponsive |
| processes left after close (seq, burst, cleanup) | 0 | 0 |
| **timing, ms (median of 3 rounds)** |  |  |
| session new p50 / max | 487 / 2614.0 | 443 / 1186.0 |
| new → marker output p50 / p95 / max | 1840 / 2375 / 4264.0 | 1706 / 2174 / 2493.0 |
| 30 parallel creates, all done | 26935 | 14845 |
| session text under load p50 / p95 | 473 / 689 | 457 / 703 |
| server back up / all sessions answered | 4750 / 8780 | 3632 / 11682 |
| close all / every process gone | 14963 / 15789 | 18726 / 19127 |
| **resources, 30 sessions (median)** |  |  |
| daemon processes / threads, idle | 30 / 163 | 1 / 7 |
| session processes, idle | 90 (conhost.exe 30, powershell.exe 30, zmx.exe 30) | 61 (conhost.exe 30, powershell.exe 30, zmx.exe 1) |
| daemon memory, idle / load, MiB | 247 / 245 | 20 / 40 |
| all session processes memory, idle / load, MiB | 2523 / 2444 | 2322 / 2258 |

### macOS (agterm Debug, zsh)

| | zmx | agmux |
|---|---|---|
| **failures** |  |  |
| seq: create → output → close, 180 cycles | 0 failed | 0 failed |
| burst: 90 parallel creates | 0 failed, 0 unresponsive, 0 close failed | 0 failed, 0 unresponsive, 0 close failed |
| load: 90 sessions × 60 s output | 0 unresponsive after, 0 of 2970 text reads without output | 0 unresponsive after, 0 of 720 text reads without output |
| server restart with 90 live sessions | 0 lost, 0 unresponsive | 0 lost, 0 unresponsive |
| processes left after close (seq, burst, cleanup) | 0 | 0 |
| **timing, ms (median of 3 rounds)** |  |  |
| session new p50 / max | 29 / 35 | 29 / 35 |
| new → marker output p50 / p95 / max | 92 / 241 / 243 | 249 / 253 / 10142 |
| 30 parallel creates, all done | 567 | 690 |
| session text under load p50 / p95 | 61 / 67 | 268 / 546 |
| server back up / all sessions answered | 706 / 2709 | 608 / 2930 |
| close all / every process gone | 529 / 1233 | 601 / 669 |
| **resources, 30 sessions (median)** |  |  |
| daemon processes / threads, idle | 31 / 31 | 1 / 13 |
| session processes, idle | 62 (-zsh 31, zmx 31) | 32 (-zsh 31, zmx 1) |
| daemon memory, idle / load, MiB | 133 / 386 | 33 / 51 |
| all session processes memory, idle / load, MiB | 256 / 469 | 157 / 143 |

The macOS run before 51cb337, for reference:

### macOS, agmux before 51cb337

| | zmx | agmux |
|---|---|---|
| **failures** |  |  |
| seq: create → output → close, 180 cycles | 0 failed | 0 failed |
| burst: 90 parallel creates | 0 failed, 0 unresponsive, 0 close failed | 0 failed, 0 unresponsive, 0 close failed |
| load: 90 sessions × 60 s output | 0 unresponsive after, 0 of 2970 text reads without output | 27 unresponsive after, 571 of 2970 text reads without output |
| server restart with 90 live sessions | 0 lost, 0 unresponsive | 27 lost, 27 unresponsive |
| processes left after close (seq, burst, cleanup) | 0 | 1 |
| **timing, ms (median of 3 rounds)** |  |  |
| session new p50 / max | 29 / 35 | 29 / 34 |
| new → marker output p50 / p95 / max | 92 / 241 / 243 | 233 / 240 / 10728 |
| 30 parallel creates, all done | 567 | 567 |
| session text under load p50 / p95 | 61 / 67 | 57 / 77 |
| server back up / all sessions answered | 706 / 2709 | 573 / 2094 |
| close all / every process gone | 529 / 1233 | 454 / 469 |
| **resources, 30 sessions (median)** |  |  |
| daemon processes / threads, idle | 31 / 31 | 1 / 13 |
| session processes, idle | 62 (-zsh 31, zmx 31) | 32 (-zsh 31, zmx 1) |
| daemon memory, idle / load, MiB | 133 / 386 | 34 / 47 |
| all session processes memory, idle / load, MiB | 256 / 469 | 157 / 139 |

