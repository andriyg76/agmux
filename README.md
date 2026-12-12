# agmux

> **Closed.** The rewrite does not change enough to replace zmx as agterm's backend; measurements and reasons in [#38](https://github.com/andriyg76/agmux/issues/38).

A Go session multiplexer: one daemon serves every session, and daemons survive an upgrade as retired generations
instead of handing sessions over. Design: [docs/agmux-design.md](docs/agmux-design.md).

## Goal

A drop-in backend for [agterm](https://github.com/umputun/agterm) and
[agterm-win](https://github.com/andriyg76/agterm-win). The binary keeps its name, `agmux`; agterm calls it where it
called `zmx`, with the same arguments. So agmux keeps API compatibility with agterm's patched zmx:

- the binary IPC protocol (1.0+ framing, every tag and payload);
- the endpoints: session sockets in `ZMX_DIR` and the environment (`ZMX_SESSION`, `ZMX_EXIT_FILE`,
  `ZMX_HOLD_UNTIL_ATTACH`, `ZMX_MANAGED`);
- the CLI agterm uses: commands, arguments, output and exit codes, agterm's own additions included (`attach
  --detached`, `screen`, `type`). An option agterm uses stays even where upstream zmx dropped or never had it.

zmx's own suites and agterm's `check.py` run against the agmux binary alone, its CLI and daemon both.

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


## CI

- `api.yml`, the API gate: zmx-win's own suite (bats; Pester on Windows) and
  agterm's `check.py` against real zmx and against agmux, on Linux x86_64/aarch64, macOS arm64 and Windows
  x64/arm64, with the agmux binary in zmx's place.
  `scripts/suite-summary.py` fails the job on any test zmx passes and agmux does not. `cmd/genscheck` checks the
  generation rules. `scripts/blackbox.sh ZMX AGMUX ZMX_TESTS RESULTS [CHECK_PY]` runs the Linux and macOS side locally.
- Runs on pushes and pull requests to `main`, and by hand. Dependencies are cached: Go modules, zig,
  libghostty-vt (`deps/`, keyed by `scripts/fetch-ghostty-vt.sh`) and the reference zmx (keyed by zmx-win's commit).
- `perf.yml`, weekly and by hand: `cmd/zmxbench` against zmx, not gated. The plan: [docs/perf-plan.md](docs/perf-plan.md).

## Releases

As agterm-win's: run `release.yml` by hand on a branch with a kind.

- `incremental`, `minor` or `major` from `main` (a `version/v<major>.<minor>` branch takes only `incremental`).
  `VERSION` holds the line as `<major>.<minor>.0`, so a line's first release is `.1`; a minor or major rewrites
  it and opens `version/v<old line>` at the old line's last release. `scripts/release-version.sh` owns the rules.
- Notes: `docs/release-notes/next.md`, kept between releases and committed before the run
  (`scripts/release-notes.sh --draft` starts it from the commits since the last release). The release publishes it
  as the GitHub notes, adds it to `CHANGELOG.md`, the release history, and deletes it.
- `pre` from any branch: `<next patch>-pre<N>`, a pre-release that never takes Latest.

The API gate runs on the release commit first. The release carries `agmux-<version>-<os>-<arch>` archives for
`linux-x86_64`, `linux-aarch64`, `macos-aarch64` (`.tar.gz`), `windows-x86_64` and `windows-aarch64` (`.zip`),
and `agmux.sha256`. Each archive holds `agmux`, `LICENSE`, `README.md` and `licenses/libghostty-vt/`
(`scripts/package.sh`), as agterm-server's does; agterm and agterm-win call it in place of `zmx`.

A Windows build from Linux:

    scripts/fetch-ghostty-vt.sh --windows amd64
    GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC="zig cc -target x86_64-windows-gnu" go build -tags ghosttyvt ./cmd/agmux
