# CI flakes

An intermittent failure is looked up here by test name or log text before it is investigated, and gets an entry
once it is understood. A flake is never skipped or allowlisted in the API gate: re-run the failed job, and treat a
second failure as a real one.

## ssh attach times out on windows-11-arm

- Test: zmx-win Pester, `zmx behind sshd` (either Describe), any test that waits for the ssh client; often
  `passes a resize of the client's terminal through to the session` or `attaches with agterm's attach line passed as one word`.
- Log: `RuntimeException: Timed out after 30s: the ssh client to attach` (`ZmxTestHelper.ps1`, `Wait-Until`).
- Seen on windows-11-arm only, on both sides:
  - agmux, cmd.exe: stage 4w (zmx-win #19); api.yml run 48759814048 attempt 1, passed on re-run;
  - reference zmx, powershell.exe: stage 3, CI run 48575058435 (zmx-win #19);
  - agmux before #37 (b4cc6b0), powershell.exe: win-repro run 48892478860, 2 of 3 passes failed in one job;
  - agmux, cmd.exe, the one-word attach: api.yml run 48887144663 (#39), both attempts.
- Cause: the runner's OpenSSH client and sshd under ConPTY on arm64 sometimes do not finish the attach within 30 s;
  the test fails before anything about the session is checked.

## ZMX_HOLD_UNTIL_ATTACH times out on Windows

- Test: zmx-win Pester, `ZMX_HOLD_UNTIL_ATTACH (0013)`, any of its tests.
- Log: `RuntimeException: Timed out after 10s: session 't-hold-…' to appear`.
- Seen on agmux on every Windows image, before and after #37: api.yml runs 48883422793 (main) and 48887136108 (#39);
  win-repro run 48892478860, 1 of 18 suite passes on e737ac5 and 1 of 18 on b4cc6b0 (before #37).
- Cause: not traced. The rate does not differ before and after #37, so it is not that change's.
