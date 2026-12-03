# Correctness review: 9ec75ec23..b6f151e76, teamchat (proto, member/state, team, engine, teamsync)

Scope: the Plan 00267 residual fixes in `src-go/internal/teamchat` (the slots a partial write
keeps, the recorded-answer list, recv held to NotBefore). The merged Plan 00282 work is out of
scope. Targeted tests run and passing: `TestAPartWrittenKeepsItsBudgetSlots`,
`TestALateAnswersRecorded...`, `TestASecondDistinctAnswer...`, `TestARecvHandsNoItemBeforeItsSlot`,
`TestABatchOfMoreHeldItemsThanTheQueueHoldsAdvances`.

## F1 (should-fix): a written bounce keeps its flood slot and takes it again when re-judged

**Where:** `member/engine/storewrite.go:352` (`idsOf(b, es[:n])` names bounces and overflowed
items) with `member/teamsync/session.go:676-694` (`commitWritten`) and
`member/engine/storewrite.go:157-168` (`view`: `SeenIDs` is pending and ledger only, not
`Dropped`).

**What is wrong:** `commitWritten` assumes that every id in `PartWritten.IDs` is "seen" when the
batch is fetched and judged again, so it will not take a slot a second time. That holds for an
item added to pending. It does not hold for:

- a bounce, which goes to `Dropped`
- an item that overflowed pending's agent share, which also goes to `Dropped`

`View.Seen` does not read `Dropped`. So `Judge` (verdict.go:232) does not ignore these events,
and the agent rule calls `Flood.ReserveBy` again (verdict.go:520). Some bounces hold a flood slot
from their first judging:

- a ping or text the delivery budget refused (`admitted` turns a Deliver into a Drop after
  `agent()` reserved its receive slot)
- an event the forge check dropped after `judgeRoom` reserved its slot

For each such bounce, the sender ends up with two receive-window slots, and with one more on
every later partial-write round. In that round the bounce is in `es[:n]` again: `apply` skips
it as known, but `idsOf` still names it.

**Scenario:** the receipt queue is nearly full. A batch holds 12 PEERs from one agent, and the
budget refuses the 11th and 12th, which are bounced `rate`. `writeFitting` writes a prefix that
includes bounce #11, so its flood slot is recorded into `t.flood`. On the re-fetch, #11 is not
Seen, is judged again, and reserves a second slot. That sender's next posts are held, or past
`MaxHoldMs` dropped `rate`, earlier than `RecvPerSenderMinute` allows. A queue that stays full
across several rounds compounds this.

**Suggested fix:** name in `PartWritten.IDs` only the ids the next `View` will report as Seen.
That means the items `apply` actually added to pending: the keys of `added`, plus unproven pings
added without a verdict. Leave out bounces and overflowed items. The other option is to add
`Dropped` ids to `View.SeenIDs`, but that changes re-read semantics more widely. Then add a
teamsync test whose fake `writePart` writes a bounce and asserts the sender's flood count after
the re-judge.

## F2 (should-fix): `Window.Taken` grows without bound on long-lived windows

**Where:** `proto/limits.go:289,300,313` (every Admit/Reserve/ReserveBy appends to `Taken`) and
`member/teamsync/forge.go:57-68` (`spentChecks.w`, which lives as long as the team goroutine).

**What is wrong:** `Taken` is cleared only by `commitJudged` and by `copyWindow` (which leaves it
out). The forge-check limiter `spentChecks.w` is never copied. `Prune` trims `Times` but not
`Taken`, so each uncached forge check adds one `Slot` that is never freed. `loadgen`'s `g.flood`
has the same leak, though that is a test tool.

**Scenario:** a link runs for weeks with steady ping traffic. Every uncached forge check adds one
`Slot` to `spentChecks.w.Taken`, so memory grows linearly with traffic and is never reclaimed.

**Suggested fix:** make the recording opt-in. One way is a `Window.Track bool` (or a separate
`Tracking` wrapper) that only the judging copies set. The other is to clear `Taken` in `Prune`
and call `Prune` from every long-lived holder.

## F3 (nit): the partial-write test covers neither the flood window nor bounces

**Where:** `member/teamsync/budget_test.go` `TestAPartWrittenKeepsItsBudgetSlots`;
`world_test.go` `fakeEngine.writePart`.

**What is wrong:** the fake writes only items, and only into pending, so every written id is
Seen on the re-fetch. The test proves the budget side. It does not cover the receive-flood side
(`j.flood.Taken` and `t.flood.Record`), and it does not cover the case where the real engine
names bounces and overflowed items (F1). `TestAWindowListsTheSlotsItTook` covers `Record` only at
the unit level.

**Suggested fix:** add a test where `RecvPerSenderMinute` is the binding limit, and one where the
written part includes a bounce, with the fake putting it in `Dropped` as the engine does.

## F4 (nit): one duplicate recorded receipt after upgrade, and past the cap

**Where:** `member/engine/owe.go:77-91` and `member/state/recorded.go`.

**What is wrong:** the old test (on time and the addressee already in `p.Answered`) is replaced
by `WasRecorded(a.ID)` alone. Two cases now owe the recorded receipt again when the answer is read
again from the floor:

- a store written before this change, whose `recorded` list is absent: an on-time ack that was
  already recorded
- once the list holds more than 512 answers to pings still in the outbox. The outbox can hold
  256 pings with 16 addressees each, so that many live answers is possible.

**Scenario:** the member upgrades, then restarts and re-reads an on-time ack at its floor. The
addressee receives a second `recorded` receipt.

**Suggested fix:** keep the old on-time and `Answered` test as a second guard (`|| a.OriginMS <= p.DueMS && answered(p, a.From)`), unless re-answering on time is meant to owe again. Either way,
say in the plan that the duplicate is accepted.

## F5 (nit): the written part's slots can be out of order with the slots of events not yet written

**Where:** `member/engine/storewrite.go:377-387` (`entriesOf` sorts by `SentMS`) and
`member/teamsync/session.go:684-693`.

**What is wrong:** the written part is a prefix in send order, but slots were taken in timeline
order. When `origin_server_ts` is not monotonic in the timeline, a written event's slot may have
been pushed later by an event that was not written. That event is re-judged at the new `now` and
may take an earlier slot. The result is a gap, a slightly longer hold, and never an overbooking.
No action needed beyond being aware of it.

## Areas checked with nothing found

- `proto.Window.Record`, `take` and `Reserve`: slots are recorded in judging order onto a
  `t.flood` that has not changed since the copy (the single session goroutine;
  `judgingHold` covers the builder), so `Times` stays sorted for `nextSlot` and `recent`.
- `reserving`: it is wrapped around `judgeRoom`'s judge, `take`'s `admitted` and the relay
  check. Replayed events use a private window, so their slots are correctly not kept. The relay
  wrapper takes no slots (`Fetched` admits no flood). Human items are not budgeted, so the
  relay-id/post-id mismatch has no effect.
- `commitJudged` niling `Taken`, and `copyWindow` leaving out `Taken`, give no cross-judging
  leakage for `t.flood` and `t.budget`.
- `PartWritten`: `Unwrap` keeps `errors.Is(err, state.ErrFull)` and `errors.As(*FullError)`
  working for every caller. `sess.persist` passes the error through unchanged. `oweFull` and
  `writeFitting` are exclusive by list.
- The recorded list:
  - memory follows disk, because `changeLocked` works on a JSON deep clone and `roll` and
    `slices.Delete` cannot alias the held store
  - `fitting` mutates only clones
  - entry size (two 44-character event ids, about 108 bytes) is within `sizeRecorded` 112
  - `checkRecorded` refuses malformed and duplicate entries
  - `omitempty` keeps old stores readable
  - `PruneRecorded` after `pruneOutbox` is in the same write
- `oweRecorded`: dedupe within one batch through `AddRecorded`; an answer delivered as an item
  is still skipped. On a later re-read the item is Seen and produces no answer.
- The recv `NotBefore` gate: it now matches `deliver.go:228` and `deliverloop.go`. `wait` polls
  every `waitRetry` while held items are pending, so a held item is handed at its slot. `inbox`
  uses only `plan.teams`, so held items are still listed.
