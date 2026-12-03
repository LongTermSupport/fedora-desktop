# Plan 00267 Phase 5: handoff after the F44 merge and the review fixes

Branch `ci/267-phase2`, worktree `untracked/wt267` (detached). Tip: the commit after e3de45d63
that carries this file.

## Done

- 5a7a8afb4: the 12 files left staged by an interrupted merge, committed by pathspec (each blob
  was from origin/F44's own history).
- 698f58acd: merge of origin/F44 0fc02b340. The two picker conflicts took F44 (this branch never
  touched those files). Plan index aged 00125 out to `Completed/README.md` (F44 itself carried 32
  completed rows). F44 had not changed claude-yolo since the merge base, so no version conflict.
- e3de45d63: Phase 5 review fixes (`261203-phase5-qa-review.md`, no blockers): `status <id>`
  over several teams without `--team`; judged kits in send states (coordinators and workers
  only, as receiptsTo, which settles review nit 6); help status's `dropped` definition and nit
  5's `recorded`; tests for the owed-bounce redelivery and a redelivered item's delivered
  receipt. ccy 3.124.346, container 2.84.346. Journal `JOURNAL/2026-12-03/002212Z-*`.
- `go test -race ./internal/teamchat/member/...` green; golangci-lint over engine, teamsync and
  cli: 0 issues.

## Left

- Phase 6 (proof), not started: Tasks 6.1-6.3 in PLAN.md.
- Phase 5 open decisions stand in PLAN.md (one page each way, kit memory only, skill at its
  size cap). The skill text was not changed by the fixes: `status <id>` needs no `--team` now.

## Tooling faults met

- project_containment judged `../untracked/scratch/...` written from the worktree's `src-go`
  against the main checkout (third time; already reported).
- `mkplan.bash --journal` still prints "wrote a action entry".
- CI's scope job refused 99cb692f3 and 29665564e only because the branch lacked F44's tip; the
  merge cures it.
