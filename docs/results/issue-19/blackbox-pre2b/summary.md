# Black-box baseline before stage 2b

agmux at 5dc3c8b (stage 2a) plus `agmux new`, driven through `scripts/zmx-shim.sh` by zmx 1.0.1's own
suites; the same suites against zmx 1.0.1 are the reference.

| suite | zmx 1.0.1 | agmux 2a |
|---|---|---|
| bats (zmx-win test/) | 79 ok / 0 not ok | 34 ok / 45 not ok |
| check.py (agterm patches) | 38 PASS / 1 FAIL | 11 PASS / 26 FAIL, then a traceback at `run` |

- Most bats failures are 20 s timeouts: `zmx run` sends Run (9), which 2a answered with Unsupported, and the zmx
  client waits forever.
- The one reference FAIL, "an exited shell's hangup-ignoring background worker is ended with the session", is
  this container: its PID 1 does not reap orphans, so the killed worker stays a zombie and `kill(pid, 0)`
  still succeeds. agmux and zmx leave the same `Z` process.
