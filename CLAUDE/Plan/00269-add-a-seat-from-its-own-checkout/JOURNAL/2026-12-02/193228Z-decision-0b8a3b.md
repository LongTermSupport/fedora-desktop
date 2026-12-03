## 19:32 · decision · —

Task 3.1 corrected after its qa-reviewer pass (`subagent-reports/261202-qa-review-task31.md`).

The earlier entry's reason for decision 3.1-a was wrong in part: root does read a team's roster
file itself, owner-checked (`restore/validate.go`, `carry/seal.go`). `member list` now reads it
that way instead of the child's `team.view`: no child, no lock, nothing written.
`enrolled_ms` is an enrolled handle's roster `since_ms` (the add's time, or the last park's for a
member parked and returned); 3.1-a is now only the last sign-in, which needs the homeserver's
devices and so the child.

`member serve` skipped the carry gate (Run judges it on serve's own, empty, arguments): serve now
judges it on the verb it runs. The new tests (`TestMemberServeListIsCarryGated`,
`TestMemberListOfATeamWithNoRoster`, the `enrolled_ms` check) were written before the code
change, but their red against the view version was not run separately; the reviewer's reading
of the old code is the evidence that they would fail. Green after the change.
