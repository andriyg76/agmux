The first release of agmux: one daemon for every session, wire-compatible with agterm's patched zmx 1.0.1, whose
daemons survive an upgrade as retired generations. Binaries for macOS arm64, Linux x86_64 and aarch64, and Windows
x64 and arm64.

agmux takes zmx's command line under its own name: agterm calls it where it called zmx, with the same commands,
arguments, output and exit codes. zmx's own suites and agterm's `check.py` pass against the agmux binary alone.
agmux's own commands are `new`, `gens` and `daemon`.
