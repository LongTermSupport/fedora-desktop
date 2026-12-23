# Plan 00267 Phase 3: handoff

Task 3.1 and the stale half of Task 3.2 are built and committed on `ci/267-phase2`, test first
(red runs in the two JOURNAL entries of 2 Dec, 21:17Z). `go test ./internal/teamchat/...` and
`golangci-lint run ./internal/teamchat/...` pass on arm64; the go gate cannot run here (#426).
The phase review (`261202-phase3a-qa-review.md`) says FIX-BEFORE-MERGE. Its findings are open:
the agent stopped at its context budget.

## Where things are

- Holding: `proto/limits.go` `Window.Slot`; rule 10 in `proto/verdict.go` (the `default:` arm
  after `j.stale`); the budget in `member/teamsync/budget.go` `sess.budget`. Pending's
  `not_before`, `held_why` and `late`, with `validHold`, are in `member/state/store.go`.
  `lookAt` in `member/engine/deliverloop.go` waits on `wallMS`.
- The bound: `team.Overflow` (`member/team/team.go`), built by `sess.overflow` and `bounceOf`
  in `teamsync/session.go`, and used by `apply` and `addDrop` in `engine/storewrite.go`.
  `overflowCounts` counts and logs the rate drops.
- Stale on replay: `Judge.Replayed`, set in `judgeRoom`; `Judge.lateOnReplay`; `Entry.Late`
  and `lateLine` in `proto/envelope.go`; `deliver.entry` maps `Late`.

## Next: fix the review findings, then the forge retry

1. **MAJOR 1, unbounded slots.** Give `Slot` a horizon: a slot later than now plus the horizon
   is not recorded, and is refused. Past it, rule 10 drops `rate` (a bounce), and the budget
   sends the item down `take`'s drop path. Proposed horizon: one hour. Add it to "Open
   decisions" and test it with a flood larger than the agent share.
2. **MAJOR 2, the stall.** An agent item that owes no bounce (an admin notice, an item that
   carries a receipt) has no `Overflow`, so a full agent share still refuses its batch. Always
   attach an `Overflow`: the `rate` drop, with `Bounce: BounceNone` and no outgoing when nothing
   is owed. That needs `Overflow.Bounce` to become `*state.Outgoing`. The drop stays in the
   ledger for Phase 5's `dropped --redeliver`.
3. **MAJOR 3.** Add a teamsync test that sends a stale event through the real replay check
   (`replay_flood_test.go` shows how to drive a replay). Assert `late` in pending, and an
   `expired` bounce for a review ping.
4. **MINOR.**
   - `HeldBack` is counted before the write, so an item that later overflows is still counted.
   - Test `sess.overflow` together with `apply`.
   - Rewrap the 130-column comment at `engine/storewrite.go:213`.
   - `Window.Admit` appends the current time after slots booked in the future. Insert in
     order, or state why a key is never used by both.
5. **Task 3.2's forge half** (DESIGN row 42). A transient `unresolved` or `forge-rate` from
   `teamsync/forge.go` `forgeCheck` today becomes a drop. To retry it durably, either hold the
   item in pending with a recheck state, which the delivery side must forge-check before it
   delivers, or keep the floor below it until a deadline. Both are design choices: write them
   up before building.

Then Phase 4 (receipts at each point).

## State

- CI run 46969429730 on cc89d7f06 was still running (only "QA (diff, go)" open) at handoff.
- `qa-changed.bash` ran over this diff before the commit (`untracked/scratch/qa-changed-3.txt`).
