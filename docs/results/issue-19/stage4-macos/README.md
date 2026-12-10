# Stage 4 (macOS pty) and parity on macOS, Linux and Windows

Local runs on 2026-12-10, agmux at this commit, against zmx 1.0.1. The test suites are zmx-win's `windows` branch
with PR #20, which sizes the large `zmx write` for macOS and makes the reattach signal test portable.

| platform | suite | zmx | agmux |
|---|---|---|---|
| macOS 27.2 arm64 | bats (79) | 79 / 0 / 0 | 79 / 0 / 0 |
| macOS 27.2 arm64 | agterm check.py (39) | 39 / 0 / 0 | 39 / 0 / 0 |
| macOS 27.2 arm64 | check-linux.sh, vt | | 15/15 |
| Linux arm64 (docker, golang:1.25-bookworm) | bats (79) | 79 / 0 / 0 | 79 / 0 / 0 |
| Linux arm64 (docker) | agterm check.py (39) | 39 / 0 / 0 | 39 / 0 / 0 |
| Linux arm64 (docker) | check-linux.sh, vt | | 15/15 |
| Windows 11 Pro amd64, powershell.exe | Pester (81) | 71 / 0 / 10 | 71 / 0 / 10 |
| Windows 11 Pro amd64, cmd.exe | Pester (81) | 70 / 0 / 11 | 70 / 0 / 11 |

Passed / failed / skipped. No test differs between the two sides anywhere. The Windows skips are the ssh suites
(sshd was not set up on the shared host) and, under cmd, one cwd test, alike on both sides.

- The large write: macOS types it through a 1 KiB tty input queue, so zmx gets about 4 KB/s there (16 KB 2 s,
  48 KB 11 s, 96 KB 23 s, 400 KB over 90 s). The test writes 48 KB on macOS and 400 KB elsewhere. agmux types
  macOS writes one line per done marker: 400 KB in 6–10 s.
- The docker run found a shim divergence: zmx's `run` sessions are always bash, but the shim created them in
  `$SHELL`. With `/bin/sh` (dash) a 64 KB write line passed the 4 KiB canonical line limit and was cut. GitHub's
  runners set `SHELL=/bin/bash`, which hid it. The shim now creates them in bash.

Files: `*-blackbox.md` and `windows-*.md` are `suite-summary.py` output, `*-check.md` is `check-linux.sh` output.
