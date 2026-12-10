# Windows bench, N=50

Microsoft Windows Server 2022 Datacenter 10.0.20348.0; INTEL(R) XEON(R) PLATINUM 8573C x4; 16 GiB. zmx: `zmx		1.0.1`; agmux: `agmux 0.0.0-dev, vt libghostty-vt 1.0.1`.

| metric | zmx | agmux |
|---|---|---|
| host processes before | 127 | 127 |
| side processes, idle | 150 (benchgen 50, conhost 50, zmx 50) | 101 (agmux 1, benchgen 50, conhost 50) |
| threads, idle | 996 | 799 |
| processes spawned while creating | 201 (zmx 100, conhost 50, benchgen 50, wsl 1) | 151 (agmux 51, conhost 50, benchgen 50) |
| working set idle / load, MiB | 854.5 / 1569.9 | 539.4 / 866.6 |
| private bytes idle / load, MiB | 3262.4 / 3936.7 | 777.2 / 1021 |
| CPU idle, % of a core | conhost 0%, zmx 0%, benchgen 3.9% | benchgen 4.4%, conhost 0%, agmux 0% |
| CPU under load, % of a core | conhost 186.5%, zmx 70.7%, benchgen 135.8% | benchgen 52.6%, conhost 292.8%, agmux 24.9% |
| create p50 / p90 / first, ms | 30.1 / 45.2 / 30.4 | 14.7 / 16.7 / 95.3 |
| program start p50 / p90, ms | 24.9 / 28.9 | 24.5 / 27 |
| all 50 creates, s | 1.84 | 1.75 |
| zmx list idle / load, ms | 34.3 / 28.3 | 37.8 / 39.4 |
| zmx history under load, ms | 32.3 | 24.7 |
| kill all: command / processes gone, ms | 185.8 / 576.7 (left 0) | 299.2 / 107.4 (left 0) |
