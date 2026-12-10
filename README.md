# agmux

A Go session multiplexer, wire-compatible with agterm's patched zmx (1.0+ framing), whose daemons survive an
upgrade as retired generations instead of handing sessions over.
Experiment; this branch shares no history with zmx-win. Design: [docs/agmux-design.md](docs/agmux-design.md).

```
go build -o agmux ./cmd/agmux
agmux list                      # sessions in ZMX_DIR, zmx's and agmux's
agmux attach work [CMD...]      # attach, creating it through the agmux daemon if none answers
agmux kill work
```

Stage 2 runs on Linux only; see the design's stage sections for what is missing.

libghostty-vt is linked only with `-tags ghosttyvt` (cgo); without it `internal/vt` is a stub that keeps no
screen.
