### Windows 11 Pro amd64 (winx64, 2 vCPU), agmux before the race fix, rounds 1-3

| | zmx | agmux |
|---|---|---|
| **failures** |  |  |
| seq: create → output → close, 180 cycles | 0 failed | 2 failed |
| burst: 90 parallel creates | 0 failed, 0 unresponsive, 0 close failed | 0 failed, 0 unresponsive, 0 close failed |
| load: 90 sessions × 60 s output | 0 unresponsive after, 0 of 540 text reads without output | 0 unresponsive after, 0 of 570 text reads without output |
| server restart with 90 live sessions | 0 lost, 0 unresponsive | 0 lost, 0 unresponsive |
| processes left after close (seq, burst, cleanup) | 0 | 0 |
| **timing, ms (median of 3 rounds)** |  |  |
| session new p50 / max | 249 / 1117.0 | 228 / 1809.0 |
| new → marker output p50 / p95 / max | 581 / 1146 / 1667.0 | 647 / 1133 / 2230.0 |
| 30 parallel creates, all done | 9738 | 9403 |
| session text under load p50 / p95 | 251 / 480 | 274 / 506 |
| server back up / all sessions answered | 2293 / 10833 | 2574 / 12897 |
| close all / every process gone | 9901 / 10770 | 12014 / 12353 |
| **resources, 30 sessions (median)** |  |  |
| daemon processes / threads, idle | 30 / 180 | 1 / 8 |
| session processes, idle | 90 (cmd.exe 30, conhost.exe 30, zmx.exe 30) | 61 (cmd.exe 30, conhost.exe 30, zmx.exe 1) |
| daemon memory, idle / load, MiB | 242 / 255 | 17 / 38 |
| all session processes memory, idle / load, MiB | 687 / 2372 | 462 / 2171 |

### Windows 11 Pro amd64 (winx64), agmux with the race fix, rounds 4-6

| | zmx | agmux |
|---|---|---|
| **failures** |  |  |
| seq: create → output → close, 180 cycles | 0 failed | 0 failed |
| burst: 90 parallel creates | 0 failed, 0 unresponsive, 0 close failed | 0 failed, 0 unresponsive, 0 close failed |
| load: 90 sessions × 60 s output | 0 unresponsive after, 0 of 510 text reads without output | 0 unresponsive after, 0 of 540 text reads without output |
| server restart with 90 live sessions | 0 lost, 0 unresponsive | 0 lost, 0 unresponsive |
| processes left after close (seq, burst, cleanup) | 0 | 0 |
| **timing, ms (median of 3 rounds)** |  |  |
| session new p50 / max | 242 / 1095.0 | 244 / 1252.0 |
| new → marker output p50 / p95 / max | 593 / 972 / 1697.0 | 667 / 1139 / 1760.0 |
| 30 parallel creates, all done | 9880 | 9889 |
| session text under load p50 / p95 | 265 / 489 | 281 / 543 |
| server back up / all sessions answered | 2401 / 10749 | 2888 / 13225 |
| close all / every process gone | 9948 / 10891 | 12237 / 12547 |
| **resources, 30 sessions (median)** |  |  |
| daemon processes / threads, idle | 30 / 180 | 1 / 8 |
| session processes, idle | 90 (cmd.exe 30, conhost.exe 30, zmx.exe 30) | 61 (cmd.exe 30, conhost.exe 30, zmx.exe 1) |
| daemon memory, idle / load, MiB | 241 / 264 | 17 / 38 |
| all session processes memory, idle / load, MiB | 687 / 1831 | 462 / 2150 |

### Linux arm64 (docker, 2 CPU, 8 GB)

| | zmx | agmux |
|---|---|---|
| **failures** |  |  |
| seq: create → output → close, 180 cycles | 0 failed | 0 failed |
| burst: 90 parallel creates | 0 failed, 0 unresponsive, 0 close failed | 0 failed, 0 unresponsive, 0 close failed |
| load: 90 sessions × 60 s output | 0 unresponsive after, 0 of 180 text reads without output | 0 unresponsive after, 0 of 600 text reads without output |
| server restart with 90 live sessions | 0 lost, 0 unresponsive | 0 lost, 0 unresponsive |
| processes left after close (seq, burst, cleanup) | 0 | 0 |
| **timing, ms (median of 3 rounds)** |  |  |
| session new p50 / max | 25 / 30 | 16 / 77 |
| new → marker output p50 / p95 / max | 65 / 69 / 71 | 55 / 59 / 125 |
| 30 parallel creates, all done | 573 | 465 |
| session text under load p50 / p95 | 407 / 3089 | 287 / 710 |
| server back up / all sessions answered | 340 / 3112 | 320 / 1390 |
| close all / every process gone | 638 / 1255 | 414 / 414 |
| **resources, 30 sessions (median)** |  |  |
| daemon processes / threads, idle | 30 / 30 | 1 / 5 |
| session processes, idle | 60 (bash 30, zmx 30) | 31 (bash 30, zmx 1) |
| daemon memory, idle / load, MiB | 133 / 388 | 13 / 39 |
| all session processes memory, idle / load, MiB | 238 / 493 | 118 / 144 |

### macOS arm64

| | zmx | agmux |
|---|---|---|
| **failures** |  |  |
| seq: create → output → close, 180 cycles | 0 failed | 0 failed |
| burst: 90 parallel creates | 0 failed, 0 unresponsive, 0 close failed | 0 failed, 0 unresponsive, 0 close failed |
| load: 90 sessions × 60 s output | 0 unresponsive after, 0 of 3480 text reads without output | 0 unresponsive after, 0 of 3810 text reads without output |
| server restart with 90 live sessions | 0 lost, 0 unresponsive | 0 lost, 0 unresponsive |
| processes left after close (seq, burst, cleanup) | 0 | 0 |
| **timing, ms (median of 3 rounds)** |  |  |
| session new p50 / max | 45 / 62 | 34 / 109 |
| new → marker output p50 / p95 / max | 110 / 114 / 133 | 105 / 110 / 183 |
| 30 parallel creates, all done | 614 | 381 |
| session text under load p50 / p95 | 51 / 60 | 48 / 57 |
| server back up / all sessions answered | 344 / 2132 | 341 / 2146 |
| close all / every process gone | 247 / 933 | 300 / 320 |
| **resources, 30 sessions (median)** |  |  |
| daemon processes / threads, idle | 30 / 30 | 1 / 13 |
| session processes, idle | 60 (-zsh 30, zmx 30) | 31 (zmx 1, zsh 30) |
| daemon memory, idle / load, MiB | 119 / 413 | 16 / 43 |
| all session processes memory, idle / load, MiB | 219 / 493 | 115 / 148 |

