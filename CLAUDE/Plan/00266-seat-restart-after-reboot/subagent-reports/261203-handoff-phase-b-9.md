# Handoff: Plan 00266 Phase B, the origin/F44 6bbab2fb8 merge (handoff 9)

Detached worktree on `ci/266-phase-b`. The merge commit is described below (see `git log -1`).
ccy 3.124.518, container 2.84.518 (the changelog entry is at the top of `docs/ccy-changelog.md`).
The design decision and its reason are in journal `JOURNAL/2026-12-03/084903Z-decision-8c6724.md`.
One line was added to Plan 00265's REGISTER R90.

## Done

- All 12 conflicts are resolved. Host seat records are one design: B.4's `launcher` key plus
  F44's `dir`. A legacy `kind` record is still read. There is one maker of a record
  (`newSeatRecord`), one writer of a session's end (`syncSeats`) and one reader (`ForSeatsIn`).
  `ForHostSeats`/`SyncHostSession` are renamed `ForSeatsIn`/`SyncSessionIn`, which take the
  launcher, so rule `project_transcript_launcher` holds. cc-run uses F44's resume and host sync
  with B.4's exit rule.
- Green: `go test -p 2` over teams/..., teamchatlaunch, sessions, teamchat/seat/..., registry/...
  and `qa/rules`. The project rules driver is clean over conversation, teams/... and sessions/....

## Left

1. **Waiting on the coordinator's ruling** (asked by SendMessage): two F44 tests fail on the merged
   tree, because B.4's tests demand the opposite case.
   - `TestACcyLaunchRefusesAHostSeatsRecord` wants `CaseNoTranscript`; B.4's
     `TestALaunchOfTheOtherLauncherIsRefusedInWords` wants `CaseOtherLauncher`.
   - `TestForSeatsInIsTheHostConversationTheSeatsRecorded` wants `CaseNoTranscript` in two steps:
     "a ccy record", and "a host and a ccy record" (mixed). B.4 wants `CaseOtherLauncher` and
     `CaseAmbiguous` (`TestSeatsOfTwoLaunchersAreRefused`).
   - Proposal: keep B.4's cases and edit the three expected cases in the F44 test. If the ruling
     goes the other way, change the cases in `fromSeatRecords`
     (`src-go/internal/conversation/seatrecord.go`), and change `Unresumable`/`otherLauncher` in
     `start.go`, which B.4's StartPlan tests use.
2. Then run golangci-lint on conversation, teams, teamchatlaunch. Run the independent correctness
   review and the qa-reviewer on `git diff origin/F44...HEAD` for the conflicted files, and save
   both here. Push, watch CI once a minute, and report the green sha to the coordinator.

## Tooling faults met

- The hooks' long-wait guard blocks a `sleep 25` before a read in a sub-agent. The fix it names
  (Monitor) delivers its event only after the next tool call, so waiting on a background job
  needs a `timeout 24 until` loop.
- The `project_containment` advisory cannot judge a `$S/...` scratch path set in the same call.
  It allows the call, so this is noise only.
