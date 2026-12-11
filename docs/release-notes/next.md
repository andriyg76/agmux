The first release of agmux: one daemon for every session, wire-compatible with agterm's patched zmx 1.0.1, whose
daemons survive an upgrade as retired generations. Binaries for macOS arm64, Linux x86_64 and aarch64, and Windows
x64 and arm64.

The daemon side is API-compatible: zmx's own suites and agterm's `check.py` pass against agmux daemons with the
real zmx client. The `zmx` command line is not complete yet: agmux has `list`, `attach`, `new`, `kill`, `gens` and
`version`.
