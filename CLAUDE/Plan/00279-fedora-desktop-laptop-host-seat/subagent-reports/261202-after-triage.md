# After-triage accepts a placed seat

## Defect

After a deploy that placed the seat, `triage.bash` failed its last leg: the team-admin
checkout's place script, run with `--check`, exits 1 and says the seat is already in this
user's pool. That is the state a deploy leaves, so the after-triage failure was false.

## Fix

- `lhs_check` (`_laptop-host-seat.inc.bash`) passes the leg when the check exits 1 and its kept
  output says the seat is already in this user's pool, and prints one line saying so. Any other
  failure, including another exit status with the same line, still fails the leg. The text
  match is deliberate; its class is logged as issue #489.
- `lhs_run_in_checkout` (`_laptop-host-seat-run.inc.bash`) returns the place script's own exit
  status when the script fails, so the caller can tell 1 from other statuses.

## Tests

`test_place_laptop_seat.py`: the stub place script gained an already-placed mode. New tests:
an already-placed `--check` passes the leg; the same line with exit 64 fails it;
`test_a_failing_check_fails_the_leg` also asserts that no already-placed message is printed.
Red before each fix, green after; shellcheck clean.

## Review

qa-reviewer: PASS WITH FINDINGS. Fixed: a test that could not fail (replaced), and the rescue
covering every exit status (narrowed to 1). Left as is: the run log shows the script's `[FAIL] ... exited 1` line before the `[OK]` line that explains it.
