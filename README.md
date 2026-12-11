# agmux

A Go session multiplexer, wire-compatible with agterm's patched zmx (1.0+ framing), whose daemons survive an
upgrade as retired generations instead of handing sessions over. One daemon serves every session.
Design: [docs/agmux-design.md](docs/agmux-design.md).

agmux is a rewrite, not a fork: it shares no code with zmx. Its specification is two inputs:

- [zmx](https://github.com/neurosnap/zmx) by Eric Bower, the original: the session model, the CLI and the IPC
  protocol (1.0+ framing).
- agterm's zmx patches, [`scripts/zmx-patches/`](https://github.com/umputun/agterm/tree/master/scripts/zmx-patches):
  the semantics of 0001, 0003–0008, 0011 and 0013 (managed leadership, atomic publish, exit file, single DA answer,
  drain on exit, hold until attach), checked by its `check.py`.

Also used: [zmx-win](https://github.com/andriyg76/zmx-win) for Windows behavior and as the test oracle (bats and
Pester suites, branch `windows`), and [libghostty-vt](https://github.com/ghostty-org/ghostty), linked through cgo
for the screen copy.

The experiment's record, with every stage's results, is
[andriyg76/zmx-win#19](https://github.com/andriyg76/zmx-win/issues/19).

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
