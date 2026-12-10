# agmux

A Go session multiplexer, wire-compatible with agterm's patched zmx (1.0+ framing), whose daemons survive an
upgrade as retired generations instead of handing sessions over.
Experiment; this branch shares no history with zmx-win. Design: [docs/agmux-design.md](docs/agmux-design.md).

```
scripts/fetch-ghostty-vt.sh                                 # once: libghostty-vt into deps/ (Linux)
CGO_ENABLED=1 go build -tags ghosttyvt -o agmux ./cmd/agmux  # without the tag: no screen copy
scripts/check-linux.sh ZMX ./agmux results/                  # checks against a real zmx, with logs
agmux list                      # sessions in ZMX_DIR, zmx's and agmux's
agmux attach work [CMD...]      # attach, creating it through the agmux daemon if none answers
agmux kill work
```

Stage 2 runs on Linux only; see the design's stage sections for what is missing.


## Black-box parity with zmx

`scripts/blackbox.sh ZMX AGMUX ZMX_TESTS CHECK_PY RESULTS` runs zmx's own suites (zmx-win's `test/*.bats` and
agterm's `scripts/zmx-patches/check.py`) against real zmx and against an agmux daemon, through
`scripts/zmx-shim.sh`, and writes a side-by-side `summary.md`.
