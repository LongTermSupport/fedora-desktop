# Plan 00267 Phase 2: handoff

Phase 2 (Tasks 2.1-2.3) is built, reviewed (`261202-phase2-qa-review.md`, both MAJOR findings
fixed) and committed on `ci/267-phase2`. Phase 3 is not started: the agent stopped at its
context budget.

## Where things are

- Bounce selection: `src-go/internal/teamchat/proto/bounce.go` (`Bouncer.Bounce`, `RawTo`).
- Drop ledger and owed receipts: `member/state/store.go` (`Drop`, `Outgoing`, `AddDrop`,
  `AddOutgoing`, `OutgoingPosted`, `ReceiptRoom`, `Outgoing.Txn`).
- Written by the engine: `member/engine/storewrite.go` (`applyDrops`); posted state and change
  channel: `member/engine/receipts.go` (`OwedReceipts`, `ReceiptPosted`, `tellReceipts`).
- Sent by the team: `member/teamsync/receipts.go` (`owedReceipt`, `sendEach`, `reported`).
- Chosen in the receive path: `member/teamsync/session.go` (`sess.bounce`, called from `take`
  for a drop and from `ignored`).
- m.read never lost: `member/engine/deliverloop.go` (`handTo`), `member/engine/proof.go`
  (`prove`/`findLate` return an error).

## Next (Phase 3, DESIGN.md C3, C4)

- Task 3.1: `Pending` gains `NotBefore` (and `HeldSince`/`HeldWhy`); rule 10 `rate` and the
  budget `admit` (`teamsync/budget.go`) hold the item instead of dropping it; the deliver
  loop's `lookAt` skips items before `NotBefore`; a full agent share of pending bounces `rate`
  (via `sess.bounce`'s ledger path). Mind the store's entry size (`sizePending`) and the
  file-cap test, which pins the rounding.
- Task 3.2: a transient forge failure retries to a deadline; stale on replay is delivered marked
  late; a waiting-only verb whose sender gave up bounces `expired`.

## Open decisions

In PLAN.md under "Open decisions (Phase 2)": the human bounce's reply form, what is not
ledgered, an older link cannot read a store with drops, and a full `outgoing` queue stalls the
sync.
