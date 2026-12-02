# qa-reviewer: Plan 00269 Task 3.2 part one (the classification)

Verdict: pass with nits, nothing blocking. Reviewed the staged diff (`seatadd/lost.go`,
`lost_test.go`, PLAN.md, the journal entry).

## Checked clean

- A seat a session holds is never lost: `PoolSeat.Held` is inside the pool seat directory and a
  placement swaps in atomically, so the pools alone cover a held seat.
- No read failure becomes "none held": only a missing pool root is empty; every other read error,
  a non-key entry and a pool-read error are errors.
- S29's refusals (version, team, prefix, a handle outside the prefix) and S30's two exclusions
  (this checkout's and another's) are tested through the production functions over real store
  paths.
- Plan and code agree; no public-repo leaks.

## Findings and what was done

1. (should fix) The held-seat claim had no test: **fixed**, a held seat with a `held/` directory
   and a session copy is tested not lost.
2. (should fix) Two error paths untested: **fixed**, a non-key pool entry and an unreadable team
   pool are tested as errors.
3. (should fix) A seat being placed (`<seat>.new-<claim>`, skipped by `system.PoolSeats`) read as
   lost, so a recovery could reissue a credential mid-placement: **fixed**, `teamSeats` counts a
   claim directory as held (red then green recorded in the journal).
4. (nit) Entries silently skipped: an unparseable seat name in a team pool is now an error
   (fixed with 3). A non-directory at the pool root or in a team pool is still skipped: the pools
   hold only directories, so a file there is no seat.
5. (nit) Duplicate or unsorted handles in the list are not refused: left; the classification does
   not depend on the order, and a duplicate only repeats a row (Task 3.2's question can dedupe).
6. (nit) A long line in PLAN.md: the formatter rewraps it.
7. (nit) The handoff file was unstaged: staged in the same commit.

Not run: `qa-all.bash` (sub-agent rule) and the go gate (#426 on arm64).
