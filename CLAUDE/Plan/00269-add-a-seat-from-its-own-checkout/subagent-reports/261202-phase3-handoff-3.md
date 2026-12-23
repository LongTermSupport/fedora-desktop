# Plan 00269 Phase 3 handoff (sixth seat, Task 3.2 part one)

The worktree is `untracked/wt269`, detached at the tip of `ci/269-seat-add`. Task 3.2 is in
progress: S30's classification is built (`src-go/internal/teams/seatadd/lost.go`, tests in
`lost_test.go`). Its review is `261202-qa-review-task32a.md`. CCY_VERSION was not touched (no file
under `files/var/local/claude-yolo/` changed).

## Correction to handoff 2

A seat a running session holds does not leave the pool: `PoolSeat.Held` (`teamchat/paths/ paths.go`, the `held/` directory) keeps the session's copy inside the pool seat's directory. So
`lostHere` reads only the pools (`store.Pool()`, each checkout key's `system.PoolSeats`); the
sessions directory is not needed. `teams/seatcheckouts` (v1) is not used.

## What is built

- `enrolledListed(doc, team, pre)`: reads `member list`'s document (S29), refuses another
  version, team or prefix or a handle outside the prefix, answers the enrolled handles with their
  times as `*int64` (nil is "not known").
- `lostHere(listed, store, team)`: the listed handles in no checkout's pool on this machine. A
  seat being placed (its `<seat>.new-<claim>` directory) counts as held, so it is never reissued
  mid-placement. An unreadable pool, or a pool entry that is no checkout key or seat, is an error.

## Left in Task 3.2 (next seat)

1. **The `Lister` seam** beside `Issuer`: `SSHIssuer.List` sends `{"v":1,"op":"list","team":T, "prefix":P}` to `sshServeArgv` after the same route check and rule probe
   (`sshissuer.go:53-87`); `SudoIssuer.List` runs `teamchat-admin member list --team T --prefix P` through `Sudo.Capture`. Chosen by `Adder.issuer`'s switch (`seatadd.go:251`); consider
   having `issuer` answer one value with both methods.
2. **In `Add`** (`seatadd.go:205`): after the prefix, list, `enrolledListed`, `lostHere`. With a
   lost seat at a terminal: S31's question through `a.Pick` (`flow.Here` crumbs for `seats add`,
   `flow.LaunchTeam` for a launch, as `askFetch` does at `seatadd.go:315`), rows "Recover that
   seat" (one per lost seat, told apart by enrolment date and last sign-in, "not known" for nil)
   and "Add a new seat". Headless with a lost seat: 78, S33's words. Recover itself is Task 3.3;
   until then the recover row can return a named "not built" error, or Task 3.2 and 3.3 land
   together.
3. **Review items** (2): a failure whose stdout holds a `"bundle"` was issued, so S28's words,
   not "nothing was issued" (`SudoIssuer.Issue`, `SSHIssuer.Issue`); (3) the issued-not-placed
   pipe at `seatadd.go:239` gives way to S28's words once R90's detector (Plan 00265 Task 4.2) is
   red on it.

## Open decisions

- 3.1-a (in PLAN.md): `last_login_ms` is always null; the question must word a null as "not
  known".

## Tool faults met

- The Bash safe-mode guard refuses `cmd; echo "exit $?" >> file` (no `set` prelude), so a
  background QA run's exit cannot be appended to its log that way; the background task's own exit
  status was read instead. Not a fault of the guard, noted for the next seat.
