# Executable sizes: zmx vs agmux

Measured 2026-12-10. zmx: upstream 1.0.1 for Linux, zmx-win release v1.0.1.4 for Windows. agmux: `agmux` branch at
`7ad27e9`, Go 1.25.5, libghostty-vt 1.0.1 linked statically.

| binary | as built | without debug info |
|---|---|---|
| zmx, Linux x64 (static) | 17.57 MiB | 3.31 MiB (`strip`) |
| agmux, Linux x64 (cgo, glibc) | 10.05 MiB | 5.64 MiB (`-ldflags="-s -w"`) |
| agmux, Linux x64, no vt | | 3.13 MiB |
| zmx-x64.exe | 3.72 MiB (release, PDB apart) | |
| agmux, Windows x64 | 9.26 MiB | 5.77 MiB |
| agmux, Windows x64, no vt | | 3.28 MiB |
| zmx-arm64.exe | 3.17 MiB | |
| agmux, Windows arm64 | 10.17 MiB | 5.10 MiB |
| zmxshim.exe (test harness only) | | 1.90 MiB |

- Without debug info, agmux is about 1.6-1.8 times zmx: Go's runtime and libraries are about 3.1-3.3 MiB, and the
  libghostty-vt it links is about 2.5 MiB. zmx compiles Ghostty's terminal into its own Zig code.
- Both Windows builds import only system DLLs; zmx-x64.exe also imports WS2_32.
- The executable is not a per-session cost. Every zmx daemon maps the same file, and its code pages are shared. The
  per-session costs are in `stage4w-windows/` and `bench/`.
