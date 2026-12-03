# Plan 00267 Phase 3: handoff after two review rounds

Branch `ci/267-phase2`, worktree `untracked/wt267`. Built test first, red runs journalled in the
two 2 Dec entries at 21:36Z and 21:47Z.

## Done

- First review (`261202-phase3a-qa-review.md`): findings 1-4, 6, 7 fixed. `proto.HoldHorizonMs`
  (one hour, open decision in PLAN.md), `Window.Slot`/`SlotBy` refuse past it; every agent item
  carries an overflow (`Overflow.Bounce` is `*state.Outgoing`, nil with bounce `none`);
  `stale_replay_test.go` drives the real replay; `team.Item.HeldBack` and `heldBackWritten`.
- Second review (`261202-phase3b-qa-review.md`): findings 1, 2, 5, 6, 7 fixed.
  `proto.HoldBound` caps a ping awaiting an answer at its deadline (`expired`); `Persist` drops
  the answers of overflowed items before `applyOutbox`. ccy 3.124.270, container 2.84.270.
- Task 3.2's forge retry: the two designs are written up in PLAN.md's open decisions
  (recommended A, pending with a recheck state). Not built: it waits for that choice.

## Left

1. Second review finding 3: a batch owing more bounces than `outgoing` (cap 128) has room for is
   refused whole, and refused again on refetch. Needs a test that proves or disproves it, then a
   bound (for example, an overflow drop whose bounce does not fit is kept with bounce `none`).
2. Second review finding 4 (first review finding 5): one teamsync-to-`Persist` round trip with
   a full agent share (the wiring e2e world, a store seeded with the agent share).
3. Task 3.2's forge retry, once the design is chosen.
4. A third qa-reviewer pass over Phase 3, then Phase 4.

## Tooling faults met (for the coordinator to log)

- The project-containment guard resolves a relative path in a Bash redirect against the session
  root, not the command's `cd`, so `cd <worktree>/src-go && ... > ../untracked/...` is refused as
  a write outside the repository.
- The error-hiding guard denies `i, _ := slices.BinarySearch(...)` (a discarded bool, not an
  error) and `at, _ := ...` of a bool.
- `mkplan.bash --journal` prints "wrote a action entry" (article).
- `qa-changed`'s go gate cannot run on arm64 (#426, known).
