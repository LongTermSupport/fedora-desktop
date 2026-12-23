# Plan 00267 Task 3.2: handoff after the forge retry

Branch `ci/267-phase2`, worktree `untracked/wt267`.

## Done

- CI on e71f9f9a6 (the go-qa `project_duration_overflow` fix) passed: every QA (diff) job green.
- Task 3.2's forge retry, design A (a66594495 and the review-fix commit after it):
  `proto.ForgeRetry`/`ForgeHeld`, pending's `held_why` takes `unresolved`/`forge-rate`,
  teamsync holds instead of drops (budget keeps the forge reason), `Refetch` judges as
  replayed, the engine rechecks a due forge-held item through `Refetch` (`forgehold.go`:
  `forgeRecheck`, `forgeDrop`), and neither a delivery nor `recv` shows it before it is proven.
- Found and fixed: `deliveryItems` ignored `not_before`, so an item a limit held went early
  beside a due one (red journalled).
- qa-reviewer: `261202-phase3e-qa-review.md`. Findings 1 (a held answer gone stale was lost
  silently; red journalled) and 2 (no delivery-loop recheck test) fixed. Its notes are PLAN.md
  open decisions (e), (f).
- ccy 3.124.292, container 2.84.292, changelog entry.

## Left

- CI on the review-fix commit: check it (the `qa.yml` runs list, select its head_sha).
- Phase 4 (receipts at each point) is not started. PLAN.md's Phase 3 open decisions (a)-(f)
  name what Task 3.2 left for Phases 4 and 5 (a rejudge drop's bounce and count, the `held back:` line naming a forge hold, a held answer's settlement).

## Tooling faults met (for the coordinator to log)

- The error-hiding guard (R-ERROR-HIDING) denied a test file for `at, _ := lookAt(...)`, whose
  discarded value is a `time.Duration`, not an error.
- The background-process advisory again tells a sub-agent to create a session cron.
- `mkplan.bash --journal` still prints "wrote a action entry".
