# agmux against zmx, 6e9241a

# Tests

### linux/aarch64: zmx `zmx 1.0.1`, agmux `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`

| suite | zmx: passed / failed / skipped | agmux: passed / failed / skipped |
|---|---|---|
| bats (79 tests) | 79 / 0 / 0 | 79 / 0 / 0 |

Tests whose outcome differs:

none

### linux/x86_64: zmx `zmx 1.0.1`, agmux `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`

| suite | zmx: passed / failed / skipped | agmux: passed / failed / skipped |
|---|---|---|
| bats (79 tests) | 79 / 0 / 0 | 79 / 0 / 0 |

Tests whose outcome differs:

none

### windows-11-arm, cmd.exe: zmx `zmx 1.0.1`, agmux `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`

| suite | zmx: passed / failed / skipped | agmux: passed / failed / skipped |
|---|---|---|
| pester (81 tests) | 80 / 0 / 1 | 80 / 0 / 1 |

Tests whose outcome differs:

none

### windows-11-arm, powershell.exe: zmx `zmx 1.0.1`, agmux `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`

| suite | zmx: passed / failed / skipped | agmux: passed / failed / skipped |
|---|---|---|
| pester (81 tests) | 80 / 1 / 0 | 81 / 0 / 0 |

Tests whose outcome differs:

| test | zmx | agmux |
|---|---|---|
| pester: zmx behind sshd with Git Bash as DefaultShell / zmx behind sshd with Git Bash as DefaultShell.attaches with agterm's attach line passed as one word | fail | pass |

### windows-2022, cmd.exe: zmx `zmx 1.0.1`, agmux `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`

| suite | zmx: passed / failed / skipped | agmux: passed / failed / skipped |
|---|---|---|
| pester (81 tests) | 79 / 0 / 2 | 79 / 0 / 2 |

Tests whose outcome differs:

none

### windows-2022, powershell.exe: zmx `zmx 1.0.1`, agmux `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`

| suite | zmx: passed / failed / skipped | agmux: passed / failed / skipped |
|---|---|---|
| pester (81 tests) | 80 / 0 / 1 | 80 / 0 / 1 |

Tests whose outcome differs:

none

### windows-2025, cmd.exe: zmx `zmx 1.0.1`, agmux `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`

| suite | zmx: passed / failed / skipped | agmux: passed / failed / skipped |
|---|---|---|
| pester (81 tests) | 80 / 0 / 1 | 80 / 0 / 1 |

Tests whose outcome differs:

none

### windows-2025, powershell.exe: zmx `zmx 1.0.1`, agmux `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`

| suite | zmx: passed / failed / skipped | agmux: passed / failed / skipped |
|---|---|---|
| pester (81 tests) | 81 / 0 / 0 | 81 / 0 / 0 |

Tests whose outcome differs:

none

# Generations

### generations, linux/arm64: old agmux 0.1.0, new agmux 0.2.0

| | check | detail |
|---|---|---|
| PASS | first create spawns the active generation; a second create reuses it | [20518 0.1.0 active 2] |
| PASS | a newer client spawns its version, which demotes the older generation | [20518 0.1.0 retired 2 →20555; 20555 0.2.0 active 1] |
| PASS | an older client creates in the newer active generation and spawns nothing | [20518 0.1.0 retired 2 →20555; 20555 0.2.0 active 2] |
| PASS | a name the retired generation owns still answers: create reports it exists | exit status 1 |
| PASS | zmx list shows the sessions of both generations | a b c d |
| PASS | the retired generation serves its session to a zmx client |  |
| PASS | the retired generation stays while it has a session | [20518 0.1.0 retired 1 →20555; 20555 0.2.0 active 2] |
| PASS | the retired generation exits with its last session | [20555 0.2.0 active 2] |
| PASS | a second daemon of the active version exits and changes nothing | [20555 0.2.0 active 2]  |
| PASS | the active generation exits with its last session | [] |
| PASS | 8 newer clients at once: one successor wins, every create lands, the losers exit | 0 failed; losers gone after 0s; [20664 0.1.0 retired 1 →20710; 20731 0.2.0 active 8] |
| PASS | an older client never demotes a newer generation | [20893 0.2.0 active 2] |
| PASS | a killed active generation frees the role: the next create spawns a new one at once | [20977 0.2.0 active 1] |
| PASS | an active generation that does not answer the demote keeps the role; the newer create fails, bounded | 10.2s; agmux: no agmux daemon of version 0.2.0 or newer became active; see /tmp/gc569378329/h/logs/agmux.log; [21023 0.1.0 active 1] |

14 of 14 passed. Generations are written pid, version, role, sessions, →successor.

### generations, linux/amd64: old agmux 0.1.0, new agmux 0.2.0

| | check | detail |
|---|---|---|
| PASS | first create spawns the active generation; a second create reuses it | [20215 0.1.0 active 2] |
| PASS | a newer client spawns its version, which demotes the older generation | [20215 0.1.0 retired 2 →20252; 20252 0.2.0 active 1] |
| PASS | an older client creates in the newer active generation and spawns nothing | [20215 0.1.0 retired 2 →20252; 20252 0.2.0 active 2] |
| PASS | a name the retired generation owns still answers: create reports it exists | exit status 1 |
| PASS | zmx list shows the sessions of both generations | a b c d |
| PASS | the retired generation serves its session to a zmx client |  |
| PASS | the retired generation stays while it has a session | [20215 0.1.0 retired 1 →20252; 20252 0.2.0 active 2] |
| PASS | the retired generation exits with its last session | [20252 0.2.0 active 2] |
| PASS | a second daemon of the active version exits and changes nothing | [20252 0.2.0 active 2]  |
| PASS | the active generation exits with its last session | [] |
| PASS | 8 newer clients at once: one successor wins, every create lands, the losers exit | 0 failed; losers gone after 0s; [20359 0.1.0 retired 1 →20399; 20397 0.2.0 active 8] |
| PASS | an older client never demotes a newer generation | [20598 0.2.0 active 2] |
| PASS | a killed active generation frees the role: the next create spawns a new one at once | [20682 0.2.0 active 1] |
| PASS | an active generation that does not answer the demote keeps the role; the newer create fails, bounded | 10.2s; agmux: no agmux daemon of version 0.2.0 or newer became active; see /tmp/gc2621259106/h/logs/agmux.log; [20727 0.1.0 active 1] |

14 of 14 passed. Generations are written pid, version, role, sessions, →successor.

### generations, windows/arm64: old agmux 0.1.0, new agmux 0.2.0

| | check | detail |
|---|---|---|
| PASS | first create spawns the active generation; a second create reuses it | [3360 0.1.0 active 2] |
| PASS | a newer client spawns its version, which demotes the older generation | [3360 0.1.0 retired 2 →5884; 5884 0.2.0 active 1] |
| PASS | an older client creates in the newer active generation and spawns nothing | [3360 0.1.0 retired 2 →5884; 5884 0.2.0 active 2] |
| PASS | a name the retired generation owns still answers: create reports it exists | exit status 1 |
| PASS | zmx list shows the sessions of both generations | a b c d |
| PASS | the retired generation serves its session to a zmx client |  |
| PASS | the retired generation stays while it has a session | [3360 0.1.0 retired 1 →5884; 5884 0.2.0 active 2] |
| PASS | the retired generation exits with its last session | [5884 0.2.0 active 2] |
| PASS | a second daemon of the active version exits and changes nothing | [5884 0.2.0 active 2]  |
| PASS | the active generation exits with its last session | [] |
| PASS | 8 newer clients at once: one successor wins, every create lands, the losers exit | 0 failed; losers gone after 10ms; [4080 0.1.0 retired 1 →4268; 6588 0.2.0 active 8] |
| PASS | an older client never demotes a newer generation | [7808 0.2.0 active 2] |
| PASS | a killed active generation frees the role: the next create spawns a new one at once | [1420 0.2.0 active 1] |
| PASS | an active generation that does not answer the demote keeps the role; the newer create fails, bounded | 10.2s; agmux: no agmux daemon of version 0.2.0 or newer became active; see C:\Users\RUNNER~1\AppData\Local\Temp\gc1014696356\h\logs\agmux.log; [4624 0.1.0 active 1] |

14 of 14 passed. Generations are written pid, version, role, sessions, →successor.

### generations, windows/arm64: old agmux 0.1.0, new agmux 0.2.0

| | check | detail |
|---|---|---|
| PASS | first create spawns the active generation; a second create reuses it | [8976 0.1.0 active 2] |
| PASS | a newer client spawns its version, which demotes the older generation | [5484 0.2.0 active 1; 8976 0.1.0 retired 2 →5484] |
| PASS | an older client creates in the newer active generation and spawns nothing | [5484 0.2.0 active 2; 8976 0.1.0 retired 2 →5484] |
| PASS | a name the retired generation owns still answers: create reports it exists | exit status 1 |
| PASS | zmx list shows the sessions of both generations | a b c d |
| PASS | the retired generation serves its session to a zmx client |  |
| PASS | the retired generation stays while it has a session | [5484 0.2.0 active 2; 8976 0.1.0 retired 1 →5484] |
| PASS | the retired generation exits with its last session | [5484 0.2.0 active 2] |
| PASS | a second daemon of the active version exits and changes nothing | [5484 0.2.0 active 2]  |
| PASS | the active generation exits with its last session | [] |
| PASS | 8 newer clients at once: one successor wins, every create lands, the losers exit | 0 failed; losers gone after 10ms; [3208 0.2.0 active 8; 10156 0.1.0 retired 1 →4632] |
| PASS | an older client never demotes a newer generation | [10212 0.2.0 active 2] |
| PASS | a killed active generation frees the role: the next create spawns a new one at once | [5340 0.2.0 active 1] |
| PASS | an active generation that does not answer the demote keeps the role; the newer create fails, bounded | 10.2s; agmux: no agmux daemon of version 0.2.0 or newer became active; see C:\Users\RUNNER~1\AppData\Local\Temp\gc293039303\h\logs\agmux.log; [10476 0.1.0 active 1] |

14 of 14 passed. Generations are written pid, version, role, sessions, →successor.

### generations, windows/amd64: old agmux 0.1.0, new agmux 0.2.0

| | check | detail |
|---|---|---|
| PASS | first create spawns the active generation; a second create reuses it | [4496 0.1.0 active 2] |
| PASS | a newer client spawns its version, which demotes the older generation | [4496 0.1.0 retired 2 →5988; 5988 0.2.0 active 1] |
| PASS | an older client creates in the newer active generation and spawns nothing | [4496 0.1.0 retired 2 →5988; 5988 0.2.0 active 2] |
| PASS | a name the retired generation owns still answers: create reports it exists | exit status 1 |
| PASS | zmx list shows the sessions of both generations | a b c d |
| PASS | the retired generation serves its session to a zmx client |  |
| PASS | the retired generation stays while it has a session | [4496 0.1.0 retired 1 →5988; 5988 0.2.0 active 2] |
| PASS | the retired generation exits with its last session | [5988 0.2.0 active 2] |
| PASS | a second daemon of the active version exits and changes nothing | [5988 0.2.0 active 2]  |
| PASS | the active generation exits with its last session | [] |
| PASS | 8 newer clients at once: one successor wins, every create lands, the losers exit | 0 failed; losers gone after 10ms; [1116 0.1.0 retired 1 →5412; 3724 0.2.0 active 8] |
| PASS | an older client never demotes a newer generation | [7396 0.2.0 active 2] |
| PASS | a killed active generation frees the role: the next create spawns a new one at once | [5236 0.2.0 active 1] |
| PASS | an active generation that does not answer the demote keeps the role; the newer create fails, bounded | 10.2s; agmux: no agmux daemon of version 0.2.0 or newer became active; see C:\Users\RUNNER~1\AppData\Local\Temp\gc2797333015\h\logs\agmux.log; [1320 0.1.0 active 1] |

14 of 14 passed. Generations are written pid, version, role, sessions, →successor.

### generations, windows/amd64: old agmux 0.1.0, new agmux 0.2.0

| | check | detail |
|---|---|---|
| PASS | first create spawns the active generation; a second create reuses it | [6312 0.1.0 active 2] |
| PASS | a newer client spawns its version, which demotes the older generation | [6312 0.1.0 retired 2 →6716; 6716 0.2.0 active 1] |
| PASS | an older client creates in the newer active generation and spawns nothing | [6312 0.1.0 retired 2 →6716; 6716 0.2.0 active 2] |
| PASS | a name the retired generation owns still answers: create reports it exists | exit status 1 |
| PASS | zmx list shows the sessions of both generations | a b c d |
| PASS | the retired generation serves its session to a zmx client |  |
| PASS | the retired generation stays while it has a session | [6312 0.1.0 retired 1 →6716; 6716 0.2.0 active 2] |
| PASS | the retired generation exits with its last session | [6716 0.2.0 active 2] |
| PASS | a second daemon of the active version exits and changes nothing | [6716 0.2.0 active 2]  |
| PASS | the active generation exits with its last session | [] |
| PASS | 8 newer clients at once: one successor wins, every create lands, the losers exit | 0 failed; losers gone after 10ms; [2132 0.1.0 retired 1 →6248; 7364 0.2.0 active 8] |
| PASS | an older client never demotes a newer generation | [6940 0.2.0 active 2] |
| PASS | a killed active generation frees the role: the next create spawns a new one at once | [6980 0.2.0 active 1] |
| PASS | an active generation that does not answer the demote keeps the role; the newer create fails, bounded | 10.2s; agmux: no agmux daemon of version 0.2.0 or newer became active; see C:\Users\RUNNER~1\AppData\Local\Temp\gc1639786032\h\logs\agmux.log; [6536 0.1.0 active 1] |

14 of 14 passed. Generations are written pid, version, role, sessions, →successor.

### generations, windows/amd64: old agmux 0.1.0, new agmux 0.2.0

| | check | detail |
|---|---|---|
| PASS | first create spawns the active generation; a second create reuses it | [3740 0.1.0 active 2] |
| PASS | a newer client spawns its version, which demotes the older generation | [3740 0.1.0 retired 2 →7232; 7232 0.2.0 active 1] |
| PASS | an older client creates in the newer active generation and spawns nothing | [3740 0.1.0 retired 2 →7232; 7232 0.2.0 active 2] |
| PASS | a name the retired generation owns still answers: create reports it exists | exit status 1 |
| PASS | zmx list shows the sessions of both generations | a b c d |
| PASS | the retired generation serves its session to a zmx client |  |
| PASS | the retired generation stays while it has a session | [3740 0.1.0 retired 1 →7232; 7232 0.2.0 active 2] |
| PASS | the retired generation exits with its last session | [7232 0.2.0 active 2] |
| PASS | a second daemon of the active version exits and changes nothing | [7232 0.2.0 active 2]  |
| PASS | the active generation exits with its last session | [] |
| PASS | 8 newer clients at once: one successor wins, every create lands, the losers exit | 0 failed; losers gone after 20ms; [5012 0.2.0 active 8; 8136 0.1.0 retired 1 →7888] |
| PASS | an older client never demotes a newer generation | [8704 0.2.0 active 2] |
| PASS | a killed active generation frees the role: the next create spawns a new one at once | [4140 0.2.0 active 1] |
| PASS | an active generation that does not answer the demote keeps the role; the newer create fails, bounded | 10.2s; agmux: no agmux daemon of version 0.2.0 or newer became active; see C:\Users\RUNNER~1\AppData\Local\Temp\gc1649690945\h\logs\agmux.log; [2948 0.1.0 active 1] |

14 of 14 passed. Generations are written pid, version, role, sessions, →successor.

### generations, windows/amd64: old agmux 0.1.0, new agmux 0.2.0

| | check | detail |
|---|---|---|
| PASS | first create spawns the active generation; a second create reuses it | [5532 0.1.0 active 2] |
| PASS | a newer client spawns its version, which demotes the older generation | [4720 0.2.0 active 1; 5532 0.1.0 retired 2 →4720] |
| PASS | an older client creates in the newer active generation and spawns nothing | [4720 0.2.0 active 2; 5532 0.1.0 retired 2 →4720] |
| PASS | a name the retired generation owns still answers: create reports it exists | exit status 1 |
| PASS | zmx list shows the sessions of both generations | a b c d |
| PASS | the retired generation serves its session to a zmx client |  |
| PASS | the retired generation stays while it has a session | [4720 0.2.0 active 2; 5532 0.1.0 retired 1 →4720] |
| PASS | the retired generation exits with its last session | [4720 0.2.0 active 2] |
| PASS | a second daemon of the active version exits and changes nothing | [4720 0.2.0 active 2]  |
| PASS | the active generation exits with its last session | [] |
| PASS | 8 newer clients at once: one successor wins, every create lands, the losers exit | 0 failed; losers gone after 10ms; [3448 0.1.0 retired 1 →1716; 4636 0.2.0 active 8] |
| PASS | an older client never demotes a newer generation | [9296 0.2.0 active 2] |
| PASS | a killed active generation frees the role: the next create spawns a new one at once | [3032 0.2.0 active 1] |
| PASS | an active generation that does not answer the demote keeps the role; the newer create fails, bounded | 10.2s; agmux: no agmux daemon of version 0.2.0 or newer became active; see C:\Users\RUNNER~1\AppData\Local\Temp\gc2871809465\h\logs\agmux.log; [7540 0.1.0 active 1] |

14 of 14 passed. Generations are written pid, version, role, sessions, →successor.

# Bench

### ubuntu-24.04-100


linux/amd64; 4 cores (AMD EPYC 7763 64-Core Processor), 15.6 GiB. zmx: `zmx 1.0.1`; agmux: `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`.

| metric | zmx | agmux |
|---|---|---|
| **start** |  |  |
| create command p50 | 11.6 ms | 4.2 ms |
| create command p95 | 12.2 ms | 5.5 ms |
| create command max | 12.8 ms | 56.3 ms |
| create → program started p50 | 3.0 ms | 4.5 ms |
| create → program started p95 | 3.8 ms | 5.8 ms |
| create → program started max | 5.9 ms | 56.5 ms |
| first create (agmux: spawns the daemon) | 12.1 ms | 56.3 ms |
| processes spawned by 100 sequential creates | 200 (benchgen 100, zmx 100) | 201 (agmux 101, benchgen 100) |
| burst: 100 creates, 16 workers, until all started | 172.3 ms | 242.5 ms |
| processes spawned by the burst | 300 | 211 |
| **idle** |  |  |
| daemon processes | 100 | 1 |
| daemon threads | 100 | 7 |
| daemon handles (fds) | 900 | 409 |
| daemon resident | 418.0 MiB | 21.7 MiB |
| daemon private resident | 212.8 MiB | 20.6 MiB |
| daemon private commit | — | — |
| daemon CPU (% of one core) | 1.1% | 3.7% |
| program processes | 100 | 100 |
| program threads | 528 | 511 |
| program handles (fds) | 600 | 700 |
| program resident | 205.8 MiB | 205.0 MiB |
| program private resident | 64.4 MiB | 63.9 MiB |
| program private commit | — | — |
| program CPU (% of one core) | 6.4% | 6.4% |
| processes on the host | 370 | 263 |
| host CPU busy (all cores) | 3.0% | 2.7% |
| processes spawned per list/screen probe | 2.3 | 1.0 |
| `zmx list` p50 / max | 19.7 ms / 27.4 ms | 30.0 ms / 33.8 ms |
| `zmx screen` p50 / max | 1.5 ms / 2.5 ms | 1.6 ms / 2.5 ms |
| **load** |  |  |
| daemon processes | 100 | 1 |
| daemon threads | 100 | 9 |
| daemon handles (fds) | 900 | 409 |
| daemon resident | 1298.3 MiB | 97.9 MiB |
| daemon private resident | 1052.5 MiB | 96.8 MiB |
| daemon private commit | — | — |
| daemon CPU (% of one core) | 22.1% | 25.5% |
| program processes | 100 | 100 |
| program threads | 611 | 603 |
| program handles (fds) | 600 | 700 |
| program resident | 625.1 MiB | 628.6 MiB |
| program private resident | 494.6 MiB | 497.6 MiB |
| program private commit | — | — |
| program CPU (% of one core) | 35.8% | 32.2% |
| processes on the host | 361 | 263 |
| host CPU busy (all cores) | 20.3% | 18.8% |
| processes spawned per list/screen probe | 1.3 | 1.1 |
| `zmx list` p50 / max | 23.2 ms / 24.6 ms | 34.2 ms / 35.5 ms |
| `zmx screen` p50 / max | 1.6 ms / 1.9 ms | 1.7 ms / 2.0 ms |
| **teardown** |  |  |
| `zmx kill` of all | 253.1 ms | 164.1 ms |
| until every process is gone | 531.0 ms | 1.4 ms |
| processes spawned by the kill | 3 | 1 |

Resident is RSS on Linux and the working set on Windows; private resident is Private_Clean+Private_Dirty on Linux and the private working set on Windows; private commit is Windows' private bytes, which Linux does not account per process.

### ubuntu-24.04-50


linux/amd64; 4 cores (AMD EPYC 9V45 96-Core Processor), 15.6 GiB. zmx: `zmx 1.0.1`; agmux: `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`.

| metric | zmx | agmux |
|---|---|---|
| **start** |  |  |
| create command p50 | 11.1 ms | 2.7 ms |
| create command p95 | 11.2 ms | 4.2 ms |
| create command max | 11.7 ms | 54.3 ms |
| create → program started p50 | 2.0 ms | 2.9 ms |
| create → program started p95 | 2.2 ms | 4.2 ms |
| create → program started max | 2.9 ms | 54.5 ms |
| first create (agmux: spawns the daemon) | 11.7 ms | 54.3 ms |
| processes spawned by 50 sequential creates | 100 (benchgen 50, zmx 50) | 101 (agmux 51, benchgen 50) |
| burst: 50 creates, 16 workers, until all started | 65.4 ms | 89.7 ms |
| processes spawned by the burst | 150 | 109 |
| **idle** |  |  |
| daemon processes | 50 | 1 |
| daemon threads | 50 | 9 |
| daemon handles (fds) | 450 | 209 |
| daemon resident | 219.6 MiB | 15.0 MiB |
| daemon private resident | 106.3 MiB | 13.7 MiB |
| daemon private commit | — | — |
| daemon CPU (% of one core) | 0.3% | 1.0% |
| program processes | 50 | 50 |
| program threads | 255 | 253 |
| program handles (fds) | 300 | 350 |
| program resident | 102.5 MiB | 102.2 MiB |
| program private resident | 31.5 MiB | 31.4 MiB |
| program private commit | — | — |
| program CPU (% of one core) | 1.8% | 1.9% |
| processes on the host | 261 | 212 |
| host CPU busy (all cores) | 0.7% | 0.9% |
| processes spawned per list/screen probe | 1.0 | 1.0 |
| `zmx list` p50 / max | 6.8 ms / 9.6 ms | 9.0 ms / 11.9 ms |
| `zmx screen` p50 / max | 1.1 ms / 1.1 ms | 1.1 ms / 1.2 ms |
| **load** |  |  |
| daemon processes | 50 | 1 |
| daemon threads | 50 | 9 |
| daemon handles (fds) | 450 | 209 |
| daemon resident | 653.9 MiB | 53.8 MiB |
| daemon private resident | 526.1 MiB | 52.6 MiB |
| daemon private commit | — | — |
| daemon CPU (% of one core) | 6.8% | 7.6% |
| program processes | 50 | 50 |
| program threads | 301 | 301 |
| program handles (fds) | 300 | 350 |
| program resident | 312.2 MiB | 312.1 MiB |
| program private resident | 245.6 MiB | 246.3 MiB |
| program private commit | — | — |
| program CPU (% of one core) | 10.3% | 8.7% |
| processes on the host | 261 | 212 |
| host CPU busy (all cores) | 5.7% | 5.5% |
| processes spawned per list/screen probe | 1.0 | 1.0 |
| `zmx list` p50 / max | 6.6 ms / 7.8 ms | 9.4 ms / 9.8 ms |
| `zmx screen` p50 / max | 1.1 ms / 1.5 ms | 1.2 ms / 1.4 ms |
| **teardown** |  |  |
| `zmx kill` of all | 92.3 ms | 56.3 ms |
| until every process is gone | 519.5 ms | 1.2 ms |
| processes spawned by the kill | 1 | 1 |

Resident is RSS on Linux and the working set on Windows; private resident is Private_Clean+Private_Dirty on Linux and the private working set on Windows; private commit is Windows' private bytes, which Linux does not account per process.

### windows-2022-100


windows/amd64; Windows 10.0.20348, 4 cores (AMD64 Family 25 Model 1 Stepping 1, AuthenticAMD), 16.0 GiB. zmx: `zmx 1.0.1`; agmux: `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`.

| metric | zmx | agmux |
|---|---|---|
| **start** |  |  |
| create command p50 | 46.1 ms | 19.5 ms |
| create command p95 | 47.9 ms | 22.5 ms |
| create command max | 49.5 ms | 79.5 ms |
| create → program started p50 | 32.5 ms | 28.2 ms |
| create → program started p95 | 37.0 ms | 31.5 ms |
| create → program started max | 77.6 ms | 90.8 ms |
| first create (agmux: spawns the daemon) | 48.9 ms | 79.5 ms |
| processes spawned by 100 sequential creates | 400 (benchgen 100, conhost 100, zmx 200) | 301 (agmux 101, benchgen 100, conhost 100) |
| burst: 100 creates, 16 workers, until all started | 1317.1 ms | 1307.2 ms |
| processes spawned by the burst | 400 | 312 |
| **idle** |  |  |
| daemon processes | 100 | 1 |
| daemon threads | 600 | 10 |
| daemon handles (fds) | 8803 | 1746 |
| daemon resident | 671.3 MiB | 31.9 MiB |
| daemon private resident | 0.0 MiB | 0.0 MiB |
| daemon private commit | 5171.9 MiB | 187.7 MiB |
| daemon CPU (% of one core) | 3.6% | 7.5% |
| conpty processes | 100 | 100 |
| conpty threads | 700 | 700 |
| conpty handles (fds) | 10600 | 10600 |
| conpty resident | 604.4 MiB | 605.1 MiB |
| conpty private resident | 0.0 MiB | 0.0 MiB |
| conpty private commit | 144.8 MiB | 144.3 MiB |
| conpty CPU (% of one core) | 0.0% | 0.0% |
| program processes | 100 | 100 |
| program threads | 605 | 601 |
| program handles (fds) | 8318 | 8306 |
| program resident | 442.5 MiB | 441.9 MiB |
| program private resident | 0.0 MiB | 0.0 MiB |
| program private commit | 1208.9 MiB | 1208.6 MiB |
| program CPU (% of one core) | 11.1% | 11.4% |
| processes on the host | 424 | 325 |
| host CPU busy (all cores) | 7.1% | 7.6% |
| processes spawned per list/screen probe | 1.0 | 1.0 |
| `zmx list` p50 / max | 73.9 ms / 293.6 ms | 91.2 ms / 96.2 ms |
| `zmx screen` p50 / max | 11.7 ms / 14.1 ms | 11.5 ms / 12.7 ms |
| **load** |  |  |
| daemon processes | 100 | 1 |
| daemon threads | 400 | 9 |
| daemon handles (fds) | 9003 | 1758 |
| daemon resident | 691.7 MiB | 108.2 MiB |
| daemon private resident | 0.0 MiB | 0.0 MiB |
| daemon private commit | 5164.0 MiB | 189.0 MiB |
| daemon CPU (% of one core) | 7.0% | 2.9% |
| conpty processes | 100 | 100 |
| conpty threads | 500 | 500 |
| conpty handles (fds) | 10600 | 10600 |
| conpty resident | 617.6 MiB | 619.3 MiB |
| conpty private resident | 0.0 MiB | 0.0 MiB |
| conpty private commit | 140.7 MiB | 140.8 MiB |
| conpty CPU (% of one core) | 16.7% | 12.7% |
| program processes | 100 | 100 |
| program threads | 502 | 605 |
| program handles (fds) | 8318 | 8930 |
| program resident | 701.2 MiB | 839.1 MiB |
| program private resident | 0.0 MiB | 0.0 MiB |
| program private commit | 1478.0 MiB | 1570.1 MiB |
| program CPU (% of one core) | 9.8% | 13.0% |
| processes on the host | 424 | 325 |
| host CPU busy (all cores) | 11.0% | 9.5% |
| processes spawned per list/screen probe | 1.0 | 1.0 |
| `zmx list` p50 / max | 71.0 ms / 968.2 ms | 94.8 ms / 770.7 ms |
| `zmx screen` p50 / max | 10.4 ms / 13.3 ms | 11.8 ms / 14.5 ms |
| **teardown** |  |  |
| `zmx kill` of all | 256.1 ms | 573.0 ms |
| until every process is gone | 577.9 ms | 54.7 ms |
| processes spawned by the kill | 1 | 1 |

Resident is RSS on Linux and the working set on Windows; private resident is Private_Clean+Private_Dirty on Linux and the private working set on Windows; private commit is Windows' private bytes, which Linux does not account per process.

### windows-2022-50


windows/amd64; Windows 10.0.20348, 4 cores (AMD64 Family 25 Model 17 Stepping 1, AuthenticAMD), 16.0 GiB. zmx: `zmx 1.0.1`; agmux: `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`.

| metric | zmx | agmux |
|---|---|---|
| **start** |  |  |
| create command p50 | 30.6 ms | 13.0 ms |
| create command p95 | 31.3 ms | 15.3 ms |
| create command max | 42.7 ms | 69.5 ms |
| create → program started p50 | 23.9 ms | 19.9 ms |
| create → program started p95 | 24.8 ms | 22.1 ms |
| create → program started max | 43.3 ms | 75.9 ms |
| first create (agmux: spawns the daemon) | 42.7 ms | 69.5 ms |
| processes spawned by 50 sequential creates | 200 (benchgen 50, conhost 50, zmx 100) | 151 (agmux 51, benchgen 50, conhost 50) |
| burst: 50 creates, 16 workers, until all started | 482.1 ms | 446.6 ms |
| processes spawned by the burst | 200 | 157 |
| **idle** |  |  |
| daemon processes | 50 | 1 |
| daemon threads | 300 | 10 |
| daemon handles (fds) | 4403 | 946 |
| daemon resident | 336.0 MiB | 21.2 MiB |
| daemon private resident | 0.0 MiB | 0.0 MiB |
| daemon private commit | 2585.7 MiB | 101.4 MiB |
| daemon CPU (% of one core) | 0.9% | 2.3% |
| conpty processes | 50 | 50 |
| conpty threads | 350 | 350 |
| conpty handles (fds) | 5300 | 5300 |
| conpty resident | 303.2 MiB | 303.1 MiB |
| conpty private resident | 0.0 MiB | 0.0 MiB |
| conpty private commit | 72.9 MiB | 72.8 MiB |
| conpty CPU (% of one core) | 0.0% | 0.0% |
| program processes | 50 | 50 |
| program threads | 300 | 301 |
| program handles (fds) | 4156 | 4150 |
| program resident | 220.6 MiB | 221.0 MiB |
| program private resident | 0.0 MiB | 0.0 MiB |
| program private commit | 603.3 MiB | 604.5 MiB |
| program CPU (% of one core) | 4.2% | 3.3% |
| processes on the host | 282 | 232 |
| host CPU busy (all cores) | 2.6% | 2.6% |
| processes spawned per list/screen probe | 1.0 | 1.0 |
| `zmx list` p50 / max | 27.9 ms / 105.8 ms | 30.7 ms / 32.7 ms |
| `zmx screen` p50 / max | 7.3 ms / 8.1 ms | 7.5 ms / 8.4 ms |
| **load** |  |  |
| daemon processes | 50 | 1 |
| daemon threads | 200 | 8 |
| daemon handles (fds) | 4503 | 946 |
| daemon resident | 422.9 MiB | 59.4 MiB |
| daemon private resident | 0.0 MiB | 0.0 MiB |
| daemon private commit | 2658.8 MiB | 101.8 MiB |
| daemon CPU (% of one core) | 0.8% | 0.9% |
| conpty processes | 50 | 50 |
| conpty threads | 250 | 250 |
| conpty handles (fds) | 5300 | 5300 |
| conpty resident | 310.8 MiB | 310.9 MiB |
| conpty private resident | 0.0 MiB | 0.0 MiB |
| conpty private commit | 72.2 MiB | 71.8 MiB |
| conpty CPU (% of one core) | 0.5% | 0.5% |
| program processes | 50 | 50 |
| program threads | 319 | 319 |
| program handles (fds) | 4570 | 4564 |
| program resident | 449.0 MiB | 451.7 MiB |
| program private resident | 0.0 MiB | 0.0 MiB |
| program private commit | 806.0 MiB | 807.7 MiB |
| program CPU (% of one core) | 5.0% | 3.6% |
| processes on the host | 281 | 231 |
| host CPU busy (all cores) | 2.6% | 2.1% |
| processes spawned per list/screen probe | 1.0 | 1.0 |
| `zmx list` p50 / max | 28.7 ms / 38.5 ms | 30.5 ms / 40.4 ms |
| `zmx screen` p50 / max | 7.7 ms / 8.0 ms | 7.7 ms / 7.9 ms |
| **teardown** |  |  |
| `zmx kill` of all | 102.8 ms | 208.1 ms |
| until every process is gone | 534.9 ms | 54.1 ms |
| processes spawned by the kill | 1 | 1 |

Resident is RSS on Linux and the working set on Windows; private resident is Private_Clean+Private_Dirty on Linux and the private working set on Windows; private commit is Windows' private bytes, which Linux does not account per process.

### windows-2025-100


windows/amd64; Windows 10.0.26100, 4 cores (AMD64 Family 25 Model 17 Stepping 1, AuthenticAMD), 16.0 GiB. zmx: `zmx 1.0.1`; agmux: `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`.

| metric | zmx | agmux |
|---|---|---|
| **start** |  |  |
| create command p50 | 31.0 ms | 13.7 ms |
| create command p95 | 46.5 ms | 15.6 ms |
| create command max | 47.6 ms | 72.5 ms |
| create → program started p50 | 26.3 ms | 21.2 ms |
| create → program started p95 | 29.5 ms | 23.7 ms |
| create → program started max | 35.8 ms | 80.1 ms |
| first create (agmux: spawns the daemon) | 36.2 ms | 72.5 ms |
| processes spawned by 100 sequential creates | 400 (benchgen 100, conhost 100, zmx 200) | 301 (agmux 101, benchgen 100, conhost 100) |
| burst: 100 creates, 16 workers, until all started | 1228.7 ms | 1161.2 ms |
| processes spawned by the burst | 400 | 312 |
| **idle** |  |  |
| daemon processes | 100 | 1 |
| daemon threads | 600 | 9 |
| daemon handles (fds) | 8803 | 1745 |
| daemon resident | 769.8 MiB | 32.5 MiB |
| daemon private resident | 323.4 MiB | 25.7 MiB |
| daemon private commit | 5180.1 MiB | 187.3 MiB |
| daemon CPU (% of one core) | 2.3% | 5.0% |
| conpty processes | 100 | 100 |
| conpty threads | 700 | 700 |
| conpty handles (fds) | 11100 | 11100 |
| conpty resident | 767.8 MiB | 767.8 MiB |
| conpty private resident | 102.6 MiB | 102.6 MiB |
| conpty private commit | 149.3 MiB | 149.4 MiB |
| conpty CPU (% of one core) | 0.0% | 0.0% |
| program processes | 100 | 100 |
| program threads | 602 | 601 |
| program handles (fds) | 8918 | 8906 |
| program resident | 519.9 MiB | 519.4 MiB |
| program private resident | 112.9 MiB | 112.7 MiB |
| program private commit | 1209.1 MiB | 1208.8 MiB |
| program CPU (% of one core) | 11.1% | 9.2% |
| processes on the host | 443 | 343 |
| host CPU busy (all cores) | 6.7% | 7.8% |
| processes spawned per list/screen probe | 1.0 | 1.0 |
| `zmx list` p50 / max | 58.3 ms / 186.9 ms | 57.8 ms / 65.3 ms |
| `zmx screen` p50 / max | 9.3 ms / 10.3 ms | 9.0 ms / 9.3 ms |
| **load** |  |  |
| daemon processes | 100 | 1 |
| daemon threads | 400 | 8 |
| daemon handles (fds) | 8803 | 1748 |
| daemon resident | 937.3 MiB | 108.9 MiB |
| daemon private resident | 472.6 MiB | 101.8 MiB |
| daemon private commit | 5320.2 MiB | 188.5 MiB |
| daemon CPU (% of one core) | 2.0% | 2.2% |
| conpty processes | 100 | 100 |
| conpty threads | 500 | 500 |
| conpty handles (fds) | 11100 | 11100 |
| conpty resident | 773.5 MiB | 774.0 MiB |
| conpty private resident | 105.2 MiB | 105.2 MiB |
| conpty private commit | 148.0 MiB | 148.4 MiB |
| conpty CPU (% of one core) | 0.0% | 0.0% |
| program processes | 100 | 100 |
| program threads | 587 | 598 |
| program handles (fds) | 9428 | 9488 |
| program resident | 985.9 MiB | 987.2 MiB |
| program private resident | 556.1 MiB | 558.0 MiB |
| program private commit | 1628.2 MiB | 1626.8 MiB |
| program CPU (% of one core) | 8.6% | 10.3% |
| processes on the host | 442 | 342 |
| host CPU busy (all cores) | 6.0% | 6.6% |
| processes spawned per list/screen probe | 1.0 | 1.0 |
| `zmx list` p50 / max | 57.2 ms / 64.8 ms | 57.9 ms / 61.3 ms |
| `zmx screen` p50 / max | 8.8 ms / 10.0 ms | 8.6 ms / 9.3 ms |
| **teardown** |  |  |
| `zmx kill` of all | 232.4 ms | 300.9 ms |
| until every process is gone | 495.4 ms | 54.9 ms |
| processes spawned by the kill | 1 | 1 |

Resident is RSS on Linux and the working set on Windows; private resident is Private_Clean+Private_Dirty on Linux and the private working set on Windows; private commit is Windows' private bytes, which Linux does not account per process.

### windows-2025-50


windows/amd64; Windows 10.0.26100, 4 cores (AMD64 Family 25 Model 17 Stepping 1, AuthenticAMD), 16.0 GiB. zmx: `zmx 1.0.1`; agmux: `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`.

| metric | zmx | agmux |
|---|---|---|
| **start** |  |  |
| create command p50 | 32.4 ms | 15.0 ms |
| create command p95 | 47.0 ms | 17.5 ms |
| create command max | 49.6 ms | 74.9 ms |
| create → program started p50 | 26.9 ms | 23.0 ms |
| create → program started p95 | 34.9 ms | 25.5 ms |
| create → program started max | 41.7 ms | 82.8 ms |
| first create (agmux: spawns the daemon) | 41.4 ms | 74.9 ms |
| processes spawned by 50 sequential creates | 200 (benchgen 50, conhost 50, zmx 100) | 151 (agmux 51, benchgen 50, conhost 50) |
| burst: 50 creates, 16 workers, until all started | 614.3 ms | 603.4 ms |
| processes spawned by the burst | 200 | 154 |
| **idle** |  |  |
| daemon processes | 50 | 1 |
| daemon threads | 300 | 9 |
| daemon handles (fds) | 4403 | 945 |
| daemon resident | 385.0 MiB | 22.4 MiB |
| daemon private resident | 161.5 MiB | 15.6 MiB |
| daemon private commit | 2588.8 MiB | 101.6 MiB |
| daemon CPU (% of one core) | 0.9% | 2.5% |
| conpty processes | 50 | 50 |
| conpty threads | 350 | 350 |
| conpty handles (fds) | 5550 | 5550 |
| conpty resident | 384.1 MiB | 384.0 MiB |
| conpty private resident | 51.4 MiB | 51.3 MiB |
| conpty private commit | 74.9 MiB | 74.8 MiB |
| conpty CPU (% of one core) | 0.0% | 0.0% |
| program processes | 50 | 50 |
| program threads | 302 | 300 |
| program handles (fds) | 4462 | 4450 |
| program resident | 260.1 MiB | 260.0 MiB |
| program private resident | 56.3 MiB | 56.4 MiB |
| program private commit | 604.5 MiB | 605.0 MiB |
| program CPU (% of one core) | 7.0% | 4.8% |
| processes on the host | 291 | 242 |
| host CPU busy (all cores) | 4.8% | 5.0% |
| processes spawned per list/screen probe | 1.0 | 1.0 |
| `zmx list` p50 / max | 33.7 ms / 133.9 ms | 34.7 ms / 37.5 ms |
| `zmx screen` p50 / max | 8.8 ms / 9.7 ms | 9.0 ms / 9.6 ms |
| **load** |  |  |
| daemon processes | 50 | 1 |
| daemon threads | 200 | 8 |
| daemon handles (fds) | 4403 | 945 |
| daemon resident | 469.0 MiB | 60.0 MiB |
| daemon private resident | 236.2 MiB | 53.0 MiB |
| daemon private commit | 2661.4 MiB | 101.4 MiB |
| daemon CPU (% of one core) | 0.4% | 1.5% |
| conpty processes | 50 | 50 |
| conpty threads | 250 | 250 |
| conpty handles (fds) | 5550 | 5550 |
| conpty resident | 386.8 MiB | 387.1 MiB |
| conpty private resident | 52.6 MiB | 52.6 MiB |
| conpty private commit | 74.1 MiB | 74.3 MiB |
| conpty CPU (% of one core) | 0.0% | 0.2% |
| program processes | 50 | 50 |
| program threads | 300 | 302 |
| program handles (fds) | 4756 | 4762 |
| program resident | 497.3 MiB | 496.0 MiB |
| program private resident | 282.1 MiB | 281.0 MiB |
| program private commit | 815.5 MiB | 816.0 MiB |
| program CPU (% of one core) | 5.0% | 5.6% |
| processes on the host | 291 | 242 |
| host CPU busy (all cores) | 4.5% | 4.5% |
| processes spawned per list/screen probe | 1.0 | 1.0 |
| `zmx list` p50 / max | 34.0 ms / 36.9 ms | 34.4 ms / 38.7 ms |
| `zmx screen` p50 / max | 9.1 ms / 9.6 ms | 8.7 ms / 9.1 ms |
| **teardown** |  |  |
| `zmx kill` of all | 143.6 ms | 164.3 ms |
| until every process is gone | 486.2 ms | 2.8 ms |
| processes spawned by the kill | 1 | 1 |

Resident is RSS on Linux and the working set on Windows; private resident is Private_Clean+Private_Dirty on Linux and the private working set on Windows; private commit is Windows' private bytes, which Linux does not account per process.

