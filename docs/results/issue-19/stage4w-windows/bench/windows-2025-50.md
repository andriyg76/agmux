# Windows bench, N=50

Microsoft Windows Server 2025 Datacenter 10.0.26100.0; AMD EPYC 9V74 80-Core Processor                 x4; 16 GiB. zmx: `zmx		1.0.1`; agmux: `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`.

| metric | zmx | agmux |
|---|---|---|
| host processes before | 140 | 138 |
| side processes, idle | 150 (benchgen 50, conhost 50, zmx 50) | 101 (agmux 1, benchgen 50, conhost 50) |
| threads, idle | 956 | 761 |
| processes spawned while creating | 200 (zmx 100, conhost 50, benchgen 50) | 151 (agmux 51, conhost 50, benchgen 50) |
| working set idle / load, MiB | 1028.4 / 1730.1 | 665.2 / 984.9 |
| private bytes idle / load, MiB | 3264.5 / 3934.8 | 781.2 / 1019.5 |
| CPU idle, % of a core | conhost 0%, benchgen 5.2%, zmx 0% | benchgen 7.7%, conhost 0%, agmux 0% |
| CPU under load, % of a core | conhost 51.5%, benchgen 19.1%, zmx 10% | benchgen 17%, conhost 65.5%, agmux 6% |
| create p50 / p90 / first, ms | 44.9 / 46.2 / 40 | 18.1 / 22.1 / 113.3 |
| program start p50 / p90, ms | 34.1 / 40.1 | 28.8 / 34.5 |
| all 50 creates, s | 2.38 | 2.07 |
| zmx list idle / load, ms | 41.1 / 37.6 | 41 / 41.9 |
| zmx history under load, ms | 29.9 | 18.4 |
| kill all: command / processes gone, ms | 159.5 / 576.8 (left 0) | 200.8 / 130.7 (left 0) |
