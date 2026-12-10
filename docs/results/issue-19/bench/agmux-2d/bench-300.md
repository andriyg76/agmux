## N = 300 sessions

zmx 1.0.1; agmux 0.0.0-dev, vt libghostty-vt 1.0.1; host: 4 cores (Intel(R) Xeon(R) Processor @ 2.10GHz), 16087 MiB

| metric | zmx | agmux |
|---|---|---|
| **start** |  |  |
| create command p50 | 11.8 ms | 5.3 ms |
| create command p95 | 12.5 ms | 7.25 ms |
| create command max | 13.9 ms | 58.4 ms |
| create → program exec p50 | 3.36 ms | 5.76 ms |
| create → program exec p95 | 4.59 ms | 7.04 ms |
| create → program exec max | 7.4 ms | 59.5 ms |
| first create (agmux: spawns the daemon) | 12.1 ms | 58.4 ms |
| processes spawned by 300 sequential creates | 900 | 603 |
| processes spawned by the burst | 900 | 605 |
| burst: 300 creates, 16 workers, until all exec'd | 0.455 s | 0.785 s |
| **idle** |  |  |
| daemon processes | 300 | 1 |
| other processes (programs) | 300 | 300 |
| processes on the host | 686 | 391 |
| daemon threads | 300 | 7 |
| daemon fds | 2700 | 1207 |
| daemon RSS (sum) | 990.0 MiB | 55.1 MiB |
| daemon PSS (sum) | 534.0 MiB | 53.7 MiB |
| daemon CPU (% of one core) | 3.83% | 10.7% |
| host CPU busy (all cores) | 3.33% | 4.26% |
| loadavg 1m at end | 0.22 | 0.22 |
| processes spawned per list/screen probe | 1.06 | 1 |
| `zmx list` p50 / max | 75.1 ms / 83.4 ms | 91.3 ms / 99.5 ms |
| `zmx screen` p50 / max | 1.46 ms / 1.96 ms | 1.55 ms / 1.75 ms |
| **load** |  |  |
| daemon processes | 300 | 1 |
| other processes (programs) | 300 | 300 |
| processes on the host | 688 | 391 |
| daemon threads | 300 | 21 |
| daemon fds | 2700 | 1207 |
| daemon RSS (sum) | 3561.6 MiB | 285.2 MiB |
| daemon PSS (sum) | 3054.8 MiB | 284.2 MiB |
| daemon CPU (% of one core) | 63.3% | 39.8% |
| host CPU busy (all cores) | 85.0% | 84.8% |
| loadavg 1m at end | 1.83 | 2.77 |
| processes spawned per list/screen probe | 1.12 | 1.06 |
| `zmx list` p50 / max | 484.4 ms / 672.5 ms | 659.8 ms / 1258.3 ms |
| `zmx screen` p50 / max | 6.45 ms / 30.3 ms | 6.94 ms / 13.5 ms |
| **teardown** |  |  |
| `zmx kill` of all | 1.62 s | 1.26 s |
| until every process is gone | 0.523 s | 0.00058 s |
| processes spawned by the kill | 1 | 1 |
