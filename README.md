# agmux

A Go session multiplexer, wire-compatible with agterm's patched zmx (1.0+ framing), whose daemons survive an
upgrade as retired generations instead of handing sessions over.
Split out of [andriyg76/zmx-win](https://github.com/andriyg76/zmx-win) (branch `agmux`, issue [#19](https://github.com/andriyg76/zmx-win/issues/19)), history kept. Design: [docs/agmux-design.md](docs/agmux-design.md).

```
scripts/fetch-ghostty-vt.sh                                 # once: libghostty-vt into deps/ (Linux)
CGO_ENABLED=1 go build -tags ghosttyvt -o agmux ./cmd/agmux  # without the tag: no screen copy
scripts/check-linux.sh ZMX ./agmux results/                  # checks against a real zmx, with logs
agmux list                      # sessions in ZMX_DIR, zmx's and agmux's
agmux attach work [CMD...]      # attach, creating it through the agmux daemon if none answers
agmux kill work
```

Linux, macOS, and Windows (ConPTY, amd64 and arm64). See the design's stage sections.


## Black-box parity with zmx

`.github/workflows/agmux.yml` runs the same two checks on Linux and Windows, each against zmx-win's own zmx and
against agmux, and puts the results on one page:

- zmx-win's own suite (`test/*.bats`, `test/windows` Pester) through `cmd/zmxshim`, which stands in for zmx and has
  agmux create every session; agmux runs as `agmux/zmx[.exe]`, so the process tree reads as zmx's.
  `scripts/blackbox.sh ZMX AGMUX ZMX_TESTS RESULTS [CHECK_PY]` is the Linux side, runnable locally, optionally with
  agterm's `scripts/zmx-patches/check.py`; `scripts/suite-summary.py` summarizes both OSes' JUnit the same way.
- `cmd/zmxbench`: N sessions on zmx daemons against N on agmux, with the same phases and rows on both OSes.
- `cmd/genscheck`: the generation rules (upgrade, demote, retire) with two agmux builds of different versions.

A Windows build from Linux:

    scripts/fetch-ghostty-vt.sh --windows amd64
    GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC="zig cc -target x86_64-windows-gnu" go build -tags ghosttyvt ./cmd/agmux
