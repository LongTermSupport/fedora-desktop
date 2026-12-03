# Plan 00267 Phase 5: handoff after Tasks 5.1 and 5.3

Branch `ci/267-phase2`, worktree `untracked/wt267`. The commit carrying this file is the tip.

## Done

- Task 5.1's link half: `Serve` answers `status.sent` (`engine/sendstate.go`);
  `team.Team.SendStates`, built in `teamsync/sendstate.go` (one backward page of 100 of main
  for `--all-open`, `GetEvent` for an id, one page of the reports room for the receipts).
  Tests `engine/sendstate_test.go`, `teamsync/sendstate_test.go`.
- Task 5.3: `team.Notices.Kits` (memory only, `teamsync/kits.go`, noted after each judge in
  `session.go` and the reports faults in `reports.go`); `records.Member.Kit` (own kit for
  self); help status defines the kit on both records; the skill (kit `skill.txt` and the
  plugin `SKILL.md`, identical) names `status <id>`, `--all-open`, `dropped`, `--redeliver`,
  and is at 8186 of its 8192 bytes.
- Red and green journalled (`JOURNAL/2026-12-02/235819Z-*`, `JOURNAL/2026-12-03/000710Z-*`).
- Phase 5 open decisions in PLAN.md.

## Left

- The qa-reviewer pass on Phase 5 (read-only; its report into this folder), and its blockers.
- Merge origin/F44 in after that (ccy 3.124.340+/container 2.84.340+ on conflict: keep the
  higher versions and both changelog entries).
- CI on the pushed tip, then the sha to the coordinator.

## Worktree hazard

wt267 carries another seat's STAGED work for Plans 00282/00283 (teams/shutdown, winddown,
picker, board, docs/agent-bus.md, both PLAN.md). It is not 00267's: commit only by pathspec
(`git commit -F msg -- <paths>`), never a bare `git commit`. The coordinator was told.

## Tooling faults met

- lint_on_edit reports "parallel golangci-lint is running" as a lint FAILURE (a deny) when a
  background golangci-lint runs: the file was never judged.
- project_containment judges a relative `../untracked/scratch` redirect from the worktree's
  `src-go` against the main checkout (met again).
- `mkplan.bash --journal` still prints "wrote a action entry".
