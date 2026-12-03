# Handoff: Plan 00266 Phase B, after B.8, its reviews and B.5 finding 4

Branch `ci/266-phase-b`, detached worktree, tip `e41c77d00` (pushed; contains origin/F44
4bc89fc78). ccy 3.124.503, container 2.84.503. The worktree is clean; the F44 merge below was
started and aborted, so nothing of it is on disk.

## Done

- `ed6df446f`: Task B.8, `ccy-teams seats recent` (`src-go/internal/teams/seatrecent.go`).
- `2a1f6e9bc`: the reviews of f08302e80..HEAD (`261203-correctness-review-phase-b-8.md`,
  `261203-qa-review-phase-b-8.md`) acted on: the installed launcher (`registry.LauncherOf`, since
  `ccy` and `cc` are shell aliases), `project_seam_commands` flags a bare `ccy` or `cc`
  (`aliasOnly`), a seat listed only for its own launcher's record, the restore's gone-transcript
  way on first. Journal `JOURNAL/2026-12-03/082255Z-action-314d9f.md`.
- `c8c712f13`: origin/F44 4bc89fc78 merged (journal `082525Z-action-abd7d8.md`).
- `e41c77d00`: B.5 review finding 4 (journal `082935Z-action-94529c.md`).
- Owner question recorded under B.8 in PLAN.md (the stat-error sweep); on the owner's list.

## Left: merge origin/F44 6bbab2fb8 (Plan 00265 landed; ccy 3.124.517 / container 2.84.517)

The coordinator's range for this merge: ccy 3.124.518-519, container 2.84.518-519 (518 if one
bump does it). Push once, watch CI once a minute, send the green sha and the F44 it contains.

A plain `git merge origin/F44` conflicts in 12 files: `CLAUDE/GoProjectRules.md`,
`docs/ccy-changelog.md`, `docs/ccy.md`, the launcher and Dockerfile (versions),
`src-go/internal/conversation/seatrecord.go` (11 hunks) and its test,
`src-go/internal/teams/teamchatlaunch/{ccrun.go,verbs.go,verbs_test.go}`,
`src-go/qa/rules/{table.go,rules_test.go}`.

The seatrecord and ccrun conflicts are not textual: Plan 00265 implemented the same feature this
branch's Task B.4 did, independently. F44's 0a0a7c0ee ("#444: a host seat's conversation is
found") records a host cc session's seats as cc records and makes `SeatRan` read a cc record's
transcript from the host's Claude home; F44's 9e6588f51 adds `conversation.ForHostSeats` and
cc-run's `hostConversation` (a plain `cc --teams` resumes the recorded host conversation). This
branch's B.4 did the same with `SeatRan(checkout, seat, Where)` (`Ran.Launcher`,
`conversation.Here`), `RecordSeatsOf(launcher, ...)`, `ForSeats` over both launchers,
`RepairLauncher`, and rule `project_transcript_launcher`. Resolving needs one design kept and
the other's callers ported, with both sides' tests passing: read `git diff 4bc89fc78 origin/F44 -- src-go/internal/conversation src-go/internal/teams/teamchatlaunch` against
`git diff 3d19f00d0 HEAD -- same paths`. Which design wins may be a coordinator call; ask before
discarding either side's behaviour.

Run afterwards: `go test -p 2` over conversation, teams/..., sessions, teamchat/seat, registry;
golangci-lint over the same; the project rules with a driver built from the merged `src-go/qa`
(`go build -o <scratch>/driver ./driver`, then `go vet -vettool=<scratch>/driver <pkgs>`), and
`go test ./rules/` in `src-go/qa`.

## Tooling faults met (reported to the coordinator, unfiled)

- lint-on-edit runs no project rules (a bare-name exec reached commit).
- The project-containment guard resolves a relative path against `/workspace`, not the command's
  `cd`.
- The secret-path guard matched the regex `.*4` as the `.vault-pass*` glob.
- lint-on-edit fails edits to a rules testdata fixture whose unkeyed literal is deliberate.
- `git commit ... | cat` masks a rejected commit's exit status.
