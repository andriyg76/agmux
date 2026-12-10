# agmux design (experiment)

agmux is a Go session multiplexer, wire-compatible with agterm's patched zmx, that lets running Live sessions
survive a multiplexer upgrade on macOS, Linux and Windows.
Status: design only, nothing implemented.

## Decisions

- Language: Go. Screen state: libghostty-vt through cgo.
- No fd/handle passing and no in-place re-exec: neither works on Windows.
  A ConPTY `HPCON` is valid only in the process that created it, and its conhost ends with that process,
  so a session cannot move between processes.
  An older daemon therefore lives as long as any of its sessions.
- Wire baseline: zmx 1.0+ framing plus the semantics of agterm's patches 0001, 0003–0008, 0011, 0013.
  No 0.8.1 support: patch 0009 is not ported, and a daemon whose Info reply does not parse in current framing
  is refused with `unsupported zmx daemon (pre-1.0)` before anything else is sent.
  Live sessions on 0.8.1 daemons need Reset Live Sessions before the switch.
- One generation is one Go process holding all its sessions. Crash blast radius is out of scope for this
  experiment.
- Generations, not a fallback chain: routing goes by session owner, never by "try the new daemon and fall back
  on an unknown answer".

## Stage 1

A client only, against running zmx daemons: `agmux list` enumerates the sessions in `ZMX_DIR` and `agmux attach
NAME` attaches to any of them (Init, Input/Output, Resize, Ctrl-\ detach). No agmux daemon yet; a missing
session is an error, not a create.

## Stage 2 (Linux)

An agmux daemon in the active role only, no demote yet. `agmux attach NAME [CMD...]` creates the session through
the active generation when no daemon answers for it, spawning `agmux daemon` (own session, log in
`ZMX_DIR/logs/agmux.log`) when none runs; `agmux kill NAME` ends any session, zmx's included. A daemon exits
when its last session ends, or 10 s after start without one.

Verified against zmx 1.0.1: `zmx list` and `zmx attach` work on agmux sessions, input, resize and detach both
ways; concurrent creates start one daemon and one session per name.

## Stage 2a (libghostty-vt)

`scripts/fetch-ghostty-vt.sh` builds libghostty-vt 1.0.1 offline from its release tarballs (Linux has no prebuilt;
Zig 0.17.1 from PyPI's `ziglang`) into `deps/ghostty-vt`, and `go build -tags ghosttyvt` links it statically.
Each session feeds pty output to its terminal. Init replays scrollback and screen as VT with every formatter
extra but the palette, so the attaching terminal keeps its colors. Screen, History (plain, VT, HTML) and Capture
answer as zmx does; Capture cuts the full history to the screen plus N rows by line count, so a wrapped line
counts as several.

## Stage 2b (agterm patches)

- Leadership (0001, 0008): Manage, Identity and Role; claim on Init, reclaim of a dropped lead, `leader_idle`.
  Unmanaged clients lead by typing; `isUserInput` and `isLeaderUse` are ported byte for byte
  (`internal/session/input.go`).
- Type encodes through libghostty-vt's key encoder, CR as a Return press and release.
- The terminal's replies (DA, DSR, OSC colors) reach the pty only while no terminal client is attached (0006).
- `ZMX_EXIT_FILE` (0005) is written before the socket closes; a kill writes none.
- Output drain on exit (0007): 2 s shared deadline; meanwhile only Detach, DetachAll, Kill and Info are served.
- Hold until attach (0013): the program starts as `agmux __gate`, which keeps its pid, session and tty and
  execs the real argv when the first leader's Init releases it or the hold expires; a kill closes the gate.
- The program's process group is killed after it exits, so a hangup-ignoring background worker ends with it.

## Stage 2c (zmx 1.0 commands)

Run with the task exit marker and TaskComplete, Send, print (client Output), Write (POSIX base64 lines),
labels, tracked env, and the cwd from OSC 7 in zmx's URI form. Output and TaskComplete go to every client, as
`tail` and `run` read them without Init.

## Black-box parity

zmx's own suites are the oracle: `test/*.bats` on zmx-win's `windows` branch and agterm's
`scripts/zmx-patches/check.py`. `cmd/zmxshim` stands in for the zmx binary: a command that would create a
session has agmux create it, then the real zmx client runs unchanged, so every check drives an agmux daemon.
A create agmux refuses for any reason but "exists" stops the shim rather than fall through to a zmx daemon.
Each suite also runs against real zmx as the reference; results are in `docs/results/issue-19/`.

Not yet:

- Switch carries no cwd.
- A Create that reaches a daemon after its last session ended but before it exits is lost to the exit; the
  client then retries against a fresh daemon only when the call itself fails.
- macOS pty (`ptyhost_other.go`).

## Stage 4w (Windows)

- `ptyhost_windows.go`: ConPTY with a Job object (`KILL_ON_JOB_CLOSE`) per program; the program starts suspended
  and a hold resumes it or ends the job. Each session costs a `conhost.exe`, on zmx-win and agmux alike.
- The daemon starts outside the client's job when the job allows breakaway, else inside it (a CI runner's job
  refuses breakaway), as zmx-win's daemonize does.
- Run and Write type in the session shell's syntax, chosen by its program name as zmx-win's `ShellKind`: POSIX,
  PowerShell (`$LASTEXITCODE` zeroed first; write chunks read by a reader the daemon waits for) or cmd (`%errorlevel%`
  on its own line; write chunks collected for `certutil -decode`).
- A cwd is reported as `file://host/D:/dir`, as zmx-win does.
- ConPTY input and output are overlapped named pipes on the daemon's side, so Go's poller serves them, and a
  program's exit is waited for on the thread pool (`RegisterWaitForSingleObject`): no OS thread per session.
- Built on Linux: cgo with `zig cc -target <arch>-windows-gnu` against the release's windows-gnu libghostty-vt, so
  the exe needs only system DLLs. `.github/workflows/agmux.yml` tests and benches it as on Linux (see README).

## Stage 3 (generations)

As designed below, Roles to Session and generation exit, with these choices:

- The version is `gen.Version`, set at build time (`-ldflags -X .../internal/gen.Version=1.2.3`); dotted numbers
  compare numerically and a pre-release sorts below its release, so an unversioned `0.0.0-dev` build never demotes
  a release.
- A client uses an active generation of its own version or newer; an older or absent one makes it spawn its own
  binary's daemon and wait up to 8 s for a usable active generation.
- The starting daemon retries for 5 s: take `active.lock`, else demote the active generation if it is older (3 s
  for the answer), else exit when it is the same or newer. A generation that does not answer `info` cannot be
  demoted, so the role stays with it and the newer create fails after about 10 s.
- Demote waits for Creates in flight through a read-write lock: each Create holds it shared, the demote takes it
  exclusively after setting Draining, then releases `active.lock` and retires.
- `agmux gens` lists the generations: pid, version, role, sessions, and the successor that demoted a retired one.
  With several successors racing, that is the first to ask, not necessarily the one that won the lock.
- `cmd/genscheck` checks the rules with two builds, versioned 0.1.0 and 0.2.0, on Linux and Windows.

## Roles

- `active`: exactly one, the newest. Only it creates sessions.
- `retired`: any number of older generations. Each serves only its own sessions, refuses Create, and exits
  when its last session ends, so generations collapse by themselves.

## Files in `ZMX_DIR`

```
ZMX_DIR/
  <name>               session socket, as in zmx; listened on by the owning generation
  .s/<pid>-<n>         staging path for atomic publish (0003)
  .agmux/
    active.lock        the active role lock
    gen-<pid>.ctl      generation control socket (create, demote, info)
    gen-<pid>.json     {version, pid, binary, role, started}, informational
```

- `.agmux/` is a dot directory, so `zmx list` skips it like `.s`.
- Generation data is served only on `.ctl`; a session socket's Info gains no fields a zmx client might reject.

## Routing

- Session-scoped requests (attach, type, screen, resize, kill) go straight to `ZMX_DIR/<name>`; its listener
  is the owner, so no proxying. This is also what zmx clients and the remote `zmx attach NAME` over ssh need.
- Aggregate requests (`list`, metadata for `zmx tree`) read `ZMX_DIR`, where every generation's sockets sit
  side by side. Extra metadata is fanned out directly to each `.ctl`, never through a chain.
- Create goes only to the active generation.

## Packages

```
cmd/agmux/          zmx-compatible CLI: attach, list, kill, screen, type, history, version; internal `daemon`
internal/wire/      zmx 1.0+ frames: header, tags, encode/decode, Info and capabilities;
                    Reader keeps a partly read frame's tail (0011)
internal/vt/        cgo wrapper for libghostty-vt
internal/ptyhost/   Pty: unix (creack/pty) and Windows (ConPTY)
internal/session/   one session: pty + vt + clients + leader
internal/listen/    atomic publish and removal of a session socket
internal/gen/       active/retired role, active.lock, .ctl, demote
internal/daemon/    generation process: session map, exit rule
internal/client/    CLI side: find a session, find or spawn the active generation, create
```

Tags and exact frame layout come from `src/ipc.zig` on zmx-win's `windows` branch; encode with `encoding/binary` and an
explicit `extern struct` layout, never `binary.Read` into an aligned Go struct.

```go
// internal/ptyhost
type Pty interface {
    io.ReadWriter
    Resize(cols, rows uint16) error
    Wait() (ExitStatus, error) // unix: Wait4; windows: WaitForSingleObject + GetExitCodeProcess
    Close() error              // windows: ClosePseudoConsole
}
func Start(spec Spec) (Pty, error) // Spec{Argv, Env, Dir, Cols, Rows}

// internal/vt: not thread-safe; owned by the session loop only
type Terminal struct{ h *C.ghostty_vt_t }
func New(cols, rows int) *Terminal
func (t *Terminal) Feed(p []byte) (replies []byte) // DA replies and the like (0006)
func (t *Terminal) Resize(cols, rows int)
func (t *Terminal) Replay() []byte                 // bytes that redraw the screen for an attach
func (t *Terminal) ScreenText() string             // zmx screen

// internal/daemon
type Daemon struct {
    role     atomic.Int32 // Active | Draining | Retired
    sessions map[string]*session.Session
    lock     *gen.Lock    // nil unless active
    ctl      net.Listener // .agmux/gen-<pid>.ctl
}
// exit rule: role == Retired && len(sessions) == 0 → remove .ctl and .json, exit
```

### Session goroutines

One loop goroutine per session owns `vt`, the client list and the leader; everything else sends it events:
`ptyReader` → `chan []byte`, per client a `clientReader` → `chan clientEvent` and a `clientWriter` with a
bounded queue, and a `waiter` (`Pty.Wait`) → `chan ExitStatus`.
The patch semantics live in that loop: leadership and reclaim (0001, 0008), DA answers before `Init` (0006),
output drain on exit with a 2 s deadline (0007), screen kept on a managed client's exit (0004),
`ZMX_EXIT_FILE` (0005), hold until the first attach (0013).

### Platform

- Lock: `flock` on unix, `LockFileEx` on Windows (`golang.org/x/sys`); the kernel drops both when the process
  dies, so a dead generation never holds the role.
- Daemon spawn: `SysProcAttr{Setsid: true}` on unix;
  `CREATE_BREAKAWAY_FROM_JOB | DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP` on Windows, and check the app's job
  allows breakaway, or closing agterm kills every session.
- Atomic publish: `link(.s/<pid>-<n>, NAME)` on unix. On Windows a hard link to an AF_UNIX socket (a reparse
  point) may fail; try `MoveFileExW` without `MOVEFILE_REPLACE_EXISTING`.
- Transport on Windows is AF_UNIX, as in zmx-win (`src/win/posix.zig`).
- cgo needs a C toolchain per target: MinGW or clang for Windows x64/arm64, musl for agterm-server.

## Create and attach

`agmux attach NAME [cmd…]`:

1. If `ZMX_DIR/NAME` answers Info, attach to it, whatever generation owns it.
2. Otherwise find the active generation (`role` over each `gen-*.ctl`):
   - none → spawn `agmux daemon` of the client's version and wait for its `.ctl`, bounded;
   - older than the client → spawn the client's version, which demotes it (below);
   - same or newer → use it.
3. Send `Create{name, argv, env, dir, size}` to its `.ctl`. The daemon publishes atomically; `AddressInUse`
   means someone else created it, so go back to step 1.
4. `ErrRetired` → re-read the active generation and repeat step 3.

## Demote

D1 is the current active (older), D2 the new daemon.

```
D2: start → bind .agmux/gen-<D2>.ctl, role = Starting
D2: TryLock(active.lock)
      ├─ acquired (D1 dead or absent) → last step
      └─ held → read D1 (.json / Info on .ctl)
D2: version(D2) <= version(D1) → exit; the client uses D1
D2 → D1: Demote{pid: D2, version: V2}                 (timeout T)
D1: role = Draining
      new Create → ErrRetired{successor: D2}
      in-flight Create completes in D1 (those sessions belong to D1)
D1: Unlock(active.lock)
D1 → D2: DemoteAck
D1: role = Retired; no sessions → clean up, exit
D2: Lock(active.lock), bounded
D2: role = Active, write gen-<D2>.json, serve Create
```

Rules:

- One way: a retired generation never becomes active again; the next client spawns a fresh daemon.
- Only an older version is demoted, so two agterm versions running at once never flip the role back and forth.
- D1 releases the lock only after it stops accepting Create, so two creating generations never coexist.

| Case | Behavior |
|---|---|
| D1 dead | lock free, D2 takes it at once |
| D1 does not answer `Demote` within T | D2 never steals the lock; it exits with an error the client reports |
| D2 dies between D1's `Unlock` and its own `Lock` | no active, D1 retired; the next client spawns a new daemon |
| Two D2s at once | both send `Demote`, D1 acks both, the lock picks one; the other sees an active of its version and exits |
| Create reaches D1 while `Draining` | `ErrRetired{successor}`, the client retries on D2 |

## Session and generation exit

pty EOF / `Wait` → drain output (0007) → write exit file (0005) → close clients → remove `NAME` → drop from the
map; a retired generation with no sessions left exits.
A retired generation keeps listening on its sockets to the end: upstream `zmx list` deletes a socket that
refuses a connection as stale.

## agterm-windows impact

- `zmx\<rev>` + `zmx\current` (`agterm-windows/Sources/agterm-win/main.swift`) already gives each version its
  own path. The installer or updater must not delete a `<rev>` folder while a generation runs from it; check
  `gen-*.json` (`binary`, `pid`).
- Switching from zmx to agmux needs a reset for Live sessions on 0.8.1 daemons.

## Prior art

`isachivka/agterm-remote` (Apache-2.0, Android app plus a Go bridge; no iOS or Swift client) has a Go zmx client,
`bridge/internal/zmxhold`, and a recording fake daemon, `zmxholdtest`. It is a size-holding client of upstream
zmx, not of agterm's patched leadership, but it pins wire facts agmux needs:

- zmx 1.x header, 8 bytes: tag (u8), protocol version (u8, `1`), two zero bytes, payload length (u32 LE).
  A 1.x daemon that reads any other version byte silently clears its whole receive buffer.
- Tags: Input 0, Output 1, Resize 2, Detach 3, Init 7.
- Init and Resize carry `ipc.Resize`: rows, cols, xpixel, ypixel as u16 LE. The zmx 1.x client sends it once;
  zmxhold also sends a 4-byte form for pre-1.0 daemons.
- A Resize with an empty payload from the daemon asks its new leader for its size.

## Verification

Debug runs against real binaries rather than unit tests: an agmux daemon under a real `zmx`/`zmx-win` client
and the reverse, with `scripts/zmx-patches/check.py` as the starting point.
