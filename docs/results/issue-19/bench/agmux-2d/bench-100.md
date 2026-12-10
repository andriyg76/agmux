## N = 100 sessions

zmx 1.0.1; agmux 0.0.0-dev, vt libghostty-vt 1.0.1; host: 4 cores (Intel(R) Xeon(R) Processor @ 2.10GHz), 16087 MiB

| metric | zmx | agmux |
|---|---|---|
| **start** |  |  |
| create command p50 | 11.7 ms | 4.52 ms |
| create command p95 | 12.3 ms | 7.83 ms |
| create command max | 14.4 ms | 56.5 ms |
| create → program exec p50 | 3.18 ms | 5.13 ms |
| create → program exec p95 | 4.85 ms | 8.78 ms |
| create → program exec max | 8.39 ms | 57.4 ms |
| first create (agmux: spawns the daemon) | 12.8 ms | 56.5 ms |
| processes spawned by 100 sequential creates | 300 | 203 |
| processes spawned by the burst | 300 | 205 |
| burst: 100 creates, 16 workers, until all exec'd | 0.18 s | 0.263 s |
| **idle** |  |  |
| daemon processes | 100 | 1 |
| other processes (programs) | 100 | 100 |
| processes on the host | 287 | 188 |
| daemon threads | 100 | 8 |
| daemon fds | 900 | 407 |
| daemon RSS (sum) | 329.6 MiB | 23.7 MiB |
| daemon PSS (sum) | 179.0 MiB | 22.4 MiB |
| daemon CPU (% of one core) | 1.26% | 3.73% |
| host CPU busy (all cores) | 1.22% | 1.73% |
| loadavg 1m at end | 0.23 | 0.24 |
| processes spawned per list/screen probe | 1 | 1 |
| `zmx list` p50 / max | 24.3 ms / 33.3 ms | 29.8 ms / 39.9 ms |
| `zmx screen` p50 / max | 1.52 ms / 1.96 ms | 1.48 ms / 2.97 ms |
| **load** |  |  |
| daemon processes | 100 | 1 |
| other processes (programs) | 100 | 100 |
| processes on the host | 287 | 188 |
| daemon threads | 100 | 12 |
| daemon fds | 900 | 407 |
| daemon RSS (sum) | 1192.2 MiB | 100.3 MiB |
| daemon PSS (sum) | 1019.7 MiB | 98.8 MiB |
| daemon CPU (% of one core) | 35.5% | 45.7% |
| host CPU busy (all cores) | 50.5% | 50.5% |
| loadavg 1m at end | 0.6 | 1.67 |
| processes spawned per list/screen probe | 1.06 | 1.06 |
| `zmx list` p50 / max | 46.2 ms / 53.1 ms | 62.2 ms / 82.5 ms |
| `zmx screen` p50 / max | 1.86 ms / 3.57 ms | 2.33 ms / 5.02 ms |
| **teardown** |  |  |
| `zmx kill` of all | 0.423 s | 0.187 s |
| until every process is gone | 0.507 s | 0.000868 s |
| processes spawned by the kill | 1 | 1 |
