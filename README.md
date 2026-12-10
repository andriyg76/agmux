# agmux

A Go session multiplexer, wire-compatible with agterm's patched zmx (1.0+ framing), whose daemons survive an
upgrade as retired generations instead of handing sessions over.
Experiment; this branch shares no history with zmx-win. Design: [docs/agmux-design.md](docs/agmux-design.md).

```
go build ./...
go vet ./...
```

libghostty-vt is linked only with `-tags ghosttyvt` (cgo); without it `internal/vt` is a stub that keeps no
screen.
