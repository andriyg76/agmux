## N = 100 sessions

zmx 1.0.1; agmux 0.0.0-dev, vt libghostty-vt 1.0.1; host: 4 cores (Intel(R) Xeon(R) Processor @ 2.10GHz), 16087 MiB

| metric | zmx | agmux |
|---|---|---|
| **start** |  |  |
| create command p50 | 11.5 ms | 5.28 ms |
| create command p95 | 12.0 ms | 8.62 ms |
| create command max | 12.3 ms | 57.6 ms |
| create → program exec p50 | 2.98 ms | 5.81 ms |
| create → program exec p95 | 3.95 ms | 9.26 ms |
| create → program exec max | 11.1 ms | 58.7 ms |
| first create (agmux: spawns the daemon) | 12.0 ms | 57.6 ms |
| burst: 100 creates, 16 workers, until all exec'd | 0.132 s | 0.261 s |
| **idle** |  |  |
| daemon processes | 100 | 1 |
| other processes (programs) | 100 | 100 |
| processes on the host | 282 | 189 |
| daemon threads | 100 | 108 |
| daemon fds | 900 | 407 |
| daemon RSS (sum) | 331.1 MiB | 26.2 MiB |
| daemon PSS (sum) | 179.0 MiB | 25.1 MiB |
| daemon CPU (% of one core) | 0% | 3.7% |
| host CPU busy (all cores) | 1.45% | 1.83% |
| loadavg 1m at end | 0.01 | 2.3 |
| `zmx list` p50 / max | 24.1 ms / 31.5 ms | 30.4 ms / 40.0 ms |
| `zmx screen` p50 / max | 1.39 ms / 1.56 ms | 1.38 ms / 1.71 ms |
| **load** |  |  |
| daemon processes | 100 | 1 |
| other processes (programs) | 100 | 100 |
| processes on the host | 287 | 189 |
| daemon threads | 100 | 109 |
| daemon fds | 900 | 407 |
| daemon RSS (sum) | 1196.2 MiB | 121.3 MiB |
| daemon PSS (sum) | 1027.3 MiB | 120.0 MiB |
| daemon CPU (% of one core) | 25.1% | 36.2% |
| host CPU busy (all cores) | 84.6% | 83.4% |
| loadavg 1m at end | 3.22 | 5.77 |
| `zmx list` p50 / max | 122.0 ms / 150.0 ms | 335.3 ms / 701.6 ms |
| `zmx screen` p50 / max | 3.47 ms / 8.48 ms | 6.38 ms / 24.4 ms |
| **teardown** |  |  |
| `zmx kill` of all | 0.43 s | 0.535 s |
| until every process is gone | 0.548 s | 0.000584 s |
