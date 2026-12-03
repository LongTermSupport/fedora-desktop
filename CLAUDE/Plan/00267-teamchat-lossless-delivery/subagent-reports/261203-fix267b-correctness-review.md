# Correctness review: 9cc09a111..a50c1cd7a, src-go/internal/teamchat

Scope: proto (limits.go, verdict.go), member/teamsync (budget.go, session.go), member/engine
(deliver.go, deliverloop.go, owe.go, recv.go, storewrite.go), member/state (store.go), and the
tests in the diff. The code was read only; nothing was run.

## Findings

### F1 (blocker): a drop bounced `rate` can still be delivered later, so the sender is told "bounced" for a message that is shown

- Where: `member/engine/storewrite.go:456-462` (addItems' `known` holds Pending and Ledger only),
  `member/engine/storewrite.go:157-165` (`view`'s SeenIDs: Pending and Ledger only), and
  `storewrite.go:481-486` (overflow), `storewrite.go:316-342` (writeFitting).
- What is wrong: this change adds drops whose verdict depends on time and room: overflow of an
  unheld agent item (pending's agent share full), and the hold-bound refusals (`ReserveBy` in
  `proto/verdict.go:520` and `teamsync/budget.go:616`). Each one lists the event in
  `Dropped` and owes a bounced receipt, but `Dropped` is neither in the Judge's `Seen` nor in
  addItems' `known`. When the same event is read again, it is judged again, and with room now
  it is `Deliver` and goes into pending. `AddDropped` dedupes the bounce, so nothing marks the
  delivery as a duplicate. The sender has already been told `bounced rate`, and the item is
  then delivered.
- Scenarios:
  1. writeFitting (new): a batch is refused because owed is full. The page that fits holds
     agent item E, which overflowed (agent share full), so E is in `Dropped` and its bounce is
     owed. Deliveries then drain pending. When the batch is fetched again, E is not Seen and
     not known, so `AddPending` succeeds: E is pending and delivered, and it was bounced.
  2. Restart: `ownedFloors` puts the floor below the oldest pending item, so a restart re-reads
     every later event. The flood and budget windows are in memory and are reset, so an event
     refused `rate` before the restart now gets a slot. It is delivered after its bounce.
  3. An admin NOTICE that overflow put only in the ledger is re-read and delivered. It stays in
     `Dropped`, so `dropped --redeliver` can show it a second time.
- Fix: treat a ledgered drop as seen. Add `Dropped` IDs to `view`'s SeenIDs and to addItems'
  `known`, at least for `rate` and `expired`. Add a test: overflow, room appears, then the
  same batch (or a restart re-read) must not re-add the item.

### F2 (should-fix): an admin notice refused by the delivery budget's hold bound is dropped with no ledger entry

- Where: `member/teamsync/budget.go:588-597` and `budget.go:12-14` (`budgeted` covers
  `KindNotice`), `teamsync/session.go:952-990`, `proto/bounce.go:31`.
- What is wrong: `admitted` turns a budgeted `Deliver` into `Drop` when its slot is more than
  `MaxHoldMs` away. That includes an admin NOTICE that is not carried. `Judge.Bounce` owes
  nothing to `SenderAdmin`, so the only effect is `j.drop`: a count and a log line. Nothing
  goes to `Dropped`. The engine's own `overflow` does ledger a notice "where `dropped --redeliver` reaches it", so this path breaks the invariant that every drop is ledgered.
  Before this diff the notice was held, never dropped. Note also that
  `proto/verdict.go:442` says the admin is not flood-limited.
- Scenario: the admin posts more notices than `deliver_per_sender` per window for over an
  hour, for example a bulk membership change. The later notices are lost, recorded only as a
  count.
- Fix: leave admin notices out of the budget's bound: `admitted` passes, or `budgeted`
  excludes the admin sender. Otherwise, emit a ledger-only `team.Bounce`-like entry for drops
  that owe no receipt.

### F3 (should-fix): oweRecorded dedupes by (ping, addressee), not by answer event, so a second distinct ack gets no receipt

- Where: `member/engine/owe.go:82`.
- What is wrong: the new skip
  `a.OriginMS <= p.DueMS && slices.Contains(p.Answered, i)` drops every on-time recorded
  answer from an addressee who already counts as answered. It is meant to stop a re-read of
  the same ack, but it also matches a different event from the same addressee.
- Scenario: X answers ping P on time with `done`. That is delivered as an item, and
  applyOutbox sets `Answered=[i]`. X then sends an on-time `ack` to P, a new event that is
  `Record`. oweRecorded skips it, so X never gets a recorded receipt for that event, and the
  receipt is silently missing. The same happens for a second ack, for example a client that
  re-sends with a new txn.
- Fix: key the dedupe on the answer's event ID, for example a set of recorded IDs kept in the
  store, or check against posted or owed receipt rows for `a.ID`. Add a test with two distinct
  on-time answers from one addressee.

### F4 (should-fix): writeFitting does not commit the flood and budget windows for the part it writes, so the re-fetch judges with fewer reservations

- Where: `member/engine/storewrite.go:316-342`, `teamsync/session.go:645-659`.
- What is wrong: `commitJudged` (windows) runs only when an answer persists. After a partial
  write, the items written are pending, so on re-fetch they are `IgnoreSeen` and reserve no
  slot. The events after them are re-judged against a window missing those reservations.
  Results:
  - (a) Later items get earlier slots than the first judging gave, which exceeds
    `recv_per_sender_minute` and `deliver_per_sender`.
  - (b) An event that the first judging refused past the bound, and that the page already
    bounced, can now be `Deliver`. That feeds F1.
- Scenario: 300 items from one agent, owed full. The page writes the first 256 (held). The
  re-fetch gives the remaining 44 slots computed as if those 256 did not exist.
- Fix: after writeFitting, keep the windows that the original judging produced. Or have the
  engine report the part written, so teamsync commits the windows for it. F1's fix covers (b).

### F5 (nit): a receive-window slot is spent on an event the budget then refuses

- Where: `proto/verdict.go:520` reserves in `j.Flood`; `teamsync/budget.go:616` can then
  refuse the same event.
- What is wrong: the refused event keeps its receive slot, so later events from that sender
  are pushed further out and more of them reach the bound.
- Fix: release the receive slot on a budget refusal, or check both bounds before reserving
  either.

### F6 (nit): the new forge back-off in recv works only when `ForgeUntil != 0`

- Where: `member/engine/recv.go:120`, `recv.go:544-546` (forgeHeld's refused bounce), and
  `recv.go:489-491` (settleRecorded's refused receipt).
- What is wrong: both paths set `NotBefore = wall + ForgeRetryEveryMs`, but `plan` skips an
  item only when `ForgeUntil != 0`. A restored item whose first re-check answers `provenance`
  goes straight to the drop path with `ForgeUntil == 0`. So does a `Record` item. Either one
  is re-fetched on every recv while the queue stays full, so the back-off does not take
  effect. The test sets `ForgeUntil` non-zero, so it does not cover this.
- Fix: skip on `NotBefore > wall` for any item that has no content in memory. Or set
  `ForgeUntil` on these paths.

### F7 (nit, tests)

- `member/engine/owe_test.go:177`: a leftover `t.Logf("DEBUG loaded ...")`.
- `member/engine/serve_test.go:~435`: the new helper `agentShareFull` and two tests were
  inserted between `TestAHeldItemPastTheAgentShareBouncesRate` and its doc comment. That
  comment now documents `agentShareFull`.
- `TestARecordedReceiptIsNotOwedAgainAfterARestart` proves the dedupe but not that a distinct
  later answer is still owed (F3).
- No test covers an overflowed item being re-read or re-fetched once room appears (F1).

### F8 (pre-existing, for the owner to decide): recv hands an item before its NotBefore slot

- Where: `member/engine/recv.go:116-121`.
- What is wrong: deliveries now wait for the slot (`deliveryItems`), but the recv plan skips
  only unproven pings. An item held by the receive window or the budget is handed by recv
  immediately. If a recv pull is meant to respect C4's hold, apply the same `NotBefore > wall`
  skip there.

### F9 (pre-existing, nit): a late answer re-read after a restart owes its recorded receipt again

- Where: `owe.go:82`.
- What is wrong: the new skip covers on-time answers only. A late `done` or `nack` is
  recorded, re-read after a restart and owed again, so the receipt is duplicated. It is not
  lost. Fixed together with F3 if the dedupe is keyed by event ID.

## Areas checked with nothing found

- `proto.Window.ReserveBy` / `nextSlot` / `take`: a refusal records nothing, a slot free now is
  always granted, and `Reserve` behaves the same as before. `HoldBy` / `HoldRefusal`: the
  deadline bound is chosen correctly. A ping whose deadline has passed still gets a free-now
  slot, and the stale and expired cases are decided earlier in `agent`.
- `bounce` rollback (storewrite.go:544-555): `AddDropped` dedupes by ID, so the delete removes
  only the new entry. `oweTo` frees a held entry before `AddOwed`, so held receipts are not
  lost on refusal.
- `settleRecorded`: owe applies to PEER/PING only, so it never sets `NotBefore` on a HUMAN or
  TIMEOUT item, and the store's slot rule holds. `c.drop(h, id, "")` cannot fail, so the
  "could not leave pending" branch is dead but harmless.
- `commitCopies` / `copies.settle`: notes and lines reach memory only for copies that were
  written. `hold` with an empty batch adds only the lines.
- `seenIDs` / `applyRedacts` / Persist's memory pruning are consistent with each other.
- `deliveryItems(h, wall)`: the slot filter matches the intent, and the test exercises it.
- `fitting`: the predicate is monotone in the prefix because lists only grow, so
  `sort.Search` is valid. A clone error stops the search and is returned.
- `withoutAnswers` and the overflow ordering in apply: oweRecorded already skips b's items, so
  an overflowed answer owes nothing and settles nothing.
- `state.Reserved` rename: mechanical.
