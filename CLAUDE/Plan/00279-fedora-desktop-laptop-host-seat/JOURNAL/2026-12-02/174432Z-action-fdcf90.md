## 17:44 · action · —

Review of the after-triage fix (qa-reviewer, PASS WITH FINDINGS) found two gaps, now closed.

- The test said to prove "the line does not rescue a failing place" could not fail: the stub
  prints the line only under `--check`, and the place leg never reads its output. The earlier
  entry's claim was therefore not demonstrated. It is replaced by a `--check` that prints the
  already-placed line but exits 64: that must still fail the leg.
- Any non-zero exit was rescued by the line. `lhs_run_in_checkout` now returns the place
  script's own exit status when it fails (1 for its other failures), and `lhs_check` rescues
  only status 1 with the already-placed line in the kept output.

Red: the new exit-64 test failed against the first fix. Green: 10 of 10 pass; shellcheck clean
on both includes, triage.bash and deploy.bash. The matched text is the line the place script
printed in the owner's after-deploy triage, as the coordinator reported it ("already in this
user's pool ... nothing was pulled or placed"). The run log still shows the script's `[FAIL] ... exited 1` line before the `[OK] already placed` line that explains it.
