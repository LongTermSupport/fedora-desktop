## 15:21 · action · —

Issue #563, Task 4.7h (Defence Before Fix). Cause: the old-range scan judged a path's owner by
its uid alone (oldrange_scan.go aggregator.add returned on !foreignUID(e.uid); oldrange_reown.go
reownDir the same), so a path with a mapped uid and an unmapped (old-range) gid was never
reported. Class: an owner judged by its uid alone.

RED (origin/F44 a9caeb500): TestEveryOwnerJudgeAgreesOnTheUidAndTheGid failed 5 owner cases
(old gid with the user's, root's or a current-range uid; an unmapped gid outside the old range;
an old gid past the current range's size); TestMoveShiftsOnlyTheUnmappedIDs failed 3 moves;
TestASharedInUseBaseLayerWithOldGidsIsHeld found no directory. The probe test's new gid-only
case failed against the F44 probe ("want .../real-gid/foreign, got []").

GREEN: package tests pass with -race, go vet and golangci-lint clean; the probe test passes 6/6.
Sweep found move(), the triage's unshiftable mark and tasks/podman-store-ownership-probe.yml in
the same class; all fixed in the same commit.
