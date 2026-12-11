# CI flakes

An intermittent failure is looked up here by test name or log text before it is investigated, and gets an entry
once it is understood. A flake is never skipped or allowlisted in the API gate: re-run the failed job, and treat a
second failure as a real one.

## ssh attach times out on windows-11-arm

- Test: zmx-win Pester, `zmx behind sshd`, usually `passes a resize of the client's terminal through to the session`.
- Log: `RuntimeException: Timed out after 30s: the ssh client to attach` (`ZmxTestHelper.ps1`, `Wait-Until`).
- Seen on windows-11-arm only, on both sides:
  - agmux, cmd.exe: stage 4w (zmx-win #19); api.yml run 48759814048 attempt 1, passed on re-run;
  - reference zmx, powershell.exe: stage 3, CI run 48575058435 (zmx-win #19).
- Cause: the runner's OpenSSH client and sshd under ConPTY on arm64 sometimes do not finish the attach within 30 s;
  the test fails before anything about the session is checked.
