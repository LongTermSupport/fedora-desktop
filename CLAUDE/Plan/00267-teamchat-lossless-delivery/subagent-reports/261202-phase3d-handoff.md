# Plan 00267 Phase 3: handoff after the third review

Branch `ci/267-phase2`, worktree `untracked/wt267`.

## Done

- F44 (92e97b3d2) merged in (`0c73d11d8`): ccy 3.124.290, container 2.84.290, every changelog
  entry kept, a 3.124.290 entry for the landing.
- Coordinator decisions recorded in PLAN.md (hold horizon a constant, silent `none` overflow,
  forge retry design A), each reversible by the owner.
- Second review finding 3 proven real (red journalled) and fixed: a batch that owes more bounces
  than `outgoing` (128) can ever hold is written once it meets an empty queue; each bounce past
  the queue's room is withheld and logged, its drop owing none (`engine/storewrite.go`
  `dropWriter`). The judged drops are written before the rate overflows. ccy 3.124.291,
  container 2.84.291.
- Finding 4: `wiring/e2e_overflow_test.go`, a real link over fakehs with pending's agent share
  filled on disk.
- CI on the merge commit failed only in go-qa's analyzers: `project_duration_overflow` at the
  Phase 3 hold wait (`engine/deliverloop.go` `lookAt`, a Duration from `not_before - now` with no
  bound). Fixed as an instance of an existing rule: `holdWait` refuses past `HoldHorizonMs`
  (a wall clock stepped back), pinned in `TestAHeldItemWaitsForItsTime`. The analyzer cannot run
  here (arm64, #426), so the next CI run is its proof.
- Third review (`261202-phase3c-qa-review.md`): findings 1-5 fixed; 6 (the test's hardcoded
  agent share) left, as the engine tests do the same. A new owner decision is in PLAN.md (a
  withheld bounce is a sender not told).

## Left: Task 3.2's forge retry, design A (not started)

What the code offers, found while reading:

- The engine already holds the forge checker (`engine.Config.Forge`, used by sends in
  `engine/send.go` `forgeCheck`) and each team's roster (`proto.Forge` config), so no new wiring
  is needed to ask the forge from the deliver loop.
- The `proto.ForgeCheck` need not be stored in pending: the verdict carries it (`v.Forge`), and
  the engine keeps each item's verdict in `h.content`, or re-fetches and re-judges it
  (`recv.go` `refetch`) after a restart.
- teamsync turns a transient `unresolved`/`forge-rate` into a drop in `teamsync/forge.go`
  `forgeCheck` (line 121). Design A instead keeps the verdict `Deliver` with `NotBefore` a
  backoff and `HeldWhy` the reason.

Pieces, each test first:

1. `state`: `validHold` accepts `held_why` `unresolved` and `forge-rate`; a deadline field (the
   verb's answer timeout from the send time) within `sizePending`.
2. teamsync: hold instead of drop for the transient reasons; `provenance` stays a drop.
3. engine deliver loop (`lookAt`): a forge-held item that falls due is rechecked off the state
   goroutine; `proven` clears the hold, `provenance` drops and bounces, a transient answer holds
   again with a longer backoff until the deadline, then drops and bounces with its reason. The
   bounce is `Outgoing{Of, To: [From], State: bounced, Reason, AtMS}` with its drop, through the
   same `dropWriter` rules.
4. `recv`: it reads held items before their time (an open decision); a forge-held item must not
   be read before it is proven.
5. Status and the `held back:` line name a forge hold; changelog and version bump.

## Tooling faults met (for the coordinator to log)

- The project-containment guard resolves a relative redirect path against the session root, not
  the command's `cd` (already reported in the 3c handoff; met again).
- `mkplan.bash --journal` prints "wrote a action entry" (already reported; met again).
- The background-process advisory tells a sub-agent to create a session cron, which a sub-agent
  should not own.
