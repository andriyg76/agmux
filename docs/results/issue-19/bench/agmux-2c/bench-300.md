## N = 300 sessions

zmx 1.0.1; agmux 0.0.0-dev, vt libghostty-vt 1.0.1; host: 4 cores (Intel(R) Xeon(R) Processor @ 2.10GHz), 16087 MiB

| metric | zmx | agmux |
|---|---|---|
| **start** |  |  |
| create command p50 | 11.5 ms | 4.47 ms |
| create command p95 | 12.1 ms | 6.58 ms |
| create command max | 32.6 ms | 57.3 ms |
| create → program exec p50 | 2.93 ms | 4.96 ms |
| create → program exec p95 | 4 ms | 7.18 ms |
| create → program exec max | 23.7 ms | 57.8 ms |
| first create (agmux: spawns the daemon) | 11.9 ms | 57.3 ms |
| burst: 300 creates, 16 workers, until all exec'd | 0.438 s | 0.889 s |
| **idle** |  |  |
| daemon processes | 300 | 1 |
| other processes (programs) | 300 | 300 |
| processes on the host | 686 | 390 |
| daemon threads | 300 | 308 |
| daemon fds | 2700 | 1207 |
| daemon RSS (sum) | 988.2 MiB | 64.8 MiB |
| daemon PSS (sum) | 534.0 MiB | 63.7 MiB |
| daemon CPU (% of one core) | 0% | 9.17% |
| host CPU busy (all cores) | 2.75% | 4.05% |
| loadavg 1m at end | 3.87 | 50.0 |
| `zmx list` p50 / max | 67.5 ms / 102.6 ms | 72.1 ms / 88.6 ms |
| `zmx screen` p50 / max | 1.41 ms / 2.52 ms | 1.35 ms / 1.58 ms |
| **load** |  |  |
| daemon processes | 300 | 1 |
| other processes (programs) | 300 | 300 |
| processes on the host | 691 | 390 |
| daemon threads | 300 | 308 |
| daemon fds | 2700 | 1207 |
| daemon RSS (sum) | 3580.3 MiB | 332.3 MiB |
| daemon PSS (sum) | 3068.7 MiB | 331.1 MiB |
| daemon CPU (% of one core) | 12.5% | 19.4% |
| host CPU busy (all cores) | 100.0% | 91.4% |
| loadavg 1m at end | 66.4 | 22.7 |
| `zmx list` p50 / max | 3780.1 ms / 3992.2 ms | 175670.4 ms / 175670.4 ms |
| `zmx screen` p50 / max | 116.6 ms / 181.9 ms | 1002.2 ms / 1002.2 ms |
| **teardown** |  |  |
| `zmx kill` of all | 5.43 s | 294.2 s |
| until every process is gone | 0.514 s | 0.00101 s |
